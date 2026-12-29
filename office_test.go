package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestRelativeWealthLoot(t *testing.T) {
	for _, tc := range []struct{ delta, bps, want int }{
		{-200000, 1000, 3200}, {-50000, 1750, 5600}, {0, 2500, 8000}, {50000, 3250, 10400}, {200000, 4000, 12800},
	} {
		m := factoryMatch()
		m.Floor.Agents[0].Cell = terminals[1]
		victim, thief := &m.Books[1], &m.Books[0]
		victim.Cash += 50000
		victim.Realized = 50000
		thief.Cash = victim.Cash - tc.delta
		preview := m.factoryView(0, false)
		if preview.StealBps != tc.bps || preview.Stealable != tc.want {
			t.Fatal(tc, preview.StealBps, preview.Stealable)
		}
		if err := thief.trade(m.prices(), 0, gold, 100, "buy"); err != nil {
			t.Fatal(err)
		}
		if n, p := m.loot(0, 1); n != tc.want || p != tc.bps {
			t.Fatal("gold changed wealth")
		}
		sum := thief.Cash + victim.Cash
		if msg := m.act(0, Order{Kind: "steal", Serial: 1, Target: 2}); msg != "" {
			t.Fatal(msg)
		}
		if thief.availableProfit() != tc.want || thief.Cash+victim.Cash != sum || victim.Realized != 50000-tc.want {
			t.Fatal("raid accounting")
		}
	}
}

func TestLeveragedTradesAndRaids(t *testing.T) {
	m := factoryMatch()
	q := m.prices()
	book := &m.Books[1]
	for _, trade := range [][3]int{{gold, 1, 2}, {0, 10, -1}, {0, 10, 4}, {0, 301, 3}, {1, 161, 2}} {
		if book.order(q, 0, trade[0], trade[1], "buy", trade[2]) == nil {
			t.Fatal("accepted", trade)
		}
	}
	if book.Cash != startCash || book.Seq != 0 {
		t.Fatal("rejected buy moved money")
	}
	if err := book.order(q, 0, 0, 300, "buy", 3); err != nil {
		t.Fatal(err)
	}
	if book.Cash != 598800 || book.Loans[0] != 800000 || book.value(q) != 998800 || book.availableProfit() != 0 {
		t.Fatal(book)
	}
	if _, p := m.loot(0, 1); p != 2482 {
		t.Fatal("loan counted as wealth", p)
	}
	if err := book.order(q, 0, 1, 160, "buy", 2); err != nil {
		t.Fatal(err)
	}
	if err := book.order(q, 0, 2, 750, "buy", 3); err == nil {
		t.Fatal("overspent margin")
	}
	m.Quotes[len(m.Quotes)-1][0] = 4200
	m.Floor.Agents[0].Cell = terminals[1]
	asset := 0
	if msg := m.act(0, Order{Kind: "liquidate", Serial: 1, Target: 2, Asset: &asset}); msg != "" {
		t.Fatal(msg)
	}
	if book.Held[0] != 225 || book.Loans[0] != 600000 || book.Realized != 14385 || book.Fills[0].Loan != 200000 || !book.Fills[0].Forced || m.Books[0].Cash != startCash {
		t.Fatal(book)
	}
	if book.order(q, 1, 0, 1, "buy", 2) == nil {
		t.Fatal("leverage changed before closing")
	}
	if err := book.trade(m.prices(), 1, 0, 225, "sell"); err != nil {
		t.Fatal(err)
	}
	if book.Loans[0] != 0 || book.Leverage[0] != 0 || book.Realized != 57540 || book.Cost[0] != 0 {
		t.Fatal(book)
	}
	if err := book.order(q, 1, 0, 1, "buy", 2); err != nil {
		t.Fatal("new leverage after closing", err)
	}
}

