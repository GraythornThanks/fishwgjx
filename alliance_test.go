package main

import (
	"encoding/json"
	"testing"
)

func pactBattle(t *testing.T) (*World, Action) {
	t.Helper()
	w := startWorld()
	for i := range w.Players {
		w.Keys[i] = randomCode(5)
		p := &w.Players[i]
		p.Auto = [3]bool{}
		if i < 2 {
			p.Lv = [6]int{2, 2, 2, 2, 2, 2}
		}
	}
	w.updateAlliance()
	if w.PactAt != Day || w.ally(2) != -1 {
		t.Fatal("pact started before observation window")
	}
	step(w, Day, false)
	if w.ally(2) != 3 || w.ally(3) != 2 || w.ally(0) >= 0 {
		t.Fatal("expected pact between lagging seats")
	}
	site := w.site(15)
	site.Owner = 2
	for _, i := range []int{0, 3} {
		att := &w.Players[i]
		att.reveal(site.Point, 6)
		a := Action{Kind: "dispatch", ID: site.ID, Force: att.Troops, Confirm: true}
		if i == 3 {
			if _, err := w.command(att, a); err == nil {
				t.Fatal("friendly fire")
			}
			continue
		}
		run(t, w, att, a)
	}
	return w, Action{Kind: "aid", Enemy: 0, Index: 2, ID: site.ID, ExpectedArrival: w.Players[0].March.Arrive}
}

func roundTripWorld(t *testing.T, w *World) *World {
	t.Helper()
	data, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	saved, _, err := decodeWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}

func TestPactSupportAndPrivateRadar(t *testing.T) {
	w, a := pactBattle(t)
	s := server{w: w}
	ally := &w.Players[3]
	original := ally.population()
	for id := 0; id < 4; id++ {
		v := s.view(id)
		if id != 3 && len(v.Alerts) > 0 || id == 3 && (len(v.Alerts) != 1 || !v.Alerts[0].Ready) {
			t.Fatal(id, "alert availability", v.Alerts)
		}
		if id == 3 && len(v.Alerts[0].Plan.Route) != 0 {
			t.Fatal("uncommitted aid leaked unseen waypoints")
		}
		if id != 2 && v.Peers[0].Incoming != nil {
			t.Fatal("leaked enemy march")
		}
	}
	if m := s.view(2).Peers[0].Incoming; m == nil || len(m.Route) != 0 || m.Force.count() != 0 {
		t.Fatalf("warning out of radar %v", m)
	}
	bad := a
	bad.ExpectedArrival++
	if _, err := w.command(ally, bad); err == nil {
		t.Fatal("accepted stale alert")
	}
	run(t, w, ally, a)
	if len(s.view(3).Alerts[0].Plan.Route) == 0 {
		t.Fatal("missing route after reinforcement order")
	}
	if _, err := w.command(ally, a); err == nil {
		t.Fatal("multiple donations")
	}
	if _, err := w.command(&w.Players[1], a); err == nil {
		t.Fatal("outsider assisted")
	}
	if ally.population() != original || ally.Guarding.count() != 4 || ally.AP != 5 {
		t.Fatal("unreserved aid")
	}
	if m := s.view(0).Me.March; m.Support != nil {
		t.Fatal("offense sees support")
	}
	if m := s.view(2).Peers[0].Incoming; m.Support == nil || len(m.Support.Route) > 0 || m.Support.Force.count() != 4 {
		t.Fatal("defender support info")
	}
	m := w.Players[0].March
	w.Players[2].Mech = m.Route[0]
	if m := s.view(2).Peers[0].Incoming; m.Force.count() != 12 || len(m.Route) == 0 {
		t.Fatal("no radar contact")
	}
	w = roundTripWorld(t, w)
	step(w, m.Arrive-w.War+10, true)
	w = roundTripWorld(t, w)
	s.w = w
	if s.view(3).Fights[0] == nil || s.view(1).Fights[0] != nil {
		t.Fatal("combat visibility")
	}
	step(w, Day, false)
	if w.Players[3].Guarding.count() != 4 || w.War != m.Arrive+10 {
		t.Fatal("restart unbound support or advanced war")
	}
	step(w, m.End-w.War, true)
	w = roundTripWorld(t, w)
	ally = &w.Players[3]
	if ally.population() != original || ally.Guarding.count() != 0 || ally.Totals.Assists != 1 || len(ally.Battles) != 1 || !ally.Battles[0].Assisted || ally.Battles[0].Troops.count() != 4 {
		t.Fatal("reinforcement settlement", ally.Guarding, ally.Battles)
	}
	step(w, 2*Hour, true)
	if ally.Troops.count() != original || ally.Repairing.count() != 0 {
		t.Fatal("repairs")
	}
}

