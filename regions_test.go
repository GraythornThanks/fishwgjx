package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func islandsWorld() *World {
	w := frontierWorld()
	w.Level = 8
	w.chart(8)
	for i := range w.Players {
		w.Players[i].Lv = [6]int{8, 8, 8, 8, 8, 8}
	}
	return w
}
func TestOpenIslandsThroughBeacon(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	for _, a := range []Action{
		{Kind: "expedition", Index: 1}, {Kind: "move", At: islands[0].pad(0)},
		{Kind: "build", Item: "outpost", At: islands[2].corner(1, 10)},
		{Kind: "scan", At: Point{20, 20}},
	} {
		if _, err := w.command(p, a); err == nil {
			t.Fatal("unlocked too early", a)
		}
	}
	step(w, 8*Day, false)
	if w.Level != 3 || len(w.Sites) != 30 || w.OpenedAt[0] != 0 || w.War != 0 {
		t.Fatal("first island", w.Level, len(w.Sites))
	}
	w = roundTripWorld(t, w)
	w.Level = 8
	w.chart(8)
	for k, land := range islands {
		for id := range w.Players {
			p := &w.Players[id]
			pad := land.pad(id)
			if p.Seen[pad.idx()] != 0 {
				t.Fatal("unvisited island was known", k, id)
			}
			run(t, w, p, Action{Kind: "expedition", Index: k + 1})
			crossings := 0
			prior := p.Mech
			for _, pt := range p.Route {
				if dist(pt, prior) > 1 {
					crossings++
					if prior != crossroads || pt != pad {
						t.Fatalf("wrong transit %v to %v", prior, pt)
					}
				}
				prior = pt
			}
			if crossings != 1 || p.Route[len(p.Route)-1] != pad {
				t.Fatal("expected travel through beacon", k, id)
			}
			step(w, w.travelTime(p), true)
			if p.Mech != pad || p.Seen[land.corner(id, 9).idx()] == 0 || p.Mission != "" || !w.canExit(p) {
				t.Fatal("unreachable arrival", k, id)
			}
			for _, s := range w.Sites {
				if s.Area != k+1 {
					continue
				}
				if _, ok := w.path(id, pad, s.Point, false); !ok {
					t.Fatalf("%s from %d cannot reach %s %v", land.Name, id, s.Name, s.Point)
				}
			}
			run(t, w, p, Action{Kind: "home"})
			step(w, w.travelTime(p), true)
			if p.Mech != p.hqExit() {
				t.Fatal("stranded", land.Name, id)
			}
		}
	}
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
}
func TestIslandGraceAndExpansion(t *testing.T) {
	w := islandsWorld()
	p := &w.Players[0]
	s := w.site(26)
	p.reveal(s.Point, 20)
	first := Action{Kind: "dispatch", ID: 26, Force: p.Troops}
	second := Action{Kind: "dispatch", ID: 27, Force: p.Troops}
	base := Action{Kind: "build", Item: "outpost", At: islands[0].Origin.add(10, 12)}
	s2 := w.site(27)
	p.reveal(s2.Point, 3)
	step(w, Day*2, false)
	if w.preview(0, first).OK || w.preview(0, base).OK {
		t.Fatal("outage spent discovery time")
	}
	step(w, Day-1, true)
	if w.preview(0, first).OK {
		t.Fatal("early occupation")
	}
	step(w, 1, true)
	v := w.preview(0, first)
	if !v.OK || !v.Forecast.Won {
		t.Fatal("opening claim", v.Reason, v.Forecast)
	}
	run(t, w, p, first)
	step(w, p.March.End-w.War, true)
	if s.Owner != 0 || !w.owns(p, "array") || w.charts(p)[0].Owned != 1 {
		t.Fatal("failed to occupy")
	}
	if !w.sees(p, s.Point.add(12, 0)) || w.sees(p, s.Point.add(14, 0)) {
		t.Fatal("array range")
	}
	step(w, 3*Hour, true)
	if w.preview(0, second).OK || w.preview(0, base).OK {
		t.Fatal("early monopoly")
	}
	other := &w.Players[1]
	other.reveal(s2.Point, 1)
	if !w.preview(1, second).OK {
		t.Fatal("independent early limit")
	}
	step(w, 3*Day-w.War, true)
	if !w.preview(0, second).OK {
		t.Fatal("permanent cap")
	}
	if !w.preview(0, base).OK {
		t.Fatal("late construction", w.preview(0, base).Reason)
	}
	run(t, w, p, base)
	road := islands[0].Origin.add(15, 10)
	if w.preview(0, Action{Kind: "build", Item: "tower", At: road}).OK {
		t.Fatal("public road blocked")
	}
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
}
func TestStationEffectsAndNoStacking(t *testing.T) {
	w := islandsWorld()
	p := &w.Players[0]
	p.Lv[3] = 7
	normal := w.quote(p, 1, 3)
	p.reveal(islands[0].pad(0), 7)
	if _, err := w.command(p, Action{Kind: "expedition", Index: 1, Enable: true}); err == nil {
		t.Fatal("teleport without gate")
	}
	for _, id := range []int{31, 32, 36, 37, 41, 42, 46, 47, 51} {
		w.site(id).Owner = p.ID
	}
	fast := w.quote(p, 1, 3)
	if fast.Cost != normal.Cost || fast.Duration != (normal.Duration*95+99)/100 {
		t.Fatal("research", normal, fast)
	}
	if stationHonor(*w.site(51), 0) != 2 {
		t.Fatal("fort")
	}
	run(t, w, p, Action{Kind: "expedition", Index: 1, Enable: true})
	if p.Mech != islands[0].pad(0) || p.RecallAt != Hour {
		t.Fatal("warp")
	}
	if _, err := w.command(p, Action{Kind: "home", Enable: true}); err == nil {
		t.Fatal("warp shares the return cooldown")
	}
	if _, err := w.command(p, Action{Kind: "expedition", Index: 4, Enable: true}); err == nil {
		t.Fatal("warp to unexplored island")
	}
	step(w, 3*Day, true)
	m, err := w.marchPlan(p, Action{ID: 26, Force: p.Troops}, true)
	if err != nil || m.Route[0] != p.Mech {
		t.Fatal("rift deploy", err)
	}
	p.Troops[0]--
	w.recoverUnit(p, Fighter{Role: scout, HP: 0, MaxHP: 25}, false)
	if p.Repaired[0]-w.Time != 2*Hour*7/8 {
		t.Fatal("dock reduction")
	}
	at := w.Players[2].Home
	if w.sees(p, at) {
		t.Fatal("remote base revealed early")
	}
	run(t, w, p, Action{Kind: "scan", At: at})
	if !w.sees(p, at) || p.Seen[at.idx()] == 0 || w.sees(p, at.add(11, 0)) {
		t.Fatal("scan")
	}
	if _, err := w.command(p, Action{Kind: "scan", At: p.Home}); err == nil {
		t.Fatal("satellite stacking")
	}
	s := &server{w: w}
	if s.view(0).Peers[2].Mech == nil || s.view(1).Peers[2].Mech != nil {
		t.Fatal("shared scan")
	}
	step(w, 600, true)
	if w.sees(p, at) || p.Seen[at.idx()] == 0 || s.view(0).Peers[2].Mech != nil {
		t.Fatal("recon did not expire")
	}
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
}
func TestMigrateExplorationFrom80Columns(t *testing.T) {
	w := frontierWorld()
	step(w, Day, true)
	w.Version = 6
	w.Level = 5
	before := w.Players[0].career()
	type info struct {
		mech      Point
		seen      []byte
		buildings []Building
	}
	var want [4]info
	for i := range w.Players {
		p := &w.Players[i]
		p.Avoid = []int{mainland*68 + 71}
		view := make([]byte, mainland*mainland)
		for y := range mainland {
			copy(view[y*mainland:(y+1)*mainland], p.Seen[y*N:y*N+mainland])
		}
		want[i] = info{p.Mech, bytes.Clone(p.Seen), p.Buildings}
		p.Seen = view
	}
	data, _ := json.Marshal(w)
	now, version, err := decodeWorld(data)
	if err != nil || version != 6 || now.Players[0].career() != before {
		t.Fatal("migration", version, err)
	}
	for i, p := range now.Players {
		if !bytes.Equal(p.Seen, want[i].seen) || p.Avoid[0] != (Point{71, 68}).idx() || p.Mech != want[i].mech || !reflect.DeepEqual(p.Buildings, want[i].buildings) {
			t.Fatal("shifted old continent")
		}
	}
	if len(now.Sites) != 40 || now.OpenedAt[2] != w.War || now.OpenedAt[3] != 0 {
		t.Fatal("legacy discovery period")
	}
}

