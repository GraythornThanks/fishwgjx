package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

// A real defeat, automatic repair and an outpost within range of a counterattack.
func counterattack(t *testing.T, w *World) Action {
	t.Helper()
	// A host with automation on can finish its second barracks level
	// before contact. Prepare a real counter to the larger reserve.
	raider := &w.Players[2]
	run(t, w, raider, Action{Kind: "enqueue", Lane: 2, Index: artillery})
	run(t, w, raider, Action{Kind: "enqueue", Lane: 2, Index: tank})
	action := extendFront(t, w)
	w.site(9).Owner = 1
	raider.reveal(w.site(9).Point, 6)
	run(t, w, raider, Action{Kind: "dispatch", ID: 9, Force: Squad{1, 5, 3, 2, 1}, Confirm: true})
	step(w, raider.March.End-w.War+2*Hour, true)
	p := &w.Players[1]
	if p.Totals.Lost != 1 || w.shieldUntil(p) != w.War+70*Hour || p.Troops.count() != 12 {
		t.Fatal("counterattack fixture", p.Totals.Lost, w.shieldUntil(p)-w.War, p.Troops)
	}
	return action
}

func TestInitiatingCombatRequiresConsentForCurrentShield(t *testing.T) {
	w := frontierWorld()
	a := counterattack(t, w)
	p := &w.Players[1]
	until := w.shieldUntil(p)
	reject := func(a Action) {
		t.Helper()
		before, _ := json.Marshal(w)
		if _, err := w.command(p, a); err == nil {
			t.Fatal("consent not checked", a)
		}
		after, _ := json.Marshal(w)
		if !bytes.Equal(before, after) {
			t.Fatal("invalid order mutated world")
		}
	}
	// The uninterrupted absence guard is independent of the clock shield.
	a.WaiveUntil = until
	reject(a)
	w.resume(p.ID)
	if !w.protected(p) || p.Report == nil || p.Report.Changes.Lost != 1 {
		t.Fatal("missing loss bulletin")
	}
	for _, wrong := range []int{0, p.Shield, until - 1, until + 1, -1} {
		a.WaiveUntil = wrong
		if !w.preview(p.ID, a).OK || w.shieldUntil(p) != until {
			t.Fatal("preview required or consumed consent")
		}
		reject(a)
	}
	a.WaiveUntil = until
	a.Confirm = false
	reject(a)
	a.Confirm = true
	// A scan moving or a failed approach must not release the protection.
	a.At.X++
	reject(a)
	a.At.X--
	run(t, w, p, a)
	if p.AP != 5 || w.protected(p) || p.Shield != 0 || p.LastRaid != 0 || p.Cooldown[0] != w.War+6*Hour {
		t.Fatal("attack remained immune or failed to set pair cooldown")
	}
	w = roundTripWorld(t, w)
	p = &w.Players[1]
	run(t, w, p, Action{Kind: "recall"})
	if w.protected(p) || p.AP != 5 {
		t.Fatal("recall restored terms")
	}
	a.WaiveUntil = 0
	reject(a)
}

func TestPeacefulActionsAndAidKeepProtection(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	w.resume(0)
	p.Shield = w.War + 6*Hour
	p.TruceAt = w.War + Day
	run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops, WaiveUntil: p.Shield})
	step(w, p.March.End-w.War, true)
	if !w.protected(p) || p.TruceAt != Day || p.Shield != 6*Hour {
		t.Fatal("camp waived truce")
	}
	step(w, 2*Hour, true)
	site := w.site(3)
	site.Owner = 2
	run(t, w, p, Action{Kind: "dispatch", ID: site.ID, Force: p.Troops, Confirm: true, WaiveUntil: p.Shield})
	if w.protected(p) || p.TruceAt != Day {
		t.Fatal("voluntary truce could be renewed immediately")
	}
	w, aid := pactBattle(t)
	helper := &w.Players[3]
	helper.LastRaid = w.War + 2*Day
	run(t, w, helper, aid)
	step(w, w.Players[0].March.End-w.War, true)
	if !w.protected(helper) || helper.Totals.Assists != 1 {
		t.Fatal("support lost protection")
	}
}

func TestShieldExpiresBetweenForecastAndDispatch(t *testing.T) {
	w := frontierWorld()
	a := counterattack(t, w)
	p := &w.Players[1]
	w.resume(p.ID)
	a.WaiveUntil = w.shieldUntil(p)
	if !w.preview(p.ID, a).OK {
		t.Fatal("protected preview blocked")
	}
	step(w, a.WaiveUntil-w.War, true)
	if _, err := w.command(p, a); err == nil || p.March != nil || p.AP != 6 || w.protected(p) {
		t.Fatal("expired waiver accepted")
	}
	a.WaiveUntil = 0
	run(t, w, p, a)
}
