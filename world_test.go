package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func startWorld() *World {
	w := newWorld()
	w.LastMS = 1000
	for i := range w.Players {
		w.Accounts[i].Legacy = digest(names[i])
	}
	return w
}
func step(w *World, seconds int, running bool) { w.advance(w.LastMS+int64(seconds)*1000, 1, running) }
func run(t *testing.T, w *World, p *Player, a Action) {
	t.Helper()
	if _, err := w.command(p, a); err != nil {
		t.Fatalf("%+v: %v", a, err)
	}
}

func TestStartingAreasAndSites(t *testing.T) {
	w := startWorld()
	for i := range w.Players {
		p := &w.Players[i]
		if !w.canExit(p) || w.rate(p) != 100 {
			t.Fatal("invalid spawn", p.ID)
		}
		for _, s := range w.Sites {
			if _, ok := w.path(p.ID, p.Mech, s.Point, false); !ok {
				t.Fatalf("spawn %d can't reach %s at %v", i, s.Name, s.Point)
			}
		}
		run(t, w, p, Action{Kind: "build", Item: "mine", At: p.Veins[1]})
		if w.rate(p) != 108 || p.Metal != 2400 {
			t.Fatal("mine must be free")
		}
		if _, err := w.command(p, Action{Kind: "build", Item: "mine", At: p.Veins[1]}); err == nil {
			t.Fatal("duplicate mine")
		}
		p.Auto = [3]bool{}
	}
	step(w, 8*Hour, false)
	for i := range w.Players {
		if w.Players[i].Metal != 2400+864 {
			t.Fatal("production")
		}
	}
}

func TestEditsAreAtomic(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	for _, a := range []Action{
		{Kind: "build", Item: "wall", At: p.Home.add(-2, 1), To: p.Mech},
		{Kind: "build", Item: "tower", At: p.Home.add(-4, 0)},
		{Kind: "relocate", ID: p.Buildings[0].ID, At: Point{1, 1}},
		{Kind: "build", Item: "wall", At: Point{-1, 1}, To: Point{1, 1}},
		{Kind: "enqueue", Lane: 2, Index: 999}, {Kind: "dispatch", Enemy: -1},
	} {
		before, _ := json.Marshal(w)
		if _, err := w.command(p, a); err == nil {
			t.Fatalf("invalid edit accepted %+v", a)
		}
		after, _ := json.Marshal(w)
		if string(before) != string(after) {
			t.Fatal("partial commit after", a)
		}
	}
	run(t, w, p, Action{Kind: "build", Item: "wall", At: p.Home.add(-2, 6), To: p.Home.add(2, 6)})
	if p.Metal != 2375 {
		t.Fatal("wrong drag price")
	}
	id := w.Next
	run(t, w, p, Action{Kind: "convert", ID: id})
	run(t, w, p, Action{Kind: "relocate", ID: id, At: p.Home.add(3, 6), Dir: 1})
	if p.building(id).Kind != "gate" || p.building(id).Dir != 1 {
		t.Fatal("lost identity")
	}
	run(t, w, p, Action{Kind: "remove", ID: id})
	if p.Metal != 2377 {
		t.Fatal("refund")
	}
	run(t, w, p, Action{Kind: "remove", ID: p.Buildings[4].ID})
	if p.Metal != 2377 {
		t.Fatal("refunded free building")
	}
}
func TestOfflineClockAndTraining(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	p.Auto = [3]bool{}
	run(t, w, p, Action{Kind: "enqueue", Index: 1})
	run(t, w, p, Action{Kind: "enqueue", Index: 0})
	run(t, w, p, Action{Kind: "enqueue", Index: 3, Lane: 1})
	run(t, w, p, Action{Kind: "enqueue", Index: 0, Lane: 2})
	run(t, w, p, Action{Kind: "enqueue", Index: 0, Lane: 2})
	run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops})
	end := p.March.End
	step(w, 60, false)
	if p.Troops[0] != 2 {
		t.Fatal("second half-minute order was delayed")
	}
	step(w, Day-60, false)
	if p.March == nil || w.War != 0 || p.Lv[0] != 2 || p.Lv[1] != 2 || p.Lv[3] != 2 {
		t.Fatal("restart must pause battle only")
	}
	step(w, end, true)
	if p.March != nil || p.Repairing.count() == 0 || p.Bonus != 60 {
		t.Fatal("victory")
	}
	step(w, 2*Hour, false)
	if p.Repairing.count() != 0 || p.Troops.count() != 14 {
		t.Fatal("offline repair")
	}
}

