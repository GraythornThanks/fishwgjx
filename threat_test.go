package main

import "testing"

// This formation wins at world level 2 and loses at 3 with identical tactics.
// Its march crosses the last second before the world unlocks its next tier.
func TestNeutralLevelEdge(t *testing.T) {
	for _, auto := range []bool{false, true} {
		for _, downtime := range []bool{false, true} {
			w := recordWorld(t)
			step(w, 8*Day-1, false)
			if w.Level != 2 {
				t.Fatal("unexpected initial level", w.Level)
			}
			p := &w.Players[0]
			p.Metal = 500
			a := Action{Kind: "dispatch", ID: 2, Force: Squad{0, 4, 2, 1, 1}, Tactic: balanced}
			plan := w.preview(0, a)
			if !plan.OK || !plan.Forecast.Won {
				t.Fatal("fixture must win against initial defenders", plan.Reason)
			}
			if auto {
				run(t, w, p, Action{Kind: "formation", Lane: 0, Force: a.Force, Tactic: a.Tactic, Enable: true})
				run(t, w, p, Action{Kind: "patrol", Index: 1})
				w.patrol(p)
			} else {
				run(t, w, p, a)
			}
			if p.March == nil || p.March.Tactic != a.Tactic || p.March.Target != 2 || p.March.Force != a.Force {
				t.Fatal("no matching accepted march", p.March)
			}
			p.AutoPatrol = false
			if downtime {
				step(w, 9*Day, false)
			} else {
				step(w, 1, true)
			}
			if w.Level <= 2 || p.March == nil {
				t.Fatal("advance or pause")
			}
			w = roundTripWorld(t, w)
			p = &w.Players[0]
			step(w, p.March.End-w.War, true)
			if len(p.Battles) != 1 || !p.Battles[0].Won {
				t.Errorf("forecast reversed: auto=%t downtime=%t newLevel=%d", auto, downtime, w.Level)
			}
		}
	}
}
func TestNeutralThreatReplayAndStalePreview(t *testing.T) {
	for _, id := range []int{2, 3, 6} {
		w := recordWorld(t)
		step(w, 8*Day-1, false)
		p := &w.Players[0]
		s := w.site(id)
		s.Infested = id == 6
		p.reveal(s.Point, 1)
		a := Action{Kind: "dispatch", ID: id, Force: p.Troops}
		old := w.preview(0, a)
		if !old.OK || old.March.Threat != 2 {
			t.Fatal("forecast", old.Reason)
		}
		a.ExpectedThreat = old.March.Threat
		step(w, 1, false)
		if _, err := w.command(p, a); err == nil || p.AP != 6 || p.March != nil {
			t.Fatal("charged a stale defender level", id, w.Level)
		}
		a.ExpectedThreat = w.Level
		run(t, w, p, a)
		eta := p.March.End
		w.Version = 17
		p.March.Threat = 0
		w = roundTripWorld(t, w)
		m := w.Players[0].March
		if m.Threat != 3 || m.End != eta {
			t.Fatal("old active order migration", m)
		}
		for _, bad := range []int{-1, 0, 1, 4, 9} {
			m.Threat = bad
			if w.validate() == nil {
				t.Fatal("invalid tier", bad)
			}
		}
	}
}
func TestNeutralInitialLineupsHoldForecastThroughUnlock(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	// Enumerate all nonempty selections of the actual opening roster.
	total := 1
	for _, n := range p.Troops {
		total *= n + 1
	}
	wins := 0
	for choice := 1; choice < total; choice++ {
		var force Squad
		left := choice
		for i, n := range p.Troops {
			force[i] = left % (n + 1)
			left /= n + 1
		}
		for order := range 3 {
			w.Level = 2
			m := &March{Kind: "camp", Enemy: -1, Target: 2, Threat: w.Level, Force: force, Tactic: order}
			old := *w.forecast(p, m)
			if old.Won {
				wins++
			}
			w.Level = 3
			if current := *w.forecast(p, m); current != old {
				t.Fatal("world level alone changed accepted forecast", force, order)
			}
		}
	}
	if wins == 0 {
		t.Fatal("no suitable patrol formation")
	}
	t.Logf("%d unchanged forecasts including %d victories", 3*(total-1), wins)
}
