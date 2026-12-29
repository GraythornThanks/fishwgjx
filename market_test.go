package main

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func seeded() draw { return rand.New(rand.NewPCG(1001, 7129)).IntN }
func allHumanSeats() [maxPlayers]bool {
	var humans [maxPlayers]bool
	for i := range humans {
		humans[i] = true
	}
	return humans
}

func TestTradingBoundsAndConversion(t *testing.T) {
	w := newWorld()
	q := w.Market.prices()
	b := &w.Market.Books[0]
	for i, a := range assetsList {
		if i == gold {
			continue
		}
		if a.Cap*q[i] != 400000 {
			t.Fatal("opening cap")
		}
		if err := b.trade(q, 0, i, a.Cap, "buy"); err != nil {
			t.Fatal(err)
		}
		if b.trade(q, 0, i, 1, "buy") == nil {
			t.Fatal("cap bypassed")
		}
		if err := b.trade(q, 0, i, a.Cap, "sell"); err != nil {
			t.Fatal(err)
		}
		if b.Cash != startCash-800 || b.Cost[i] != 0 {
			t.Fatal("fees or cost basis")
		}
		b.Cash = startCash
	}
	for x := 731; x <= 1270; x++ {
		q[gold] = x
		for _, n := range []int{1, 13, b.Cash / x} {
			if err := b.trade(q, 0, gold, n, "buy"); err != nil {
				t.Fatal(err)
			}
			if b.value(q) != startCash {
				t.Fatal("gold mark mismatch")
			}
			if err := b.trade(q, 0, gold, n, "sell"); err != nil {
				t.Fatal(err)
			}
			if b.Cash != startCash || b.Cost[gold] != 0 {
				t.Fatal("roundtrip changed cash")
			}
		}
	}
	for _, n := range []int{-1, 0, 100001, 1 << 30} {
		if b.trade(q, 0, gold, n, "buy") == nil || b.trade(q, 0, gold, n, "sell") == nil {
			t.Fatal("invalid size")
		}
	}
	if b.trade(q, 0, gold, 10000, "buy") == nil || b.trade(q, 0, 2, 1, "sell") == nil || b.Cash != startCash {
		t.Fatal("credit or shorting")
	}
	if len(b.Fills) != 12 {
		t.Fatal("unbounded history")
	}
}

func TestSharedTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game.db")
	s := testHost(t, path)
	var cookies [4]*http.Cookie
	for i := range cookies {
		rr := requestJSON(s, "register", testCredentials(i), nil)
		if rr.Code != 200 {
			t.Fatal(rr.Code)
		}
		cookies[i] = rr.Result().Cookies()[0]
	}
	send := func(id int, o Order, want int) {
		t.Helper()
		o.Seat = id + 1
		out := requestJSON(s, "order", o, cookies[id])
		if out.Code != want {
			t.Fatal(o.Kind, id, out.Code, want)
		}
	}
	for _, kind := range []string{"ready", "start", "confirm", "skip"} {
		send(0, Order{Kind: kind, Number: 1, Round: 1}, 409)
	}
	if s.w.Market.Human != [maxPlayers]bool{true, true, true, true} {
		t.Fatal("corners not occupied")
	}
	i := 0
	trade := Order{Kind: "trade", Number: 1, Round: 1, Seq: 1, Asset: &i, Units: 11, Side: "buy"}
	send(0, trade, 200)
	send(0, trade, 409)
	if s.w.Market.Books[0].Held[0] != 11 {
		t.Fatal("duplicate executed")
	}
	r := requestJSON(s, "state", nil, cookies[1])
	var d Desk
	if json.Unmarshal(r.Body.Bytes(), &d) != nil || d.Wallet.Cash != startCash || d.Wallet.Seq != 0 || d.Me != 1 {
		t.Fatal("participant wallet")
	}
	for _, field := range []string{"Salt", "Hash", "Digest", "Books", "Browsers", "Password", "bias"} {
		if bytes.Contains(r.Body.Bytes(), []byte(field)) {
			t.Fatal("leaked", field)
		}
	}
	if r.Body.Len() > 5120 {
		t.Fatalf("snapshot %d bytes", r.Body.Len())
	}
	if requestJSON(s, "state?since="+d.Tag, nil, cookies[1]).Code != 204 {
		t.Fatal("idle state sent")
	}
	deadline := s.w.Market.Until
	s.db.Close()
	s = testHost(t, path)
	if s.w.Market.Until != deadline || s.w.Market.Books[0].Held[0] != 11 {
		t.Fatal("restart lost position")
	}
	s.w.Market.Until = time.Now().UnixMilli() - 1
	trade.Seq++
	send(0, trade, 409)
	if s.w.Market.Step != 1 {
		t.Fatal("stale quote not rejected")
	}
	trade.Step = 1
	send(0, trade, 200)
	s.db.Close()
	trade.Seq++
	send(0, trade, 500)
	if s.w.Market.Books[0].Held[0] != 22 {
		t.Fatal("failed order not rolled back")
	}
}