func TestPactWithdrawOrCancel(t *testing.T) {
	for _, mid := range []bool{false, true} {
		w, a := pactBattle(t)
		p := &w.Players[3]
		troops := p.Troops
		run(t, w, p, a)
		exit := Action{Kind: "leavePact", Index: 2, ID: w.AlliedUntil}
		if _, err := w.command(p, exit); err == nil {
			t.Fatal("no confirmation")
		}
		exit.Confirm = true
		run(t, w, p, exit)
		if w.ally(3) >= 0 || p.Cooldown[2] != 6*Hour || w.Players[2].Cooldown[3] != 6*Hour || p.NoPactUntil != w.Time+Day || w.aidAlert(p, 0) == nil {
			t.Fatal("unsafe break")
		}
		attacker := &w.Players[0]
		if mid {
			step(w, attacker.March.Arrive-w.War+10, true)
			w.cancelAttack(attacker)
		} else {
			run(t, w, attacker, Action{Kind: "recall"})
		}
		if p.AP != 6 || p.Troops != troops || p.Guarding.count() != 0 || w.Players[2].Guarding.count() != 0 || p.Totals.Assists != 0 {
			t.Fatal("should return all troops and aid AP")
		}
		step(w, Hour, true)
		if w.ally(p.ID) != -1 {
			t.Fatal("rejoined too early")
		}
		step(w, Day, true)
		if w.ally(p.ID) != 2 {
			t.Fatal("did not reassess after consent cooldown")
		}
		roundTripWorld(t, w)
	}
}

func TestPactLateAndCorrupt(t *testing.T) {
	w, a := pactBattle(t)
	p := &w.Players[3]
	step(w, w.aidAlert(p, 0).Deadline+1, true)
	if _, err := w.command(p, a); err == nil || p.AP != 6 {
		t.Fatal("late support accepted")
	}
	w, a = pactBattle(t)
	run(t, w, &w.Players[3], a)
	m := w.Players[0].March
	m.Support.Route[0] = Point{-1, -1}
	if w.validate() == nil {
		t.Fatal("corrupt support route")
	}
	w, _ = pactBattle(t)
	w.Allies[1] = 55
	if w.validate() == nil {
		t.Fatal("invalid pact members")
	}
}

func TestPactNeedsPersistentGap(t *testing.T) {
	w := startWorld()
	for i := range w.Players {
		w.Players[i].Auto = [3]bool{}
	}
	for _, i := range []int{2, 3} {
		w.Players[i].Lv = [6]int{2, 2, 2, 2, 2, 2}
	}
	w.updateAlliance()
	step(w, Day-1, true)
	if w.ally(0) != -1 {
		t.Fatal("early pact")
	}
	// Exactly 75% is outside the catch-up window.
	w.Players[0].Lv = [6]int{2, 2, 2, 1, 1, 1}
	step(w, 1, true)
	if w.PactAt != 0 || w.ally(1) != -1 {
		t.Fatal("gap ceased")
	}
	w.Players[0].Lv = [6]int{2, 1, 1, 1, 1, 1}
	w.updateAlliance()
	// Swapping order within the same pair keeps the window.
	step(w, Hour+3, true)
	w.Players[1].Lv = [6]int{2, 2, 1, 1, 1, 1}
	step(w, Day-Hour-3, true)
	if w.ally(1) != 0 {
		t.Fatal("pair changed due to ordering")
	}
	w.Players[1].Lv = [6]int{2, 2, 2, 2, 2, 2}
	step(w, Day, true)
	if w.ally(1) != -1 || w.PactAt != 0 {
		t.Fatal("pact continued after recovery")
	}
}
