package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The first three entries identify attackers in server acceptance order,
// the last one the holder. Use real paths, declarations and 600s warnings.
func coArrival(t *testing.T, w *World, order [4]int, forces [3]Squad) {
	t.Helper()
	d := &w.Players[order[3]]
	for k, id := range order[:3] {
		s := w.site(3 + 3*k)
		s.Owner = d.ID
		d.reveal(s.Point, 8)
		p := &w.Players[id]
		p.reveal(s.Point, 8)
		force := forces[k]
		if force.count() == 0 {
			force = p.Troops
		}
		run(t, w, p, Action{Kind: "dispatch", ID: s.ID, Force: force, Confirm: true})
		if p.March.Arrive != 600 || p.March.LaunchOrder != k {
			t.Fatal("expected co-arrival", order, k, p.March.Arrive)
		}
		if (&server{w: w}).view(id).Me.March.LaunchOrder != 0 {
			t.Fatal("other attackers revealed")
		}
	}
}
func committedGuards(w *World, order [4]int) (sizes [3]int) {
	for k, id := range order[:3] {
		for _, u := range w.Fights[id].Units {
			if u.Owner == order[3] {
				sizes[k]++
			}
		}
	}
	return sizes
}

func TestSimultaneousFronts(t *testing.T) {
	count := 0
	for a := range 4 {
		for b := range 4 {
			for c := range 4 {
				if a == b || a == c || b == c {
					continue
				}
				order := [4]int{a, b, c, 6 - a - b - c}
				w := frontierWorld()
				coArrival(t, w, order, [3]Squad{})
				step(w, 599, true)
				original := roundTripWorld(t, w)
				step(original, 91, true)
				w = roundTripWorld(t, w)
				step(w, 1, true)
				guards := committedGuards(w, order)
				if guards != [3]int{4, 4, 4} {
					t.Fatalf("guards for %v were %v", order, guards)
				}
				step(w, 51, true)
				w = roundTripWorld(t, w)
				for range 39 {
					step(w, 1, true)
				}
				if !reflect.DeepEqual(w, original) {
					t.Fatal("settlement changed after save, restore and small ticks", order)
				}
				d := &w.Players[order[3]]
				owned := [3]int{w.site(3).Owner, w.site(6).Owner, w.site(9).Owner}
				if owned != [3]int{a, d.ID, d.ID} || d.Totals.Lost != 1 || len(d.Battles) != 1 || !w.protected(d) || d.Guarding.count() != 0 {
					t.Fatal("seat-dependent result", order, guards, owned, d.Totals.Lost)
				}
				for _, id := range order[:3] {
					p := &w.Players[id]
					if p.March != nil || p.population() != 12 || w.Fights[id] != nil || (id == a && (p.AP != 5 || len(p.Battles) != 1)) || (id != a && (p.AP != 6 || p.Troops.count() != 12 || len(p.Battles) != 0)) {
						t.Fatal("unsettled units or AP", order, id, p.AP)
					}
				}
				step(w, 2*Hour, true)
				if err := w.validate(); err != nil {
					t.Fatal(err)
				}
				for id := range 4 {
					if w.Players[id].Troops.count() != 12 {
						t.Fatal("unit conservation", order, id)
					}
				}
				count++
			}
		}
	}
	t.Logf("%d permutations, 4+4+4 guards, one loss, two canceled sorties, three save round trips per run", count)
}
func TestUnevenFronts(t *testing.T) {
	order := [4]int{2, 1, 0, 3}
	for _, trial := range []struct {
		force    [3]Squad
		expected [3]int
	}{
		{[3]Squad{{1}, {2, 4}, {}}, [3]int{1, 4, 7}},
		{[3]Squad{{1}, {1}, {}}, [3]int{3, 2, 7}},
		{[3]Squad{{1}, {1}, {1}}, [3]int{4, 4, 4}},
	} {
		w := frontierWorld()
		coArrival(t, w, order, trial.force)
		step(w, 600, true)
		sizes := committedGuards(w, order)
		if sizes != trial.expected {
			t.Errorf("%v: guards %v want %v", trial.force, sizes, trial.expected)
		}
		t.Logf("incoming %d/%d/%d, guards %v", w.Players[2].March.Force.count(), w.Players[1].March.Force.count(), w.Players[0].March.Force.count(), sizes)
		step(w, 90, true)
		if trial.force[2].count() == 0 && w.site(9).Owner != 0 {
			t.Fatal("failed feint defeated a real assault")
		}
		if trial.force[2].count() == 1 && w.Players[3].Totals.Defended != 3 {
			t.Fatal("unsuccessful assault canceled another defense")
		}
		if err := w.validate(); err != nil {
			t.Fatal(err)
		}
	}
}
func TestMigratingConcurrentSorties(t *testing.T) {
	w := frontierWorld()
	order := [4]int{2, 0, 1, 3}
	coArrival(t, w, order, [3]Squad{})
	step(w, 240, true)
	w.Version = 13
	for _, id := range order[:3] {
		w.Players[id].March.LaunchOrder = 0
	}
	data, _ := json.Marshal(w)
	next, was, err := decodeWorld(data)
	if err != nil || was != 13 {
		t.Fatal(was, err)
	}
	step(next, 450, true)
	if next.site(3).Owner != 2 || next.Players[3].Totals.Lost != 1 {
		t.Fatal("legacy stable priority")
	}
	w.Players[0].March.LaunchOrder = 3
	if w.validate() == nil {
		t.Fatal("bad launch order accepted")
	}
}
