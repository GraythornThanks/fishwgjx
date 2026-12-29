package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func operationOrder(w *World, p *Player) Action {
	return Action{Kind: "dispatch", Operation: w.operationView().Number, ID: oldSites, Pilot: true, Force: p.Troops}
}
func reconBeacon(t *testing.T, w *World, ids ...int) {
	t.Helper()
	for _, id := range ids {
		run(t, w, &w.Players[id], Action{Kind: "explore", At: w.operationView().At})
	}
	step(w, 1200, true)
	for _, id := range ids {
		p := &w.Players[id]
		if p.Mech != w.operationView().At || p.Seen[p.Mech.idx()] == 0 || len(p.Route) != 0 {
			t.Fatal("did not reach the beacon", id)
		}
	}
}

func TestOperationIndependentSectors(t *testing.T) {
	w := frontierWorld()
	reconBeacon(t, w, 0, 1, 2, 3)
	for i := range w.Players {
		p := &w.Players[i]
		a := operationOrder(w, p)
		before, _ := json.Marshal(w)
		forecast := w.preview(i, a)
		after, _ := json.Marshal(w)
		if !bytes.Equal(before, after) || !forecast.OK || !forecast.Forecast.Won || forecast.March.Threat != 2 {
			t.Fatal("initial operation forecast", i, forecast.Reason)
		}
		run(t, w, p, a)
		if p.AP != 5 || p.March.Operation != 1 || p.March.Kind != "carrier" || p.population() != 12 {
			t.Fatal("deployment", i)
		}
	}
	v := (&server{w: w}).view(1)
	if v.Operation.Count != 0 || v.Peers[2].Incoming != nil || v.Peers[3].Incoming != nil {
		t.Fatal("another seat's order leaked")
	}
	p := &w.Players[0]
	step(w, p.March.Arrive-w.War+10, true)
	if w.Fights[0] == nil || w.Fights[0].Round != 1 {
		t.Fatal("missing live combat")
	}
	w = roundTripWorld(t, w)
	war := w.War
	step(w, Day*9, false)
	if w.War != war || w.operationView().Number != 1 || w.Operation.count() != 0 || w.Fights[0].Round != 1 {
		t.Fatal("downtime advanced the wave")
	}
	w = roundTripWorld(t, w)
	step(w, Hour, true)
	if w.Operation.count() != 4 || w.Operation.QuietUntil <= w.War+53*Hour || w.Operation.QuietUntil > w.War+54*Hour {
		t.Fatal(w.Operation)
	}
	for i := range w.Players {
		p = &w.Players[i]
		if p.Totals.JointWins != 1 || p.Totals.Captured != 0 || p.Totals.Victories != 1 || p.Totals.Loot != 0 || p.Totals.Honor != 0 || p.population() != 12 || p.career()[4] != 1 || len(p.Battles) != 1 || p.Battles[0].Kind != "carrier" {
			t.Fatal("duplicate reward or lost units", i, p.Totals)
		}
		w.resume(i)
		if p.Report == nil || p.Report.Changes.JointWins != 1 {
			t.Fatal("missing offline credit")
		}
	}
	roundTripWorld(t, w)
}
func TestOperationAsynchronousAndQuiet(t *testing.T) {
	w := frontierWorld()
	reconBeacon(t, w, 1, 3)
	w.Accounts[0].Legacy = digest(randomCode(24))
	w.resume(0)
	p := &w.Players[1]
	run(t, w, p, operationOrder(w, p))
	step(w, Day, true)
	if w.Operation.count() != 1 || p.Totals.JointWins != 0 || w.Operation.QuietUntil != 0 {
		t.Fatal("one seat got a team reward")
	}
	if _, err := w.command(p, operationOrder(w, p)); err == nil || p.AP != 6 {
		t.Fatal("one player farmed both sectors")
	}
	other := &w.Players[3]
	run(t, w, other, operationOrder(w, other))
	step(w, other.March.End-w.War, true)
	if w.Operation.count() != 2 || w.Operation.QuietUntil != w.War+raidCycle || p.Totals.JointWins != 1 || other.Totals.JointWins != 1 {
		t.Fatal("asynchronous completion")
	}
	w.resume(1)
	if p.Report.Changes.JointWins != 1 {
		t.Fatal("earlier participant was offline")
	}
	step(w, raidCycle-w.War, true)
	if w.Fronts[0].Siege != nil || !w.site(6).Infested || w.Fronts[0].Strength != 3 {
		t.Fatal("new natural raids only should be blocked")
	}
	if _, err := w.defensePlan(&w.Players[0], 1); err != nil {
		t.Fatal("optional challenge was blocked", err)
	}
	step(w, raidCycle, true)
	if w.Fronts[0].Siege == nil {
		t.Fatal("natural raids failed to resume")
	}
}
func TestOperationConsentAndRollover(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	check := func(a Action, message string) {
		before, _ := json.Marshal(w)
		v := w.preview(p.ID, a)
		_, err := w.command(p, a)
		after, _ := json.Marshal(w)
		if v.OK || err == nil || !strings.Contains(v.Reason, message) || !strings.Contains(err.Error(), message) || !bytes.Equal(before, after) {
			t.Fatalf("invalid command %v: %s %v", a, v.Reason, err)
		}
	}
	old := operationOrder(w, p)
	check(old, "侦察")
	reconBeacon(t, w, 0, 1)
	m := w.preview(0, old).March
	if m == nil {
		t.Fatal("no route")
	}
	run(t, w, p, old)
	run(t, w, p, Action{Kind: "recall"})
	if p.population() != 12 || p.AP != 5 || w.Operation.count() != 0 {
		t.Fatal("recall awarded a section")
	}
	a := old
	a.ID = 2
	check(a, "轮换")
	a = old
	a.Operation = 0
	check(a, "目标")
	step(w, Week-w.War-(m.End-m.Start), true)
	run(t, w, p, old)
	if p.March.End != Week {
		t.Fatal("expected arrival on boundary")
	}
	step(w, 1, true)
	p = &w.Players[1]
	if w.preview(1, operationOrder(w, p)).OK {
		// Starting positions are not equidistant. Move to the last second.
		step(w, Week-w.War-1, true)
	}
	check(operationOrder(w, p), "换防")
	step(w, Week-w.War, true)
	if w.Operation.count() != 0 || w.operationView().Number != 2 || w.Players[0].Totals.Victories != 1 || w.Players[0].Totals.JointWins != 0 {
		t.Fatal("did not finish before rollover")
	}
	check(old, "轮换")
	roundTripWorld(t, w)
}
func TestOperationDefeatThenRetry(t *testing.T) {
	w := frontierWorld()
	reconBeacon(t, w, 0)
	p := &w.Players[0]
	a := operationOrder(w, p)
	a.Pilot = false
	a.Force = Squad{1}
	run(t, w, p, a)
	step(w, p.March.End-w.War, true)
	if p.Totals.Defeats != 1 || p.Repairing[0] != 1 || p.population() != 12 || w.Operation.count() != 0 || p.AP != 5 {
		t.Fatal("defeat consequences")
	}
	step(w, 2*Hour, true)
	run(t, w, p, operationOrder(w, p))
	step(w, p.March.End-w.War, true)
	if w.Operation.count() != 1 || p.Totals.Victories != 1 || p.AP != 4 {
		t.Fatal("retry lost")
	}
}
func TestOperationOpeningArmyHasViableTactics(t *testing.T) {
	for k := range escorts {
		for lv := 1; lv <= 8; lv++ {
			w := frontierWorld()
			p := &w.Players[0]
			w.War = k * Week
			w.Level = 8
			p.Lv[4], p.Lv[5] = lv, lv
			p.Mech = w.operationView().At
			p.reveal(p.Mech, 7)
			a := operationOrder(w, p)
			canWin := false
			for tactic := range 3 {
				a.Tactic = tactic
				v := w.preview(0, a)
				if !v.OK || v.March.Threat != min(8, lv+1) || v.Forecast.Guard != escorts[k] {
					t.Fatal("difficulty mismatch", k, lv)
				}
				canWin = canWin || v.Forecast.Won
			}
			if !canWin {
				t.Fatal("no viable opening army and pilot tactic", k, lv)
			}
		}
	}
}

