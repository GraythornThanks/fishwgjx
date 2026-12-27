package main

// Gather only this seat's active sources, once per view or path search.
// Keep no cache between commands: outposts change hands, scans expire and
// mechs cross a portal without necessarily advancing the world clock.
type visionZone struct {
	Point
	Area, Radius int
	Square       bool `json:",omitempty"`
}
type coverage []visionZone

func (w *World) sight(p *Player) coverage {
	zones := make(coverage, 0, 8)
	add := func(pt Point, r int, square bool) {
		zones = append(zones, visionZone{pt, pt.area(), r, square})
	}
	add(p.Home, 13, false)
	add(p.Mech, 7, false)
	if p.ScanUntil > w.War {
		add(p.Scan, 10, false)
	}
	for _, b := range p.Buildings {
		switch b.Kind {
		case "outpost":
			add(b.Point, outpostRadius, true)
		case "radar":
			add(b.Point, radarRadius, true)
		}
	}
	for i := range w.Sites {
		s := &w.Sites[i]
		if s.Inspected[p.ID] && s.ruinFeature() == "sensor" {
			add(s.Point, 6, false)
		}
		if s.Owner == p.ID && s.Facility == "array" {
			add(s.Point, 13, false)
		}
	}
	return zones
}
func (zones coverage) sees(at Point) bool {
	area := at.area()
	for _, z := range zones {
		if area != z.Area {
			continue
		}
		if z.Square {
			if dist(z.Point, at) <= z.Radius {
				return true
			}
		} else if withinRadius(z.Point, at, z.Radius) {
			return true
		}
	}
	return false
}
func (w *World) sees(p *Player, at Point) bool { return w.sight(p).sees(at) }

// A paid order reveals the unit's own itinerary. A hidden tower gives
// away its position only when it opens fire. Renumber any visible hits
// against this view, without rewriting combat or the persisted march.
func (m *March) scoutingReport(sight coverage) *March {
	report := *m
	report.Support = nil
	report.LaunchOrder = 0
	report.Resist = 0
	report.Batteries, report.Hits = nil, nil
	var fired [2]bool
	for _, hit := range m.Hits {
		fired[hit.Battery] = true
	}
	var index [2]int
	for i, b := range m.Batteries {
		if fired[i] || sight.sees(b.Point) {
			index[i] = len(report.Batteries)
			report.Batteries = append(report.Batteries, b)
		}
	}
	for _, hit := range m.Hits {
		hit.Battery = index[hit.Battery]
		report.Hits = append(report.Hits, hit)
	}
	return &report
}
