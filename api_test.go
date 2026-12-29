package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func testHost(t *testing.T, path string) *server {
	t.Helper()
	s, err := openServer(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	return s
}

func requestJSON(s *server, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	method := "POST"
	if body == nil {
		method = "GET"
	}
	data, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "http://home/api/"+path, bytes.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	s.api(rr, r)
	return rr
}

func testCredentials(id int) credentials {
	return credentials{fmt.Sprintf("tester%d", id+1), "offline-fixture"}
}

func testBrowser(w *World, id int) string {
	token := randomCode(32)
	w.Accounts[id] = newAccount(testCredentials(id))
	w.Accounts[id].Browsers = []browserSession{{digest(token), time.Now().Unix() + sessionSeconds}}
	return token
}

func claim(t *testing.T, s *server, id int) *http.Cookie {
	t.Helper()
	var rr *httptest.ResponseRecorder
	for i := 0; i <= id; i++ {
		if !s.w.claimed(i) {
			rr = requestJSON(s, "register", testCredentials(i), nil)
		} else if i == id {
			rr = requestJSON(s, "login", testCredentials(i), nil)
		}
	}
	if rr.Code != 200 || len(rr.Result().Cookies()) != 1 || s.w.lookup(testCredentials(id).Username) != id {
		t.Fatalf("could not claim seat %d (%d)", id, rr.Code)
	}
	return rr.Result().Cookies()[0]
}

func TestRetryReceiptSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.db")
	s := testHost(t, path)
	cookie := claim(t, s, 0)
	order := Action{Request: "one", Seat: 1, Kind: "build", Item: "tower", At: Point{19, 19}, Seq: 1}
	first := requestJSON(s, "command", order, cookie)
	if first.Code != 200 {
		t.Fatal(first.Body.String())
	}
	if requestJSON(s, "command", Action{Request: "two", Seq: 2, Seat: 1, Kind: "rename", Name: "南湾"}, cookie).Code != 200 {
		t.Fatal("later command")
	}
	s.db.Close()
	s = testHost(t, path)
	var message string
	for i := 0; i < 10; i++ {
		rr := requestJSON(s, "command", order, cookie)
		var ack struct {
			Message  string
			Replayed bool
			State    View
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &ack); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			message = ack.Message
		}
		if rr.Code != 200 || !ack.Replayed || message == "" || ack.Message != message || ack.State.Me.Name != "南湾" || ack.State.Me.Seq != 2 || ack.State.Me.Metal != 2340 {
			t.Fatal("duplicate lost original receipt or debited twice")
		}
	}
	changed := order
	changed.At.X++
	if requestJSON(s, "command", changed, cookie).Code != 409 {
		t.Fatal("changed payload accepted")
	}
	changed = order
	changed.Seq = 3
	if requestJSON(s, "command", changed, cookie).Code != 409 {
		t.Fatal("request id reused with later sequence")
	}
	changed.Request = "three"
	changed.Seat = 2
	if requestJSON(s, "command", changed, cookie).Code != 401 {
		t.Fatal("cookie changed seat unexpectedly")
	}
	for i := 3; i <= receiptCount+3; i++ {
		a := Action{Request: fmt.Sprint(i), Seq: i, Kind: "stop"}
		if rr := requestJSON(s, "command", a, cookie); rr.Code != 200 {
			t.Fatal("history order")
		}
	}
	if len(s.w.Receipts[0]) != receiptCount || requestJSON(s, "command", order, cookie).Code != 409 {
		t.Fatal("bounded receipt history")
	}
}

func TestLogoutAndSameSeatConcurrency(t *testing.T) {
	s := testHost(t, ":memory:")
	req := httptest.NewRequest("POST", "http://home/api/register", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:80"
	res := httptest.NewRecorder()
	s.api(res, req)
	if len(res.Result().Cookies()) != 0 || s.w.LastMS != 0 {
		t.Fatal("loopback bypassed registration")
	}
	c0, c1 := claim(t, s, 0), claim(t, s, 1)
	order := Action{Request: "mine", Seq: 1, Kind: "build", Item: "mine", At: s.w.Players[0].Veins[1]}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if rr := requestJSON(s, "command", order, c0); rr.Code != 200 {
				t.Errorf("repeat failed: %v", rr.Code)
			}
		}()
	}
	wg.Wait()
	if s.w.Players[0].Seq != 1 || s.w.Players[0].count("mine") != 2 {
		t.Fatal("double spend")
	}
	if requestJSON(s, "logout", struct{}{}, c0).Code != 200 || requestJSON(s, "state", nil, c0).Code != 401 || requestJSON(s, "state", nil, c1).Code != 200 {
		t.Fatal("logout scope")
	}
	if rr := requestJSON(s, "state", nil, claim(t, s, 0)); rr.Code != 200 || s.w.Players[0].count("mine") != 2 {
		t.Fatal("lost player after login")
	}
}

type delayedBody struct {
	entered chan struct{}
	release chan struct{}
	ready   bool
}

func (d *delayedBody) Read(b []byte) (int, error) {
	if d.ready {
		return 0, io.EOF
	}
	close(d.entered)
	<-d.release
	d.ready = true
	return copy(b, "{}"), nil
}
func TestPlayerRequestsDoNotBlockTheWorld(t *testing.T) {
	s := testHost(t, ":memory:")
	cookie := claim(t, s, 0)
	body := &delayedBody{entered: make(chan struct{}), release: make(chan struct{})}
	r := httptest.NewRequest("POST", "http://home/api/command", body)
	r.AddCookie(cookie)
	r.Header.Set("Content-Type", "application/json")
	done := make(chan struct{})
	go func() { s.api(httptest.NewRecorder(), r); close(done) }()
	<-body.entered
	other := make(chan int, 1)
	go func() { other <- requestJSON(s, "state", nil, cookie).Code }()
	select {
	case code := <-other:
		if code != 200 {
			t.Error(code)
		}
	case <-time.After(2 * time.Second):
		t.Error("slow request blocked world")
	}
	close(body.release)
	<-done
}
