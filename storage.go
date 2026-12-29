package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const worldTable = "CREATE TABLE world (id INTEGER PRIMARY KEY, state BLOB NOT NULL)"
const snapshotRow = "SELECT state FROM world WHERE id=1"

type storage struct {
	db   *sql.DB
	path string
	// saved is the last durable version. A failed write must not leave the in-memory
	// world ahead of the one that will be loaded after a restart.
	saved                        []byte
	flushed, nextBackup, retryAt time.Time
	failed, backupWarning        bool
}

func openDB(path string, readOnly bool) (*sql.DB, error) {
	dsn := path
	if path != ":memory:" {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		name := filepath.ToSlash(abs)
		if !strings.HasPrefix(name, "/") {
			name = "/" + name
		}
		u := url.URL{Scheme: "file", Path: name}
		if readOnly {
			u.RawQuery = "mode=ro"
		}
		dsn = u.String()
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// Zero means no override. It is never stored or used for simulation.
func openServer(path string, speed int) (*server, error) {
	if !between(speed, 0, maxSpeed) {
		return nil, fmt.Errorf("倍率应在 1 至 %d 之间", maxSpeed)
	}
	calendar, err := loadCalendar(path)
	if err != nil {
		return nil, err
	}
	fresh := true
	if path != ":memory:" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, err
		}
		info, err := f.Stat()
		f.Close()
		if err != nil {
			return nil, err
		}
		fresh = info.Size() == 0
	}
	db, err := openDB(path, false)
	if err != nil {
		return nil, err
	}
	s := &server{calendar: calendar, boot: randomCode(9), storage: storage{db: db, path: path}, speed: speed, rev: time.Now().UnixMilli()}
	if err := s.load(fresh); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *server) load(fresh bool) error {
	if _, err := s.db.Exec("PRAGMA locking_mode=EXCLUSIVE"); err != nil {
		return err
	}
	if fresh {
		s.w = newWorld()
		if s.speed != 0 {
			s.w.Speed = s.speed
		}
		s.speed = s.w.Speed
		s.w.Market.begin(time.Now().UnixMilli(), s.speed, [maxPlayers]bool{})
		return createWorld(s.db, s.w, &s.saved)
	}
	data, err := readSnapshot(s.db)
	if err != nil {
		return fmt.Errorf("无法打开存档，请确认文件完整且没有其他主机正在使用该存档: %w", err)
	}
	w, original, err := decodeWorld(data)
	if err != nil {
		return err
	}
	if original < saveVersion {
		name := fmt.Sprintf("before-v%d-to-v%d-%s.db", original, saveVersion, time.Now().Format("20060102-150405.000000000"))
		if err := s.backup(name, data); err != nil {
			return fmt.Errorf("升级前备份失败，原存档未改动: %w", err)
		}
	}
	s.w = w
	// Settle offline positions before applying any new quote speed.
	w.Market.advance(time.Now().UnixMilli(), w.Speed, rand.IntN)
	if s.speed != 0 && w.Speed != s.speed {
		if w.Market.Until > 0 {
			now := time.Now().UnixMilli()
			w.Market.Until = now + max(1, (w.Market.Until-now)*int64(w.Speed)/int64(s.speed))
		}
		w.Speed = s.speed
	}
	s.speed = w.Speed
	return s.save()
}

// Create the schema and the first row together, so a partial first boot cannot
// be mistaken for a valid empty world.
func createWorld(db *sql.DB, w *World, stored *[]byte) error {
	data, err := json.Marshal(w)
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(worldTable); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO world(id,state) VALUES(1,?)", data); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if stored != nil {
		*stored = data
	}
	return nil
}

func readSnapshot(db *sql.DB) ([]byte, error) {
	var check string
	if err := db.QueryRow("PRAGMA quick_check").Scan(&check); err != nil {
		return nil, err
	}
	if check != "ok" {
		return nil, errors.New("SQLite 完整性检查失败")
	}
	var data []byte
	if err := db.QueryRow(snapshotRow).Scan(&data); err != nil {
		return nil, err
	}
	return data, nil
}