func TestShortAbsenceIncludesJointVictory(t *testing.T) {
	w := frontierWorld()
	w.resume(0)
	p := &w.Players[0]
	w.breakSection(p)
	w.leave(0)
	step(w, 2, true)
	w.breakSection(&w.Players[1])
	w.resume(0)
	if p.Report == nil || p.Report.Changes.JointWins != 1 || p.Report.Changes.Victories != 0 {
		t.Fatal("cooperation during brief disconnect was dropped")
	}
}

func TestOperationSaveValidation(t *testing.T) {
	for name, corrupt := range map[string]func(*World){
		"wrong rotation":  func(w *World) { w.Players[0].March.Operation++ },
		"excessive quiet": func(w *World) { w.Operation.QuietUntil = w.War + 109*Hour },
		"double claim":    func(w *World) { w.Operation.Cleared[0] = true },
		"missing engine": func(w *World) {
			for i, u := range w.Fights[0].Units {
				if u.Role == carrier {
					w.Fights[0].Units[i].Role = gun
				}
			}
		},
		"forged credit": func(w *World) {
			for i, u := range w.Fights[0].Units {
				if u.Role == carrier {
					w.Fights[0].Units[i].Owner = 1
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := frontierWorld()
			reconBeacon(t, w, 0)
			p := &w.Players[0]
			run(t, w, p, operationOrder(w, p))
			step(w, p.March.Arrive-w.War, true)
			if err := w.validate(); err != nil {
				t.Fatal(err)
			}
			corrupt(w)
			if w.validate() == nil {
				t.Fatal("invalid operation accepted")
			}
		})
	}
}