func TestEquivalentSettlementAcrossIntervals(t *testing.T) {
	a, b := startWorld(), startWorld()
	for _, w := range []*World{a, b} {
		p := &w.Players[0]
		run(t, w, p, Action{Kind: "build", Item: "mine", At: p.Veins[1]})
		run(t, w, p, Action{Kind: "auto", Lane: 2, Enable: true})
		run(t, w, p, Action{Kind: "enqueue", Lane: 2, Index: 0})
	}
	step(a, 8*Day, false)
	for remaining := 8 * Day; remaining > 0; {
		interval := min(remaining, 173)
		step(b, interval, false)
		remaining -= interval
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("one catch-up differs from incremental time: %+v / %+v", a.Players[0].Lv, b.Players[0].Lv)
	}
	step(a, 48*Day, false)
	if a.Level != 8 {
		t.Fatal("level cap", a.Level)
	}
	for i := range a.Players {
		p := &a.Players[i]
		if p.power() != 42 || p.Metal > Capacity {
			t.Fatal("steward progression", i, p.power(), p.Metal)
		}
	}
}

func TestBattleProtectionBlueprintAndRepair(t *testing.T) {
	w := startWorld()
	defender, attacker, third := &w.Players[0], &w.Players[1], &w.Players[2]
	defender.Auto = [3]bool{}
	a := Point{33, 20}
	defender.reveal(a, 10)
	run(t, w, defender, Action{Kind: "build", Item: "outpost", At: a})
	id := w.Next
	run(t, w, defender, Action{Kind: "build", Item: "tower", At: a.add(3, 0)})
	attacker.Mech = a.add(0, 3)
	attack := Action{Kind: "dispatch", Enemy: 0, Index: id, Force: attacker.Troops}
	if _, err := w.command(attacker, attack); err == nil {
		t.Fatal("requires PvP confirmation")
	}
	attack.Confirm = true
	run(t, w, attacker, attack)
	if attacker.March.Arrive < 600 {
		t.Fatal("warning too short")
	}
	if _, err := w.command(defender, Action{Kind: "remove", ID: w.Next}); err == nil {
		t.Fatal("frontline not locked")
	}
	cash := defender.Metal
	step(w, attacker.March.End, true)
	if len(defender.Blueprint) != 1 || defender.building(id) != nil || attacker.building(id) == nil || defender.Metal < cash+180 {
		t.Fatal("capture recovery")
	}
	w.Sites[2].Owner = defender.ID
	third.reveal(w.Sites[2].Point, 5)
	if err := w.dispatch(third, 3, 0, 0, third.Troops, true); err == nil {
		t.Fatal("defeated player lost protection")
	}
	loc := Point{34, 5}
	defender.reveal(loc, 10)
	run(t, w, defender, Action{Kind: "build", Item: "outpost", At: loc})
	base := w.Next
	run(t, w, defender, Action{Kind: "rebuild", ID: base})
	if defender.building(w.Next).Zone != base {
		t.Fatal("incorrect blueprint parent")
	}
	run(t, w, third, Action{Kind: "dispatch", ID: 14, Force: Squad{1, 1, 0, 0, 0}})
	step(w, third.March.End-w.War, true)
	if third.Repairing.count() != 2 {
		t.Fatal("all defeated units should be repairing")
	}
	step(w, 2*Hour, false)
	if third.Troops.count() != 12 || third.Repairing.count() != 0 {
		t.Fatal("lost units")
	}
}

func TestBonusAndCatchup(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	if p.earn(120) != 120 || p.earn(120) != 24 || p.earn(60) != 0 {
		t.Fatal("daily bonus")
	}
	for i := range w.Sites {
		if w.Sites[i].Kind == "relay" {
			w.Sites[i].Owner = p.ID
		}
	}
	if w.rate(p) != 104 {
		t.Fatal("diminishing income")
	}
	for i := 0; i < 2; i++ {
		w.Players[i].Auto = [3]bool{}
	}
	step(w, 3*Day+2*Hour, false)
	if w.ally(p.ID) != 1 || p.Aid == 0 || p.Bonus != 0 || w.quote(p, 0, 0).Cost != 0 {
		t.Fatal("ally, aid or daily reset", w.Allies, p.Aid, p.Bonus)
	}
	run(t, w, p, Action{Kind: "truce"})
	if p.Shield != w.War+6*Hour {
		t.Fatal("ceasefire")
	}
}
