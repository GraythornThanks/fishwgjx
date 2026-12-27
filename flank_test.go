package main

import (
	"reflect"
	"testing"
)

func extendFront(t *testing.T, w *World) Action {
	t.Helper()
	def, att := &w.Players[0], &w.Players[1]
	q := Point{33, 20}
	def.reveal(q, 12)
	run(t, w, def, Action{Kind: "build", Item: "outpost", At: q})
	id := w.Next
	run(t, w, def, Action{Kind: "build", Item: "tower", At: q.add(5, 0)})
	for _, site := range []int{3, 6, 12} {
		s := w.site(site)
		s.Owner = 0
		def.reveal(s.Point, 9)
	}
	run(t, w, att, Action{Kind: "explore", At: q.add(-5, 0)})
	step(w, 10*60, true)
	if att.Mech != q.add(-5, 0) {
		t.Fatal("could not position pilot", att.Mech)
	}
	return Action{Kind: "dispatch", Enemy: 0, Index: id, Force: att.Troops, Flank: true, At: att.Mech, Confirm: true}
}
func TestFlankUsesRealApproach(t *testing.T) {
	w := frontierWorld()
	a := extendFront(t, w)
	att := &w.Players[1]
	if w.territorialLeader() != 0 {
		t.Fatal("dominant seat not reported")
	}
	s := &server{w: w}
	if v := s.view(3); v.Leader != 0 || v.Peers[0].Home != nil || len(v.Peers[0].Buildings) != 0 {
		t.Fatal("overextension exposed positions")
	}
	regular := a
	regular.Flank = false
	full, err := w.marchPlan(att, regular, false)
	if err != nil {
		t.Fatal(err)
	}
	v := w.preview(1, a)
	if !v.OK || att.AP != 6 || !v.March.Flank || v.March.Route[0] != a.At || v.March.Arrive-w.War < 600 || len(v.March.Batteries) >= len(full.Batteries) {
		t.Fatal("flank lost its route or warning", v.Reason, v.March, full.Batteries)
	}
	t.Logf("regular %d tiles, %d batteries; guided %d tiles, %d batteries, warning %ds", len(full.Route)-1, len(full.Batteries), len(v.March.Route)-1, len(v.March.Batteries), v.March.Arrive-w.War)
	run(t, w, att, a)
	if !reflect.DeepEqual(v.March, att.March) || att.AP != 5 || att.March.Pilot || att.Cooldown[0] != w.War+6*Hour {
		t.Fatal("different dispatch from preview")
	}
	if m := s.view(0).Peers[1].Incoming; m == nil || !m.Flank {
		t.Fatal("missing defender alert")
	}
	// The pilot is free after marking the landing. Loss of the territorial
	// lead does not rewrite a committed deployment, even after a restart.
	run(t, w, att, Action{Kind: "home"})
	w.site(12).Owner = -1
	w = roundTripWorld(t, w)
	att = &w.Players[1]
	step(w, att.March.End-w.War, true)
	if att.March != nil || !att.Battles[0].Flank || !w.Players[0].Battles[0].Flank || att.Battles[0].Pilot || att.population() != 12 {
		t.Fatal("wrong battle report or troops")
	}
}
func TestFlankRestrictions(t *testing.T) {
	w := frontierWorld()
	a := extendFront(t, w)
	p := &w.Players[1]
	block := func(desc string, order Action) {
		t.Helper()
		if v := w.preview(1, order); v.OK {
			t.Fatal("unexpected preview", desc)
		}
		if _, err := w.command(p, order); err == nil || p.AP != 6 || p.March != nil {
			t.Fatal("rejected order changed state", desc, err)
		}
	}
	changed := a
	changed.At = changed.At.add(1, 0)
	block("changed direction", changed)
	changed = a
	changed.Pilot = true
	block("pilot cannot join", changed)
	changed = a
	changed.ID = 9
	block("neutral", changed)
	w.Players[0].Shield = w.War + Hour
	block("shield", a)
	w.Players[0].Shield = 0
	p.PilotRepair = w.Time + Hour
	block("repair", a)
	p.PilotRepair = 0
	run(t, w, p, Action{Kind: "home"})
	block("moving", a)
	run(t, w, p, Action{Kind: "stop"})
	p.Mech = Point{31, 20}
	near := a
	near.At = p.Mech
	block("too close", near)
	p.Mech = a.At
	w.site(12).Owner = -1
	block("too few holdings", a)
	w.site(12).Owner = 0
	for _, id := range []int{15, 18, 21} {
		w.site(id).Owner = 2
	}
	block("only a one-point lead", a)
	w.site(24).Owner = 2
	block("tie", a)
	if flankRange(Point{29, 100}, Point{35, 100}) {
		t.Fatal("cross-island flank")
	}
}
