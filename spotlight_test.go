package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestSpotlightRotationAndFog(t *testing.T) {
	w := recordWorld(t)
	for i, want := range []int{3, 12, 15, 24, 9, 18, 21, 6, 15, 24, 3, 12, 21, 6, 9, 18} {
		for _, week := range []int{i + 1, i + 17} {
			s := w.spotlight(week)
			if s.ID != want || stationHonor(*w.site(want), (week-1)*Week) != 2 {
				t.Fatal("rotation or doubled station", week, s)
			}
		}
	}
	w.site(3).Owner = 0
	w.site(3).Inspected[0] = true
	scout := &w.Players[2]
	seen := bytes.Clone(scout.Seen)
	v := (&server{w: w, speed: 1}).view(scout.ID)
	a := v.Spotlight
	if a.ID != 3 || a.Point != w.site(3).Point || a.Name != w.site(3).Name || seen[a.idx()] != 0 || !bytes.Equal(scout.Seen, seen) || len(v.Peers[0].Buildings) != 0 {
		t.Fatal("signal must not grant sight")
	}
	for _, s := range v.Sites {
		if s.ID == a.ID {
			t.Fatal("unexplored point returned", s)
		}
	}
	data, _ := json.Marshal(a)
	fields := map[string]any{}
	if json.Unmarshal(data, &fields) != nil || len(fields) != 4 {
		t.Fatal("unexpected public information", string(data))
	}
	run(t, w, scout, Action{Kind: "explore", At: a.Point})
	step(w, Hour, true)
	v = (&server{w: w, speed: 1}).view(scout.ID)
	for _, s := range v.Sites {
		if s.ID == a.ID && s.Owner == 0 && s.Inspected == [4]bool{} {
			return
		}
	}
	t.Fatal("exploration failed to identify the owner")
}

func TestSpotlightCompleteHoursAndLimits(t *testing.T) {
	w := recordWorld(t)
	p := &w.Players[0]
	step(w, 1, false)
	w.site(3).HeldSince = w.Time
	w.site(3).Owner = p.ID
	w.site(6).Owner = p.ID
	w.site(6).HeldSince = w.Time
	step(w, Hour-1, true)
	if p.FocusHours != 0 || p.Score != 0 {
		t.Fatal("partial hour")
	}
	step(w, 8*Hour, false)
	if p.FocusHours != 8 || p.Score != 24 || p.Daily != 24 {
		t.Fatal("saturated allowance", p.Score, p.FocusHours)
	}
	before, rate := p.Metal, w.rate(p)
	step(w, 2*Hour, true)
	if p.FocusHours != 10 || p.Score != 24 || p.Daily != 24 || p.Metal-before != 2*rate {
		t.Fatal("full allowance should not stop the clock or grant production", p.Metal-before, rate)
	}
	w = roundTripWorld(t, w)
	w.site(3).Owner = 1
	w.site(3).HeldSince = w.Time
	w.Players[1].Joined = w.Time + 1
	step(w, 2*Hour, false)
	if w.Players[1].FocusHours != 1 || w.Players[0].FocusHours != 10 {
		t.Fatal("nonmember or previous owner credited")
	}
	w.Accounts[1] = account{}
	step(w, Hour, false)
	if w.Players[1].FocusHours != 1 {
		t.Fatal("unclaimed seat credited")
	}
}

func TestSpotlightRankAndBoundary(t *testing.T) {
	b := Board{Rows: []Standing{{ID: 2, Honor: 31, FocusHours: 19}, {ID: 1, Honor: 31, FocusHours: 19}, {ID: 0, Honor: 32}, {ID: 3, FocusHours: 20}}}
	b.rank()
	for i, rank := range []int{1, 2, 2, 0} {
		if b.Rows[i].ID != i || b.Rows[i].Rank != rank {
			t.Fatal("tie, zero or higher honor", b)
		}
	}
	w := recordWorld(t)
	w.site(3).Owner = 0
	w.site(12).Owner = 1
	step(w, Week, false)
	if w.Archive.Weeks[0].Spotlight.ID != 3 || w.Players[0].FocusHours != 0 || w.Archive.Weeks[0].Rows[0].FocusHours != 168 {
		t.Fatal("last hour misassigned")
	}
	step(w, Hour, false)
	v := w.records(1)
	if v.CurrentWeek.Spotlight.ID != 12 || v.CurrentWeek.Rows[0].FocusHours != 1 || v.CurrentWeek.Rows[0].ID != 1 || v.CurrentSeason.Spotlight != nil || boardSeat(t, v.CurrentSeason, 0).FocusHours != 168 {
		t.Fatal("new focus or season", v.CurrentWeek)
	}
	step(w, 3*Week-Hour, false)
	w = roundTripWorld(t, w)
	for _, id := range []int{0, 1} {
		a := boardSeat(t, w.Archive.Seasons[0], id)
		if a.FocusHours != 168 || a.Rank != 1 {
			t.Fatal("season totals", a)
		}
	}
}

func TestSpotlightValidationAndUpgrade(t *testing.T) {
	w := recordWorld(t)
	w.site(12).Owner = 1
	step(w, Week+Hour, true)
	w.Version = 15
	w.Players[1].FocusHours = 0
	w.Archive.Weeks[0].Spotlight = nil
	data, _ := json.Marshal(w)
	v, old, err := decodeWorld(data)
	if err != nil || old != 15 || v.Players[1].FocusHours != 0 || v.Archive.Weeks[0].Spotlight != nil {
		t.Fatal("migration invented hours", old, err)
	}
	step(v, Hour, true)
	if v.Players[1].FocusHours != 1 {
		t.Fatal("not counting new hours")
	}
	v.Players[0].FocusHours = 2
	if v.validate() == nil {
		t.Fatal("credited more hours than elapsed")
	}
	v.Players[0].FocusHours = 0
	bogus := v.spotlight(2)
	v.Archive.Weeks[0].Spotlight = &bogus
	if v.validate() == nil {
		t.Fatal("wrong archive waypoint")
	}
	bogus = v.spotlight(1)
	v.Archive.Weeks[0].Rows[0].FocusHours = 167
	v.Archive.Weeks[0].Rows[1].FocusHours = 2
	if v.validate() == nil {
		t.Fatal("overlapping archived hours")
	}
}
