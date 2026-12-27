package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestServerPreviewIsPure(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	// Reveal two cells but leave the radar's surroundings unknown.
	at := p.Home.add(8, 8)
	p.Seen[at.add(3, 3).idx()] = 0
	for _, a := range []Action{
		{Kind: "build", Item: "radar", At: at},
		{Kind: "build", Item: "wall", At: p.Home.add(-2, 6), To: p.Home.add(3, 6)},
		{Kind: "relocate", ID: p.Buildings[3].ID, At: p.Home.add(-2, 3)},
		{Kind: "convert", ID: p.Buildings[5].ID},
		{Kind: "remove", ID: p.Buildings[3].ID},
	} {
		before, _ := json.Marshal(w)
		v := w.preview(0, a)
		if !v.OK || v.Reason != "" {
			t.Fatalf("valid preview %+v failed: %+v", a, v)
		}
		if a.Item == "wall" && (v.Count != 6 || v.Cost != 30) {
			t.Fatal("incorrect quote", v)
		}
		after, _ := json.Marshal(w)
		if !bytes.Equal(before, after) {
			t.Fatal("preview left permanent changes", a)
		}
	}
	if w.preview(0, Action{Kind: "rename", Name: "x"}).OK {
		t.Fatal("arbitrary commands were accepted by preview")
	}
}

func TestPreviewBlockAndRevalidate(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	a := Action{Kind: "build", Item: "wall", At: p.Home.add(-2, 6), To: p.Home.add(3, 6)}
	if !w.preview(p.ID, a).OK {
		t.Fatal("initial plan")
	}
	obstacle := p.Home.add(1, 6)
	run(t, w, p, Action{Kind: "build", Item: "tower", At: obstacle})
	before, _ := json.Marshal(w)
	v := w.preview(p.ID, a)
	if v.OK || v.Blocked == nil || *v.Blocked != obstacle || v.Cost != 30 {
		t.Fatal("did not identify obstruction", v)
	}
	if _, err := w.command(p, a); err == nil || v.Reason != err.Error() {
		t.Fatal("preview and server disagree")
	}
	after, _ := json.Marshal(w)
	if !bytes.Equal(before, after) {
		t.Fatal("a failed multi-tile order left changes")
	}
}

func TestWallCannotTrapAnotherPilot(t *testing.T) {
	w := startWorld()
	p, other := &w.Players[0], &w.Players[1]
	other.Mech = p.Home.add(2, 6)
	for _, d := range directions[:3] {
		at := other.Mech.add(d.X, d.Y)
		run(t, w, p, Action{Kind: "build", Item: "wall", At: at, To: at})
	}
	at := other.Mech.add(0, -1)
	for _, kind := range []string{"wall", "gate"} {
		a := Action{Kind: "build", Item: kind, At: at, To: at}
		if v := w.preview(0, a); v.OK || v.Reason != "请为其他阵营保留公共通道" {
			t.Fatal("allowed sealing enemy mech", v)
		}
		if _, err := w.command(p, a); err == nil {
			t.Fatal("trapped another pilot")
		}
	}
}

func TestHomeEscapeMustReachPublicRoad(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	for dx := -12; dx <= 12; dx++ {
		for dy := -12; dy <= 12; dy++ {
			if max(abs(dx), abs(dy)) != 12 {
				continue
			}
			at := p.Home.add(dx, dy)
			if pass(at) {
				w.build(&w.Players[1], "wall", at, 0, 0)
			}
		}
	}
	if w.canExit(p) {
		t.Fatal("one step beyond home does not count as an exit")
	}
}

func BenchmarkPlacementChecks(b *testing.B) {
	w := startWorld()
	p := &w.Players[0]
	a := Action{Kind: "build", Item: "wall", At: p.Home.add(-2, 6), To: p.Home.add(3, 6)}
	b.ReportAllocs()
	for b.Loop() {
		if v := w.preview(0, a); !v.OK {
			b.Fatal(v)
		}
	}
}
