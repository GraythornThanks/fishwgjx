package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func frontierWorld() *World {
	w := startWorld()
	for i := range w.Players {
		w.Keys[i] = randomCode(5)
		w.Players[i].Auto = [3]bool{}
		w.leave(i)
	}
	return w
}

func TestRedExpansionIndependentOfPresence(t *testing.T) {
	w := frontierWorld()
	w.site(12).Owner = 3
	w.site(14).Ready = 2*redInterval + 10
	step(w, Day*2, false)
	if w.Fronts != [4]Frontier{} || w.site(6).Infested {
		t.Fatal("war time advanced during outage")
	}
	step(w, redInterval, true)
	if w.site(6).Infested || w.Fronts[0].Strength != 1 {
		t.Fatal("expanded too early")
	}
	step(w, redInterval, true)
	if !w.site(6).Infested || w.site(12).Infested || w.site(12).Owner != 3 || w.site(18).Infested || w.site(3).Infested {
		t.Fatal("red growth ignores players or suppression")
	}
	step(w, raidCycle*2, true)
	for i, f := range w.Fronts {
		if f.Siege != nil || w.Players[i].Totals.Breached+w.Players[i].Totals.Repelled != 0 || f.Strength != 3 {
			t.Fatal("offline raid or no growth", i)
		}
	}
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestRedTurnDoesNotChangeDispatchedGuard(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	p.reveal(w.site(6).Point, 1)
	step(w, redInterval*2-1, true)
	run(t, w, p, Action{Kind: "dispatch", ID: 6, Force: p.Troops})
	step(w, 1, true)
	if p.March.Infested || w.site(6).Infested {
		t.Fatal("enemy sent troops into ongoing march")
	}
	step(w, p.March.End-w.War, true)
	if w.site(6).Owner != p.ID {
		t.Fatal("first station capture failed")
	}
	step(w, raidCycle, true)
	if w.site(6).Owner != p.ID || w.site(6).Infested {
		t.Fatal("station stolen")
	}
	p.reveal(w.site(12).Point, 2)
	if !w.site(12).Infested {
		t.Fatal("need red garrison")
	}
	p.Lv[4], p.Lv[5], w.Level = 8, 8, 8
	p.Troops = Squad{1, 4, 3, 2, 2}
	a := Action{Kind: "dispatch", ID: 12, Force: p.Troops, Tactic: focusFire, ExpectedOwner: 1}
	if _, err := w.command(p, a); err == nil {
		t.Fatal("accepted stale neutral forecast")
	}
	a.ExpectedOwner = -1
	v := w.preview(0, a)
	if !v.OK || !v.March.Infested || !v.Forecast.Won || v.Forecast.Guard.count() != 10 {
		t.Fatalf("occupied forecast %v %+v", v.Reason, v.Forecast)
	}
	run(t, w, p, a)
	step(w, p.March.End-w.War, true)
	if w.site(12).Owner != 0 || w.site(12).Infested || w.Fronts[1].Strength != 1 {
		t.Fatal("liberation")
	}
}

func TestRaidRequiresThisSeatAndPausesOnShutdown(t *testing.T) {
	w := frontierWorld()
	w.resume(1)
	w.resume(3)
	w.Players[3].Shield = raidCycle + 30
	step(w, raidCycle-10, true)
	w.resume(2)
	step(w, 10, true)
	for i, f := range w.Fronts {
		if (f.Siege != nil) != (i == 1) {
			t.Fatalf("wrong target %d, raid=%t", i, f.Siege != nil)
		}
	}
	m := w.Fronts[1].Siege.March
	if m.Arrive-w.War < 600 || m.Target != 0 {
		t.Fatal("warning")
	}
	s := &server{w: w, speed: 1}
	if s.view(0).Frontier.Siege != nil || s.view(1).Frontier.Siege == nil {
		t.Fatal("private siege visibility")
	}
	w.leave(1)
	step(w, 34, true)
	w = roundTripWorld(t, w)
	if w.watching != [4]bool{} {
		t.Fatal("presence restored on reboot")
	}
	step(w, 4*Day, false)
	if w.Fronts[1].Siege.March.Arrive-w.War != m.Arrive-raidCycle-34 {
		t.Fatal("outage consumed prewarning")
	}
	step(w, m.Arrive-w.War+volleySeconds, true)
	raid := w.Fronts[1].Siege
	p := &w.Players[1]
	if raid.Fight == nil || p.Guarding.count() != 8 || raid.Fight.Round != 1 {
		t.Fatal("guards")
	}
	run(t, w, p, Action{Kind: "tactic", Lane: 1, Tactic: guarded})
	w = roundTripWorld(t, w)
	p = &w.Players[1]
	step(w, m.End-w.War, true)
	if len(p.Battles) != 1 || p.Battles[0].Kind != "siege" || !p.Battles[0].Defense || p.Battles[0].Enemy != -1 || p.Guarding.count() != 0 || p.population() != 12 || p.Battles[0].Rounds[2].Tactic[1] != guarded {
		t.Fatalf("incomplete siege %+v", p.Battles)
	}
	w.resume(1)
	if p.Report == nil || p.Report.Changes.Repelled+p.Report.Changes.Breached != 1 || p.Report.Paused != 4*Day {
		t.Fatal("missing siege in report")
	}
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestDefenseChallenge(t *testing.T) {
	var baseline [4]Forecast
	for id := range 4 {
		for wave := 1; wave <= 3; wave++ {
			w := frontierWorld()
			p := &w.Players[id]
			a := Action{Kind: "defense", Index: wave}
			before, _ := json.Marshal(w)
			v := w.preview(id, a)
			after, _ := json.Marshal(w)
			if string(before) != string(after) || !v.OK {
				t.Fatal("preview changed world", v.Reason)
			}
			m := v.March
			t.Logf("id%d wave%d len%d towers%d breaches%d %+v", id, wave, len(m.Route), len(m.Batteries), m.Breaches, v.Forecast)
			if id == 0 {
				baseline[wave] = *v.Forecast
			} else if *v.Forecast != baseline[wave] {
				t.Fatal("spawn changed initial defense", id, wave)
			}
			if len(m.Batteries) != 2 || m.Breaches == 0 || wave == 1 && !v.Forecast.Won || wave == 3 && v.Forecast.Won {
				t.Fatal("challenge levels or approach")
			}
			run(t, w, p, a)
			if !reflect.DeepEqual(w.Fronts[id].Siege.March, m) {
				t.Fatal("order differs from preview")
			}
			for _, bad := range []Action{a, {Kind: "relocate", ID: p.Buildings[0].ID, At: p.Home.add(2, -3)}, {Kind: "remove", ID: p.Buildings[3].ID}, {Kind: "build", Item: "mine", At: p.Veins[1]}} {
				if _, err := w.command(p, bad); err == nil {
					t.Fatal("unlocked home or double challenge")
				}
			}
			step(w, m.Arrive-w.War, true)
			if err := w.validate(); err != nil {
				t.Fatal(err)
			}
			step(w, m.End-w.War, true)
			r := p.Battles[0]
			if r.Won != v.Forecast.Won || r.Damaged.count() != v.Forecast.Damaged || r.Salvos != len(watchedHits(m)) || r.Troops.count() != 8 || p.AP != 6 || p.Totals.Lost != 0 || p.Metal < 2400 || p.Shield != 0 {
				t.Fatalf("bad settlement for %d/%d %+v", id, wave, r)
			}
			if !r.Won {
				if p.Buildings[0].RepairUntil != w.Time+600 {
					t.Fatal("no HQ repair")
				}
				if _, err := w.command(p, Action{Kind: "relocate", ID: p.Buildings[0].ID, At: p.Buildings[0].Point}); err == nil {
					t.Fatal("damaged HQ could be moved")
				}
				run(t, w, p, Action{Kind: "enqueue", Lane: 0, Index: 0})
			}
			if _, err := w.command(p, a); err == nil {
				t.Fatal("rate limit")
			}
			step(w, 2*Hour, false)
			if w.Fronts[id].Siege != nil || p.Troops.count() != 12 || p.Buildings[0].RepairUntil > w.Time || p.population() != 12 {
				t.Fatal("delayed recovery")
			}
			if err := w.validate(); err != nil {
				t.Fatal(err)
			}
			step(w, redInterval, true)
			run(t, w, p, a)
		}
	}
}
func watchedHits(m *March) []int {
	var a []int
	for _, b := range m.Batteries {
		a = append(a, b.At[:b.Shots]...)
	}
	return a
}

func TestRaidLayoutAndStanceMatter(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	a := Action{Kind: "defense", Index: 3}
	if w.preview(0, a).Forecast.Won {
		t.Fatal("hard wave without preparation")
	}
	p.Lv = [6]int{2, 2, 2, 2, 2, 2}
	p.Troops = Squad{0, 0, 0, 4, 4}
	p.Special = 3
	var winner bool
	for tactic := range 3 {
		p.DefenseOrder = tactic
		if w.preview(0, a).Forecast.Won {
			winner = true
			break
		}
	}
	if !winner {
		t.Fatal("cannot beat the hard wave with the counter formation")
	}
	for _, b := range append([]Building(nil), p.Buildings...) {
		if b.Kind == "tower" {
			run(t, w, p, Action{Kind: "remove", ID: b.ID})
		}
	}
	plan := w.preview(0, a)
	if !plan.OK || len(plan.March.Batteries) > 0 || plan.Forecast.Won {
		t.Fatal("removing the home guns had no effect")
	}
}

func TestSiegeRejectCorruptSave(t *testing.T) {
	w := frontierWorld()
	run(t, w, &w.Players[0], Action{Kind: "defense", Index: 2})
	step(w, w.Fronts[0].Siege.March.Arrive+10, true)
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*Siege){
		func(s *Siege) { s.March = nil },
		func(s *Siege) { s.March.Times = nil },
		func(s *Siege) { s.March.Enemy = -1 },
		func(s *Siege) { s.March.Hits[0].Target = 50 },
		func(s *Siege) { s.Fight.Shots = []Strike{{From: 78, To: 0}} },
		func(s *Siege) { s.Fight.Units[0].Owner = 3 },
		func(s *Siege) { s.Fight = nil },
	} {
		clone := roundTripWorld(t, w)
		change(clone.Fronts[0].Siege)
		if clone.validate() == nil {
			t.Fatal("accepted broken siege")
		}
	}
}
