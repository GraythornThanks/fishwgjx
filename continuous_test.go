package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func officeTime(stamp string) int64 {
	t, err := time.ParseInLocation("2006-01-02 15:04", stamp, officeZone)
	if err != nil {
		panic(err)
	}
	return t.UnixMilli()
}

func TestWorkingCalendar(t *testing.T) {
	c := officeCalendar()
	for _, tc := range []struct {
		when string
		open bool
		next string
	}{
		{"2026-12-29 07:59", false, "2026-12-29 08:00"},
		{"2026-12-29 08:00", true, "2026-12-29 18:00"},
		{"2026-12-29 17:59", true, "2026-12-29 18:00"},
		{"2026-12-29 18:00", false, "2026-12-30 08:00"},
		{"2026-12-26 10:00", false, "2026-12-28 08:00"},
		{"2026-09-25 09:00", false, "2026-09-28 08:00"},
		{"2026-10-10 09:00", true, "2026-10-10 18:00"},
		{"2026-12-31 18:00", false, "2027-01-04 08:00"},
		{"2027-01-01 16:00", false, "2027-01-04 08:00"},
		{"2027-02-08 09:00", false, "2027-02-14 08:00"},
		{"2027-02-14 08:00", true, "2027-02-14 18:00"},
		{"2027-06-09 17:00", false, "2027-06-10 08:00"},
	} {
		w := c.window(officeTime(tc.when))
		if w.Open != tc.open || w.ChangeAt != officeTime(tc.next) {
			t.Fatalf("%s: %+v", tc.when, w)
		}
	}
	path := filepath.Join(t.TempDir(), "game.db")
	if err := os.WriteFile(path+".calendar.json", []byte(`{"2026-12-29":false,"2026-12-26":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	s := testHost(t, path)
	if s.calendar.window(officeTime("2026-12-29 10:00")).Open || !s.calendar.window(officeTime("2026-12-26 10:00")).Open {
		t.Fatal("company override")
	}
	for _, broken := range []string{`{"2026-02-30":false}`, `{"2026-12-29":null}`, `null`, `{"2026-12-29":1}`} {
		if err := os.WriteFile(path+".calendar.json", []byte(broken), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadCalendar(path); err == nil {
			t.Fatal("invalid calendar", broken)
		}
	}
}

func TestClosedOfficeRejectsBothRaidsAndKeepsTrading(t *testing.T) {
	s := testHost(t, ":memory:")
	m := factoryMatch()
	m.Floor.Agents[0].Cell = terminals[1]
	a := &m.Floor.Agents[1]
	a.Locked, a.Installed = true, true
	victim := &m.Books[1]
	victim.Pending = 10000
	asset := 0
	if err := victim.trade(m.prices(), 0, asset, 10, "buy"); err != nil {
		t.Fatal(err)
	}
	o := Order{Number: m.Number, Round: m.Round, Seat: 1, Serial: 1, Target: 2, Asset: &asset, Units: 1, Side: "buy", Seq: 1}
	close := officeTime("2026-12-29 18:00")
	for _, now := range []int64{officeTime("2026-12-29 08:00") - 1, close, officeTime("2027-02-08 10:00"), officeTime("2026-12-27 11:00")} {
		for _, kind := range []string{"steal", "liquidate"} {
			o.Kind = kind
			if s.execute(&m, 0, o, false, now) == "" || !a.Locked || victim.Pending != 10000 || victim.Held[0] != 10 || m.Floor.Agents[0].Serial != 0 {
				t.Fatal("after hours raid succeeded", kind)
			}
		}
		d := s.view(&m, 0, true, "", s.calendar.window(now))
		if d.Floor.Stealable != 0 || d.Floor.Stock[0] != 0 || d.Raid.Open {
			t.Fatal("closed desk leaked amounts")
		}
	}
	o.Kind = "trade"
	if msg := s.execute(&m, 0, o, false, close); msg != "" {
		t.Fatal("trading blocked", msg)
	}
	o.Kind = "steal"
	if msg := s.execute(&m, 0, o, false, close-1); msg != "" || a.Locked || a.SafeUntil != close-1+lockCooldownMS {
		t.Fatal("lock at last millisecond", msg)
	}
}

func TestGlobalDeskProtectionSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cooldown.db")
	s := testHost(t, path)
	now := officeTime("2026-12-29 09:00")
	m := &s.w.Market
	*m = newMatch(1, seeded())
	for i := range 3 {
		s.w.Accounts[i] = newAccount(testCredentials(i))
	}
	m.begin(now, 1, [maxPlayers]bool{true, true, true})
	victim := &m.Books[1]
	victim.Pending = 20000
	stock := 0
	if err := victim.trade(m.prices(), 0, stock, 8, "buy"); err != nil {
		t.Fatal(err)
	}
	m.Floor.Agents[0].Cell = terminals[1]
	o := Order{Kind: "steal", Number: 1, Round: 1, Seat: 1, Serial: 1, Target: 2, Asset: &stock}
	if msg := s.execute(m, 0, o, false, now); msg != "" || victim.Pending >= 20000 || m.Books[0].Realized != 20000-victim.Pending || victim.Realized != 0 {
		t.Fatal("dividend loot", msg)
	}
	until := now + raidCooldownMS
	if !s.commit() {
		t.Fatal("save")
	}
	data, err := readSnapshot(s.db)
	if err != nil {
		t.Fatal(err)
	}
	w, _, err := decodeWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	m = &w.Market
	if m.Floor.Agents[1].SafeUntil != until {
		t.Fatal("timer lost")
	}
	m.advance(until-1, 1, seeded())
	o.Step = m.Step
	for _, id := range []int{0, 2} {
		m.Floor.Agents[id].Cell = terminals[1]
		o.Seat, o.Serial = id+1, m.Floor.Agents[id].Serial+1
		for _, kind := range []string{"steal", "liquidate"} {
			o.Kind = kind
			if s.execute(m, id, o, false, until-1) == "" || m.Floor.Agents[1].SafeUntil != until {
				t.Fatal("cooldown bypassed or extended")
			}
		}
		if d := s.view(m, id, true, "", s.calendar.window(until-1)); d.Floor.Stock[0] != 0 || d.Floor.Stealable != 0 || d.Seats[1].SafeUntil != until {
			t.Fatal("protected preview")
		}
	}
	m.advance(until, 1, seeded())
	o.Step = m.Step
	if msg := s.execute(m, 2, o, false, until); msg != "" || m.Books[1].Held[0] != 6 || m.Floor.Agents[1].SafeUntil != until+raidCooldownMS {
		t.Fatal("sell after cooldown", msg)
	}
	m.advance(until+raidCooldownMS, 1, seeded())
	m.Floor.Agents[0].Cell = terminals[1]
	o.Kind, o.Seat, o.Serial, o.Step = "steal", 1, 2, m.Step
	if msg := s.execute(m, 0, o, false, until+raidCooldownMS); msg != "" {
		t.Fatal("same player still locked", msg)
	}
}

func TestOvernightDividendAndCollection(t *testing.T) {
	s := testHost(t, ":memory:")
	now := officeTime("2026-12-31 18:00")
	rng := seeded()
	m := newMatch(1, rng)
	m.begin(now, 1, allHumanSeats())
	b := &m.Books[0]
	if err := b.trade(m.prices(), 0, 0, 100, "buy"); err != nil {
		t.Fatal(err)
	}
	m.Floor.Agents[0].Smokes = 2
	m.Floor.Agents[0].Raided[1] = true
	end := officeTime("2027-01-01 08:00")
	m.advance(end, 1, rng)
	if m.Step != 280 || len(m.Quotes) != maxQuotes || b.Pending != 5600 || b.Cash != 599600 || b.Held[0] != 100 || m.Floor.Agents[0].Smokes != 2 || m.Floor.Agents[0].hits() != 0 || m.DayStart != officeTime("2027-01-01 00:00") {
		t.Fatal("overnight mismatch", m.Step, b)
	}
	total := b.value(m.prices())
	m.advance(end, 1, rng)
	o := Order{Kind: "collect", Number: 1, Round: 1, Step: m.Step, Seat: 1, Seq: b.Seq + 1}
	if msg := s.execute(&m, 0, o, false, end); msg != "" || b.value(m.prices()) != total || b.Cash != 605200 || b.availableProfit() != 5600 || b.vulnerable() != 0 {
		t.Fatal("collection", msg, b)
	}
	if s.execute(&m, 0, o, false, end) == "" {
		t.Fatal("duplicated dividend")
	}
	o.Kind, o.Item, o.Serial = "shop", "smoke", 1
	if msg := s.execute(&m, 0, o, false, end); msg != "" || b.Banked != 5600-plant.Catalog[0].Price || b.Realized != 0 {
		t.Fatal("banked dividend not spent", msg)
	}
	m.advance(end+365*86400000, 1, rng)
	if b.Pending != dividendCap || m.Phase != "live" || m.Step != 280+365*480 || len(m.Quotes) != maxQuotes {
		t.Fatal("long suspension")
	}
}

func TestTimeWeightedDividendsAndLegacyPortfolio(t *testing.T) {
	now := officeTime("2026-12-29 17:00")
	w := newWorld()
	w.Version = 33
	m := &w.Market
	w.Accounts[0] = newAccount(testCredentials(0))
	m.begin(now, 1, [maxPlayers]bool{true})
	b := &m.Books[0]
	m.Quotes[history-1][6] = 15500
	if err := b.order(m.prices(), 0, 6, 30, "buy", 3); err != nil {
		t.Fatal(err)
	}
	if err := b.trade(m.prices(), 0, gold, 12, "buy"); err != nil {
		t.Fatal(err)
	}
	b.Realized = 12345
	data, _ := json.Marshal(w)
	next, _, err := decodeWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	wallet := &next.Market.Books[0]
	if wallet.Realized != 12345 || wallet.Loans[6] != 310000 || wallet.Held[gold] != 12 || next.Market.prices()[6] != 15500 || wallet.Pending != 0 {
		t.Fatal("migration destroyed assets")
	}
	wallet.YieldAt = now
	for i := 1; i <= 3600; i++ {
		wallet.accrue(now + int64(i)*1000)
	}
	if wallet.Pending != 155 {
		t.Fatal("leverage, gold or rounding affected dividends", wallet.Pending)
	}
	wallet.accrue(now + 1800000)
	wallet.accrue(now + 3600000)
	if wallet.Pending != 155 {
		t.Fatal("clock rollback paid twice")
	}
}
