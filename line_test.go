package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestReinforcedGuardLimits(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	if _, err := w.formation(p, Action{Lane: 1, Force: p.Troops}); err == nil {
		t.Fatal("twelve priorities before upgrade")
	}
	sites := []int{3, 6, 9, 12, 15, 18, 21, 24}
	for n := 0; n <= len(sites); n++ {
		if n > 0 {
			w.site(sites[n-1]).Owner = 0
		}
		p.Lv[2] = 1
		base := []int{8, 8, 8, 7, 6, 5, 4, 4, 4}[n]
		if w.guardLimit(p) != base || w.lineLimit(p, 2) != base {
			t.Fatal("original defense changed", n)
		}
		p.Lv[0], p.Lv[2] = 2, 2
		v := (&server{w: w}).view(0)
		want := []int{12, 12, 12, 12, 10, 8, 6, 4, 4}[n]
		if v.GuardSlots != 12 || v.GuardLimit != want || v.HomeGuardLimit != base || v.Garrison.count() != want || w.contactGuardLimit(p, &March{Kind: "siege"}) != base {
			t.Fatal("wrong budget", n, v.GuardSlots, v.GuardLimit, v.HomeGuardLimit, v.Garrison)
		}
		for towers := 0; towers <= 2; towers++ {
			m := &March{Kind: "relay", Batteries: make([]Battery, towers)}
			if limit := w.contactGuardLimit(p, m); limit != max(4, want-towers) {
				t.Fatal(n, towers, limit)
			}
		}
	}
	if _, err := w.formation(p, Action{Lane: 1, Force: Squad{13}}); err == nil {
		t.Fatal("oversized reserve")
	}
	run(t, w, p, Action{Kind: "formation", Lane: 1, Force: p.Troops})
	if team, _ := p.patrolTeam(); team.count() != 0 {
		t.Fatal("automatic sortie spent reserves")
	}
}

func TestReinforcedContactRestart(t *testing.T) {
	w := frontierWorld()
	d, a := &w.Players[0], &w.Players[1]
	d.Lv[0], d.Lv[2] = 2, 2
	s := w.site(3)
	s.Owner = d.ID
	a.reveal(s.Point, 2)
	run(t, w, a, Action{Kind: "dispatch", Force: a.Troops, ID: s.ID, Confirm: true})
	step(w, a.March.Arrive-w.War, true)
	if d.Guarding.count() != 12 || d.Troops.count() != 0 {
		t.Fatal("contact", d.Guarding, d.Troops)
	}
	w = roundTripWorld(t, w)
	step(w, combatRounds*volleySeconds, true)
	if w.Players[0].Totals.Defended != 1 || w.Players[0].Guarding.count() != 0 || w.Players[0].population() != 12 || w.site(3).Owner != 0 {
		t.Fatal("garrison resolution")
	}
	step(w, 2*Hour, true)
	if w.Players[0].Troops.count() != 12 {
		t.Fatal("mobile reserve did not return")
	}
	run(t, w, &w.Players[0], Action{Kind: "formation", Lane: 1, Force: w.Players[0].Troops})
	w = roundTripWorld(t, w)
	if w.Players[0].Formation.Guard.count() != 12 {
		t.Fatal("guard not restored")
	}
}

func TestReinforcedSplit(t *testing.T) {
	w := islandsWorld()
	d := &w.Players[3]
	d.Troops = Squad{6, 9, 9, 4, 4}
	for id, towers := range []int{2, 1, 0} {
		w.Players[id].March = &March{Kind: "relay", Enemy: 3, Force: Squad{12}, Batteries: make([]Battery, towers)}
	}
	before := d.Troops
	var guards [4]Squad
	w.splitGarrison(d, []int{0, 1, 2}, &guards)
	if got := [3]int{guards[0].count(), guards[1].count(), guards[2].count()}; got != [3]int{10, 11, 11} || d.Troops.count() != 0 || d.Guarding != before {
		t.Fatal("individual caps or troop conservation", got, d.Guarding)
	}
}

func TestReinforcedMigrationKeepsPriorBattle(t *testing.T) {
	w := frontierWorld()
	coArrival(t, w, [4]int{2, 0, 1, 3}, [3]Squad{})
	step(w, 620, true)
	w.Players[3].Lv = [6]int{2, 1, 2, 1, 1, 1}
	w.Version = 19
	data, _ := json.Marshal(w)
	next, was, err := decodeWorld(data)
	if err != nil || was != 19 || next.Version != saveVersion || !reflect.DeepEqual(w.Fights, next.Fights) || next.Players[3].Guarding != w.Players[3].Guarding {
		t.Fatal("in-flight garrison changed", was, err)
	}
	step(next, 70, true)
	if err := next.validate(); err != nil {
		t.Fatal(err)
	}
}

// Full-health teams at equal technology. Sweep exactly twelve chassis drawn
// from any of the five roles, and all three orders. This tests possibility,
// not probability: the compositions are deliberately not weighted.
func TestReinforcedCounterplay(t *testing.T) {
	if testing.Short() {
		t.Skip("composition sweep")
	}
	w := frontierWorld()
	d, p := &w.Players[0], &w.Players[1]
	d.Troops = d.TrainGoal
	for _, lv := range []int{2, 3, 5, 8} {
		for i := range p.Lv {
			p.Lv[i], d.Lv[i] = lv, lv
		}
		for towers := 0; towers <= 2; towers++ {
			m := &March{Kind: "relay", Enemy: 0}
			for range towers {
				m.Batteries = append(m.Batteries, Battery{Shots: 3})
			}
			guard := d.selectGuard(w.contactGuardLimit(d, m), Squad{})
			tries, wins := 0, 0
			var check func(int, int)
			check = func(role, remaining int) {
				if role == len(m.Force)-1 {
					m.Force[role] = remaining
					for order := range 3 {
						m.Tactic = order
						c := w.prepareCombat(p, m, guard)
						c.simulate()
						tries++
						if c.tookPoint() {
							wins++
						}
					}
					return
				}
				for i := 0; i <= remaining; i++ {
					m.Force[role] = i
					check(role+1, remaining-i)
				}
			}
			check(0, 12)
			t.Logf("Lv%d towers%d garrison%v attacks %d/%d", lv, towers, guard, wins, tries)
			if tries != 5460 || wins == 0 || wins == tries {
				t.Fatal("no viable counterplay")
			}
		}
	}
}
