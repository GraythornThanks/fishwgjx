package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestFactoryRoutes(t *testing.T) {
	for i, p := range plant.Grid {
		if len(p) != width {
			t.Fatalf("width %d", i)
		}
	}
	for _, route := range plant.Routes {
		for k, frame := range route {
			if !passable(frame.Cell) || distance(frame.Cell, route[(k+1)%len(route)].Cell) != 1 {
				t.Fatal("patrol crosses wall")
			}
			for p, lit := range frame.visible {
				if lit && (!passable(p) || !clearLine(frame.Cell, p)) {
					t.Fatal("light through wall")
				}
			}
		}
	}
	random := seeded()
	m := newMatch(1, random)
	m.begin(1, 1, [maxPlayers]bool{true, true, true, true})
	// One complete cycle for the 14- and 24-step patrols at three ticks per step.
	const cycle = 504
	for id, home := range spawn {
		var success [maxPlayers]int
		total := 0
		for target, desk := range terminals {
			if target == id {
				continue
			}
			path := pathTo(home, desk)
			if len(path) == 0 {
				t.Fatal("unreachable terminal")
			}
			for start := range cycle {
				m.Floor = newFactory()
				f := &m.Floor
				f.Tick = start
				f.Last = 1
				f.Agents[id].Path = path
				m.walk(1 + int64(len(path)+3)*tileMS)
				if f.near(f.Agents[id].Cell) == target {
					success[target]++
				}
			}
			total += success[target]
			if !between(success[target], 50, 486) || id < baseSeats && target < baseSeats && success[target] > 330 {
				t.Fatalf("route %d to %d too easy or hard: %d/%d", id, target, success[target], cycle)
			}
		}
		if !between(total, 1200, 1510) {
			t.Fatalf("unbalanced eight-player routes %d: %d", id, total)
		}
		if firstFour := success[0] + success[1] + success[2] + success[3]; id < baseSeats && !between(firstFour, 440, 530) {
			t.Fatalf("unbalanced corner %d: %d", id, total)
		}
		t.Logf("seat %d direct route successes per %d offsets: %v", id+1, cycle, success)
	}
	if slices.Contains(pathTo(spawn[0], terminals[3]), cell(13, 8)) {
		t.Fatal("moved through machinery")
	}
}

func factoryMatch() Match {
	m := newMatch(1, seeded())
	m.begin(1, 1, [maxPlayers]bool{true, true, true, true})
	return m
}

func TestShopOnlyUsesNetStockProfit(t *testing.T) {
	m := factoryMatch()
	b := &m.Books[0]
	a := &m.Floor.Agents[0]
	q := m.prices()
	trade := func(asset, n int, side string) {
		t.Helper()
		if err := b.trade(q, 0, asset, n, side); err != nil {
			t.Fatal(err)
		}
	}
	smoke := Order{Kind: "shop", Item: "smoke", Serial: 1}
	if m.act(0, smoke) == "" {
		t.Fatal("principal paid for item")
	}
	trade(gold, 100, "buy")
	q[gold] += 100
	trade(gold, 100, "sell")
	trade(0, 100, "buy")
	q[0] += 100
	if b.availableProfit() != 0 || m.act(0, smoke) == "" {
		t.Fatal("used gold or unrealized profits")
	}
	trade(0, 100, "sell")
	if b.availableProfit() != 9190 {
		t.Fatalf("net stock gain %d", b.availableProfit())
	}
	cash := b.Cash
	if m.act(0, smoke) != "" || m.act(0, smoke) == "" {
		t.Fatal("purchase or replay")
	}
	if m.act(0, Order{Kind: "shop", Item: "pulse", Serial: 2}) != "" || m.act(0, Order{Kind: "shop", Item: "lock", Serial: 3}) != "" {
		t.Fatal("shop")
	}
	if a.Smokes != 1 || a.Pulses != 1 || !a.Locked || b.availableProfit() != 3690 || b.Cash != cash-5500 {
		t.Fatal(a, b)
	}
	if m.act(0, Order{Kind: "shop", Item: "lock", Serial: 4}) == "" {
		t.Fatal("reinstall")
	}
	if m.act(0, Order{Kind: "smoke", Serial: 4}) != "" || a.Hidden != 32 || a.Smokes != 0 {
		t.Fatal("smoke duration")
	}
	b.Cash = 117
	if b.availableProfit() != 117 {
		t.Fatal("cash ceiling")
	}
	m.openRound(seeded())
	if a.Installed || a.Smokes+a.Pulses+a.Hidden != 0 || b.Realized != 0 {
		t.Fatal("benefits carried over")
	}
}

