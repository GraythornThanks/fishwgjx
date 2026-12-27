package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The helper forces a rollback journal to disk, dirties more pages than
// SQLite's cache and exits without a commit, rollback, or database close.
func TestCrashDuringSQLiteWrite(t *testing.T) {
	const file = "中断写入.db"
	const flag = "WGJX_TEST_UNCOMMITTED_EXIT"
	if os.Getenv(flag) == "child" {
		s, err := openServer(file, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.db.Exec("PRAGMA cache_size=3"); err != nil {
			t.Fatal(err)
		}
		tx, err := s.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec("UPDATE world SET state=zeroblob(2097152) WHERE id=1"); err != nil {
			t.Fatal(err)
		}
		os.Exit(77)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, file)
	s, err := openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	s.w.Sessions[0] = randomCode(24)
	p := &s.w.Players[0]
	run(t, s.w, p, Action{Kind: "build", Item: "mine", At: p.Veins[1]})
	run(t, s.w, p, Action{Kind: "enqueue", Lane: 0, Index: 0})
	if err = s.save(); err != nil {
		t.Fatal(err)
	}
	if err = s.db.Close(); err != nil {
		t.Fatal(err)
	}
	helper := exec.Command(os.Args[0], "-test.run=^TestCrashDuringSQLiteWrite$")
	helper.Dir = dir
	helper.Env = append(os.Environ(), flag+"=child")
	var result *exec.ExitError
	out, err := helper.CombinedOutput()
	if !errors.As(err, &result) || result.ExitCode() != 77 {
		t.Fatalf("did not reach interruption: %v %s", err, out)
	}
	if info, err := os.Stat(path + "-journal"); err != nil || info.Size() == 0 {
		t.Fatal("no hot journal")
	}
	recovered, err := openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.db.Close()
	q := &recovered.w.Players[0]
	if q.count("mine") != 2 || p.Metal != q.Metal || q.Jobs[0] == nil || *q.Jobs[0] != *p.Jobs[0] || s.w.Sessions != recovered.w.Sessions || s.w.Keys != recovered.w.Keys {
		t.Fatal("did not recover committed orders")
	}
}
