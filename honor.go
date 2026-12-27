package main

// The hour ending exactly on a week boundary belongs to the outgoing week.
// Keep the original eight stations in alternating groups, independent of who
// discovered them and the order in which additional regions were unlocked.
func stationHonor(s Site, periodStart int) int {
	if s.Kind != "relay" {
		return 0
	}
	if s.Facility == "fort" {
		return 2
	}
	if s.ID <= 24 {
		local := s.ID % 6
		if local == 3 && periodStart/Week%2 == 0 || local == 0 && periodStart/Week%2 == 1 {
			return 2
		}
	}
	return 1
}

func (w *World) honorAt(p *Player, end int) int {
	since := end - Hour
	if w.Sessions[p.ID] == "" || p.Joined > since || p.Daily >= 24 {
		return 0
	}
	earned := 0
	for _, b := range p.Buildings {
		if b.Kind == "outpost" && b.HeldSince <= since {
			earned++
		}
	}
	for _, s := range w.Sites {
		if s.Owner == p.ID && s.HeldSince <= since {
			earned += stationHonor(s, since)
		}
	}
	return min(earned, 24-p.Daily)
}
