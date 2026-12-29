package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestFactoryRoutes(t *testing.T) {
	if len(plant.Routes) != 6 || len(plant.Desks) != 8 {
		t.Fatal("expected six guards and eight desks")
	}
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
	m.begin(1, 1, allHumanSeats())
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
			if !between(success[target], 80, 486) || id < baseSeats && target < baseSeats && success[target] > 330 {
				t.Fatalf("route %d to %d too easy or hard: %d/%d", id, target, success[target], cycle)
			}
		}
		if !between(total, 1450, 1750) {
			t.Fatalf("unbalanced eight-player routes %d: %d", id, total)
		}
		if firstFour := success[0] + success[1] + success[2] + success[3]; id < baseSeats && !between(firstFour, 560, 650) {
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
	m.begin(1, 1, allHumanSeats())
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
	if m.act(0, smoke, raidWindow{Open: true, Now: 1}) == "" {
		t.Fatal("principal paid for item")
	}
	trade(gold, 100, "buy")
	q[gold] += 100
	trade(gold, 100, "sell")
	trade(0, 100, "buy")
	q[0] += 100
	if b.availableProfit() != 0 || m.act(0, smoke, raidWindow{Open: true, Now: 1}) == "" {
		t.Fatal("used gold or unrealized profits")
	}
	trade(0, 100, "sell")
	if b.availableProfit() != 9190 {
		t.Fatalf("net stock gain %d", b.availableProfit())
	}
	cash := b.Cash
	if m.act(0, smoke, raidWindow{Open: true, Now: 1}) != "" || m.act(0, smoke, raidWindow{Open: true, Now: 1}) == "" {
		t.Fatal("purchase or replay")
	}
	if m.act(0, Order{Kind: "shop", Item: "pulse", Serial: 2}, raidWindow{Open: true, Now: 1}) != "" || m.act(0, Order{Kind: "shop", Item: "lock", Serial: 3}, raidWindow{Open: true, Now: 1}) != "" {
		t.Fatal("shop")
	}
	if a.Smokes != 1 || a.Pulses != 1 || !a.Locked || b.availableProfit() != 190 || b.Cash != cash-9000 {
		t.Fatal(a, b)
	}
	if m.act(0, Order{Kind: "shop", Item: "lock", Serial: 4}, raidWindow{Open: true, Now: 1}) == "" {
		t.Fatal("reinstall")
	}
	if m.act(0, Order{Kind: "smoke", Serial: 4}, raidWindow{Open: true, Now: 1}) != "" || a.Hidden != 32 || a.Smokes != 0 {
		t.Fatal("smoke duration")
	}
	b.Cash = 117
	if b.availableProfit() != 117 {
		t.Fatal("cash ceiling")
	}
	m.newDay(m.DayStart + 86400000)
	if !a.Installed || a.Pulses != 1 || b.Cash != 117 {
		t.Fatal("lost inventory or cash at midnight")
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
	if m.act(0, grab, raidWindow{Open: true, Now: 1}) == "" || m.factoryView(0, false, raidWindow{Open: true, Now: 1}).Stealable != 0 {
		t.Fatal("remote access")
	}
	a.Cell = terminals[1]
	if m.factoryView(0, true, raidWindow{Open: true, Now: 1}).Stealable != 0 || m.factoryView(0, false, raidWindow{Open: true, Now: 1}).Stealable != 9920 {
		t.Fatal("proximity visibility")
	}
	if m.act(0, grab, raidWindow{Open: true, Now: 1}) != "" || a.Cell != spawn[0] || v.availableProfit() != 30080 || b.availableProfit() != 9920 || v.Cash+b.Cash != 2*startCash+40000 {
		t.Fatal("missing $99.20 transfer at 31%")
	}
	f.Agents[2].Cell = terminals[1]
	if m.act(2, grab, raidWindow{Open: true, Now: 1}) == "" {
		t.Fatal("protection not enforced")
	}
	f.Tick = 81
	a.Cell = terminals[1]
	repeat := grab
	repeat.Serial++
	if m.act(0, repeat, raidWindow{Open: true, Now: 1}) == "" {
		t.Fatal("repeat raid")
	}
	v.Realized = 3203
	if m.act(2, grab, raidWindow{Open: true, Now: raidCooldownMS + 1}) != "" || m.Books[2].Realized != 945 {
		t.Fatal("wrong relative share or blocked")
	}
	if a.hits() != 1 || f.Agents[2].hits() != 1 {
		t.Fatal("daily visits")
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
	if m.factoryView(0, false, raidWindow{Open: true, Now: 1}).Stock != [assetCount]int{} {
		t.Fatal("visible from home")
	}
	a.Cell = terminals[1]
	v.Locked, v.Installed = true, true
	if m.act(0, sell, raidWindow{Open: true, Now: 1}) == "" || !v.Locked {
		t.Fatal("gold or invalid order triggered lock")
	}
	stock = 0
	if m.act(0, sell, raidWindow{Open: true, Now: 1}) != "" || v.Locked || v.SafeUntil != lockCooldownMS+1 || a.Cell != spawn[0] || a.Raided[1] || book.Held[0] != 11 {
		t.Fatal("lock")
	}
	v.SafeUntil = 0
	a.Cell = terminals[1]
	sell.Serial++
	if m.factoryView(0, false, raidWindow{Open: true, Now: 1}).Stock[0] != 3 || m.act(0, sell, raidWindow{Open: true, Now: 1}) != "" {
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
	if m.act(0, Order{Kind: "strike", Serial: 1}, raidWindow{Open: true, Now: 1}) == "" || f.exposure(a.Cell, a.Cell) != 1 {
		t.Fatal("front strike or cone")
	}
	a.Cell = g.Cell - delta
	if m.act(0, Order{Kind: "strike", Serial: 1}, raidWindow{Open: true, Now: 1}) != "" || f.Down[0] != 80 || a.Kills != 1 || m.Books[0].Cash != startCash {
		t.Fatal("back strike")
	}
	if f.exposure(g.Cell, g.Cell) != 0 {
		t.Fatal("absent guard")
	}
	f.Tick = 81
	a.Cell = f.hat(0).Cell
	m.walk(1 + tileMS)
	if a.Cell != spawn[0] || a.Stunned != 94 || m.act(0, Order{Kind: "move", To: &terminals[1], Serial: 2}, raidWindow{Open: true, Now: 1}) == "" {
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
	if m.act(0, Order{Kind: "pulse", Serial: 2}, raidWindow{Open: true, Now: 1}) != "" || a.Pulses != 0 || a.Kills != 2 {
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

func TestFogVisibility(t *testing.T) {
	m := factoryMatch()
	f := &m.Floor
	a := &f.Agents[0]
	a.Cell = cell(5, 3)
	f.Agents[1].Cell = cell(7, 3) // wall in between
	f.Agents[2].Cell = cell(4, 3)
	f.Agents[3].Cell = cell(5, 2)
	f.Agents[3].Hidden = 2
	v := m.factoryView(0, false, raidWindow{Now: 1})
	if !v.Sight.sees(a.Cell) || v.Players[0].Cell != a.Cell || !v.Sight.sees(cell(4, 3)) || v.Players[2].Cell != cell(4, 3) {
		t.Fatal("lost visible player")
	}
	if v.Sight.sees(cell(7, 3)) || v.Players[1] != (Actor{Cell: -1}) || v.Players[3].Cell != -1 || v.Players[7].Cell != -1 {
		t.Fatal("disclosed player in fog or smoke")
	}
	a.Cell = cell(10, 5)
	if !views[a.Cell].sees(cell(17, 5)) || views[a.Cell].sees(cell(18, 5)) {
		t.Fatal("sight boundary")
	}
	f.Agents[3].Cell = cell(9, 5)
	before := f.Rev
	m.walk(1 + 2*tileMS)
	if f.Rev == before || m.factoryView(0, false, raidWindow{Now: 501}).Players[3].Cell < 0 {
		t.Fatal("smoke expiration")
	}
	for _, route := range plant.Routes {
		for _, g := range route {
			for pos, inBeam := range g.visible {
				if inBeam && !views[pos].sees(g.Cell) {
					t.Fatalf("guard at %d could detect %d from fog", g.Cell, pos)
				}
			}
		}
	}
}

func TestLoadEightGuardSave(t *testing.T) {
	var floor Factory
	if err := json.Unmarshal([]byte(`{"Down":[1,2,3,4,5,6,7,8]}`), &floor); err != nil || floor.Down != [6]int{1, 2, 3, 4, 5, 6} {
		t.Fatal("remaining guard timers", err)
	}
}
