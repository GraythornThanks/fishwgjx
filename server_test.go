package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSeatsAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "campaign.db")
	s, err := openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	mux := s.routes(http.NotFoundHandler())
	request := func(method, route, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://lan.example"+route, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, req)
		if rr.Code != status {
			t.Fatalf("expected %d got %d: %.150s", status, rr.Code, rr.Body.String())
		}
		return rr
	}
	request("GET", "/api/state", "", nil, 401)
	request("GET", "/api/session", "", nil, 200)
	request("POST", "/api/join", `{"Code":"INVALID"}`, nil, 405)
	if s.w.LastMS != 0 {
		t.Fatal("anonymous request started clock")
	}
	var cookies [4]*http.Cookie
	for i := range cookies {
		rr := request("POST", "/api/register", fmt.Sprintf(`{"username":"tester%d","password":"offline-fixture"}`, i+1), nil, 200)
		for _, private := range []string{"tester", "offline-fixture", s.w.Accounts[i].Browsers[0].Digest, "Accounts", "Password"} {
			if strings.Contains(rr.Body.String(), private) {
				t.Fatal("leaked account data")
			}
		}
		cookies[i] = rr.Result().Cookies()[0]
		if !cookies[i].HttpOnly {
			t.Fatal("visible cookie")
		}
		var view View
		if err := json.Unmarshal(rr.Body.Bytes(), &view); err != nil || view.Me.ID != i || len(view.Sites) != 4 {
			t.Fatal("wrong personal view", i, err, len(view.Sites))
		}
		for _, peer := range view.Peers {
			if len(peer.Buildings) > 0 || peer.Mech != nil {
				t.Fatal("enemy base should be hidden")
			}
		}
	}
	cmd := `{"Kind":"build","Item":"mine","At":{"X":12,"Y":18},"Seq":1}`
	request("POST", "/api/command", cmd, cookies[0], 200)
	request("POST", "/api/command", cmd, cookies[0], 409)
	if s.w.rate(&s.w.Players[0]) != 108 || s.w.rate(&s.w.Players[1]) != 100 {
		t.Fatal("seats not isolated")
	}
	// Simulate downtime in the database. A restored raid cannot lose its warning window.
	p := &s.w.Players[0]
	p.Auto = [3]bool{}
	run(t, s.w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops})
	s.w.LastMS = time.Now().Add(-8 * time.Hour).UnixMilli()
	balance, war := p.Metal, s.w.War
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	mux = s.routes(http.NotFoundHandler())
	request("GET", "/api/state", "", cookies[0], 200)
	p = &s.w.Players[0]
	if p.Metal != balance+864 || s.w.War > war+1 || p.March == nil || p.Seq != 1 {
		t.Fatal("restore did not preserve session, economy and war")
	}
	s.db.Close()
	request("POST", "/api/command", `{"Kind":"rename","Name":"未保存","Seq":2}`, cookies[0], 500)
	if s.w.Players[0].Seq != 1 || s.w.Players[0].Name == "未保存" {
		t.Fatal("failed save leaked mutation")
	}
}

func TestResearchMovesIntoHQ(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	s, err := openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := catalog["lab"]; ok {
		t.Fatal("obsolete building in catalog")
	}
	for i := range s.w.Players {
		p := &s.w.Players[i]
		if p.count("lab") != 0 || p.count("hq") != 1 {
			t.Fatal("incorrect starting buildings")
		}
		// A v1 player could move the free lab. Remove it by type, not by coordinates.
		s.w.build(p, "lab", p.Home.add(3, -3), 0, 0)
		p.Lv[0] = 2
		p.Lv[3] = 2
		run(t, s.w, p, Action{Kind: "special", Index: 1})
		run(t, s.w, p, Action{Kind: "enqueue", Lane: 1, Index: 4})
		run(t, s.w, p, Action{Kind: "enqueue", Lane: 1, Index: 5})
	}
	s.w.Version = 1
	old := s.w
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if s.w.Version != saveVersion || s.w.Next != old.Next {
		t.Fatal("version or building IDs changed unexpectedly")
	}
	for i := range s.w.Players {
		p, prev := &s.w.Players[i], &old.Players[i]
		if p.count("lab") != 0 || p.count("hq") != 1 || p.Lv != prev.Lv || p.Metal != prev.Metal || p.Special != 2 ||
			p.Jobs[1] == nil || *p.Jobs[1] != *prev.Jobs[1] || len(p.Queues[1]) != 1 || p.Queues[1][0] != 5 {
			t.Fatalf("research state not preserved for seat %d", i)
		}
		if _, err := s.w.command(p, Action{Kind: "build", Item: "lab", At: p.Home.add(3, -3)}); err == nil {
			t.Fatal("lab can still be placed")
		}
		run(t, s.w, p, Action{Kind: "build", Item: "repair", At: p.Home.add(3, -3)})
	}
	s.w.LastMS = 1000
	step(s.w, 600, false)
	for i := range s.w.Players {
		lv := s.w.Players[i].Lv
		if lv[3] != 2 || lv[4] != 2 || lv[5] != 2 {
			t.Fatal("research stalled after migration")
		}
	}
}