func TestMarginLiquidationAndRounding(t *testing.T) {
	m := factoryMatch()
	b := &m.Books[0]
	if err := b.order(m.prices(), 0, 0, 300, "buy", 3); err != nil {
		t.Fatal(err)
	}
	if err := b.trade(m.prices(), 0, 1, 1, "buy"); err != nil {
		t.Fatal(err)
	}
	m.Quotes[len(m.Quotes)-1][0] = 3400
	m.checkMargin()
	if b.Held[0] != 300 {
		t.Fatal("premature liquidation")
	}
	m.Signal = 3
	m.advance(m.Until, 1, func(int) int { return 0 })
	if b.Held[0] != 0 || b.Loans[0] != 0 || b.Held[1] != 1 || !b.Fills[0].MarginCall || b.Realized >= 0 || len(m.Floor.Agents[0].Messages) == 0 {
		t.Fatal("margin call", b)
	}
	for l := 2; l <= 3; l++ {
		cash := Wallet{Cash: startCash}
		q := Quote{4001, 8000, 5000, 1000}
		if err := cash.order(q, 0, 0, 17, "buy", l); err != nil {
			t.Fatal(err)
		}
		for _, units := range []int{3, 4, 1, 9} {
			if err := cash.trade(q, 1, 0, units, "sell"); err != nil {
				t.Fatal(err)
			}
		}
		if cash.Loans[0]+cash.Cost[0]+cash.Held[0] != 0 || cash.Cash-startCash != cash.Realized || cash.Realized >= 0 {
			t.Fatal("debt remainder", cash)
		}
	}
}

func TestEightSeatsAndSparseRoster(t *testing.T) {
	for _, ids := range [][]int{{0, 1, 2, 3, 4, 5, 6, 7}, {2, 7}} {
		s := testHost(t, filepath.Join(t.TempDir(), "office.db"))
		var players [maxPlayers]bool
		for _, i := range ids {
			players[i] = true
			s.w.Accounts[i] = newAccount(testCredentials(i))
		}
		m := &s.w.Market
		m.begin(time.Now().UnixMilli(), 1, players)
		count := m.participants()
		if count != maxPlayers {
			t.Fatal(count)
		}
		m.Floor.Agents[2].Cell = terminals[4]
		if !players[4] {
			v := m.factoryView(2, false)
			if v.Nearby != 4 || v.Stock[0] == 0 || v.Stock[gold] != 0 {
				t.Fatal("secondary bot desk not available", v)
			}
		}
		if err := m.Books[7].order(m.prices(), 0, 0, 17, "buy", 2); err != nil {
			t.Fatal(err)
		}
		if err := s.save(); err != nil {
			t.Fatal(err)
		}
		saved, _, err := decodeWorld(s.saved)
		if err != nil || saved.Market.Books[7].Loans[0] != 34000 {
			t.Fatal("leverage reload", err)
		}
		m.Floor.Agents[2].home(2)
		for m.Phase != "done" {
			m.advance(m.Until, 1, seeded())
			if err := s.w.validate(); err != nil {
				t.Fatal(err)
			}
			if m.Phase == "live" && m.Step == 0 && m.Books[7].Loans[0] != 0 {
				t.Fatal("debt survived reset")
			}
		}
		if len(m.Results) != 3 {
			t.Fatal(m.Results)
		}
		for _, res := range m.Results {
			sum := 0
			for i, pts := range res.Points {
				if !m.active(i) && (pts != 0 || res.Equity[i] != 0) {
					t.Fatal("inactive seat scored")
				}
				sum += pts
			}
			if sum != count*(count-1) {
				t.Fatal("points", sum)
			}
		}
	}
}

