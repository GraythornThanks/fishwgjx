package main

import (
	"bytes"
	"slices"
	"testing"
)

func TestScoutingClockAndFog(t *testing.T) {
	for id := 0; id < 4; id++ {
		w := startWorld()
		p := &w.Players[id]
		s := server{w: w}
		other := (id + 2) % 4
		if s.view(id).Peers[other].Home != nil {
			t.Fatal("unseen home disclosed")
		}
		run(t, w, p, Action{Kind: "scout", Index: other})
		eta := w.travelTime(p)
		if eta < 300 || eta > 660 {
			t.Fatal("unexpected diagonal travel", eta, id)
		}
		origin := p.Mech
		step(w, 5, true)
		if p.Mech != origin {
			t.Fatal("pilot moved too early")
		}
		step(w, Day, false)
		if p.Mech != origin || w.travelTime(p) != eta-5 {
			t.Fatal("pilot moved during downtime")
		}
		step(w, 1, true)
		if dist(p.Mech, origin) != 1 {
			t.Fatal("first step")
		}
		step(w, eta-6, true)
		// Encounters with walls in fog can lengthen a route.
		if len(p.Route) != 0 {
			step(w, 120, true)
		}
		home := s.view(id).Peers[other].Home
		if home == nil || *home != w.Players[other].Home || len(p.Route) != 0 || p.March != nil || p.AP != 6 {
			t.Fatal("scouting should reveal without hostilities", id, eta, p.Mech, w.Players[other].Home, p.AP, len(p.Route), home, p.Logs[0])
		}
		run(t, w, p, Action{Kind: "home"})
		step(w, w.travelTime(p)+240, true)
		peer := s.view(id).Peers[other]
		if p.Mech != p.hqExit() || peer.Home == nil || peer.Mech != nil || len(peer.Buildings) != 0 {
			t.Fatal("static memory vs live intel", id, p.Mech, p.hqExit(), peer.Home, peer.Mech, len(peer.Buildings), len(p.Route), p.Logs[0])
		}
	}
}

func TestOneShotSurveyAndRecall(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	before := bytes.Clone(p.Seen)
	run(t, w, p, Action{Kind: "survey"})
	target := p.Route[len(p.Route)-1]
	if before[target.idx()] != 0 || w.travelTime(p) == 0 {
		t.Fatal("expected new territory")
	}
	step(w, w.travelTime(p), true)
	if len(p.Route) > 0 || p.Mech != target || p.Mission != "" || p.Seen[target.idx()] == 0 {
		t.Fatal("didn't stop on arrival")
	}
	step(w, Hour, true)
	if p.Mech != target {
		t.Fatal("spontaneous scouting")
	}
	if _, err := w.command(p, Action{Kind: "home", Enable: true}); err == nil {
		t.Fatal("early teleport")
	}
	w.Level = 4
	run(t, w, p, Action{Kind: "home", Enable: true})
	if p.Mech != p.hqExit() || p.RecallAt != w.War+Hour {
		t.Fatal("emergency return")
	}
	run(t, w, p, Action{Kind: "survey"})
	step(w, 6, true)
	if _, err := w.command(p, Action{Kind: "home", Enable: true}); err == nil || len(p.Route) == 0 {
		t.Fatal("cooldown check interrupted order")
	}
}

func TestWalkDetourAndHiddenBuilding(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	a := Action{Kind: "move", At: Point{24, 19}}
	run(t, w, p, a)
	next := p.Route[0]
	w.build(p, "wall", next, 0, 0)
	step(w, mechStep, true)
	if p.Mech == next || len(p.Route) == 0 {
		t.Fatal("blocked despite passable alternate")
	}
	step(w, w.travelTime(p), true)
	if p.Mech != a.At {
		t.Fatal("detour did not reach goal")
	}
	remote := w.Players[1].Buildings[0].Point
	run(t, w, p, Action{Kind: "move", At: remote})
	if len(p.Route) == 0 || p.Route[len(p.Route)-1] != remote {
		t.Fatal("fog revealed blocked cell")
	}
	step(w, Hour, true)
	if p.Mech == remote || len(p.Route) > 0 || p.Seen[remote.idx()] == 0 {
		t.Fatal("failed to stop at inaccessible destination", p.Mech, remote, len(p.Route), p.Logs[0])
	}
	if _, err := w.command(p, Action{Kind: "move", At: remote}); err == nil {
		t.Fatal("repeatedly entering visible building")
	}
}

func TestPilotReplayAcrossHostStops(t *testing.T) {
	w := startWorld()
	for i := range w.Players {
		w.Keys[i] = randomCode(5)
		p := &w.Players[i]
		run(t, w, p, Action{Kind: "explore", Enable: true, ID: i*6 + 1})
	}
	step(w, 23, true)
	clone := roundTripWorld(t, w)
	step(w, Day, false)
	step(w, Day, true)
	step(clone, Day, false)
	for remaining := Day; remaining > 0; {
		n := min(remaining, 1+remaining%201)
		step(clone, n, true)
		remaining -= n
	}
	for i := range w.Players {
		a, b := w.Players[i], clone.Players[i]
		if a.Mech != b.Mech || !slices.Equal(a.Seen, b.Seen) || a.Metal != b.Metal || a.Totals != b.Totals || a.Discoveries != 1 || a.Discoveries != b.Discoveries {
			t.Fatal("time step changed result", i)
		}
	}
}

func TestDirectionStopsOnDisconnect(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	origin := p.Mech
	run(t, w, p, Action{Kind: "step", Dir: 0})
	w.leave(p.ID)
	step(w, 12, true)
	if p.Mech != origin || w.walking() {
		t.Fatal("direction held after disconnect")
	}
	w.resume(p.ID)
	run(t, w, p, Action{Kind: "move", At: origin.add(0, 2)})
	w.leave(p.ID)
	step(w, 12, true)
	if p.Mech != origin.add(0, 2) {
		t.Fatal("an explicit destination must survive disconnect")
	}
}
