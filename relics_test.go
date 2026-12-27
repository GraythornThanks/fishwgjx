package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestRuinStudyCarriesAcrossIdleOrdersAndRestarts(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "explore", Enable: true, ID: 1})
	step(w, w.travelTime(p), true)
	if p.ResearchLead != 120 || p.Totals.ResearchSeconds != 0 || p.Totals.Loot != 120 {
		t.Fatal("deferred progress")
	}
	run(t, w, p, Action{Kind: "enqueue", Lane: 1, Index: 4})
	if p.ResearchLead != 120 || p.Jobs[1] != nil {
		t.Fatal("blocked order used progress")
	}
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	run(t, w, p, Action{Kind: "enqueue", Lane: 0, Index: 0})
	step(w, 300, false)
	if p.Jobs[1] == nil || p.Jobs[1].End-w.Time != 180 || p.ResearchLead != 0 || p.Totals.ResearchSeconds != 120 {
		t.Fatal("deferred progress missed on offline start")
	}
	step(w, 180, false)
	if p.Lv[4] != 2 || p.Jobs[1] != nil || p.Totals.Spent[1] != 300 || w.quote(p, 1, 5).Saved != 0 {
		t.Fatal("repeat or unintended price change")
	}
	w.resume(0)
	if p.Report == nil || p.Report.Changes.ResearchSeconds != 120 {
		t.Fatal("no itemized research savings")
	}
	roundTripWorld(t, w)
}
func TestRuinStudyNearEndKeepsOneSecondAndCarriesRemainder(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	p.Lv[0] = 2
	p.Mech = w.site(1).Point
	run(t, w, p, Action{Kind: "enqueue", Lane: 1, Index: 3})
	run(t, w, p, Action{Kind: "enqueue", Lane: 1, Index: 4})
	step(w, 288, false)
	run(t, w, p, Action{Kind: "salvage", ID: 1})
	if p.Totals.ResearchSeconds != 11 || p.ResearchLead != 109 || p.Jobs[1].End-w.Time != 1 {
		t.Fatal("lost progress or instant finish")
	}
	q := w.quote(p, 1, 4)
	if q.Duration != 191 || q.Cost != 300 || q.Saved != 109 || q != w.quote(p, 1, 4) {
		t.Fatal(q)
	}
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	step(w, 1, false)
	if p.Jobs[1].Index != 4 || p.Jobs[1].End-w.Time != q.Duration || p.Totals.ResearchSeconds != 120 || p.ResearchLead != 0 {
		t.Fatal("queued study carry")
	}
	if _, err := w.command(p, Action{Kind: "salvage", ID: 1}); err == nil || p.ResearchLead != 0 {
		t.Fatal("double bonus")
	}
}
func TestRuinDiscoveryWithCappedResearchAndAid(t *testing.T) {
	w := islandsWorld()
	p := &w.Players[0]
	p.Mech = w.site(1).Point
	run(t, w, p, Action{Kind: "salvage", ID: 1})
	if p.ResearchLead != 0 {
		t.Fatal("permanently capped research got phantom lead")
	}
	p.Lv = [6]int{2, 1, 1, 1, 1, 1}
	p.Aid = 1
	p.Mech = w.site(4).Point
	run(t, w, p, Action{Kind: "salvage", ID: 4})
	q := w.quote(p, 1, 5)
	if q.Duration != 1 || q.Cost != 0 || q.Saved != 59 {
		t.Fatal("aid priority", q)
	}
	run(t, w, p, Action{Kind: "enqueue", Lane: 1, Index: 5})
	if p.Aid != 0 || p.ResearchLead != 61 || p.Totals.ResearchSeconds != 59 {
		t.Fatal("consumption")
	}
	step(w, 1, true)
	if p.Lv[5] != 2 {
		t.Fatal("aid did not complete")
	}
}
func TestTunnelIsPersonalAndUsesRecallClock(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	entrance := w.site(4)
	beacon := w.site(oldSites)
	p.Mech = entrance.Point
	a := Action{Kind: "tunnel", Index: 4, ID: oldSites}
	reject := func(actor *Player, order Action) {
		t.Helper()
		before, _ := json.Marshal(w)
		if _, err := w.command(actor, order); err == nil {
			t.Fatal("invalid tunnel accepted", order)
		}
		after, _ := json.Marshal(w)
		if !bytes.Equal(before, after) {
			t.Fatal("rejected trip changed state")
		}
	}
	reject(p, a)
	run(t, w, p, Action{Kind: "salvage", ID: 4})
	other := &w.Players[1]
	other.Mech = entrance.Point
	other.reveal(entrance.Point, 3)
	reject(other, a)
	reject(p, Action{Kind: "tunnel", Index: 4, ID: 10})
	reject(p, Action{Kind: "tunnel", Index: -2, ID: oldSites})
	p.PilotRepair = 10
	reject(p, a)
	step(w, 10, false)
	run(t, w, p, Action{Kind: "explore", At: p.hqExit()})
	reject(p, a)
	run(t, w, p, Action{Kind: "stop"})
	if p.Seen[beacon.idx()] != 0 {
		t.Fatal("already known")
	}
	run(t, w, p, a)
	if p.Mech != beacon.Point || p.Seen[beacon.idx()] == 0 || p.RecallAt != w.War+Hour || p.AP != 6 {
		t.Fatal("failed to discover exit")
	}
	back := Action{Kind: "tunnel", Index: oldSites, ID: 4}
	reject(p, back)
	step(w, Day, false)
	reject(p, back)
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	step(w, Hour, true)
	reject(p, Action{Kind: "tunnel", Index: oldSites, ID: 10})
	run(t, w, p, back)
	if p.Mech != entrance.Point || p.AP != 6 || p.Totals.Discoveries != 1 {
		t.Fatal("return duplicated reward")
	}
}
func TestRestoredSensorViewAndMigration(t *testing.T) {
	w := islandsWorld()
	s := w.site(30)
	p := &w.Players[0]
	p.Mech = s.Point
	p.reveal(p.Mech, 7)
	run(t, w, p, Action{Kind: "salvage", ID: s.ID})
	p.Mech = p.hqExit()
	w.Players[1].Mech = s.Point.add(6, 0)
	other := &w.Players[2]
	other.reveal(s.Point, 11)
	if !w.sees(p, w.Players[1].Mech) || w.sees(other, w.Players[1].Mech) || w.sees(p, s.Point.add(6, 1)) {
		t.Fatal("personal 6-tile sensor")
	}
	w.Version = 10
	w = roundTripWorld(t, w)
	view := (&server{w: w}).view(0)
	if view.Peers[1].Mech == nil || view.Me.ResearchLead != 0 || view.Me.Totals.ResearchSeconds != 0 {
		t.Fatal("old inspection did not restore station or duplicate savings")
	}
	if (&server{w: w}).view(2).Peers[1].Mech != nil {
		t.Fatal("sensor leaked to a different seat")
	}
	w.Players[1].Mech = s.Point.add(7, 0)
	if (&server{w: w}).view(0).Peers[1].Mech != nil {
		t.Fatal("stale live contact")
	}
}
