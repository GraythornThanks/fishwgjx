package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func fullCamp() *World {
	w := frontierWorld()
	p := &w.Players[0]
	p.Troops = Squad{4, 6, 4, 2, 2}
	p.TrainGoal = p.Troops
	return w
}

func TestRefitAtCapacityAndOnReturn(t *testing.T) {
	w := fullCamp()
	p := &w.Players[0]
	w.leave(0)
	a := Action{Kind: "refit", Index: tank, ID: drone}
	q := trainingQuote(p, drone)
	run(t, w, p, a)
	if p.Metal != 2400-q.Cost || p.Totals.Spent[2] != q.Cost || p.population() != 18 || p.owned(tank) != 3 || p.owned(drone) != 3 || p.Troops[drone] != 2 {
		t.Fatal("wrong reservation")
	}
	if _, err := w.command(p, a); err == nil {
		t.Fatal("refit bypassed busy lane")
	}
	if err := w.enqueue(p, 2, drone); err == nil {
		t.Fatal("refitting unit lost population")
	}
	step(w, q.Duration-1, false)
	before := p.Totals
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	if p.Jobs[2].Replaced != tank+1 || p.Jobs[2].Index != drone {
		t.Fatal("refit lost")
	}
	step(w, 1, false)
	w.resume(0)
	if p.Troops != (Squad{4, 6, 3, 2, 3}) || p.Totals.Refits != 1 || p.Totals.Completed[2] != 1 || p.Totals.Spent != before.Spent || p.Report == nil || p.Report.Changes.Refits != 1 {
		t.Fatal("return report or accounting", p.Report)
	}
	if p.Metal != 2400+p.Totals.net() {
		t.Fatal("ledger mismatch")
	}
}
func TestRejectedRefitHasNoSideEffects(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: Squad{2, 1, 0, 0, 0}})
	test := func(a Action) {
		before, _ := json.Marshal(w)
		if _, err := w.command(p, a); err == nil {
			t.Fatalf("invalid operation %+v", a)
		}
		after, _ := json.Marshal(w)
		if string(before) != string(after) {
			t.Fatal("rejected operation mutated state")
		}
	}
	for _, a := range []Action{{Kind: "refit", Index: 0, ID: tank}, {Kind: "refit", Index: drone, ID: drone}, {Kind: "refit", Index: -1, ID: 4}, {Kind: "refit", Index: 1, ID: 5}, {Kind: "formation", Lane: 1, Force: Squad{0, 9}}, {Kind: "formation", Force: Squad{-5, 8}}, {Kind: "formation", Lane: 3}, {Kind: "formation", Enable: true}, {Kind: "formation", Tactic: 99}} {
		test(a)
	}
	step(w, p.March.End-w.War, true)
	test(Action{Kind: "refit", Index: 0, ID: drone})
	p.Metal = 0
	test(Action{Kind: "refit", Index: tank, ID: artillery})
	run(t, w, p, Action{Kind: "enqueue", Lane: 2, Index: tank})
	p.Metal = 200
	test(Action{Kind: "refit", Index: tank, ID: artillery})
}
func TestStewardRefitOnlyWhenEnabledAndSurplus(t *testing.T) {
	w := fullCamp()
	p := &w.Players[0]
	p.AutoAt = 0
	p.Auto[2] = true
	a := Action{Kind: "plan", Force: Squad{2, 6, 4, 4, 2}, ID: 300}
	run(t, w, p, a)
	step(w, Hour, false)
	if p.Jobs[2] != nil || p.Totals.Spent[2] != 0 {
		t.Fatal("implicit conversion")
	}
	p.Metal = 300
	a.Enable = true
	run(t, w, p, a)
	step(w, Hour, false)
	if p.Jobs[2] != nil || p.Metal != 400 {
		t.Fatal("ignores reserved budget")
	}
	run(t, w, p, Action{Kind: "formation", Lane: 1, Force: Squad{4, 4}})
	step(w, 2*Hour, false)
	if p.Jobs[2] != nil || p.Troops[scout] != 4 || !strings.Contains(w.laneStatus(p, 2), "驻军") {
		t.Fatal("took reserved units")
	}
	run(t, w, p, Action{Kind: "formation", Lane: 1, Force: Squad{2, 4}})
	step(w, 60, false)
	if p.Jobs[2] == nil || p.Jobs[2].Replaced != 1 || p.Troops[scout] != 3 || p.population() != 18 {
		t.Fatal("not refitting at capacity")
	}
	step(w, Day*7, false)
	if p.Troops != p.TrainGoal || p.Jobs[2] != nil || p.Totals.Spent[2] != 2*unitCost[artillery] || p.Totals.Refits != 2 || p.population() != 18 {
		t.Fatal("refit loop or wrong target", p.Troops, p.Totals)
	}
}
func TestGuardPreferenceAndPatrol(t *testing.T) {
	w := fullCamp()
	p := &w.Players[0]
	guard := Squad{1, 1, 3, 2, 1}
	run(t, w, p, Action{Kind: "formation", Lane: 1, Force: guard})
	if w.garrison(p) != guard {
		t.Fatal("wrong guard")
	}
	p.Troops[tank] -= 2
	if w.garrison(p).count() != 8 || w.garrison(p)[tank] != 2 {
		t.Fatal("missing reserve fallback")
	}
	p.Troops[tank] += 2
	force, _ := p.patrolTeam()
	if force != (Squad{3, 5, 1, 0, 1}) {
		t.Fatal("patrol took guard", force)
	}
	run(t, w, p, Action{Kind: "formation", Force: Squad{2, 3, 2, 1}, Enable: true})
	run(t, w, p, Action{Kind: "patrol", Index: 1})
	w.patrol(p)
	if p.March != nil || !strings.Contains(p.patrolWait(), "常用编队") || p.AP != 6 {
		t.Fatal("partial saved patrol")
	}
	run(t, w, p, Action{Kind: "formation", Lane: 1, Force: Squad{1, 1, 1}})
	run(t, w, p, Action{Kind: "formation", Force: Squad{2, 5, 2, 2, 1}, Tactic: focusFire, Enable: true})
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	w.patrol(p)
	if p.March == nil || p.March.Force != p.Formation.Field || p.March.Tactic != focusFire || p.AP != 5 || p.Runs != 1 {
		t.Fatal("patrol ignored saved formation")
	}
	if p.Troops[1] < 1 || p.Troops[0] < 1 || p.Troops[2] < 1 || !reflect.DeepEqual((&server{w: w}).view(0).Garrison, w.garrison(p)) {
		t.Fatal("lost guard or wrong preview")
	}
	step(w, p.March.End-w.War, true)
	if p.population() != 18 || p.Totals.Victories != 1 {
		t.Fatal("lost troops", p.population())
	}
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestTrainingSaveInvariants(t *testing.T) {
	for name, corrupt := range map[string]func(*Player){
		"over capacity":          func(p *Player) { p.Troops[tank]++ },
		"overbooking":            func(p *Player) { p.Queues[2] = []int{scout} },
		"oversized queue":        func(p *Player) { p.Queues[1] = []int{3, 4, 5, 3} },
		"unknown chassis":        func(p *Player) { p.Troops[0]--; p.Jobs[2] = &Task{Index: tank, Replaced: 6, End: 100} },
		"invalid auto formation": func(p *Player) { p.Formation.Patrol = true },
		"oversized guard":        func(p *Player) { p.Formation.Guard = Squad{5, 4} },
		"oversized plan":         func(p *Player) { p.TrainGoal[0]++ },
	} {
		t.Run(name, func(t *testing.T) {
			w := fullCamp()
			if err := w.validate(); err != nil {
				t.Fatal(err)
			}
			corrupt(&w.Players[0])
			if w.validate() == nil {
				t.Fatal("corrupt training state accepted")
			}
		})
	}
}
