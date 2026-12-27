package main

// Gather only this seat's active sources, once per view or path search.
// Keep no cache between commands: outposts change hands, scans expire and
// mechs cross a portal without necessarily advancing the world clock.
type visionZone struct {
	center       Point
	area, radius int
	square       bool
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
			add(b.Point, 6, true)
		case "radar":
			add(b.Point, 10, true)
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
		if area != z.area {
			continue
		}
		if z.square {
			if dist(z.center, at) <= z.radius {
				return true
			}
		} else if withinRadius(z.center, at, z.radius) {
			return true
		}
	}
	return false
}
func (w *World) sees(p *Player, at Point) bool { return w.sight(p).sees(at) }
