package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestBlockerDistinguishesMissingPrerequisiteAndTemporaryWait(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	p.Metal = 0
	if b := w.blocker(p); b != nil {
		t.Fatal("empty manual queue", b)
	}
	run(t, w, p, Action{Kind: "enqueue", Lane: 1, Index: 3})
	if b := w.blocker(p); b == nil || b.Kind != "hq" || b.Lane != 1 || b.Index != 3 {
		t.Fatal("research without HQ", b)
	}
	run(t, w, p, Action{Kind: "enqueue", Lane: 0, Index: 0})
	if b := w.blocker(p); b != nil {
		t.Fatal("waiting for manual HQ", b)
	}
	p.Metal = 500
	w.processJobs(p, false)
	if p.Jobs[0] == nil || w.blocker(p) != nil {
		t.Fatal("HQ already underway")
	}
	step(w, Hour, false)
	if w.blocker(p) != nil {
		t.Fatal("normal income wait")
	}
}
func TestBlockerReserveAndVisibility(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	p.Reserve = Capacity
	p.Auto = [3]bool{true, true, false}
	run(t, w, p, Action{Kind: "enqueue", Lane: 0, Index: 1})
	b := w.blocker(p)
	if b == nil || b.Kind != "reserve" || b.Index != 0 || b.Limit != Capacity-w.quote(p, 0, 0).Cost {
		t.Fatal("waiting for auto HQ", b)
	}
	before, _ := json.Marshal(w)
	s := server{w: w, speed: 1}
	if s.view(0).Blocker == nil || s.view(1).Blocker != nil {
		t.Fatal("private advice")
	}
	after, _ := json.Marshal(w)
	if !bytes.Equal(before, after) {
		t.Fatal("reading advice changed settings")
	}
	p.Reserve = b.Limit
	if w.blocker(p) != nil {
		t.Fatal("could start once full")
	}
	p.Reserve = Capacity
	run(t, w, p, Action{Kind: "enqueue", Lane: 0, Index: 0})
	if w.blocker(p) != nil {
		t.Fatal("reserve does not affect manual orders")
	}
}
func TestBlockerTraining(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	p.Auto[2] = true
	p.Troops = Squad{10, 4, 2, 1, 1}
	if b := w.blocker(p); b == nil || b.Kind != "capacity" {
		t.Fatal("full without refit", b)
	}
	p.AutoRefit = true
	if b := w.blocker(p); b != nil {
		t.Fatal("auto refit", b)
	}
	p.Formation.Guard = Squad{6}
	if b := w.blocker(p); b == nil || b.Kind != "guard" || b.Limit != 2 {
		t.Fatal("impossible target", b)
	}
	p.Formation.Guard = Squad{4}
	if b := w.blocker(p); b != nil {
		t.Fatal("satisfiable target", b)
	}
}
