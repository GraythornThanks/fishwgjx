package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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
	s := &server{boot: randomCode(9), storage: storage{db: db, path: path}, speed: speed, rev: time.Now().UnixMilli()}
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
	for i := range w.Players {
		w.leave(i)
	}
	// Settle everything up to this launch at the *previous* rate. An
	// explicit override takes effect only after this boundary.
	w.useLegacySpeed(original, s.speed)
	w.advance(time.Now().UnixMilli(), w.Speed, false)
	if s.speed != 0 {
		w.Speed = s.speed
	}
	s.speed = w.Speed
	return s.save()
}

// v25 and older did not record a clock rate. The first launch or restore
// uses the supplied rate for the missing history, as those versions did.
func (w *World) useLegacySpeed(original, requested int) {
	if original < 26 && requested != 0 {
		w.Speed = requested
	}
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

func decodeWorld(data []byte) (*World, int, error) {
	var w World
	if err := json.Unmarshal(data, &w); err != nil {
		return nil, 0, fmt.Errorf("读取世界数据失败: %w", err)
	}
	original := w.Version
	if w.Version == 1 {
		// Technology was always stored on the seat, including tasks in progress.
		isLab := func(b Building) bool { return b.Kind == "lab" }
		for i := range w.Players {
			p := &w.Players[i]
			p.Buildings = slices.DeleteFunc(p.Buildings, isLab)
			p.Blueprint = slices.DeleteFunc(p.Blueprint, isLab)
		}
		w.Version = 2
	}
	if w.Version == 2 {
		for i := range w.Players {
			w.Players[i].PatrolLimit = 2
			w.Players[i].Totals.Discoveries = w.Players[i].Discoveries
		}
		w.Version = 3
	}
	if w.Version == 3 {
		w.migrateMarch()
		w.Version = 4
	}
	if w.Version == 4 {
		w.beginRecords()
		w.Version = 5
	}
	if w.Version == 5 {
		// Frontier strength begins at zero. There are no retroactive raids.
		w.Version = 6
	}
	if w.Version == 6 {
		if err := w.migrateIslands(); err != nil {
			return nil, original, err
		}
		w.Version = 7
	}
	if w.Version == 7 {
		// Empty formation preferences retain the previous allocation order.
		w.Version = 8
	}
	if w.Version == 8 {
		// No retroactive participation or raid protection.
		w.Version = 9
	}
	if w.Version == 9 {
		for i := range w.Players {
			p := &w.Players[i]
			for j, b := range p.Blueprint {
				p.Blueprint[j] = shape(b, Point{})
			}
			if len(p.Blueprint) > 0 {
				p.LayoutRev[0] = 1
			}
		}
		w.Version = 10
	}
	if w.Version == 10 {
		// Existing inspections unlock their landmarks. Never re-grant
		// a research reduction that may already have been applied.
		w.Version = 11
	}
	if w.Version == 11 {
		// Old saves know today's total, not the contribution of each holding.
		// Preserve it inside the same 24-point ceiling until the next day.
		for i := range w.Players {
			p := &w.Players[i]
			p.HonorToday = HonorSources{Prior: p.Daily}
		}
		w.Version = 12
	}
	if w.Version == 12 {
		// Existing sorties keep their original departure and direction.
		w.Version = 13
	}
	if w.Version == 13 {
		// Orders accepted before launch order was recorded use their original
		// start time and target to break simultaneous combat ties.
		w.Version = 14
	}
	if w.Version == 14 {
		// The first new conquest starts the consolidation clock.
		w.Version = 15
	}
	if w.Version == 15 {
		// Past standings retain the original ranks. Count only new hours.
		w.Version = 16
	}
	if w.Version == 16 {
		// Existing routes remain single-destination orders.
		w.Version = 17
	}
	if w.Version == 17 {
		// Older orders used the level at contact. Use the last persisted tier,
		// before any time away is applied. Keep already deployed units intact.
		for i := range w.Players {
			if m := w.Players[i].March; m != nil && m.Kind != "carrier" && m.Enemy < 0 {
				m.Threat = w.Level
			}
		}
		w.Version = 18
	}
	if w.Version == 18 {
		// Preserve any existing choice, with no retroactive lock or new order.
		for i, a := range w.Away {
			if a != nil {
				a.Special = w.Players[i].Special
			}
		}
		w.Version = 19
	}
	if w.Version == 19 {
		// Existing guard priorities remain valid. Only future contacts may
		// draw additional units. Do not touch fighters already in a battle.
		w.Version = 20
	}
	if w.Version == 20 {
		// Only active radars can supply the formerly missing corners. Don't
		// infer anything about old positions or another player's instruments.
		for i := range w.Players {
			p := &w.Players[i]
			if len(p.Seen) != N*N {
				return nil, original, fmt.Errorf("席位 %d 的探索记录长度无效", i+1)
			}
			for _, b := range p.Buildings {
				if b.Kind == "radar" && b.Point.valid() {
					p.revealRadar(b.Point)
				}
			}
		}
		w.Version = 21
	}
	if w.Version == 21 {
		// Prior battles have aggregate summaries only.
		w.Version = 22
	}
	if w.Version == 22 {
		w.Version = 23
	}
	if w.Version == 23 {
		w.Version = 24
	}
	if w.Version == 24 {
		w.Version = 25
	}
	if w.Version == 25 {
		w.Speed = defaultSpeed
		w.Version = 26
	}
	if w.Version == 26 {
		// Existing deployments retain their selected path and exact ETA.
		w.Version = 27
	}
	if w.Version == 27 {
		// A previous browser can bind its own account once. Drop all invite
		// codes and never grant anonymous access to an occupied commander.
		var old struct{ Sessions [4]string }
		if err := json.Unmarshal(data, &old); err != nil {
			return nil, original, err
		}
		for i, token := range old.Sessions {
			if token != "" {
				w.Accounts[i] = account{Legacy: digest(token)}
			}
		}
		w.Version = 28
	}
	if w.Version == 28 {
		// Existing players stay enabled and registration stays open. A zero
		// LastLogin means that no login has been observed since the upgrade.
		w.Version = 29
	}
	if w.Version != saveVersion {
		return nil, original, fmt.Errorf("无法识别存档版本 %d，原文件未改动", original)
	}
	if err := w.validate(); err != nil {
		return nil, original, fmt.Errorf("存档检查失败，原文件未改动: %w", err)
	}
	return &w, original, nil
}

func (w *World) validate() error {
	if err := w.checkAccounts(); err != nil {
		return err
	}
	if !between(w.Speed, 1, maxSpeed) {
		return errors.New("世界倍率异常")
	}
	if !between(w.Level, 2, len(costs)+1) || w.Time < 0 || !between(w.LevelAt, 0, w.Time) || w.War < 0 || w.War > w.Time || w.LastMS < 0 || !between(w.Fraction, 0, 999) || len(w.Sites) == 0 {
		return errors.New("世界时间、等级或地图异常")
	}
	if w.PactAt != 0 && (w.PactAt < 0 || !between(w.PactCandidates[0], 0, 3) || !between(w.PactCandidates[1], 0, 3) || w.PactCandidates[1] <= w.PactCandidates[0]) {
		return errors.New("互助盟约候选席位无效")
	}
	if w.AlliedUntil > 0 && (!between(w.Allies[0], 0, 3) || !between(w.Allies[1], 0, 3) || w.Allies[0] == w.Allies[1]) {
		return errors.New("互助盟约的席位无效")
	}
	for i, s := range w.Sites {
		if s.ID >= len(HonorSources{}.Points) || !s.valid() || !w.areaOpen(s.Point) || s.Area != s.Point.area() || s.Infested && (s.Kind != "relay" || s.Owner >= 0 || !borderSpot(s.ID)) || !between(s.HeldSince, 0, w.Time) || s.ID != i+1 || !between(s.Owner, -1, 3) {
			return fmt.Errorf("地点 %d 异常", i+1)
		}
	}
	ids := map[int]bool{}
	var occupied [N * N]bool
	for i := range w.Players {
		p := &w.Players[i]
		if a := w.Away[i]; a != nil && !between(a.Special, 0, 3) {
			return fmt.Errorf("席位 %d 离线专精异常", i+1)
		}
		if p.Report != nil && !between(p.Report.NewSpecial, 0, 3) {
			return fmt.Errorf("席位 %d 离线报告异常", i+1)
		}
		if !between(p.Lag, 0, aidInterval-1) || !between(p.Aid, 0, maxAid) {
			return fmt.Errorf("席位 %d 追赶进度无效", i+1)
		}
		if !between(p.LastExpansion, 0, w.War) || !between(p.ExchangeAt, 0, w.War+Day) {
			return fmt.Errorf("席位 %d 战线整备时间无效", i+1)
		}
		if !p.HonorToday.valid(p, w) {
			return fmt.Errorf("席位 %d 今日荣誉明细不符", i+1)
		}
		if p.ID != i || !p.Home.valid() || !p.Mech.valid() || !w.areaOpen(p.Mech) || len(p.Seen) != N*N || !between(p.Metal, 0, Capacity) || !between(p.Focus, 0, 2) || !p.validSpecial(w.Time) {
			return fmt.Errorf("席位 %d 状态异常", i+1)
		}
		if !between(p.ResearchLead, 0, (8+len(islands))*researchPerRuin) || p.Totals.ResearchSeconds < 0 || p.Totals.ResearchSeconds+p.ResearchLead > (8+len(islands))*researchPerRuin {
			return fmt.Errorf("席位 %d 遗迹科研进度异常", i+1)
		}
		if err := p.checkLayouts(); err != nil {
			return err
		}
		for j, plan := range w.HomePlans[i] {
			if !w.validHomePlan(p, plan) {
				return fmt.Errorf("席位 %d 第 %d 份家园方案异常", i+1, j+1)
			}
		}
		if !p.Formation.valid(p.guardSlots()) || !validSquad(p.TrainGoal, p.capacity()) {
			return fmt.Errorf("席位 %d 训练或编队计划异常", i+1)
		}
		if !between(p.PatrolLimit, 1, maxPatrols) || !between(p.Fraction, 0, Hour-1) || !between(p.Waste, 0, Hour-1) || p.PendingRefund < 0 {
			return fmt.Errorf("席位 %d 收支或托管异常", i+1)
		}
		if a := w.Away[i]; a != nil && (!between(a.Time, 0, w.Time) || !between(a.War, 0, w.War) || !between(a.Metal, 0, Capacity)) {
			return fmt.Errorf("席位 %d 离线时间或库存异常", i+1)
		}
		for _, lv := range p.Lv {
			if !between(lv, 1, w.Level) {
				return fmt.Errorf("席位 %d 等级异常", i+1)
			}
		}
		for _, b := range p.Buildings {
			n := catalog[b.Kind].Size
			if !w.areaOpen(b.Point) || !between(b.HeldSince, 0, w.Time) || n == 0 || !b.Point.valid() || !b.Point.add(n-1, n-1).valid() || !between(b.Dir, 0, 3) || !between(b.ID, 1, w.Next) || ids[b.ID] {
				return fmt.Errorf("席位 %d 建筑 %d 异常", i+1, b.ID)
			}
			for y := range n {
				for x := range n {
					tile := b.Point.add(x, y)
					if tile.area() != b.Point.area() || ground[tile.Y][tile.X] != '.' || occupied[tile.idx()] || islandRoad(tile) {
						return fmt.Errorf("席位 %d 建筑 %d 地形或占地异常", i+1, b.ID)
					}
					occupied[tile.idx()] = true
				}
			}
			ids[b.ID] = true
		}
		if p.count("hq") != 1 || p.count("mine") == 0 || p.count("barracks") == 0 {
			return fmt.Errorf("席位 %d 缺少基础建筑", i+1)
		}
		for lane, t := range p.Jobs {
			if len(p.Queues[lane]) > 3 {
				return fmt.Errorf("席位 %d 等待队列过长", i+1)
			}
			validIndex := func(i int) bool {
				if lane == 2 {
					return between(i, 0, len(units)-1)
				}
				return between(i, lane*3, lane*3+2)
			}
			if t != nil && t.Replaced != 0 && (lane != 2 || !between(t.Replaced, 1, 5) || t.Replaced == t.Index+1) {
				return fmt.Errorf("席位 %d 改训记录异常", i+1)
			}
			if t != nil && (!validIndex(t.Index) || t.End <= w.Time || t.Start > t.End) {
				return fmt.Errorf("席位 %d 任务异常", i+1)
			}
			for _, index := range p.Queues[lane] {
				if !validIndex(index) {
					return fmt.Errorf("席位 %d 队列异常", i+1)
				}
			}
		}
		for _, r := range p.Recovery {
			if !between(r.Index, 0, len(units)-1) || r.Count <= 0 {
				return fmt.Errorf("席位 %d 维修记录异常", i+1)
			}
		}
		if !w.validRecon(p) {
			return fmt.Errorf("席位 %d 的巡察路线异常", i+1)
		}
		if p.Mission == "scout" && (!between(p.ScoutSeat, 0, 3) || p.ScoutSeat == i) {
			return fmt.Errorf("席位 %d 侦察目标异常", i+1)
		}
		if p.SearchTarget != 0 {
			t := w.site(p.SearchTarget)
			if t == nil || t.Kind != "ruin" || len(p.Route) == 0 || t.Point != p.Route[len(p.Route)-1] {
				return fmt.Errorf("席位 %d 探索目标异常", i+1)
			}
		}
		for _, cell := range p.Avoid {
			if !between(cell, 0, N*N-1) {
				return fmt.Errorf("席位 %d 路径障碍异常", i+1)
			}
		}
		for _, pt := range p.Route {
			if !pt.valid() || !w.areaOpen(pt) {
				return fmt.Errorf("席位 %d 机甲路线异常", i+1)
			}
		}
		if m := p.March; m != nil {
			valid := len(m.Route) > 0 && m.End > w.War && between(m.Enemy, -1, 3)
			if m.Kind == "pvp" {
				valid = valid && m.Enemy >= 0 && w.Players[m.Enemy].building(m.Target) != nil && w.Players[m.Enemy].building(m.Target).Kind == "outpost"
			} else if m.Kind == "carrier" {
				valid = valid && m.Enemy == -1
			} else {
				valid = valid && w.site(m.Target) != nil && (m.Kind == "camp" || m.Kind == "relay") && w.site(m.Target).Kind == m.Kind && w.site(m.Target).Owner == m.Enemy
			}
			if m.Exchange != 0 {
				valid = valid && m.Kind == "relay" && w.exchangeFree(p, m.Exchange)
			}
			if m.Flank {
				valid = valid && m.Enemy >= 0 && !m.Pilot && flankRange(m.Route[0], m.TargetAt) && m.Arrive-m.Start >= 600
			}
			if !valid {
				return fmt.Errorf("席位 %d 出征记录异常", i+1)
			}
		}
	}
	if err := w.checkOperation(); err != nil {
		return err
	}
	if err := w.checkCharts(); err != nil {
		return err
	}
	if err := w.checkRecords(); err != nil {
		return err
	}
	if err := w.checkReplays(); err != nil {
		return err
	}
	if err := w.checkSignals(); err != nil {
		return err
	}
	return w.checkFights()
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
		for i, n := range s.online {
			if n == 0 {
				s.w.leave(i)
			} else {
				s.w.resume(i)
			}
		}
		s.w.advance(now.UnixMilli(), s.speed, false)
		// Verify the database is writable even if the clock did not move.
		if _, err := s.db.Exec("UPDATE world SET state=state WHERE id=1"); err != nil {
			s.pauseWrites(err)
			return
		}
		if err := s.save(); err != nil {
			s.pauseWrites(err)
			return
		}
		s.failed = false
		s.rev++
		log.Println("存档写入已恢复")
	}
	s.tick()
	if s.w.LastMS == 0 {
		return
	}
	if now.Sub(s.flushed) >= 5*time.Second {
		if err := s.save(); err != nil {
			s.pauseWrites(err)
			return
		}
	}
	if !now.Before(s.nextBackup) {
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
