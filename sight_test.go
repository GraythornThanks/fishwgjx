package main

import "testing"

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
			zones := w.sight(p)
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
