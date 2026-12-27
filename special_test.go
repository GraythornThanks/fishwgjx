package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestSpecialChoicesAndBooking(t *testing.T) {
	w := recordWorld(t)
	step(w, 137, true)
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "special"})
	ready := w.Time + Day
	if w.rate(p) != 104 || p.SpecialAt != ready {
		t.Fatal("initial choice")
	}
	attempt := func(a Action) {
		t.Helper()
		before, _ := json.Marshal(p)
		if _, err := w.command(p, a); err == nil {
			t.Fatal("invalid change", a)
		}
		after, _ := json.Marshal(p)
		if !bytes.Equal(before, after) {
			t.Fatal("failed order changed plan")
		}
	}
	attempt(Action{Kind: "special", Index: 1})
	attempt(Action{Kind: "special", Index: 2, Enable: true, ID: ready - 1})
	attempt(Action{Kind: "special", Index: 0, Enable: true, ID: ready})
	attempt(Action{Kind: "special", Index: -1, Enable: true, ID: ready})
	attempt(Action{Kind: "special", Index: 3, Enable: true, ID: ready})
	schedule := Action{Kind: "special", Index: 2, ID: ready, Enable: true}
	cancel := Action{Kind: "special", Index: -1, ID: ready, Enable: true}
	run(t, w, p, schedule)
	if p.Special != 1 || p.NextSpecial != 3 || w.rate(p) != 104 {
		t.Fatal("schedule changed active grant")
	}
	run(t, w, p, cancel)
	if p.NextSpecial != 0 || p.SpecialAt != ready {
		t.Fatal("cancellation changed period")
	}
	run(t, w, p, schedule)
	schedule.Index = 1
	run(t, w, p, schedule)
	step(w, Day-1, true)
	if p.Special != 1 || p.NextSpecial != 2 || p.SpecialAt != ready {
		t.Fatal("early change")
	}
	w.leave(p.ID)
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	step(w, 1, false)
	if p.Special != 2 || p.NextSpecial != 0 || p.SpecialAt != ready+Day || w.rate(p) != 100 {
		t.Fatal("missed transition")
	}
	if fire, _ := p.modifiers(); fire != 106 {
		t.Fatal("attack bonus")
	}
	w.resume(p.ID)
	if p.Report == nil || p.Report.NewSpecial != 2 || p.Report.Paused != 1 {
		t.Fatal("short absence missed change", p.Report)
	}
	attempt(cancel)
	attempt(schedule)
	step(w, 2*Day, false)
	if p.Special != 2 || p.NextSpecial != 0 || p.SpecialAt != ready+Day {
		t.Fatal("booking repeated")
	}
	run(t, w, p, Action{Kind: "special", Index: 2})
}

func TestSpecialEconomyExactAcrossOutage(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	step(w, 137, true)
	run(t, w, p, Action{Kind: "special", Index: 1})
	run(t, w, p, Action{Kind: "special", Index: 0, ID: p.SpecialAt, Enable: true})
	w.leave(0)
	original := roundTripWorld(t, w)
	step(w, Day+3*Hour, false)
	// 137 seconds at the base rate do not yet produce a whole unit.
	if p.Metal != 2400+2400+312+137*100/Hour || p.Fraction != 137*100%Hour {
		t.Fatal("wrong rate at switch", p.Metal, p.Fraction)
	}
	for _, interval := range []int{Day - 9, 5, 3, 1, 3 * Hour} {
		step(original, interval, true)
		original = roundTripWorld(t, original)
	}
	live := original.Players[0]
	if live.Metal != p.Metal || live.Fraction != p.Fraction || live.SpecialAt != p.SpecialAt || live.Special != p.Special || live.Totals != p.Totals {
		t.Fatal("live vs offline")
	}
}

func TestSpecialMigrationAndCorruption(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	p.Special = 2
	w.leave(0)
	step(w, Hour, false)
	w.Version = 18
	w.Away[0].Special = 0
	w = roundTripWorld(t, w)
	w.resume(0)
	p = &w.Players[0]
	if p.Special != 2 || p.SpecialAt != 0 || p.NextSpecial != 0 || p.Report.NewSpecial != 0 {
		t.Fatal("migration made up a change")
	}
	run(t, w, p, Action{Kind: "special", Index: 2})
	for _, pair := range [][2]int{{0, w.Time + Day + 1}, {3, w.Time + 1}, {4, w.Time + 1}, {1, w.Time}} {
		p.NextSpecial, p.SpecialAt = pair[0], pair[1]
		if w.validate() == nil {
			t.Fatal("accepted invalid special schedule", pair)
		}
	}
}

func TestSpecialAtDispatchAndDefense(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "special", Index: 1})
	run(t, w, p, Action{Kind: "special", Index: 0, Enable: true, ID: Day})
	step(w, Day-1, true)
	run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops})
	if p.March.Fire != 106 {
		t.Fatal("departure")
	}
	step(w, 2, true)
	if p.Special != 1 || p.March.Fire != 106 {
		t.Fatal("retroactive change")
	}
	w = recordWorld(t)
	p = &w.Players[0]
	run(t, w, p, Action{Kind: "special", Index: 0})
	run(t, w, p, Action{Kind: "special", Index: 2, Enable: true, ID: Day})
	step(w, Day-1, true)
	a := Action{Kind: "defense", Index: 3}
	before, _ := json.Marshal(w)
	plan := w.preview(0, a)
	after, _ := json.Marshal(w)
	if !plan.OK || !bytes.Equal(before, after) {
		t.Fatal("booked forecast", plan.Reason)
	}
	run(t, w, p, a)
	step(w, plan.March.End-w.War, true)
	r := p.Battles[0]
	if p.Special != 3 || r.Won != plan.Forecast.Won || r.Damaged.count() != plan.Forecast.Damaged {
		t.Fatal("held specialization ignored at contact", r.Won, plan.Forecast)
	}
}