// Upgrading a v28/v29 world transfers identities only. No former resource,
// building or progression carries a price or advantage in the new market.
func decodeWorld(data []byte) (*World, int, error) {
	var raw struct{ Version int }
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, 0, err
	}
	var w World
	switch raw.Version {
	case 28, 29:
		var prior struct {
			Accounts           []account
			Players            []Player
			RegistrationClosed bool
		}
		if err := json.Unmarshal(data, &prior); err != nil || len(prior.Accounts) != 4 || len(prior.Players) != 4 {
			return nil, 0, errors.New("原账号存档不完整")
		}
		w = *newWorld()
		w.RegistrationClosed = prior.RegistrationClosed
		for i, a := range prior.Accounts {
			a.Browsers = nil
			w.Accounts[i] = a
			if prior.Players[i].Name != "" {
				w.Players[i] = prior.Players[i]
			}
		}
	case 30, 31, 32, 33, saveVersion:
		if err := json.Unmarshal(data, &w); err != nil {
			return nil, 0, err
		}
		w.Version = saveVersion
		if raw.Version < 33 {
			// Legacy quotes and positions occupy the first four slots (gold
			// included). Never reprice a position in the middle of a round.
			for i := range w.Market.Quotes {
				for j := 4; j < assetCount; j++ {
					w.Market.Quotes[i][j] = assetsList[j].Open
				}
			}
		}
		if raw.Version < 32 {
			for i := baseSeats; i < maxPlayers; i++ {
				w.Players[i].Name = corners[i]
				w.Market.Books[i] = Wallet{Cash: startCash}
				w.Market.Floor.Agents[i].home(i)
			}
		}
		if raw.Version == 30 {
			w.Market.Floor = newFactory()
			if w.Market.Phase == "live" {
				w.Market.Floor.Last = time.Now().UnixMilli()
			}
		}
	default:
		return nil, 0, fmt.Errorf("不支持存档版本 %d，请使用独立的交易所存档", raw.Version)
	}
	if raw.Version < saveVersion {
		m := &w.Market
		if m.Phase == "waiting" {
			w.Market = newMatch(m.Number, rand.IntN)
		}
		if len(m.Quotes) < history || !between(w.Speed, 1, maxSpeed) || !between(m.Signal, 0, len(news)-1) {
			return nil, 0, errors.New("原市场存档异常")
		}
		if err := m.validateQuotes(); err != nil {
			return nil, 0, err
		}
		now := time.Now().UnixMilli()
		// Preserve the last real positions and prices. No retrospective
		// dividends for time before the continuous market existed.
		for i := range w.Accounts {
			if w.claimed(i) {
				m.occupy(i, now)
			}
		}
		m.begin(now, w.Speed, m.Human)
	}
	if err := w.validate(); err != nil {
		return nil, 0, err
	}
	return &w, raw.Version, nil
}

func (s *server) save() error {
	data, err := json.Marshal(s.w)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, s.saved) {
		if _, err = s.db.Exec("INSERT OR REPLACE INTO world(id,state) VALUES(1,?)", data); err != nil {
			return err
		}
		s.saved = data
	}
	s.flushed = time.Now()
	return nil
}

func (s *server) pauseWrites(err error) {
	log.Printf("存档写入失败，暂停推进并等待重试: %v", err)
	var previous World
	if err := json.Unmarshal(s.saved, &previous); err != nil {
		panic(err)
	}
	s.w = &previous
	s.failed = true
	s.retryAt = time.Now().Add(5 * time.Second)
	s.rev++
}

func (s *server) pulse(now time.Time) {
	if s.failed {
		if now.Before(s.retryAt) {
			return
		}
		if _, err := s.db.Exec("UPDATE world SET state=state WHERE id=1"); err != nil {
			s.pauseWrites(err)
			return
		}
		s.failed = false
		s.rev++
	}
	s.tick()
	if !s.failed && !now.Before(s.nextBackup) {
		s.dailyBackup(now)
	}
}

func (s *server) health(rw http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	paused, warning := s.failed, s.backupWarning
	s.mu.Unlock()
	status := http.StatusOK
	if paused {
		status = http.StatusServiceUnavailable
	}
	jsonResponse(rw, status, map[string]any{"ready": !paused, "backupWarning": warning, "version": saveVersion})
}
