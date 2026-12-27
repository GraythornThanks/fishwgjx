package main

import (
	"reflect"
	"testing"
)

func meeting() *World {
	w := frontierWorld()
	for i := range w.Players {
		w.resume(i)
		p := &w.Players[i]
		p.Mech = Point{40, 40}
		p.reveal(p.Mech, 7)
	}
	return w
}

func challenge(enemy int, force Squad) Action {
	return Action{Kind: "duel", Item: "offer", Force: force, Tactic: guarded, Enemy: enemy, Confirm: true}
}
func answerDuel(d *Duel, force Squad) Action {
	return Action{Kind: "duel", Item: "accept", ID: d.ID, Enemy: d.Host, Force: force, Tactic: focusFire, Confirm: true}
}
func rejectOrder(t *testing.T, w *World, id int, a Action) {
	t.Helper()
	if _, err := w.command(&w.Players[id], a); err == nil {
		t.Fatalf("seat %d accepted invalid order %+v", id, a)
	}
}

func TestDuelRequiresProximityConsentAndAvailability(t *testing.T) {
	w := meeting()
	f := Squad{0, 1, 2, 1}
	offer := challenge(1, f)
	for _, a := range []Action{
		challenge(-1, f), challenge(4, f), challenge(0, f), challenge(1, Squad{1, 1, 2, 1}), challenge(1, Squad{-1}), challenge(1, Squad{0, 0, 0, 2}),
		{Kind: "duel", Item: "offer", Enemy: 1},
		{Kind: "duel", Item: "offer", Enemy: 1, Confirm: true, Tactic: 3},
	} {
		rejectOrder(t, w, 0, a)
	}
	a, b := &w.Players[0], &w.Players[1]
	w.leave(1)
	rejectOrder(t, w, 0, offer)
	w.resume(1)
	point := a.Mech
	a.Mech, b.Mech = a.Home, a.Home
	rejectOrder(t, w, 0, offer)
	a.Mech, b.Mech = point, point.add(5, 6)
	rejectOrder(t, w, 0, offer)
	b.Mech = point.add(3, 4)
	b.PilotRepair = w.Time + 1
	rejectOrder(t, w, 0, offer)
	step(w, 1, true)
	before := a.Troops
	s := server{w: w}
	if !s.view(0).Peers[1].CanInvite {
		t.Fatal("ready pair missing")
	}
	run(t, w, a, offer)
	d := w.Duels[0]
	pending := s.view(1).Duel
	if pending == nil || pending.Size != 4 || pending.Force != nil || pending.Tactic != nil || s.view(2).Duel != nil ||
		*s.view(0).Duel.Force != f || a.Troops != before || a.Guarding.count() != 0 || w.pilotAvailable(b) != nil {
		t.Fatal("premature disclosure or reservation")
	}
	roundTripWorld(t, w)
	rejectOrder(t, w, 2, challenge(1, f))
	rejectOrder(t, w, 1, challenge(2, f))
	rejectOrder(t, w, 0, challenge(3, f))
	accept := answerDuel(d, f)
	deny := accept
	deny.Confirm = false
	rejectOrder(t, w, 1, deny)
	deny = accept
	deny.ID++
	rejectOrder(t, w, 1, deny)
	deny = accept
	deny.Enemy = 2
	rejectOrder(t, w, 1, deny)
	rejectOrder(t, w, 3, accept)
	rejectOrder(t, w, 1, answerDuel(d, Squad{0, 1}))
	rejectOrder(t, w, 1, Action{Kind: "duel", Item: "withdraw", Enemy: 0, ID: d.ID})
	run(t, w, b, Action{Kind: "duel", Item: "decline", Enemy: 0, ID: d.ID})
	rejectOrder(t, w, 0, offer)
	rejectOrder(t, w, 1, accept)
	if s.view(0).Peers[1].InviteAt != inviteCooldown+1 || a.Mech != point || before != a.Troops || b.AP != 6 || a.AP != 6 || len(a.Battles) > 0 || a.Cooldown[1] != 0 {
		t.Fatal("decline changed progress")
	}
	step(w, inviteCooldown, true)
	run(t, w, a, offer)
	rejectOrder(t, w, 1, accept)
	run(t, w, a, Action{Kind: "duel", Item: "withdraw", ID: w.Duels[0].ID, Enemy: 1})
}
func TestPendingDuelBreaksCleanly(t *testing.T) {
	for _, why := range []string{"walk", "leave", "depart", "timeout", "redeploy"} {
		t.Run(why, func(t *testing.T) {
			w := meeting()
			p := &w.Players[0]
			run(t, w, p, challenge(1, Squad{2}))
			accept := answerDuel(w.Duels[0], Squad{2})
			switch why {
			case "walk":
				run(t, w, &w.Players[1], Action{Kind: "home"})
			case "leave":
				w.leave(0)
			case "depart":
				w.leave(1)
			case "timeout":
				step(w, inviteDuration-1, true)
				if w.Duels[0] == nil {
					t.Fatal("expired too early")
				}
				step(w, 1, true)
			case "redeploy":
				run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops})
			}
			if w.duelFor(0) != nil || w.duelFor(1) != nil {
				t.Fatal("stale invitation")
			}
			rejectOrder(t, w, 1, accept)
			roundTripWorld(t, w)
		})
	}
}
func TestDuelActiveOrdersOfflineRebootAndRepairs(t *testing.T) {
	w := meeting()
	f := Squad{0, 1, 2, 1}
	g := Squad{2, 0, 0, 0, 2}
	for _, id := range []int{0, 2} {
		p, q := &w.Players[id], &w.Players[id+1]
		p.Shield = Day
		run(t, w, p, challenge(q.ID, f))
		run(t, w, q, answerDuel(w.Duels[id], g))
		if p.Guarding != f || q.Guarding != g || p.population() != 12 || q.population() != 12 {
			t.Fatal("missing escort")
		}
	}
	s := server{w: w}
	if s.view(1).Duel.Fight.Trace != nil || s.view(1).Duel.Host != 0 || s.view(3).Duel.Host != 2 {
		t.Fatal("live duel leaked")
	}
	d := w.Duels[0]
	for _, a := range []Action{{Kind: "move", At: Point{39, 40}}, {Kind: "home"}, {Kind: "stop"}, {Kind: "duel", Item: "withdraw", ID: d.ID, Enemy: 1}, {Kind: "duel", Item: "tactic", ID: d.ID, Enemy: 1, Tactic: 3}} {
		rejectOrder(t, w, 0, a)
	}
	run(t, w, &w.Players[0], Action{Kind: "build", Item: "mine", At: w.Players[0].Veins[1]})
	run(t, w, &w.Players[1], Action{Kind: "duel", Item: "tactic", ID: d.ID, Enemy: 0, Tactic: guarded})
	run(t, w, &w.Players[0], Action{Kind: "duel", Item: "tactic", ID: d.ID, Enemy: 1, Tactic: balanced})
	step(w, duelInterval-1, true)
	if d.Fight.Round != 0 {
		t.Fatal("premature volley")
	}
	step(w, 1, true)
	if d.Fight.Round != 1 || d.Fight.Summary[1].Tactic != [2]int{balanced, guarded} {
		t.Fatal("tactics ignored")
	}
	w = roundTripWorld(t, w)
	for id := range w.Players {
		w.leave(id)
	}
	step(w, Day, false)
	if w.Duels[0].Fight.Round != 1 {
		t.Fatal("combat consumed during shutdown")
	}
	for w.duelFor(0) != nil || w.duelFor(2) != nil {
		step(w, duelInterval, true)
		if w.War > combatRounds*duelInterval {
			t.Fatal("stuck fight")
		}
	}
	w = roundTripWorld(t, w)
	for i := range w.Players {
		w.resume(i)
		p := &w.Players[i]
		if len(p.Battles) != 1 || p.Totals.PilotFights != 1 || p.Report == nil || p.Report.Changes.PilotFights != 1 {
			t.Fatal("missing report")
		}
		r := p.Battles[0]
		if r.Kind != "duel" || !r.Pilot || r.Enemy != i^1 || r.At != (Point{40, 40}) || r.Troops.count() != 4 || r.Damaged != p.Repairing ||
			p.Guarding.count() != 0 || p.population() != 12 || r.Loot != 0 || p.AP != 6 || p.Score != 0 || p.Totals.Victories+p.Totals.Defeats+p.Totals.Lost != 0 || i%2 == 0 && p.Shield != Day {
			t.Fatal("bad settlement", i, r)
		}
		if !r.Draw && !r.Won && (!r.PilotDown || p.Mech != p.hqExit() || p.PilotRepair != w.Time+300 || r.Damaged.count() != 4) {
			t.Fatal("missing defeat repairs")
		}
		if !reflect.DeepEqual(w.replay(i, r.ReplayID), w.replay(i^1, r.ReplayID)) {
			t.Fatal("inconsistent replay")
		}
	}
	step(w, 2*Hour, true)
	for _, p := range w.Players {
		if p.Troops != (Squad{2, 5, 2, 1, 2}) || w.pilotAvailable(&p) != nil {
			t.Fatal("permanent damage")
		}
	}
	roundTripWorld(t, w)
}
func TestDuelSimultaneousKnockoutAndCorruption(t *testing.T) {
	w := meeting()
	run(t, w, &w.Players[0], challenge(1, Squad{}))
	a := answerDuel(w.Duels[0], Squad{})
	a.Tactic = guarded
	run(t, w, &w.Players[1], a)
	for _, damage := range []func(*World){
		func(w *World) { w.Duels[0].Guest = 4 },
		func(w *World) { w.Duels[0].Fight.Units[1].Owner = 2 },
		func(w *World) { w.Duels[0].Fight.Units[1].Role = assault },
		func(w *World) { w.Duels[0].Start++ },
		func(w *World) { w.Duels[0].Fight.Trace = nil },
		func(w *World) { w.Players[0].PilotRepair = w.Time + 1 },
		func(w *World) { w.InviteAt[0][1] = 0 },
		func(w *World) { w.Players[1].Route = []Point{{40, 41}} },
	} {
		broken := roundTripWorld(t, w)
		damage(broken)
		if broken.validate() == nil {
			t.Fatal("accepted corrupt duel")
		}
	}
	step(w, combatRounds*duelInterval, true)
	for _, i := range []int{0, 1} {
		r := w.Players[i].Battles[0]
		if !r.Draw || r.Won || !r.PilotDown || r.Troops.count() != 0 || r.At != (Point{40, 40}) {
			t.Fatal("seat bias", r)
		}
	}
	roundTripWorld(t, w)
}
