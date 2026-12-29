package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestHostOptions(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "游戏 主机", "wgjx.exe")
	defaults, err := parseHost(exe, nil, io.Discard)
	if err != nil || defaults.speed != 0 || defaults.addr != ":17840" || defaults.path != filepath.Join(filepath.Dir(exe), "data", "world.db") {
		t.Fatal(defaults, err)
	}
	opts, err := parseHost(exe, []string{"-addr", "127.0.0.1:0", "-db", "test.db", "-speed", "30", "-require-code"}, io.Discard)
	if err != nil || opts.speed != 30 || opts.path != "test.db" {
		t.Fatal(opts, err)
	}
	if _, err := parseHost(exe, []string{"-help"}, io.Discard); !errors.Is(err, flag.ErrHelp) {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-speed", "0"}, {"-speed", "121"}, {"-speed", "-1"}, {"-set-account", "5"},
		{"-version", "-restore-from", "old.db"}, {"-check", "-set-account", "1"},
		{"-doctor", "-check"}, {"-doctor", "-restore-from", "a.db"}, {"-db", ""},
		{"-bad-option"}, {"-db", ":memory:"}, {"save.db", "-check"},
	} {
		if _, err := parseHost(exe, args, io.Discard); err == nil {
			t.Fatal("unexpected launch", args)
		}
	}
}

func TestDoctorDoesNotStartOrMigrate(t *testing.T) {
	dir := t.TempDir()
	var out bytes.Buffer
	o := hostOptions{addr: "127.0.0.1:0", path: filepath.Join(dir, "游戏 data #1", "世界.db")}
	if err := o.diagnose(&out); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal("doctor left a data directory or probe behind", err)
	}
	if err := os.MkdirAll(filepath.Dir(o.path), 0700); err != nil {
		t.Fatal(err)
	}
	s := testHost(t, o.path)
	claim(t, s, 0)
	s.w.Version = 25
	s.w.Speed = 0
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(o.path)
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := o.diagnose(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "旧档未记录倍率") {
		t.Fatal("no legacy hint")
	}
	for _, key := range []string{s.w.Accounts[0].Username, s.w.Accounts[0].Browsers[0].Digest} {
		if strings.Contains(out.String(), key) {
			t.Fatal("diagnostics exposed a seat secret")
		}
	}
	after, err := os.ReadFile(o.path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("save was rewritten or upgraded")
	}
	if files, err := os.ReadDir(filepath.Dir(o.path)); err != nil || len(files) != 1 {
		t.Fatal("doctor created a migration copy or left a test file")
	}
}

func TestDoctorReportsIndependentFailures(t *testing.T) {
	root := t.TempDir()
	ln, err := listenHost("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	path := filepath.Join(root, "game.db")
	if err := os.WriteFile(path, []byte("incomplete snapshot"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "backups"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	opts := hostOptions{addr: ln.Addr().String(), path: path}
	err = opts.diagnose(io.Discard)
	if err == nil || !errors.Is(err, portInUse) {
		t.Fatal("missed occupied port", err)
	}
	for _, part := range []string{"端口已占用", "无法打开存档", "备份目录"} {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("missing %s from %v", part, err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != "incomplete snapshot" {
		t.Fatal("damaged file replaced")
	}
	if got, _ := os.ReadFile(filepath.Join(root, "backups")); string(got) != "keep" {
		t.Fatal("backup obstacle removed")
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 2 {
		t.Fatal("left temporary files on failure")
	}
}

func TestStopWithConnectedSeats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "day.db")
	s := testHost(t, path)
	var cookies [4]*http.Cookie
	for i := range cookies {
		cookies[i] = claim(t, s, i)
	}
	ln, err := listenHost("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.serve(ctx, ln, http.NotFoundHandler()) }()
	var peers [4]*websocket.Conn
	for i, cookie := range cookies {
		d := websocket.Dialer{HandshakeTimeout: 3 * time.Second}
		c, _, err := d.Dial("ws://"+ln.Addr().String()+"/api/ws", http.Header{"Cookie": {cookie.String()}})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		_ = c.SetReadDeadline(time.Now().Add(8 * time.Second))
		if _, _, err = c.ReadMessage(); err != nil {
			t.Fatal(err)
		}
		peers[i] = c
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("shutdown blocked on a connected browser")
	}
	for _, c := range peers {
		for {
			_, _, err := c.ReadMessage()
			if err == nil {
				continue
			}
			if !websocket.IsCloseError(err, websocket.CloseGoingAway) {
				t.Fatal("no shutdown notification", err)
			}
			break
		}
	}
	snapshot := s.w.LastMS
	if rr := requestJSON(s, "session", nil, cookies[0]); rr.Code != 503 || s.w.LastMS != snapshot {
		t.Fatal("late request changed the world")
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	closed, _, err := inspectFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range closed.Away {
		if a == nil || a.Time != closed.Time || a.War != closed.War {
			t.Fatal("offline interval missing", i)
		}
	}
	if closed.LastMS != snapshot {
		t.Fatal("live clock ahead of durable state")
	}
	next := testHost(t, path)
	for _, cookie := range cookies {
		if rr := requestJSON(next, "state", nil, cookie); rr.Code != 200 {
			t.Fatal("session lost")
		}
	}
}

func TestStopReportsUnsavedData(t *testing.T) {
	s := testHost(t, ":memory:")
	s.failed = true
	if err := s.saveAndStop(); err == nil {
		t.Fatal("paused writes hidden")
	}
	s.failed = false
	s.w.Players[0].Name = "changed"
	_ = s.db.Close()
	if err := s.saveAndStop(); err == nil {
		t.Fatal("final write failure hidden")
	}
}