func TestRaidRequiresProximityAndConservesMoney(t *testing.T) {
	m := factoryMatch()
	f := &m.Floor
	a := &f.Agents[0]
	b, v := &m.Books[0], &m.Books[1]
	v.Realized = 40000
	v.Cash += v.Realized
	grab := Order{Kind: "steal", Serial: 1, Target: 2}
	if m.act(0, grab) == "" || m.factoryView(0, false).Stealable != 0 {
		t.Fatal("remote access")
	}
	a.Cell = terminals[1]
	if m.factoryView(0, true).Stealable != 0 || m.factoryView(0, false).Stealable != 9920 {
		t.Fatal("proximity visibility")
	}
	if m.act(0, grab) != "" || a.Cell != spawn[0] || v.availableProfit() != 30080 || b.availableProfit() != 9920 || v.Cash+b.Cash != 2*startCash+40000 {
		t.Fatal("missing $99.20 transfer at 31%")
	}
	f.Agents[2].Cell = terminals[1]
	if m.act(2, grab) == "" {
		t.Fatal("protection not enforced")
	}
	f.Tick = 81
	a.Cell = terminals[1]
	repeat := grab
	repeat.Serial++
	if m.act(0, repeat) == "" {
		t.Fatal("repeat raid")
	}
	v.Realized = 3203
	if m.act(2, grab) != "" || m.Books[2].Realized != 945 {
		t.Fatal("wrong relative share or blocked")
	}
	m.settle()
	if m.Results[0].Raids != [maxPlayers]int{1, 0, 1, 0} || m.Score != [maxPlayers]int{6, 6, 4, 0} {
		t.Fatal("scoring", m.Results)
	}
}

func TestLockedDeskAndForcedSale(t *testing.T) {
	m := factoryMatch()
	a, v := &m.Floor.Agents[0], &m.Floor.Agents[1]
	book := &m.Books[1]
	if err := book.trade(m.prices(), 0, 0, 11, "buy"); err != nil {
		t.Fatal(err)
	}
	before := book.Cash
	stock := gold
	sell := Order{Kind: "liquidate", Target: 2, Asset: &stock, Serial: 1}
	if m.factoryView(0, false).Stock != [3]int{} {
		t.Fatal("visible from home")
	}
	a.Cell = terminals[1]
	v.Locked, v.Installed = true, true
	if m.act(0, sell) == "" || !v.Locked {
		t.Fatal("gold or invalid order triggered lock")
	}
	stock = 0
	if m.act(0, sell) != "" || v.Locked || v.Protected != 60 || a.Cell != spawn[0] || a.Raided[1] || book.Held[0] != 11 {
		t.Fatal("lock")
	}
	m.Floor.Tick = 60
	a.Cell = terminals[1]
	sell.Serial++
	if m.factoryView(0, false).Stock[0] != 3 || m.act(0, sell) != "" {
		t.Fatal("forced sale")
	}
	if book.Held[0] != 8 || book.Cash != before+11988 || book.Realized != -24 || !book.Fills[0].Forced || !a.Raided[1] || m.Books[0].Cash != startCash {
		t.Fatal("proceeds or fees", book)
	}
}

func TestPatrolContactAndStrike(t *testing.T) {
	m := factoryMatch()
	f := &m.Floor
	a := &f.Agents[0]
	g := f.hat(0)
	delta := [4]int{1, width, -1, -width}[g.Facing]
	a.Cell = g.Cell + delta
	if m.act(0, Order{Kind: "strike", Serial: 1}) == "" || f.exposure(a.Cell, a.Cell) != 1 {
		t.Fatal("front strike or cone")
	}
	a.Cell = g.Cell - delta
	if m.act(0, Order{Kind: "strike", Serial: 1}) != "" || f.Down[0] != 80 || a.Kills != 1 || m.Books[0].Cash != startCash {
		t.Fatal("back strike")
	}
	if f.exposure(g.Cell, g.Cell) != 0 {
		t.Fatal("absent guard")
	}
	f.Tick = 81
	a.Cell = f.hat(0).Cell
	m.walk(1 + tileMS)
	if a.Cell != spawn[0] || a.Stunned != 94 || m.act(0, Order{Kind: "move", To: &terminals[1], Serial: 2}) == "" {
		t.Fatal("contact and stun", a)
	}
	m.walk(1 + tileMS*13)
	a.Cell = f.hat(0).Cell
	a.Hidden = f.Tick + 2
	m.walk(1 + tileMS*14)
	if a.Cell == spawn[0] || a.Alert != 0 {
		t.Fatal("smoke did not block detection")
	}
	a.Pulses = 1
	if m.act(0, Order{Kind: "pulse", Serial: 2}) != "" || a.Pulses != 0 || a.Kills != 2 {
		t.Fatal("pulse")
	}
	if clearLine(cell(5, 3), cell(7, 3)) || clearLine(cell(9, 5), cell(10, 6)) || clearLine(cell(7, 6), cell(8, 5)) {
		t.Fatal("wall penetration")
	}
}

func TestDeskUpgradePreservesPositions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "market.db")
	s := testHost(t, path)
	user := requestJSON(s, "register", testCredentials(0), nil).Result().Cookies()[0]
	s.w.Market.begin(time.Now().UnixMilli(), 1, [maxPlayers]bool{true})
	if err := s.w.Market.Books[0].trade(s.w.Market.prices(), 0, 0, 20, "buy"); err != nil {
		t.Fatal(err)
	}
	s.w.Market.Floor = Factory{}
	s.w.Version = 30
	data, err := json.Marshal(s.w)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE world SET state=? WHERE id=1", data); err != nil {
		t.Fatal(err)
	}
	s.db.Close()
	s = testHost(t, path)
	if requestJSON(s, "state", nil, user).Code != 200 || s.w.Version != saveVersion || s.w.Market.Books[0].Held[0] != 20 || s.w.Market.Floor.Agents[0].Cell != spawn[0] || s.w.Market.Floor.Last <= 0 {
		t.Fatal("v30 upgrade")
	}
	if copies, _ := filepath.Glob(filepath.Join(s.backupDir(), "before-v30-*.db")); len(copies) != 1 {
		t.Fatal("missing pre-upgrade backup")
	}
}