func TestPracticeOnly(t *testing.T) {
	s := testHost(t, ":memory:")
	demo := requestJSON(s, "demo", nil, nil)
	cookie := demo.Result().Cookies()[0]
	if demo.Code != 200 || !cookie.HttpOnly {
		t.Fatal("practice")
	}
	asset := gold
	o := Order{Kind: "trade", Number: 1, Round: 1, Seat: 1, Asset: &asset, Side: "buy", Units: 35, Seq: 1}
	if requestJSON(s, "demo", o, cookie).Code != 200 || requestJSON(s, "order", o, cookie).Code != 401 {
		t.Fatal("practice isolation")
	}
	if s.w.Market.Phase != "live" || s.w.Market.Human[0] || s.w.reserved(0) {
		t.Fatal("guest affected main table")
	}
	var other Desk
	if json.Unmarshal(requestJSON(s, "demo", nil, nil).Body.Bytes(), &other) != nil || other.Wallet.Held[gold] != 0 {
		t.Fatal("practice state leaked")
	}
}

func TestAccountUpgradeAndAdmin(t *testing.T) {
	for _, version := range []int{28, 29} {
		path := filepath.Join(t.TempDir(), "world.db")
		s := testHost(t, path)
		session := requestJSON(s, "register", testCredentials(0), nil).Result().Cookies()[0]
		b, err := json.Marshal(map[string]any{"Accounts": s.w.Accounts[:baseSeats], "Players": s.w.Players[:baseSeats], "Version": version, "Level": 99, "Metal": 999999})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.db.Exec("UPDATE world SET state=? WHERE id=1", b); err != nil {
			t.Fatal(err)
		}
		s.db.Close()
		s = testHost(t, path)
		if requestJSON(s, "state", nil, session).Code != 401 || requestJSON(s, "login", testCredentials(0), nil).Code != 200 {
			t.Fatal("account migration")
		}
		if copies, _ := filepath.Glob(filepath.Join(s.backupDir(), "before-*.db")); len(copies) != 1 || s.w.Market.Books[0].Cash != startCash {
			t.Fatal("backup or reset")
		}
		a := &adminConsole{s: s, file: path + ".admin.json"}
		handler := a.routes(http.NotFoundHandler())
		admin := func(path string, body any, token *http.Cookie, origin string) *httptest.ResponseRecorder {
			data, _ := json.Marshal(body)
			req := httptest.NewRequest("POST", "http://127.0.0.1:8001/api/admin/"+path, bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-WGJX-Admin", "1")
			req.Header.Set("Origin", origin)
			if token != nil {
				req.AddCookie(token)
			}
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			return res
		}
		const host = "http://127.0.0.1:8001"
		body := adminRequest{Password: "private-test-only"}
		if admin("setup", body, nil, "http://wrong").Code != 403 {
			t.Fatal("origin guard")
		}
		setup := admin("setup", body, nil, host)
		if setup.Code != 200 || admin("setup", body, nil, host).Code != 409 {
			t.Fatal("setup")
		}
		file, err := os.ReadFile(a.file)
		if err != nil || bytes.Contains(file, []byte(body.Password)) {
			t.Fatal("password storage")
		}
		token := setup.Result().Cookies()[0]
		revision := s.w.Accounts[0].Revision
		change := adminRequest{Action: "disable", Seat: 1, Revision: &revision}
		if admin("accounts", change, session, host).Code != 401 || admin("accounts", change, token, host).Code != 200 || admin("accounts", change, token, host).Code != 409 {
			t.Fatal("admin or stale edit")
		}
		if requestJSON(s, "login", testCredentials(0), nil).Code != 403 {
			t.Fatal("disabled player")
		}
	}
}

// The eight identical policies choose independently and get exactly the same
// tape. Fractional first places only affect this diagnostic, never a wallet.
func TestBalanceSimulation(t *testing.T) {
	const samples = 10000
	rng := seeded()
	var wins [maxPlayers]float64
	var scores [maxPlayers]int
	for n := 0; n < samples; n++ {
		m := newMatch(n+1, rng)
		m.begin(1, 1, allHumanSeats())
		for range 24 {
			if m.Phase == "live" {
				for i := range maxPlayers {
					b := &m.Books[i]
					q := m.prices()
					if m.Step == 0 || rng(4) == 0 {
						for j, u := range b.Held {
							if u > 0 {
								if err := b.trade(q, m.Step, j, u, "sell"); err != nil {
									t.Fatal(err)
								}
							}
						}
						asset := rng(assetCount)
						count := min(400000/q[asset], 100000)
						if asset != gold {
							count = min(count, assetsList[asset].Cap)
						}
						if err := b.trade(q, m.Step, asset, count, "buy"); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			m.advance(m.Until, 1, rng)
		}
		for i := range m.Books {
			scores[i] = m.Books[i].value(m.prices()) - m.Opening[i]
		}
		best := slices.Max(scores[:])
		leaders := 0
		for _, s := range scores[:] {
			if s == best {
				leaders++
			}
		}
		for i, s := range scores[:] {
			if s == best {
				wins[i] += 1 / float64(leaders)
			}
		}
	}
	for _, n := range wins {
		if n < samples*.10 || n > samples*.15 {
			t.Fatal("unexpected corner bias", wins)
		}
	}
	t.Logf("%d samples, 24 quotes each. First-place shares by seat: %.2f.", samples, wins)
}

func TestOfficeTiming(t *testing.T) {
	m := newMatch(1, seeded())
	m.begin(100, 1, [maxPlayers]bool{true})
	if m.Until != 180100 {
		t.Fatal("office clock", m.Until)
	}
	m.Books[0].trade(m.prices(), 0, gold, 35, "buy")
	m.advance(m.Until, 1, seeded())
	if m.Step != 1 || m.Books[0].Held[gold] != 35 {
		t.Fatal("idle position changed")
	}
}