func TestUpgradeFactoryV31(t *testing.T) {
	w := newWorld()
	w.Accounts[1] = newAccount(testCredentials(1))
	m := &w.Market
	m.begin(time.Now().UnixMilli(), 1, [maxPlayers]bool{false, true})
	m.Books[1].Realized = 15000
	m.Floor.Agents[1].Smokes = 2
	m.Floor.Agents[1].Raided[0] = true
	m.Floor.Agents[1].Path = pathTo(spawn[1], terminals[2])
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var old map[string]any
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err = d.Decode(&old); err != nil {
		t.Fatal(err)
	}
	old["Version"] = 31
	market := old["Market"].(map[string]any)
	floor := market["Floor"].(map[string]any)
	for _, obj := range []map[string]any{old, market, floor} {
		for key, value := range obj {
			if list, ok := value.([]any); ok && len(list) == maxPlayers && key != "Down" {
				obj[key] = list[:baseSeats]
			}
		}
	}
	for _, wallet := range market["Books"].([]any) {
		delete(wallet.(map[string]any), "Loans")
		delete(wallet.(map[string]any), "Leverage")
	}
	data, err = json.Marshal(old)
	if err != nil {
		t.Fatal(err)
	}
	upgraded, prev, err := decodeWorld(data)
	if err != nil || prev != 31 || upgraded.Version != saveVersion {
		t.Fatal(prev, err)
	}
	a := upgraded.Market.Floor.Agents[1]
	if a.Smokes != 2 || a.hits() != 1 || len(a.Path) == 0 || upgraded.Market.Books[1].Realized != 15000 || upgraded.Market.Floor.Agents[7].Cell != spawn[7] || upgraded.reserved(7) {
		t.Fatal("bad upgrade")
	}
}

