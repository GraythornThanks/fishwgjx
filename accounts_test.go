package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAccountLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.db")
	s := testHost(t, path)
	c := credentials{"月港_ABC", "my-test-password"}
	for _, invalid := range []credentials{{"", c.Password}, {"a/b", c.Password}, {"蚁", c.Password}, {c.Username, ""}, {c.Username, " \t　"}} {
		if rr := requestJSON(s, "register", invalid, nil); rr.Code != 400 || len(rr.Result().Cookies()) != 0 {
			t.Fatal("invalid credentials accepted")
		}
	}
	if s.w.Market.Until == 0 || s.w.claimed(0) {
		t.Fatal("invalid credentials changed a seat")
	}
	register := requestJSON(s, "register", c, nil)
	if register.Code != 200 || s.w.Market.Until == 0 || !s.w.claimed(0) {
		t.Fatal("registration did not bind")
	}
	first := register.Result().Cookies()[0]
	if first.SameSite != http.SameSiteStrictMode || !first.HttpOnly || first.MaxAge != sessionSeconds {
		t.Fatal("cookie attributes")
	}
	if bytes.Contains(s.saved, []byte(c.Password)) || bytes.Contains(s.saved, []byte(first.Value)) {
		t.Fatal("plaintext secret in snapshot")
	}
	c.Username = "月港_abc"
	if res := requestJSON(s, "register", c, nil); res.Code != 409 || s.w.claimed(1) {
		t.Fatal("duplicate username accepted")
	}
	bad := requestJSON(s, "login", credentials{c.Username, "wrong-password"}, nil)
	unknown := requestJSON(s, "login", credentials{"unknown", c.Password}, nil)
	if bad.Code != 401 || unknown.Code != 401 || bad.Body.String() != unknown.Body.String() || len(bad.Result().Cookies()) > 0 {
		t.Fatal("wrong password handling")
	}
	login := requestJSON(s, "login", c, nil)
	if login.Code != 200 {
		t.Fatal("could not sign in on second browser")
	}
	second := login.Result().Cookies()[0]
	if first.Value == second.Value {
		t.Fatal("shared session")
	}
	if res := requestJSON(s, "logout", struct{}{}, first); res.Code != 200 || res.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatal("cookie not cleared")
	}
	s.db.Close()
	s = testHost(t, path)
	if requestJSON(s, "state", nil, first).Code != 401 || requestJSON(s, "state", nil, second).Code != 200 || !s.w.claimed(0) {
		t.Fatal("session lifetime or ownership")
	}
	s.w.Accounts[0].Browsers[0].Expires = time.Now().Unix() - 1
	if requestJSON(s, "state", nil, second).Code != 401 || !s.w.claimed(0) {
		t.Fatal("expired session")
	}
	for i := 1; i < maxPlayers; i++ {
		r := requestJSON(s, "register", credentials{fmt.Sprintf("新手%d", i), c.Password}, nil)
		if r.Code != 200 || bytes.Equal(s.w.Accounts[i].Hash, s.w.Accounts[0].Hash) {
			t.Fatal("independent salts")
		}
	}
	if requestJSON(s, "register", credentials{"第九人", c.Password}, nil).Code != 409 {
		t.Fatal("world over capacity")
	}
	if res := requestJSON(s, "login", c, nil); res.Code != 200 {
		t.Fatal("existing account locked out of full world")
	}
	if err := s.w.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestPlayerPasswordLengths(t *testing.T) {
	s := testHost(t, ":memory:")
	short := credentials{"短密码玩家", "7"}
	long := credentials{"长密码玩家", strings.Repeat("星", 129)}
	for _, c := range []credentials{short, long} {
		for _, action := range []string{"register", "login"} {
			if rr := requestJSON(s, action, c, nil); rr.Code != http.StatusOK {
				t.Fatalf("%s %s: HTTP %d", action, c.Username, rr.Code)
			}
		}
	}
	truncated := credentials{long.Username, strings.Repeat("星", 128)}
	if requestJSON(s, "login", truncated, nil).Code != http.StatusUnauthorized {
		t.Fatal("the password was truncated")
	}
	// The administrator can also set a short or long password on a player account.
	for _, action := range []string{"create", "reset"} {
		c := credentials{"预留玩家", short.Password}
		if action == "reset" {
			c.Password = long.Password
		}
		revision := s.w.Accounts[2].Revision
		req := adminRequest{Action: action, Seat: 3, Username: c.Username, Password: c.Password, Revision: &revision}
		if r := s.manageAccount(req); r.status != http.StatusOK {
			t.Fatalf("%s: HTTP %d", action, r.status)
		}
		if requestJSON(s, "login", c, nil).Code != http.StatusOK {
			t.Fatalf("login after %s", action)
		}
	}
}

func TestAtomicRegistration(t *testing.T) {
	s := testHost(t, ":memory:")
	c := testCredentials(0)
	start := make(chan struct{})
	var wg sync.WaitGroup
	status := make([]int, 4)
	for i := range status {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			status[i] = requestJSON(s, "register", c, nil).Code
		}()
	}
	close(start)
	wg.Wait()
	success := 0
	for _, code := range status {
		if code == 200 {
			success++
		} else if code != 409 {
			t.Fatal("unexpected status", code)
		}
	}
	if success != 1 || s.w.claimed(1) {
		t.Fatal("duplicate racing registrations")
	}
	s.db.Close()
	if rr := requestJSON(s, "register", testCredentials(1), nil); rr.Code != 500 || len(rr.Result().Cookies()) != 0 || s.w.claimed(1) {
		t.Fatal("registration escaped a failed save")
	}
}

func TestLoginBoundary(t *testing.T) {
	s := testHost(t, ":memory:")
	req := httptest.NewRequest("POST", "http://lan/api/register", strings.NewReader(`{"username":"name","password":"test-only"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://different")
	rr := httptest.NewRecorder()
	s.routes(http.NotFoundHandler()).ServeHTTP(rr, req)
	if rr.Code != 403 || s.w.claimed(0) {
		t.Fatal("cross-origin registration")
	}
	for range 10 {
		if requestJSON(s, "login", testCredentials(0), nil).Code != 401 {
			t.Fatal("unexpected invalid login result")
		}
	}
	if requestJSON(s, "login", testCredentials(0), nil).Code != 429 {
		t.Fatal("missing limit")
	}
	if s.w.Market.Until == 0 {
		t.Fatal("failed logins stopped the clock")
	}
}
