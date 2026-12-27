package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func approachExample(t *testing.T, w *World) Action {
	t.Helper()
	a := extendFront(t, w)
	a.Flank = false
	p := &w.Players[1]
	at := Point{33, 24}
	run(t, w, p, Action{Kind: "explore", At: at})
	step(w, w.travelTime(p), true)
	if p.Mech != at || !w.sees(p, Point{38, 20}) {
		t.Fatal("tower was not scouted")
	}
	return a
}

func TestApproachSelection(t *testing.T) {
	w := frontierWorld()
	a := approachExample(t, w)
	p := &w.Players[1]
	capture := func() []byte {
		raw, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	old := capture()
	plan := w.preview(1, a)
	fast, alt := plan.March, plan.Alternative
	if !plan.OK || alt == nil || fast.AvoidFire || !alt.AvoidFire || fast.salvos() <= alt.salvos() {
		t.Fatalf("missing comparison %+v %v %v", plan, fast, alt)
	}
	t.Logf("fast %d tiles %ds %d salvos, alternative %d tiles %ds %d salvos", len(fast.Route)-1, fast.Arrive-fast.Start, fast.salvos(), len(alt.Route)-1, alt.Arrive-alt.Start, alt.salvos())
	a.AvoidFire = true
	selected := w.preview(1, a)
	if !selected.OK || !reflect.DeepEqual(selected.March, alt) || !slices.Equal(old, capture()) {
		t.Fatal("selection changed the board or path")
	}
	if alt.Arrive-alt.Start < 600 || alt.Arrive < fast.Arrive || !slices.IsSorted(alt.Times) || alt.Times[0] != alt.Start || alt.Times[len(alt.Route)-1] != alt.Arrive {
		t.Fatal("invalid detour timing")
	}
	run(t, w, p, a)
	if p.AP != 5 || !reflect.DeepEqual(p.March, alt) {
		t.Fatalf("dispatch changed plan %+v", p.March)
	}
	w = roundTripWorld(t, w)
	p = &w.Players[1]
	if !reflect.DeepEqual(p.March, alt) {
		t.Fatal("route or exposure changed during reload")
	}
	step(w, Day, false)
	if p.March == nil || !reflect.DeepEqual(p.March, alt) {
		t.Fatal("offline host consumed a march")
	}
	step(w, p.March.End-w.War, true)
	if p.March != nil || len(p.Battles) == 0 || !p.Battles[0].AvoidFire || p.Battles[0].Salvos != alt.salvos() || w.Players[0].Battles[0].AvoidFire {
		t.Fatal("wrong report or shared private route choice")
	}
	_ = roundTripWorld(t, w)
}

func TestApproachFogAndStaleSelection(t *testing.T) {
	w := frontierWorld()
	a := approachExample(t, w)
	attacker, defender := &w.Players[1], &w.Players[0]
	base := w.preview(1, a)
	a.AvoidFire = true
	selected := w.preview(1, a)
	if base.Alternative == nil || !selected.OK {
		t.Fatal("missing alternative")
	}
	tower := Point{35, 15}
	if w.sees(attacker, tower) {
		t.Fatal("extra tower must be hidden")
	}
	run(t, w, defender, Action{Kind: "build", Item: "tower", At: tower})
	if !reflect.DeepEqual(w.preview(1, a), selected) {
		t.Fatal("hidden tower leaked via explicit preview")
	}
	a.AvoidFire = false
	if !reflect.DeepEqual(w.preview(1, a), base) {
		t.Fatal("hidden tower leaked via route comparison")
	}
	a.AvoidFire = true
	// Losing sight of just the original tower leaves the target visible.
	run(t, w, attacker, Action{Kind: "explore", At: Point{28, 20}})
	step(w, w.travelTime(attacker), true)
	if !w.sees(attacker, Point{33, 20}) || w.sees(attacker, Point{38, 20}) {
		t.Fatal("bad sight setup")
	}
	attacker.LastRaid = w.War + Day
	a.WaiveUntil = attacker.LastRaid
	if w.preview(1, a).OK {
		t.Fatal("offered a phantom detour")
	}
	if _, err := w.command(attacker, a); err == nil || attacker.AP != 6 || attacker.March != nil || attacker.LastRaid != a.WaiveUntil || attacker.Cooldown[0] != 0 {
		t.Fatal("stale route silently dispatched or waived protection")
	}
	if w.preview(1, Action{Kind: "dispatch", ID: 8, Force: attacker.Troops, AvoidFire: true}).OK {
		t.Fatal("detour against neutral camp")
	}
	a.AvoidFire = false
	if v := w.preview(1, a); !v.OK || v.Alternative != nil || v.March.salvos() != 0 {
		t.Fatal("regular attack should still be available", v.Reason)
	}
}

func TestApproachExposureIsNotTravelTime(t *testing.T) {
	w := frontierWorld()
	a := approachExample(t, w)
	m := w.preview(1, a).March
	// Force a visible unavoidable gun on the end of a long path. Planning
	// weights must never be charged to ETA or to an individual step.
	m.AvoidFire = true
	m.Bridges, m.Breaches = 0, 0
	tower := &w.Players[0].Buildings[len(w.Players[0].Buildings)-1]
	tower.Point = Point{34, 22}
	if err := w.findApproach(1, []Point{{76, 75}}, m, &w.Players[1]); err != nil {
		t.Fatal(err)
	}
	if len(m.Batteries) == 0 || m.Arrive-m.Start <= 600 || m.Breaches != 0 {
		t.Fatal("fixture needs a long march under fire")
	}
	elapsed := 0
	for i, pt := range m.Route {
		if i > 0 {
			elapsed += 7
			if ground[pt.Y][pt.X] == '=' {
				elapsed += 4
			}
			if dist(pt, m.Route[i-1]) > 1 {
				elapsed += 45
			}
		}
		if m.Times[i] != m.Start+elapsed {
			t.Fatalf("tile %d visible risk incorrectly increased ETA", i)
		}
	}
	if m.Arrive != m.Start+elapsed {
		t.Fatal("arrival inflated")
	}
}

func TestApproachChoiceDoesNotRouteAroundUnseenGun(t *testing.T) {
	w := frontierWorld()
	a := approachExample(t, w)
	defender, attacker := &w.Players[0], &w.Players[1]
	defender.Lv[2] = 2
	plan := w.preview(1, a)
	normal, detour := plan.March, plan.Alternative
	if detour == nil || w.contactGuardLimit(defender, normal)+1 != w.contactGuardLimit(defender, detour) {
		t.Fatal("avoiding a gun must also release its guard slot")
	}
	ambush := Point{35, 15}
	run(t, w, defender, Action{Kind: "build", Item: "tower", At: ambush})
	a.AvoidFire = true
	run(t, w, attacker, a)
	actual := attacker.March
	if !slices.Equal(detour.Route, actual.Route) || len(actual.Batteries) != 1 || actual.Batteries[0].Point != ambush {
		t.Fatal("paid route avoided hidden fire", actual.Route, detour.Route, actual.Batteries)
	}
	gun := actual.Batteries[0]
	s := server{w: w}
	step(w, gun.First-w.War-1, true)
	if v := s.view(1).Me.March; !v.AvoidFire || len(v.Batteries) > 0 {
		t.Fatal("forecast revealed ambush early")
	}
	step(w, 1, true)
	if v := s.view(1).Me.March; len(v.Batteries) != 1 || len(v.Hits) != 1 || v.Batteries[0].Point != ambush {
		t.Fatal("hidden tower failed to intercept")
	}
}

func TestInvalidApproachDoesNotLoad(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops})
	p.March.AvoidFire = true
	if err := w.validate(); err == nil {
		t.Fatal("neutral detour in save was accepted")
	}
}
