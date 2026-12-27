package main

import (
	"encoding/json"
	"testing"
)

// Identical duration and no active input. Points should reflect defended
// strategic ground, not how many empty outpost shells fit on the coast.
func TestHoldingPortfolio(t *testing.T) {
	for _, test := range []struct {
		name  string
		posts int
		sites []int
		want  int
	}{
		{"single outpost", 1, nil, 8},
		{"three outposts", 3, nil, 8},
		{"ordinary", 0, []int{6}, 8},
		{"weekly", 0, []int{3}, 16},
		{"outpost and weekly", 1, []int{3}, 24},
		{"two regular", 0, []int{6, 12}, 16},
		{"three regular", 0, []int{6, 12, 18}, 24},
		{"overextended", 3, []int{3, 6, 9, 12, 18}, 24},
	} {
		w := frontierWorld()
		p := &w.Players[0]
		for i := range test.posts {
			w.build(p, "outpost", []Point{{33, 20}, {34, 5}, {11, 36}}[i], 0, 0)
		}
		for _, id := range test.sites {
			w.site(id).Owner = 0
		}
		step(w, Day, true)
		t.Logf("%-21s day 1 honor %d", test.name, p.Score)
		if p.Score != test.want {
			t.Errorf("%s: got %d want %d", test.name, p.Score, test.want)
		}
		if p.Daily != 0 {
			t.Fatal("daily reset")
		}
		step(w, Week-Day, false)
		if w.Archive.Weeks[0].Rows[0].Honor != test.want*7 {
			t.Errorf("%s weekly score %d", test.name, w.Archive.Weeks[0].Rows[0].Honor)
		}
	}
}

func TestHonorSourceAccounting(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	w.site(3).Owner = 0
	step(w, 7*Hour, true)
	for range 10 {
		if w.honorAt(p, 8*Hour) != 2 || p.HonorToday.Points[3] != 14 {
			t.Fatal("forecast consumed a source")
		}
	}
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	step(w, Hour, true)
	if p.Daily != 16 || w.honorAt(p, 9*Hour) != 0 {
		t.Fatal("weekly station scored after 8 hours")
	}
	site := w.site(3)
	site.Owner, site.HeldSince = 1, w.Time
	step(w, 2*Hour, true)
	if w.Players[1].Daily != 4 {
		t.Fatal("points shared across seats")
	}
	site.Owner, site.HeldSince = 0, w.Time
	step(w, Hour, true)
	if p.Daily != 16 {
		t.Fatal("retake refreshed daily points")
	}
	w.site(6).Owner = 0
	w.site(6).HeldSince = w.Time
	step(w, 4*Hour, true)
	if p.Daily != 20 || p.HonorToday.Points[6] != 4 {
		t.Fatal("ordinary station did not score")
	}
	step(w, Day-w.Time, false)
	if p.Daily != 0 || p.HonorToday != (HonorSources{}) || p.Score != 24 {
		t.Fatal("daily sources not reset")
	}
	step(w, Hour, true)
	if p.Daily != 3 || p.Score != 27 {
		t.Fatal("new day")
	}
	p.HonorToday.Points[6]++
	if w.validate() == nil {
		t.Fatal("tampered control points accepted")
	}
}

func TestHonorBeforeSourceMigration(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	w.Version = 11
	w.Time = 12 * Hour
	w.site(3).Owner = 0
	p.Daily = 23
	p.Score = 23
	p.Totals.Honor = 23
	raw, _ := json.Marshal(w)
	next, version, err := decodeWorld(raw)
	if version != 11 || err != nil {
		t.Fatal(version, err)
	}
	p = &next.Players[0]
	if p.Daily != 23 || p.HonorToday.Prior != 23 || next.honorAt(p, 13*Hour) != 1 {
		t.Fatal("old daily total was reset")
	}
	step(next, 12*Hour, false)
	if p.Score != 24 || p.HonorToday != (HonorSources{}) {
		t.Fatal("old day's cap or clear")
	}
	step(next, Day, true)
	if p.Score != 40 {
		t.Fatal("new sources after migration", p.Score)
	}
}
