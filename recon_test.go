package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
)

func trip(targets ...Point) Action {
	a := Action{Kind: "recon"}
	a.Waypoints.count = copy(a.Waypoints.points[:], targets)
	return a
}

func TestReconItineraryAndPrivacy(t *testing.T) {
	w := recordWorld(t)
	for i := range w.Players {
		p := &w.Players[i]
		v := (&server{w: w, speed: 1}).view(i)
		if v.NextSpotlight != w.spotlight(2) {
			t.Fatal("wrong preview week")
		}
		a := trip(v.Spotlight.Point, v.Operation.At, v.NextSpotlight.Point)
		raw, _ := json.Marshal(w)
		plan := w.preview(i, a)
		after, _ := json.Marshal(w)
		if !bytes.Equal(raw, after) || !plan.OK || len(plan.Route) != plan.Count || plan.Count == 0 {
			t.Fatal("preview is not independent", i, plan.Reason)
		}
		run(t, w, p, a)
		if p.Mission != "recon" || !slices.Equal(p.Route, plan.Route) || !w.validRecon(p) {
			t.Fatal("preview mismatch", i, p.Mission)
		}
		other := (&server{w: w, speed: 1}).view((i + 1) % 4)
		peer, _ := json.Marshal(other.Peers[i])
		if bytes.Contains(peer, []byte("Waypoints")) || bytes.Contains(peer, []byte("Route")) {
			t.Fatal("leaked an itinerary")
		}
	}
	step(w, mechStep*3, true)
	w = roundTripWorld(t, w)
	routes := [4][]Point{}
	for i, p := range w.Players {
		routes[i] = slices.Clone(p.Route)
	}
	step(w, 2*Day, false)
	w = roundTripWorld(t, w)
	for i, p := range w.Players {
		if !slices.Equal(routes[i], p.Route) {
			t.Fatal("shutdown moved pilot")
		}
	}
	step(w, Hour, true)
	for _, p := range w.Players {
		for _, target := range []Point{w.spotlight(1).Point, w.operationView().At, w.spotlight(2).Point} {
			if p.Seen[target.idx()] == 0 {
				t.Fatal("missed destination", p.ID, target)
			}
		}
		if !nearStop(p.Mech, w.spotlight(2).Point) || len(p.Route) > 0 || p.Mission != "" || len(p.Waypoints) > 0 || p.AP != 6 || p.March != nil || p.Bonus != 0 || p.Totals.Victories != 0 || p.Score != 0 {
			t.Fatal("did not stop or unintended automatic action", p.ID, p.Mech, p.Mission)
		}
	}
}

