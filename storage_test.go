package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupRotationAndRestore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "开拓 四席 #1.db")
	s, err := openServer(path, 30)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if _, err := openServer(path, 30); err == nil {
		t.Fatal("two servers obtained write access")
	}
	s.w.Sessions[0] = randomCode(24)
	run(t, s.w, &s.w.Players[0], Action{Kind: "build", Item: "mine", At: s.w.Players[0].Veins[1]})
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2028, 2, 23, 23, 59, 59, 0, time.FixedZone("SGT", 8*3600))
	for i := 0; i < 12; i++ {
		now := day.AddDate(0, 0, i)
		s.dailyBackup(now)
		if s.backupWarning || s.nextBackup.Sub(now) != time.Second {
			t.Fatal("invalid schedule", now, s.nextBackup)
		}
	}
	files, err := os.ReadDir(s.backupDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 7 || files[0].Name() != "daily-2028-02-28.db" {
		t.Fatalf("rotation: %v", files)
	}
	source := filepath.Join(s.backupDir(), files[2].Name())
	if err := restoreFile(source, path, 0); err == nil {
		t.Fatal("live save overwritten")
	}
	dest := filepath.Join(dir, "还原 游戏.db")
	if err := restoreFile(source, dest, 0); err != nil {
		t.Fatal(err)
	}
	w, v, err := inspectFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !w.RequireCode || v != saveVersion || w.Keys != s.w.Keys || w.Players[0].count("mine") != 2 || w.Sessions[0] == s.w.Sessions[0] || w.Sessions[0] == "" || w.Sessions[1] != "" {
		t.Fatal("restored seat or economy differs")
	}
	before, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if err := restoreFile(source, dest, 0); err == nil {
		t.Fatal("non-empty restore destination accepted")
	}
	after, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("existing destination changed")
	}
	if err := os.WriteFile(source, []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := restoreFile(source, dest+".bad", 0); err == nil {
		t.Fatal("corrupt restore source accepted")
	}
	if _, err := os.Stat(dest + ".bad"); !os.IsNotExist(err) {
		t.Fatal("partial destination created")
	}
}

func TestNoMigrationWithoutBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.db")
	s, err := openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	s.w.Version = 1
	s.w.build(&s.w.Players[0], "lab", Point{20, 15}, 0, 0)
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	s.db.Close()
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "backups"), []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := openServer(path, 1); err == nil {
		t.Fatal("migration started without a verified copy")
	}
	if _, v, err := inspectFile(path); err != nil || v != 1 {
		t.Fatal("original was modified", v, err)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(path), "backups")); err != nil {
		t.Fatal(err)
	}
	next, err := openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer next.db.Close()
	list, err := os.ReadDir(next.backupDir())
	if err != nil || len(list) != 1 {
		t.Fatal("missing upgrade backup", err)
	}
	if _, v, err := inspectFile(filepath.Join(next.backupDir(), list[0].Name())); err != nil || v != 1 {
		t.Fatal("backup is not old version")
	}
	if next.w.Version != saveVersion || next.w.Players[0].count("lab") > 0 {
		t.Fatal("did not migrate")
	}
}

func TestRejectInvalidWorld(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*World)
	}{
		{"future", func(w *World) { w.Version = saveVersion + 1 }},
		{"level-clock", func(w *World) { w.LevelAt = w.Time + 1 }},
		{"aid", func(w *World) { w.Players[0].Aid = maxAid + 1 }},
		{"lag", func(w *World) { w.Players[3].Lag = aidInterval }},
		{"fog", func(w *World) { w.Players[0].Seen = nil }},
		{"job", func(w *World) { w.Players[0].Jobs[0] = &Task{Index: 999, Start: 3, End: 30} }},
		{"terrain", func(w *World) { w.Players[3].Buildings[0].Point = Point{79, 79} }},
		{"march", func(w *World) { w.Players[2].March = &March{Target: 0, Enemy: -5, Kind: "pvp", End: 10} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "game.db")
			s, err := openServer(path, 30)
			if err != nil {
				t.Fatal(err)
			}
			tc.change(s.w)
			if err := s.save(); err != nil {
				t.Fatal(err)
			}
			s.db.Close()
			if _, err := openServer(path, 30); err == nil {
				t.Fatal("invalid world opened")
			}
			db, err := openDB(path, true)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			data, err := readSnapshot(db)
			if err != nil || !bytes.Equal(data, s.saved) {
				t.Fatal("original changed")
			}
		})
	}
}

func TestWriteFailureAndRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.db")
	s, err := openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	s.w.LastMS = time.Now().Add(-time.Hour).UnixMilli()
	s.w.Players[0].Auto = [3]bool{}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("PRAGMA query_only=ON"); err != nil {
		t.Fatal(err)
	}
	want := s.w.Players[0].Metal
	s.w.Players[0].Metal -= 60
	if s.commit() || s.w.Players[0].Metal != want || !s.failed {
		t.Fatal("write not rolled back")
	}
	assertHealth := func(code int) {
		rr := httptest.NewRecorder()
		s.routes(http.NotFoundHandler()).ServeHTTP(rr, httptest.NewRequest("GET", "/api/health", nil))
		var v map[string]any
		if json.Unmarshal(rr.Body.Bytes(), &v) != nil || v["ready"] != (code == 200) || rr.Code != code || len(v) != 3 {
			t.Fatal("bad health response", rr.Body.String())
		}
	}
	assertHealth(503)
	if _, err := s.db.Exec("PRAGMA query_only=OFF"); err != nil {
		t.Fatal(err)
	}
	s.retryAt = time.Time{}
	s.pulse(time.Now())
	if s.failed || s.w.Players[0].Metal != want+100 || s.w.War != 0 {
		t.Fatal("did not recover economic-only progression", s.w.War, s.w.Players[0].Metal)
	}
	assertHealth(200)
}
