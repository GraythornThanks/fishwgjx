package main

import (
	"bytes"
	"encoding/json"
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
	for _, invalid := range []credentials{{"", c.Password}, {"a/b", c.Password}, {"蚁", c.Password}, {c.Username, "1234567"}, {c.Username, "        "}, {c.Username, strings.Repeat("星", 129)}} {
		if rr := requestJSON(s, "register", invalid, nil); rr.Code != 400 || len(rr.Result().Cookies()) != 0 {
			t.Fatal("invalid credentials accepted")
		}
	}
	if s.w.LastMS != 0 || s.w.claimed(0) {
		t.Fatal("validation started a world")
	}
	register := requestJSON(s, "register", c, nil)
	if register.Code != 200 || s.w.LastMS == 0 || !s.w.claimed(0) {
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
	for i := 1; i < 4; i++ {
		r := requestJSON(s, "register", credentials{fmt.Sprintf("新手%d", i), c.Password}, nil)
		if r.Code != 200 || bytes.Equal(s.w.Accounts[i].Hash, s.w.Accounts[0].Hash) {
			t.Fatal("independent salts")
		}
	}
	if requestJSON(s, "register", credentials{"第五人", c.Password}, nil).Code != 409 {
		t.Fatal("world over capacity")
	}
	if res := requestJSON(s, "login", c, nil); res.Code != 200 {
		t.Fatal("existing account locked out of full world")
	}
	if err := s.w.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestAccountMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	s := testHost(t, path)
	old := &http.Cookie{Name: "wgjx", Value: randomCode(24)}
	s.w.Version = 27
	s.w.LastMS = time.Now().UnixMilli()
	s.w.Players[0].Name = "旧世界"
	s.w.Players[0].Seq = 5
	raw, err := json.Marshal(struct {
		*World
		Sessions, Keys [4]string
	}{s.w, [4]string{old.Value}, [4]string{"OLD-CODE"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE world SET state=? WHERE id=1", raw); err != nil {
		t.Fatal(err)
	}
	s.db.Close()
	s = testHost(t, path)
	if !s.w.claimed(0) || bytes.Contains(s.saved, []byte(old.Value)) || bytes.Contains(s.saved, []byte("OLD-CODE")) {
		t.Fatal("migration lost ownership or retained old secrets")
	}
	if requestJSON(s, "state", nil, old).Code != 401 {
		t.Fatal("legacy session bypassed account binding")
	}
	if info := requestJSON(s, "session", nil, old); !strings.Contains(info.Body.String(), `"bind":true`) {
		t.Fatal("missing invitation to bind")
	}
	fresh := requestJSON(s, "register", testCredentials(1), nil)
	if fresh.Code != 200 || s.w.lookup("tester2") != 1 {
		t.Fatal("newcomer took an existing commander")
	}
	bound := requestJSON(s, "register", testCredentials(0), old)
	if bound.Code != 200 || s.w.lookup("tester1") != 0 || s.w.Players[0].Name != "旧世界" || s.w.Players[0].Seq != 5 || s.w.Accounts[0].Legacy != "" {
		t.Fatal("binding reset progress")
	}
	if requestJSON(s, "state", nil, old).Code != 401 {
		t.Fatal("legacy token survived migration")
	}
	if requestJSON(s, "state", nil, bound.Result().Cookies()[0]).Code != 200 {
		t.Fatal("missing new session")
	}
	if copies, _ := filepath.Glob(filepath.Join(s.backupDir(), fmt.Sprintf("before-v27-to-v%d-*.db", saveVersion))); len(copies) != 1 {
		t.Fatal("missing pre-account backup")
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
	if s.w.LastMS != 0 {
		t.Fatal("failed logins started the clock")
	}
}