func TestReconBlockedAndStop(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	a := trip(w.spotlight(1).Point, w.operationView().At, w.spotlight(2).Point)
	before := w.preview(0, a)
	var block Point
	for _, pt := range before.Route {
		if dist(pt, w.operationView().At) <= 6 && !w.sees(p, pt) && !nearStop(pt, w.spotlight(1).Point) {
			block = pt
			break
		}
	}
	if block == (Point{}) {
		t.Fatal("no blind point")
	}
	w.build(&w.Players[1], "wall", block, 0, 0)
	after := w.preview(0, a)
	if !slices.Equal(before.Route, after.Route) {
		t.Fatal("hypothetical future sight leaked a hidden structure")
	}
	run(t, w, p, a)
	seenLengths := [4]bool{}
	for n := 0; n < 500 && len(p.Route) > 0; n++ {
		if !w.validRecon(p) {
			t.Fatal("invalid after detour", p.Mech, p.Waypoints)
		}
		seenLengths[len(p.Waypoints)] = true
		step(w, mechStep, true)
		if p.Mech == block {
			t.Fatal("walked through wall")
		}
	}
	if !seenLengths[1] || !seenLengths[2] || !seenLengths[3] || !nearStop(p.Mech, w.spotlight(2).Point) {
		t.Fatal("lost a stop", seenLengths, p.Logs[0])
	}
	run(t, w, p, a)
	route := slices.Clone(p.Route)
	if _, err := w.command(p, a); err == nil || !slices.Equal(route, p.Route) {
		t.Fatal("overwrote moving pilot")
	}
	run(t, w, p, Action{Kind: "stop"})
	if len(p.Route) > 0 || len(p.Waypoints) > 0 || len(p.Avoid) > 0 || p.Mission != "" {
		t.Fatal("incomplete cancellation")
	}
	run(t, w, p, a)
	run(t, w, p, Action{Kind: "home"})
	if p.Mission != "home" || len(p.Waypoints) > 0 {
		t.Fatal("ordinary move didn't clear plan")
	}
}
func TestReconConstraintsReplayAndView(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	pt := w.site(3).Point
	for _, a := range []Action{{Kind: "recon"}, trip(pt, pt), trip(Point{-1, 8}), trip(Point{79, 86}), trip(islands[0].pad(0)), trip(p.Mech)} {
		if _, err := w.command(p, a); err == nil || w.preview(0, a).OK || len(p.Route) > 0 {
			t.Fatal("invalid target approved", a)
		}
	}
	a := trip(pt, w.operationView().At)
	p.PilotRepair = 1
	if _, err := w.command(p, a); err == nil || w.preview(0, a).OK {
		t.Fatal("repairing pilot left")
	}
	p.PilotRepair = 0
	a.Request = "test-trail"
	a.Seq = 1
	a.Seat = 1
	data, _ := json.Marshal(a)
	var parsed Action
	if json.Unmarshal(data, &parsed) != nil || parsed != a {
		t.Fatal("wire comparison", string(data))
	}
	for _, bad := range []string{`{"Waypoints":[]}`, `{"Waypoints":[{},{},{},{}]}`, `{"Waypoints":[1]}`} {
		if json.Unmarshal([]byte(bad), &parsed) == nil {
			t.Fatal("bad wire", bad)
		}
	}
	w.Receipts[0] = []Receipt{{a, "巡察"}}
	p.Seq = 1
	run(t, w, p, a)
	v := roundTripWorld(t, w)
	srv := &server{w: v}
	if reply := srv.issue(0, a); reply.status != 200 || !bytes.Contains(reply.data, []byte("replayed")) {
		t.Fatal("valid replay not recognized")
	}
	a.Waypoints.points[1].X++
	if reply := srv.issue(0, a); reply.status != 409 {
		t.Fatal("changed trip replay")
	}
	v.Players[0].Route[1] = pt
	if v.validate() == nil {
		t.Fatal("invalid movement retained")
	}
	v = roundTripWorld(t, w)
	v.Players[0].Waypoints = nil
	if v.validate() == nil {
		t.Fatal("missing stops")
	}
	v = roundTripWorld(t, w)
	v.Players[0].Mission = "home"
	if v.validate() == nil {
		t.Fatal("orphaned stops")
	}
}

func TestReconIslandsAndLegacyRoute(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[1]
	run(t, w, p, Action{Kind: "explore", At: crossroads})
	w.Version = 16
	w = roundTripWorld(t, w)
	p = &w.Players[1]
	if len(p.Route) == 0 || len(p.Waypoints) != 0 || p.Mission == "recon" {
		t.Fatal("legacy movement")
	}
	step(w, 42*Day, true)
	targets := []Point{islands[2].Origin.add(14, 14), islands[4].Origin.add(12, 9), crossroads}
	run(t, w, p, trip(targets...))
	w = roundTripWorld(t, w)
	step(w, Hour, true)
	p = &w.Players[1]
	for _, pt := range targets {
		if p.Seen[pt.idx()] == 0 {
			t.Fatal("missed remote seat", pt, p.Mech)
		}
	}
	if len(p.Route) > 0 || !nearStop(p.Mech, crossroads) {
		t.Fatal("island trip stalled")
	}
}