func TestSinglePlayerAndLateTakeover(t *testing.T) {
	s := testHost(t, ":memory:")
	host := requestJSON(s, "register", testCredentials(0), nil).Result().Cookies()[0]
	var d Desk
	if err := json.Unmarshal(requestJSON(s, "state", nil, host).Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	for i, seat := range d.Seats {
		if !seat.Active || seat.Bot != (i != 0) || seat.Name == "" || seat.Equity != 1_000_000 {
			t.Fatalf("lobby seat %d: %+v", i, seat)
		}
	}
	o := Order{Number: 1, Round: 1, Seat: 1}
	for _, kind := range []string{"ready", "start"} {
		o.Kind = kind
		if rr := requestJSON(s, "order", o, host); rr.Code != 200 {
			t.Fatal(rr.Code, rr.Body)
		}
	}
	m := &s.w.Market
	for i := 1; i < maxPlayers; i++ {
		if s.w.reserved(i) || m.Human[i] || len(m.Books[i].Fills) == 0 {
			t.Fatal("bot either blocked registration or did not trade", i)
		}
	}
	if m.interval() != practiceMS {
		t.Fatal("solo clock")
	}
	late := requestJSON(s, "register", testCredentials(1), nil).Result().Cookies()[0]
	pre := m.Books[1]
	o.Kind = "join"
	if requestJSON(s, "order", o, late).Code != 409 {
		t.Fatal("late player took another seat")
	}
	o.Seat = 2
	if requestJSON(s, "order", o, late).Code != 200 || requestJSON(s, "order", o, late).Code != 409 {
		t.Fatal("takeover must be one-time")
	}
	if !m.Human[1] || m.interval() != officeMS {
		t.Fatal("wrong participation after joining")
	}
	m.planBots(seeded())
	if !reflect.DeepEqual(pre, m.Books[1]) {
		t.Fatal("join reset the portfolio or a bot continued trading")
	}
	if err := s.w.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestExpandedMarketAndTutorialExample(t *testing.T) {
	m := factoryMatch()
	if len(assetsList) != 9 || m.Books[0].Cash != 1_000_000 {
		t.Fatal("starting assets")
	}
	q := m.prices()
	for i, code := range []string{"INTC", "BAC", "F", "GOLD", "AAPL", "MSFT", "NVDA", "TSLA", "KO"} {
		if assetsList[i].Symbol != code || q[i] != assetsList[i].Open {
			t.Fatal(i, code)
		}
		if i == gold {
			continue
		}
		b := Wallet{Cash: startCash}
		if err := b.order(q, 0, i, assetsList[i].Cap*3, "buy", 3); err != nil || b.Loans[i] != 800000 || b.Cash != 598800 {
			t.Fatal("leverage", code, err)
		}
	}
	const apple = 4
	b := &m.Books[0]
	if err := b.trade(q, 0, apple, 10, "buy"); err != nil || b.Cash != 799800 {
		t.Fatal("tutorial purchase", err)
	}
	q[apple] = 20600
	if err := b.trade(q, 1, apple, 10, "sell"); err != nil || b.availableProfit() != 5594 {
		t.Fatal("tutorial sale", err)
	}
	if m.act(0, Order{Kind: "shop", Item: "smoke", Serial: 1}) != "" || b.availableProfit() != 3594 {
		t.Fatal("tutorial purchase of smoke")
	}
	last := assetCount - 1
	if err := m.Books[7].order(q, 0, last, 12, "buy", 3); err != nil {
		t.Fatal(err)
	}
	m.Floor.Agents[0].Cell = terminals[7]
	if m.factoryView(0, false).Stock[last] != 3 ||
		m.act(0, Order{Kind: "liquidate", Target: 8, Serial: 2, Asset: &last}) != "" ||
		m.Books[7].Held[last] != 9 || m.Books[7].Loans[last] != 37500 {
		t.Fatal("last security was not correctly liquidated")
	}
	m.Quotes[len(m.Quotes)-1][last] = 5000
	m.checkMargin()
	if m.Books[7].Held[last] != 0 || !m.Books[7].Fills[0].MarginCall {
		t.Fatal("margin check skipped added instruments")
	}
}

func TestV32SparseTableKeepsLoansAndScores(t *testing.T) {
	w := newWorld()
	w.Version = 32
	w.Accounts[7] = newAccount(testCredentials(7))
	m := &w.Market
	m.LegacyRoster = true
	m.Human[7] = true
	q := Quote{4000, 8000, 5000, 1000}
	for i := range m.Quotes {
		m.Quotes[i] = q
	}
	for range steps {
		m.Quotes = append(m.Quotes, q)
	}
	if err := m.Books[7].order(q, 0, 1, 50, "buy", 2); err != nil {
		t.Fatal(err)
	}
	if err := m.Books[7].trade(q, 0, gold, 13, "buy"); err != nil {
		t.Fatal(err)
	}
	m.Phase, m.Until, m.Step = "break", 1000000, steps
	m.Floor.Agents[7].Smokes = 2
	m.settle()
	data, _ := json.Marshal(w)
	var old map[string]any
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatal(err)
	}
	market := old["Market"].(map[string]any)
	delete(market, "LegacyRoster")
	for i, row := range market["Quotes"].([]any) {
		market["Quotes"].([]any)[i] = row.([]any)[:4]
	}
	for _, row := range market["Books"].([]any) {
		b := row.(map[string]any)
		for _, key := range []string{"Held", "Cost", "Leverage", "Loans"} {
			b[key] = b[key].([]any)[:4]
		}
	}
	data, _ = json.Marshal(old)
	next, version, err := decodeWorld(data)
	if err != nil || version != 32 {
		t.Fatal(version, err)
	}
	n := &next.Market
	if n.Score != m.Score || n.participants() != 5 || n.prices()[1] != 8000 ||
		!reflect.DeepEqual(n.Books[7], m.Books[7]) || n.Floor.Agents[7].Smokes != 2 {
		t.Fatal("lost a secondary desk, shares, loans or old scoring")
	}
	n.advance(n.Until, 1, seeded())
	if err := next.validate(); err != nil || n.prices()[1] != assetsList[1].Open {
		t.Fatal("next round", err)
	}
	n.advance(1<<50, 1, seeded())
	if err := next.validate(); err != nil || n.Phase != "done" {
		t.Fatal("old table failed to settle", err)
	}
	s := &server{w: next, speed: 1}
	s.ready[7], s.seen[7] = true, time.Now()
	if msg := s.execute(n, 7, Order{Seat: 8, Kind: "start", Number: 1, Round: rounds, Step: steps}, false, 100); msg != "" ||
		n.participants() != maxPlayers || n.LegacyRoster {
		t.Fatal("new game did not fill all seats", msg)
	}
}
