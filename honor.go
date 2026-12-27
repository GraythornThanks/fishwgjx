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

const honorHours = 8
const dailyHonorLimit = 24

// Index zero groups all player-built outposts. Each strategic site has a
// stable ID. Losing and retaking it must not reset this seat's daily credit.
type HonorSources struct {
	Prior  int `json:",omitempty"`
	Points [1 + oldSites + len(islands)*islandSites]uint8
}

func (book HonorSources) valid(p *Player, w *World) bool {
	if !between(book.Prior, 0, dailyHonorLimit) || !between(p.Daily, 0, dailyHonorLimit) {
		return false
	}
	total := book.Prior
	for id, amount := range book.Points {
		if amount == 0 {
			continue
		}
		rate := 1
		if id != 0 {
			site := w.site(id)
			if site == nil {
				return false
			}
			rate = stationHonor(*site, w.Time)
		}
		if int(amount) > rate*honorHours {
			return false
		}
		total += int(amount)
	}
	return p.Daily == total
}

// Forecast on a copy. Only the clock settlement may spend source budgets.
func (w *World) honorAt(p *Player, end int) int {
	preview := p.HonorToday
	return w.creditHour(p, end, &preview)
}
func (w *World) creditHour(p *Player, end int, book *HonorSources) int {
	since := end - Hour
	if w.Sessions[p.ID] == "" || p.Joined > since || p.Daily >= dailyHonorLimit {
		return 0
	}
	earned := 0
	add := func(id, rate int) {
		amount := min(rate, rate*honorHours-int(book.Points[id]), dailyHonorLimit-p.Daily-earned)
		if amount <= 0 {
			return
		}
		book.Points[id] += uint8(amount)
		earned += amount
	}
	for _, b := range p.Buildings {
		if b.Kind == "outpost" && b.HeldSince <= since {
			add(0, 1)
			break
		}
	}
	for _, s := range w.Sites {
		if s.Owner == p.ID && s.HeldSince <= since {
			add(s.ID, stationHonor(s, since))
		}
	}
	return earned
}