func TestIslandRuinIsIndependentAndDoesNotRevealAnotherSeat(t *testing.T) {
	w := islandsWorld()
	ruin := w.site(30)
	for id := range 4 {
		p := &w.Players[id]
		run(t, w, p, Action{Kind: "expedition", Index: 1})
		step(w, w.travelTime(p), true)
		run(t, w, p, Action{Kind: "move", At: ruin.Point})
		step(w, w.travelTime(p), true)
		run(t, w, p, Action{Kind: "salvage", ID: ruin.ID})
		if p.Totals.Loot != 120 || p.Bonus != 120 || !ruin.Inspected[id] {
			t.Fatal("shared reward", id)
		}
		if _, err := w.command(p, Action{Kind: "salvage", ID: ruin.ID}); err == nil {
			t.Fatal("repeated reward")
		}
		s := &server{w: w}
		for _, item := range s.view(id).Sites {
			if item.ID != ruin.ID {
				continue
			}
			for other, v := range item.Inspected {
				if (id == other) != v {
					t.Fatal("cross-seat private discovery", id, other)
				}
			}
		}
	}
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
}

func TestLosingUplinkEndsRemoteVision(t *testing.T) {
	w := islandsWorld()
	// A full reinforced line holds against the starting all-purpose force.
	// Train one additional tank for the breakthrough instead of reducing
	// the defender's roster or bypassing the capture.
	run(t, w, &w.Players[0], Action{Kind: "enqueue", Lane: 2, Index: tank})
	step(w, 3*Day, true)
	p, enemy := &w.Players[0], &w.Players[1]
	s := w.site(46)
	s.Owner = enemy.ID
	at := w.Players[2].Home
	p.reveal(s.Point, 2)
	run(t, w, p, Action{Kind: "dispatch", ID: s.ID, Force: Squad{2, 5, 3, 1, 1}, Confirm: true})
	step(w, p.March.Arrive-w.War, true)
	run(t, w, enemy, Action{Kind: "scan", At: at})
	if !w.sees(enemy, at) {
		t.Fatal("missing active scan")
	}
	step(w, p.March.End-w.War, true)
	if s.Owner != p.ID || enemy.ScanUntil != 0 || enemy.ScanAt == 0 || w.sees(enemy, at) {
		t.Fatal("lost station kept live recon")
	}
}
