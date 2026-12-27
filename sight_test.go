package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

// Independent tile-by-tile reference for the original visibility rules.
func seesTile(w *World, p *Player, at Point) bool {
	if withinRadius(p.Home, at, 13) || p.Mech.area() == at.area() && withinRadius(p.Mech, at, 7) {
		return true
	}
	for _, b := range p.Buildings {
		if b.Point.area() == at.area() && (b.Kind == "outpost" && dist(at, b.Point) <= 6 || b.Kind == "radar" && dist(at, b.Point) <= 10) {
			return true
		}
	}
	if p.ScanUntil > w.War && p.Scan.area() == at.area() && withinRadius(p.Scan, at, 10) {
		return true
	}
	for i := range w.Sites {
		s := &w.Sites[i]
		if s.Area != at.area() {
			continue
		}
		if s.Inspected[p.ID] && s.ruinFeature() == "sensor" && withinRadius(s.Point, at, 6) {
			return true
		}
		if s.Owner == p.ID && s.Facility == "array" && withinRadius(s.Point, at, 13) {
			return true
		}
	}
	return false
}

func TestPrivateSightAcrossCharts(t *testing.T) {
	w := frontierWorld()
	w.Level = 8
	w.chart(8)
	for i := range w.Players {
		p := &w.Players[i]
		p.Mech = islands[2+i].pad(i)
		p.Buildings = append(p.Buildings, Building{Kind: "radar", Point: islands[2].Origin.add(28, 9+i*4)}, Building{Kind: "outpost", Point: Point{26 + i*5, 41}})
		p.Scan = islands[4].corner(i, 4)
		p.ScanUntil = w.War + 1
		w.site(26 + i).Owner = i
		for k := range w.Sites {
			s := &w.Sites[k]
			s.Inspected[i] = (s.ID+i)%3 == 0
		}
	}
	for phase := range 2 {
		for i := range w.Players {
			p := &w.Players[i]
			s := server{w: w, speed: 1}
			wire, err := json.Marshal(s.view(i))
			if err != nil {
				t.Fatal(err)
			}
			var view struct{ Sight coverage }
			if err := json.Unmarshal(wire, &view); err != nil {
				t.Fatal(err)
			}
			zones := view.Sight
			for k := range N * N {
				pt := atIndex(k)
				if zones.sees(pt) != seesTile(w, p, pt) {
					t.Fatalf("visibility mismatch seat %d phase %d point %v", i, phase, pt)
				}
			}
			if zones.sees(islands[3].Origin.add(2, 9+i*4)) && p.Mech.area() != 4 {
				t.Fatalf("radar crossed sea for %d", i)
			}
		}
		w.War++
		for i := range w.Players {
			w.site(26 + i).Owner = -1
			w.Players[i].Mech = w.Players[i].Home
		}
	}
}

func TestRadarCoverageOnBuildMoveAndMigration(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	origin := p.Home.add(-3, -3)
	corner := origin.add(-radarRadius, -radarRadius)
	other := bytes.Clone(w.Players[1].Seen)
	a := Action{Kind: "build", Item: "radar", At: origin}
	if !w.preview(0, a).OK || p.Seen[corner.idx()] != 0 || w.sees(p, corner) {
		t.Fatal("preview changed exploration")
	}
	run(t, w, p, a)
	if p.Seen[corner.idx()] == 0 || !w.sees(p, corner) || p.Seen[origin.add(-11, -10).idx()] != 0 {
		t.Fatal("square radar was not surveyed exactly")
	}
	if !bytes.Equal(other, w.Players[1].Seen) {
		t.Fatal("shared a private survey")
	}
	// Old versions only painted the circular portion.
	p.Seen[corner.idx()] = 0
	w.Version = 20
	raw, _ := json.Marshal(w)
	loaded, version, err := decodeWorld(raw)
	if err != nil || version != 20 || loaded.Version != saveVersion || loaded.Players[0].Seen[corner.idx()] == 0 || !bytes.Equal(other, loaded.Players[1].Seen) {
		t.Fatalf("radar migration: %v", err)
	}
	w = loaded
	p = &w.Players[0]
	end := p.Home.add(3, -3)
	id := w.Next
	next := end.add(10, -10)
	if p.Seen[next.idx()] != 0 {
		t.Fatal("fixture already known")
	}
	run(t, w, p, Action{Kind: "relocate", ID: id, At: end})
	if p.Seen[next.idx()] == 0 || !w.sees(p, next) || p.Seen[corner.idx()] == 0 || w.sees(p, corner) {
		t.Fatal("moving a radar must change current sight, preserve memory and map new corners")
	}
	run(t, w, p, Action{Kind: "remove", ID: id})
	if w.sees(p, next) || p.Seen[next.idx()] == 0 {
		t.Fatal("removed radar continued observing or forgot survey")
	}
	coast := islands[2].Origin.add(29, 7)
	p.revealRadar(coast)
	if p.Seen[coast.add(3, 0).idx()] != 0 || p.Seen[coast.add(-10, 10).idx()] == 0 {
		t.Fatal("survey clipped to wrong island")
	}
}
