package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const dailyBackups = 7

func (s *server) backupDir() string {
	return filepath.Join(filepath.Dir(s.path), "backups", filepath.Base(s.path))
}

func inspectFile(path string) (*World, int, error) {
	db, err := openDB(path, true)
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()
	data, err := readSnapshot(db)
	if err != nil {
		return nil, 0, err
	}
	return decodeWorld(data)
}

// VACUUM INTO takes a consistent SQLite snapshot even while the main database
// is locked by this host. Publish only a complete, verified copy.
func (s *server) backup(name string, expected []byte) error {
	if s.path == ":memory:" {
		return nil
	}
	dir := s.backupDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	target := filepath.Join(dir, name)
	if _, err := os.Stat(target); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.CreateTemp(dir, ".saving-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := s.db.Exec("VACUUM INTO ?", temp); err != nil {
		return err
	}
	db, err := openDB(temp, true)
	if err != nil {
		return err
	}
	data, err := readSnapshot(db)
	db.Close()
	if err != nil {
		return err
	}
	if !bytes.Equal(data, expected) {
		return errors.New("备份内容校验失败")
	}
	if _, _, err = decodeWorld(data); err != nil {
		return err
	}
	f, err = os.OpenFile(temp, os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	err = f.Sync()
	f.Close()
	if err != nil {
		return err
	}
	return os.Rename(temp, target)
}

func (s *server) dailyBackup(now time.Time) {
	if s.path == ":memory:" {
		return
	}
	y, m, d := now.Date()
	s.nextBackup = time.Date(y, m, d+1, 0, 0, 0, 0, now.Location())
	name := "daily-" + now.Format(time.DateOnly) + ".db"
	file := filepath.Join(s.backupDir(), name)
	_, err := os.Stat(file)
	switch {
	case errors.Is(err, os.ErrNotExist):
		err = s.backup(name, s.saved)
	case err == nil:
		_, _, err = inspectFile(file)
	}
	if err == nil {
		err = s.pruneDaily()
	}
	if err != nil {
		s.nextBackup = now.Add(15 * time.Minute)
		log.Printf("自动备份未完成，15 分钟后重试: %v", err)
	}
	if s.backupWarning != (err != nil) {
		s.backupWarning = err != nil
		s.rev++
	}
}

func (s *server) pruneDaily() error {
	entries, err := os.ReadDir(s.backupDir())
	if err != nil {
		return err
	}
	var days []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasPrefix(name, "daily-") || !strings.HasSuffix(name, ".db") {
			continue
		}
		if _, err := time.Parse("daily-"+time.DateOnly+".db", name); err == nil {
			days = append(days, name)
		}
	}
	sort.Strings(days)
	for _, name := range days[:max(0, len(days)-dailyBackups)] {
		if err := os.Remove(filepath.Join(s.backupDir(), name)); err != nil {
			return err
		}
	}
	return nil
}

// Restore to an unused path only. Players keep their accounts and progress,
// but old browser cookies no longer authorize access to the restored world.
func restoreFile(source, dest string, requestedSpeed int) error {
	w, original, err := inspectFile(source)
	if err != nil {
		return fmt.Errorf("不能恢复该备份: %w", err)
	}
	w.useLegacySpeed(original, requestedSpeed)
	for i := range w.Accounts {
		a := &w.Accounts[i]
		a.Browsers = nil
		if a.Legacy != "" {
			// Restored legacy owners need the host's offline account binding.
			a.Legacy = digest(randomCode(32))
		}
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return errors.New("恢复目标已存在，请用 -db 指定一个全新的文件名")
	}
	if err != nil {
		return err
	}
	f.Close()
	keep := false
	defer func() {
		if !keep {
			os.Remove(dest)
		}
	}()
	db, err := openDB(dest, false)
	if err != nil {
		return err
	}
	err = createWorld(db, w, nil)
	db.Close()
	if err != nil {
		return err
	}
	if _, _, err = inspectFile(dest); err != nil {
		return err
	}
	keep = true
	return nil
}
