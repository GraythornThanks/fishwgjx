package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
)

func TestForecastCannotProbePrivateDefenses(t *testing.T) {
	w := frontierWorld()
	a := extendFront(t, w)
	a.Flank = false
	def, att := &w.Players[0], &w.Players[1]
	s := &server{w: w}
	tower := def.Buildings[len(def.Buildings)-1]
	if tower.Kind != "tower" || w.sees(att, tower.Point) {
		t.Fatal("test requires a hidden tower")
	}
	marshal := func(v any) []byte {
		t.Helper()
		out, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	original := marshal(w)
	baseline := w.preview(att.ID, a)
	if !baseline.OK || baseline.Forecast != nil || baseline.March.Resist != 0 || len(baseline.March.Batteries) != 0 {
		t.Fatal("unscouted forecast", baseline.Reason, baseline.March)
	}
	if !bytes.Equal(marshal(w), original) {
		t.Fatal("forecast mutated world")
	}
	troops := def.Troops
	def.Troops = Squad{}
	def.Special = 3
	buildings := def.Buildings
	def.Buildings = def.Buildings[:len(def.Buildings)-1]
	if !bytes.Equal(marshal(w.preview(att.ID, a)), marshal(baseline)) {
		t.Fatal("troops, specialization or tower leaked in response")
	}
	// Put a hidden wall on an otherwise clear approach. Neither enemy nor
	// third-party obstacles should disclose a detour via the free API.
	def.Buildings = buildings
	def.Troops, def.Special = troops, 0
	for _, id := range []int{0, 2} {
		owner := &w.Players[id]
		old := owner.Buildings
		tested := false
		for _, at := range baseline.March.Route {
			if w.sees(att, at) || at == tower.Point {
				continue
			}
			owner.Buildings = append(slices.Clone(old), Building{Point: at, ID: w.Next + 1, Zone: a.Index, Kind: "wall"})
			actual, err := w.marchPlan(att, a, false)
			if err == nil && slices.Equal(actual.Route, baseline.March.Route) && actual.Breaches == 0 {
				continue
			}
			if !bytes.Equal(marshal(w.preview(att.ID, a)), marshal(baseline)) {
				t.Fatal("unseen obstacle changed preview", at, id)
			}
			tested = true
			break
		}
		owner.Buildings = old
		if !tested {
			t.Fatal("missing hidden obstacle", id)
		}
	}
	start := att.Mech
	att.Mech = Point{32, 20}
	visible := w.preview(att.ID, a)
	if !visible.OK || len(visible.March.Batteries) != 1 || visible.March.Batteries[0].Point != tower.Point {
		t.Fatal("scouting did not expose coverage")
	}
	att.Mech = start
	run(t, w, att, a)
	real := att.March
	if len(real.Batteries) != 1 || real.Resist != 0 {
		t.Fatal("real combat skipped unseen tower")
	}
	step(w, real.Batteries[0].First-w.War-1, true)
	before := marshal(w)
	if m := s.view(att.ID).Me.March; len(m.Batteries) != 0 || len(m.Hits) != 0 || !bytes.Equal(marshal(w), before) {
		t.Fatal("private ambush revealed too early")
	}
	step(w, 1, true)
	if m := s.view(att.ID).Me.March; len(m.Batteries) != 1 || m.Batteries[0].Point != tower.Point || len(m.Hits) != 1 || m.Hits[0].Damage == 0 {
		t.Fatal("opening salvo did not expose tower and damage")
	}
}

func TestBattleVisibilityPreservesHitIndexesAndRadarBoundary(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	here, far := p.Home, p.Home.add(16, 0)
	m := &March{Start: 1, Arrive: 100, End: 190, Enemy: p.ID, Resist: 120,
		Support: &Support{}, Route: []Point{here, here.add(1, 0), far, here}, Times: []int{1, 10, 20, 100},
		Batteries: []Battery{{Point: far}, {Point: far.add(1, 0)}}, Hits: []Interception{{Battery: 1, Damage: 6}}}
	w.War = 2
	before := w.warning(p, m)
	if !slices.Equal(before.Route, m.Route[:2]) || !slices.Equal(before.Times, m.Times[:2]) {
		t.Fatal("radar revealed a later unseen segment")
	}
	w.War = 20
	if a := w.warning(p, m); len(a.Route) != 0 || len(a.Times) != 0 {
		t.Fatal("radar persisted out of range")
	}
	view := m.scoutingReport(w.sight(p))
	if view.Resist != 0 || view.Support != nil || len(view.Batteries) != 1 || view.Batteries[0].Point != m.Batteries[1].Point || view.Hits[0].Battery != 0 {
		t.Fatal("wrong visible tower", view)
	}
	if m.Hits[0].Battery != 1 || len(m.Batteries) != 2 || m.Support == nil {
		t.Fatal("mutated real encounter")
	}
}

func TestUnknownOutpostDoesNotAdvertiseSeparation(t *testing.T) {
	w := frontierWorld()
	a := Action{Kind: "build", Item: "outpost", At: Point{33, 20}}
	before := w.preview(3, a)
	if before.OK || before.Reason != "需要先探索这片区域" {
		t.Fatal("unexplored", before)
	}
	extendFront(t, w)
	if after := w.preview(3, a); after.OK || after.Reason != before.Reason {
		t.Fatal("outpost scanner", after)
	}
}
