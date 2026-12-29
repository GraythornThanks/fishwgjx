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

func TestRankingAndReset(t *testing.T) {
	random := seeded()
	m := newMatch(1, random)
	m.begin(10, 1, allHumanSeats())
	for i, v := range []int{2_000_000, 800000, 800000, 900000} {
		m.Books[i].Cash = v
	}
	m.advance(10+steps*officeMS, 1, random)
	if m.Phase != "break" || m.Score != [maxPlayers]int{14, 1, 1, 4, 9, 9, 9, 9} {
		t.Fatal(m.Score)
	}
	m.advance(m.Until, 1, random)
	for _, b := range m.Books {
		if b.Cash != startCash || b.Held != [assetCount]int{} || b.Seq != 0 || len(b.Fills) != 0 {
			t.Fatal("wealth carried over")
		}
	}
	for r := 2; r <= rounds; r++ {
		m.Books[0].Cash--
		m.Books[1].Cash++
		m.advance(m.Until+7*officeMS, 1, random)
		if r < rounds {
			m.advance(m.Until, 1, random)
		}
	}
	if m.Phase != "done" || m.Until != 0 || m.Score[1] <= m.Score[0] || len(m.Results) != 3 {
		t.Fatal("comeback or final freeze", m.Score)
	}
	before, _ := json.Marshal(m)
	if m.advance(1<<55, 1, random) {
		t.Fatal("post-game passive income")
	}
	after, _ := json.Marshal(m)
	if !bytes.Equal(before, after) {
		t.Fatal("post-game mutation")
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
	o := Order{Kind: "ready", Number: 1, Round: 1}
	send(0, o, 200)
	start := o
	start.Kind = "start"
	send(1, start, 409)
	for i := 1; i < 4; i++ {
		send(i, o, 200)
	}
	send(3, start, 200)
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
	if r.Body.Len() > 4096 {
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
	if s.w.Market.Phase != "waiting" || s.w.reserved(0) {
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
	var firstUnique, overtaken, retained int
	for n := 0; n < samples; n++ {
		m := newMatch(n+1, rng)
		m.begin(1, 1, allHumanSeats())
		for m.Phase != "done" {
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
			if m.Phase == "live" && m.Step == 0 {
				for _, b := range m.Books {
					if b.Cash != startCash || b.Held != [assetCount]int{} {
						t.Fatal("round carry")
					}
				}
			}
		}
		best := slices.Max(m.Score[:])
		leaders := 0
		for _, s := range m.Score[:] {
			if s == best {
				leaders++
			}
		}
		for i, s := range m.Score[:] {
			if s == best {
				wins[i] += 1 / float64(leaders)
			}
			if m.Results[0].Points[i] == 2*(maxPlayers-1) {
				firstUnique++
				if s < best {
					overtaken++
				} else if leaders == 1 {
					retained++
				}
			}
		}
	}
	for _, n := range wins {
		if n < samples*.10 || n > samples*.15 {
			t.Fatal("unexpected corner bias", wins)
		}
	}
	t.Logf("%d matches. First-place shares by seat: %.2f. Unique first-round leaders %d: fell behind %d, tied first %d, sole champion %d.", samples, wins, firstUnique, overtaken, firstUnique-overtaken-retained, retained)
}

func TestOfficeTiming(t *testing.T) {
	s := testHost(t, ":memory:")
	m := newMatch(1, seeded())
	m.begin(100, 1, [maxPlayers]bool{true, false, true, false})
	if m.Until != 180100 {
		t.Fatal("office clock", m.Until)
	}
	act := func(id int, kind string, ok bool) {
		t.Helper()
		problem := s.execute(&m, id, Order{Kind: kind, Seat: id + 1, Seq: 1, Round: 1, Number: 1}, false, 300)
		if ok != (problem == "") {
			t.Fatal(kind, problem)
		}
	}
	act(1, "confirm", false)
	act(0, "confirm", true)
	act(0, "trade", false)
	act(0, "reopen", true)
	act(2, "confirm", true)
	if m.Step != 0 {
		t.Fatal("advanced before everyone agreed")
	}
	act(0, "confirm", true)
	if m.Step != 1 || m.Until != 180300 || m.Confirmed != [maxPlayers]bool{} {
		t.Fatal("confirmation not settled cleanly")
	}
	act(0, "confirm", false)
	m.Books[0].trade(m.prices(), 1, gold, 35, "buy")
	m.advance(m.Until, 1, seeded())
	if m.Step != 2 || m.Books[0].Held[gold] != 35 {
		t.Fatal("idle position changed")
	}
}
