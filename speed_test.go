package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Install a known clock boundary; the actual elapsed milliseconds up to
// openServer are obtained from its save. No sleeps or clock tolerances.
func speedCheckpoint(t *testing.T, file string, speed int, legacy bool) int64 {
	t.Helper()
	s, err := openServer(file, speed)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if s.speed != speed || s.w.Speed != speed {
		t.Fatal("wrong initial rate")
	}
	w := s.w
	w.Accounts[0].Legacy = digest(randomCode(24))
	w.LastMS = time.Now().Add(-11*time.Hour - 321*time.Millisecond).UnixMilli()
	w.Fraction = 73
	if legacy {
		w.Version, w.Speed = 25, 0
	}
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	return w.LastMS
}

func TestStoredSpeed(t *testing.T) {
	for _, tt := range []struct {
		launch, override, past, live int
		old, restore                 bool
	}{
		{1, 0, 1, 1, false, false},
		{1, 120, 1, 120, false, false},
		{30, 1, 30, 1, false, false},
		{120, 1, 120, 1, false, true},
		{1, 0, 1, 1, false, true},
		{1, 0, 30, 30, true, false},
		{30, 1, 1, 1, true, false},
		{1, 15, 15, 15, true, true},
	} {
		t.Run(fmt.Sprintf("%dx-to-%dx-old%t-restore%t", tt.launch, tt.override, tt.old, tt.restore), func(t *testing.T) {
			folder := t.TempDir()
			file := filepath.Join(folder, "主机 甲 #1.db")
			last := speedCheckpoint(t, file, tt.launch, tt.old)
			if tt.restore {
				dest := filepath.Join(folder, "新主机.db")
				if err := restoreFile(file, dest, tt.override); err != nil {
					t.Fatal(err)
				}
				file = dest
			}
			s, err := openServer(file, tt.override)
			if err != nil {
				t.Fatal(err)
			}
			defer s.db.Close()
			w := s.w
			want := (w.LastMS-last)*int64(tt.past) + 73
			if got := int64(w.Time)*1000 + int64(w.Fraction); got != want || w.War != 0 {
				t.Fatalf("downtime got %dms want %dms, war=%d", got, want, w.War)
			}
			if s.speed != tt.live || w.Speed != tt.live || s.view(0).Speed != tt.live {
				t.Fatal("next rate was not applied")
			}
			if tt.old && !tt.restore {
				files, err := os.ReadDir(s.backupDir())
				if err != nil || len(files) != 1 {
					t.Fatal("pre-upgrade copy missing")
				}
				old, version, err := inspectFile(filepath.Join(s.backupDir(), files[0].Name()))
				if err != nil || version != 25 || old.Time != 0 || old.LastMS != last {
					t.Fatal("old clock was rewritten")
				}
			}
			if err := s.db.Close(); err != nil {
				t.Fatal(err)
			}
			stored, _, err := inspectFile(file)
			if err != nil || stored.Speed != tt.live || stored.Time != w.Time {
				t.Fatal("new rate not durable")
			}
			doubleClick, err := openServer(file, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer doubleClick.db.Close()
			if doubleClick.speed != tt.live || !doubleClick.w.claimed(0) {
				t.Fatal("lost host preference on next launch")
			}
		})
	}
}

func TestDefaultAndInvalidSpeeds(t *testing.T) {
	file := filepath.Join(t.TempDir(), "clock.db")
	for _, bad := range []int{-1, 121} {
		if _, err := openServer(file, bad); err == nil {
			t.Fatal("bad override accepted", bad)
		}
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("bad rate created a world")
		}
	}
	s, err := openServer(file, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if s.speed != 30 || s.w.Speed != 30 || s.w.LastMS != 0 {
		t.Fatal("wrong default or premature start")
	}
	for _, bad := range []int{-1, 0, 121} {
		s.w.Speed = bad
		raw, err := json.Marshal(s.w)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err = decodeWorld(raw); err == nil {
			t.Fatal("corrupt rate treated as a valid clock")
		}
	}
}
