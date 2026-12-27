package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestPatrolLimitAndSafeChoices(t *testing.T) {
	for id := 0; id < 4; id++ {
		w := startWorld()
		p := &w.Players[id]
		for i := range p.Seen {
			p.Seen[i] = 1
		}
		run(t, w, p, Action{Kind: "patrol", Index: 1})
		step(w, 300, true)
		if p.March == nil || p.March.Target != id*6+2 || p.March.Enemy != -1 || p.Runs != 1 {
			t.Fatal("wrong nearby neutral target", id, p.March)
		}
		step(w, Day-301, true)
		if p.Bonus != 60 || p.Runs != 1 || p.Totals.Victories != 1 {
			t.Fatal("ran past daily cap", p.Totals)
		}
		run(t, w, p, Action{Kind: "patrol", Index: 3})
		step(w, Day, true)
		if p.Bonus != 144 || p.Runs != 3 || p.Totals.Victories != 4 {
			t.Fatal("3 daily runs", id, p.Bonus, p.Runs, p.Totals)
		}
		run(t, w, p, Action{Kind: "patrol", Index: 0})
		step(w, 2*Day, true)
		if p.March != nil || p.Runs != 0 || p.Totals.Victories != 4 || p.AutoPatrol {
			t.Fatal("disabled patrol attacked")
		}
		if _, err := w.command(p, Action{Kind: "patrol", Index: 4}); err == nil {
			t.Fatal("unbounded patrol")
		}
	}
}

func TestPatrolCannotSpendOnNoTarget(t *testing.T) {
	for _, scenario := range []string{"full", "weak", "cap", "hidden", "owned", "healing", "down"} {
		t.Run(scenario, func(t *testing.T) {
			w := startWorld()
			p := &w.Players[0]
			p.Auto = [3]bool{}
			p.AutoPatrol = true
			s := w.site(2)
			switch scenario {
			case "full":
				p.Metal = Capacity
			case "weak":
				p.Troops = Squad{1}
			case "cap":
				p.Bonus = 144
			case "hidden":
				p.Seen[s.idx()] = 0
			case "owned":
				s.Owner = 2
			case "healing":
				s.Ready = Day
			}
			step(w, Hour, scenario != "down")
			if p.AP != 6 || p.Runs != 0 || p.March != nil || w.Players[2].LastRaid != 0 {
				t.Fatal("spent on invalid patrol")
			}
		})
	}
}

func TestOneShotSearch(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	site := w.site(1)
	if _, err := w.command(p, Action{Kind: "explore", Enable: true, ID: 7}); err == nil {
		t.Fatal("accepted unseen target")
	}
	a := Action{Kind: "explore", Enable: true, ID: site.ID}
	run(t, w, p, a)
	w.walk()
	run(t, w, p, Action{Kind: "stop"})
	if w.walk() || p.SearchTarget != 0 || p.Discoveries != 0 {
		t.Fatal("stop did not cancel the mission")
	}
	run(t, w, p, a)
	w.walk()
	run(t, w, p, Action{Kind: "move", At: p.Home.add(0, 1)})
	if p.SearchTarget != 0 {
		t.Fatal("manual reroute did not override the mission")
	}
	run(t, w, p, a)
	for i := range w.Keys {
		w.Keys[i] = randomCode(5)
	}
	data, _ := json.Marshal(w)
	w, _, err := decodeWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	p = &w.Players[0]
	w.leave(0)
	for range N * N {
		if !w.walk() {
			break
		}
	}
	w.resume(0)
	if p.Discoveries != 1 || p.SearchTarget != 0 || p.Metal != 2520 || !w.site(1).Inspected[0] || w.site(1).Inspected[1] || p.Report == nil || p.Report.Changes.Discoveries != 1 {
		t.Fatal("not exactly one search after reboot")
	}
	if _, err := w.command(p, a); err == nil || p.Metal != 2520 {
		t.Fatal("double exploration")
	}
	s := w.site(4)
	run(t, w, p, Action{Kind: "explore", Enable: true, ID: s.ID})
	p.Metal = Capacity
	for range N * N {
		if !w.walk() {
			break
		}
	}
	if p.SearchTarget != 0 || s.Inspected[0] || p.Discoveries != 1 {
		t.Fatal("consumed a zero-reward ruin")
	}
	run(t, w, p, Action{Kind: "salvage", ID: s.ID, Confirm: true})
	if p.Metal != Capacity || p.Discoveries != 2 {
		t.Fatal("manual exploration at cap")
	}
}

func TestReorderAndSteward(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	p.Auto = [3]bool{}
	p.Metal = 0
	for _, i := range []int{0, 3, 1} {
		run(t, w, p, Action{Kind: "enqueue", Lane: 2, Index: i})
	}
	run(t, w, p, Action{Kind: "prioritize", Lane: 2, Index: 1, ID: 4})
	if !reflect.DeepEqual(p.Queues[2], []int{3, 0, 1}) {
		t.Fatal("bad queue order", p.Queues[2])
	}
	if _, err := w.command(p, Action{Kind: "cancel", Lane: 2, Index: 1, ID: 4}); err == nil {
		t.Fatal("stale queue edit accepted")
	}
	step(w, Hour, false)
	if p.Jobs[2] != nil || p.Metal != 100 {
		t.Fatal("skipped expensive manual task")
	}
	run(t, w, p, Action{Kind: "cancel", Lane: 2, Index: 0, ID: 4})
	if p.Jobs[2] == nil || p.Jobs[2].Index != 0 || p.Metal != 75 {
		t.Fatal("next order did not start")
	}
	run(t, w, p, Action{Kind: "enqueue", Lane: 0, Index: 1})
	run(t, w, p, Action{Kind: "enqueue", Lane: 0, Index: 0})
	if _, err := w.command(p, Action{Kind: "prioritize", Lane: 0, Index: 1, ID: 2}); err == nil {
		t.Fatal("HQ prerequisite deadlock")
	}
}

func TestAutoReplacementCountsAwayUnits(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	p.TrainGoal = p.Troops
	p.Auto = [3]bool{false, false, true}
	run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops})
	step(w, 300, true)
	if p.Totals.Spent[2] != 0 || w.autoChoice(p, 2) != -1 {
		t.Fatal("wrong replacement while repairing")
	}
	step(w, 2*Hour, true)
	if p.population() != 12 || p.Totals.Spent[2] != 0 || w.laneStatus(p, 2) != "已达到补兵目标" {
		t.Fatal("over-trained army")
	}
}

func TestStewardReservesManualBudget(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	p.Metal = 320
	p.Reserve = 0
	p.AutoAt = 0
	// A queued tank must have enough funds after the current scout completes.
	run(t, w, p, Action{Kind: "enqueue", Lane: 2, Index: 0})
	run(t, w, p, Action{Kind: "enqueue", Lane: 2, Index: 2})
	p.Metal = 310
	w.processJobs(p, true)
	if p.Jobs[0] != nil {
		t.Fatal("steward spent the queued budget")
	}
	step(w, 30, false)
	if p.Jobs[2] == nil || p.Jobs[2].Index != 2 || p.Totals.Spent[2] != 115 {
		t.Fatal("queued tank did not train")
	}
}
