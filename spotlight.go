package main

// The public signal is a waypoint, not a scouting result. Do not attach an
// owner, garrison, or inspection status to an undiscovered point.
type Spotlight struct {
	Point
	ID   int
	Name string
}

// Each season visits all four quadrants. Shifting the starting quadrant
// also changes which of its two stations is featured next season.
func spotlightID(week int) int {
	index := week - 1
	quadrant := (index + index/seasonWeeks) % 4
	return quadrant*6 + 3 + 3*(index%2)
}
func (w *World) spotlight(week int) Spotlight {
	s := w.site(spotlightID(week))
	return Spotlight{Point: s.Point, ID: s.ID, Name: s.Name}
}

// Count a complete hour once. This is a separate tie-breaker that never
// consumes a site's daily allowance or creates points, income or power.
func (w *World) creditSpotlight(end int) {
	from := end - Hour
	s := w.site(spotlightID(from/Week + 1))
	if s.Owner < 0 || s.HeldSince > from || w.Sessions[s.Owner] == "" {
		return
	}
	if p := &w.Players[s.Owner]; p.Joined <= from {
		p.FocusHours++
	}
}
