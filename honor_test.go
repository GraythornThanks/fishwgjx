package main

import "testing"

func TestHonorFullHoursAndRotation(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	for _, id := range []int{3, 6, 9, 12, 15, 18, 21, 24} {
		s := *w.site(id)
		a, b := stationHonor(s, 0), stationHonor(s, Week)
		if a+b != 3 || a == b || a != stationHonor(s, 2*Week) {
			t.Fatal("rotation", id)
		}
	}
	step(w, Hour-1, true)
	s := w.site(3)
	s.Owner = 0
	s.HeldSince = w.Time
	w.build(p, "outpost", Point{35, 20}, 0, 0)
	if w.honorAt(p, Hour) != 0 {
		t.Fatal("last-second capture counted")
	}
	step(w, 1, true)
	if p.Score != 0 {
		t.Fatal("unearned points")
	}
	step(w, Hour, true)
	if p.Score != 3 || p.Totals.Honor != 3 {
		t.Fatal("two for the tower, one for the post", p.Score)
	}
	step(w, Day-w.Time, false)
	if p.Score != 24 || p.Daily != 0 || p.Totals.Honor != 24 {
		t.Fatal("daily ceiling")
	}
	step(w, Week-w.Time-Hour, false)
	p.Daily = 0
	p.HonorToday = HonorSources{}
	if w.honorAt(p, Week) != 3 || w.honorAt(p, Week+Hour) != 2 {
		t.Fatal("wrong week used at rollover")
	}
	step(w, Hour, true)
	if p.Score != 0 || p.Daily != 0 {
		t.Fatal("weekly reset")
	}
	step(w, Hour, true)
	if p.Score != 2 || p.Daily != 2 {
		t.Fatal("new rotation")
	}
}

func TestNoPartialHonorOnTransfer(t *testing.T) {
	w := startWorld()
	s := w.site(3)
	s.Owner = 1
	p := &w.Players[0]
	def := &w.Players[1]
	def.Troops = Squad{}
	step(w, Hour, true)
	run(t, w, p, Action{Kind: "dispatch", ID: s.ID, Force: p.Troops, Confirm: true})
	step(w, p.March.End-w.War, true)
	if s.Owner != 0 || s.HeldSince != w.Time {
		t.Fatal("transfer did not reset holding period")
	}
	step(w, 2*Hour-w.Time, false)
	if p.Score != 0 || def.Score != 2 {
		t.Fatal("partial ownership scored", p.Score, def.Score)
	}
	step(w, Hour, true)
	if p.Score != 2 {
		t.Fatal("first complete hour")
	}
}
