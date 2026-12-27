package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"testing"
)

// The same bounded sequence of decisions at each visit. The player only
// knows their own view, chart markers and public terrain. No grant, capture,
// scouting, AP, travel or repair is injected into the world.
type campaignRules struct {
	shift                     int
	waive, exchange, priority bool
}

type operatorProfile struct {
	campaignRules
	exchanges, emptyDays                      int
	visits, attacks, posts, missions, battles int
	lossesAtLogout, orders, highest           int
	patrolPoint                               int
}

func (bot *operatorProfile) visit(t *testing.T, w *World, id int, comeback bool) {
	t.Helper()
	p := &w.Players[id]
	view := (&server{w: w, speed: 1}).view(id)
	bot.visits++
	used := 0
	issue := func(a Action) bool {
		if used >= 5 {
			return false
		}
		if _, err := w.command(p, a); err != nil {
			return false
		}
		used++
		bot.orders++
		return true
	}
	defer func() { bot.highest = max(bot.highest, used) }()
	if comeback {
		for lane := range 2 {
			if !issue(Action{Kind: "auto", Lane: lane, Enable: true}) {
				t.Fatal("cannot resume")
			}
		}
	}
	if p.Metal >= 600 && p.Donations == 0 && w.Beacon < 4 {
		issue(Action{Kind: "donate"})
	}
	// Build a defensible forward point near a previously discovered relay.
	x, y := 1, 1
	if p.Home.X > mainland/2 {
		x = -1
	}
	if p.Home.Y > mainland/2 {
		y = -1
	}
	fort := p.Home.add(16*x, 3*y)
	if p.count("outpost") == 0 && p.Seen[fort.idx()] != 0 && p.Metal >= 960 && issue(Action{Kind: "build", Item: "outpost", At: fort}) {
		bot.posts++
		issue(Action{Kind: "build", Item: "tower", At: fort.add(x*3, y)})
	}
	// The same squad picker is used in all corners. Only launch a PvP order
	// against a known, unprotected non-ally. Only waive a shield when enabled in this run.
	force := defaultSquad(p.Troops)
	send := func(a Action) bool {
		if used >= 5 || force.count() < 9 || p.AP == 0 || p.March != nil {
			return false
		}
		a.Kind = "dispatch"
		a.Force = force
		a.Tactic = guarded
		if a.Confirm && view.Peers[id].Protected {
			if !bot.waive {
				return false
			}
			a.WaiveUntil = view.Peers[id].Shield
		}
		// Separate the effect of ordinary conquests from a stress case in
		// which players repeatedly offer a low-value held station for trade.
		if view.ExpansionAt > view.War && a.Operation == 0 {
			if !bot.exchange || a.ID == 0 || view.Me.ExchangeAt > view.War {
				return false
			}
			if a.Confirm && !slices.ContainsFunc(view.Sites, func(s Site) bool { return s.ID == a.ID && s.Owner == view.Leader }) {
				return false
			}
			best := 1000
			for _, s := range view.Sites {
				if bot.priority && s.ID == view.Spotlight.ID || s.Kind != "relay" || s.Owner != id || slices.ContainsFunc(view.Peers[:], func(o Peer) bool {
					return o.Incoming != nil && o.Incoming.Kind == "relay" && o.Incoming.Target == s.ID
				}) {
					continue
				}
				score := s.Honor * 25
				if dist(s.Point, p.Home) <= 20 {
					score += 100
				}
				if score < best {
					a.Exchange, a.ExchangeSince, best = s.ID, s.HeldSince, score
				}
			}
			if a.Exchange == 0 {
				return false
			}
			a.ConfirmExchange = true
		}
		plan := w.preview(id, a)
		if !plan.OK || plan.Forecast != nil && !plan.Forecast.Won {
			return false
		}
		if !issue(a) {
			t.Fatal("unmodified order changed after forecast", a)
		}
		if a.Confirm {
			bot.attacks++
		}
		if a.Exchange != 0 {
			bot.exchanges++
		}
		if a.Operation > 0 {
			bot.missions++
		}
		bot.battles++
		return true
	}
	if p.AP > 0 && p.March == nil && force.count() >= 9 {
		var candidates []Site
		for _, s := range view.Sites {
			if s.Kind == "relay" && s.Owner != id && (s.Owner < 0 || s.Owner != view.Ally && !view.Peers[s.Owner].Protected && p.Cooldown[s.Owner] <= w.War) {
				candidates = append(candidates, s)
			}
		}
		// Reclaim nearby stations first, then attack today's valuable
		// objectives. Prefer shorter marches for otherwise equal choices.
		priority := func(s Site) int {
			score := s.Honor * 25
			if dist(s.Point, p.Home) <= 20 {
				score += 100
			}
			if s.Owner >= 0 {
				score += 10
			}
			if s.Area != 0 && !w.owns(p, s.Facility) {
				score += 8
			}
			return score
		}
		slices.SortFunc(candidates, func(a, b Site) int {
			return cmp.Or(cmp.Compare(priority(b), priority(a)), cmp.Compare(dist(a.Point, p.Home), dist(b.Point, p.Home)))
		})
		if bot.priority {
			for _, s := range view.Sites {
				if s.ID != view.Spotlight.ID || s.Owner == id {
					continue
				}
				expected := s.Owner + 2
				if s.Infested {
					expected = -1
				}
				send(Action{ID: s.ID, ExpectedOwner: expected, Confirm: s.Owner >= 0})
				break
			}
		}
		if view.Land >= 2 && !view.Operation.Cleared[id] && p.Seen[view.Operation.At.idx()] != 0 {
			send(Action{ID: view.Operation.Site, Operation: view.Operation.Number, Pilot: len(p.Route) == 0 && dist(p.Mech, view.Operation.At) <= 3})
		}
		if p.March == nil && (bot.waive || !view.Peers[id].Protected) {
			for _, other := range view.Peers {
				if other.ID == id || other.Protected || other.ID == view.Ally {
					continue
				}
				for _, b := range other.Buildings {
					if b.Kind == "outpost" && send(Action{Index: b.ID, Enemy: other.ID, Confirm: true}) {
						break
					}
				}
				if p.March != nil {
					break
				}
			}
		}
		if p.March == nil {
			for _, s := range candidates {
				expected := s.Owner + 2
				if s.Infested {
					expected = -1
				}
				if send(Action{ID: s.ID, ExpectedOwner: expected, Confirm: s.Owner >= 0}) {
					break
				}
			}
		}
	}
	if p.March != nil && p.March.Pilot || p.PilotRepair > w.Time || len(p.Route) > 0 {
		return
	}
	// Scout the center and the four mainland sectors. The selected
	// coordinates are fixed map destinations, independent of hidden units.
	if bot.priority && p.Seen[view.Spotlight.idx()] == 0 && issue(Action{Kind: "explore", At: view.Spotlight.Point}) {
		return
	}
	if p.Seen[view.Operation.At.idx()] == 0 && issue(Action{Kind: "explore", At: view.Operation.At}) {
		return
	}
	for _, land := range view.Islands {
		if land.Level <= view.Level && !land.Visited && issue(Action{Kind: "expedition", Index: land.ID}) {
			return
		}
	}
	for _, s := range view.Sites {
		if s.Kind == "ruin" && !s.Inspected[id] && p.Metal < Capacity && p.Bonus < 144 && issue(Action{Kind: "explore", Enable: true, ID: s.ID}) {
			return
		}
	}
	points := []Point{{31, 20}, {27, 37}, {48, 20}, {52, 37}, {48, 59}, {52, 42}, {31, 59}, {27, 42}}
	at := points[(bot.patrolPoint+id*2)%len(points)]
	bot.patrolPoint++
	if issue(Action{Kind: "explore", At: at}) {
		return
	}
	issue(Action{Kind: "survey"})
}

func TestCompetitiveEightWeeks(t *testing.T) {
	if testing.Short() {
		t.Skip("multiplayer campaigns")
	}
	for _, rules := range []campaignRules{{}, {exchange: true}, {waive: true}, {exchange: true, waive: true}} {
		for _, priority := range []bool{false, true} {
			rules.priority = priority
			t.Run(fmt.Sprintf("focus-%t/exchange-%t/waive-%t", priority, rules.exchange, rules.waive), func(t *testing.T) { competitiveRotations(t, rules) })
		}
	}
}

type campaignTotals struct {
	solo, honor, top, withoutFocus [4]int
	spread                         int
}

type campaignGroup [4]operatorProfile

func setupCampaign(t *testing.T, rules campaignRules) (*World, campaignGroup) {
	t.Helper()
	w := startWorld()
	var bots campaignGroup
	for i := range bots {
		bots[i].campaignRules = rules
	}
	for i := range w.Players {
		p := &w.Players[i]
		w.Keys[i] = randomCode(5)
		run(t, w, p, Action{Kind: "build", Item: "mine", At: p.Veins[1]})
		run(t, w, p, Action{Kind: "auto", Lane: 2, Enable: true})
		run(t, w, p, Action{Kind: "patrol", Index: 2})
		w.leave(i)
	}
	return w, bots
}

// The fourth player disables development before the first absence only.
// Both experiments visit at the same time of day, including recovery day.
func (bots *campaignGroup) playDay(t *testing.T, w *World, rotation, day int, away, comeback bool) *World {
	t.Helper()
	rules := bots[0].campaignRules
	for slot := range 10 {
		shift := rules.shift
		present := [4]bool{
			true,
			slot == (3+shift)%10,
			slot == (5+3*shift)%10 && (day%7 == shift%7 || day%7 == (shift+3)%7),
			slot == (7+2*shift)%10 && !away,
		}
		for i, yes := range present {
			if !yes {
				continue
			}
			id := (i + rotation) % 4
			p := &w.Players[id]
			if p.Totals.Lost-bots[i].lossesAtLogout > 1 {
				t.Fatal("multiple passive losses", rotation, day, i)
			}
			w.resume(id)
			bots[i].visit(t, w, id, i == 3 && comeback)
		}
		step(w, 300, true)
		for i, yes := range present {
			if !yes {
				continue
			}
			id := (i + rotation) % 4
			p := &w.Players[id]
			if i == 3 && day == 6 {
				for lane := range 2 {
					run(t, w, p, Action{Kind: "auto", Lane: lane, Enable: false})
				}
			}
			w.leave(id)
			bots[i].lossesAtLogout = p.Totals.Lost
		}
		step(w, Day/10-300, true)
	}
	if day%7 == 6 {
		w = roundTripWorld(t, w)
	}
	if err := w.validate(); err != nil {
		t.Fatal("world after", rotation, day, err)
	}
	return w
}

func competitiveRotations(t *testing.T, rules campaignRules) (totals campaignTotals) {
	var topCounts, shared, solo, originalTies [4]int
	var worstSpread, leaderless int

	for rotation := range 4 {
		w, bots := setupCampaign(t, rules)
		seat := func(profile int) int { return (profile + rotation) % 4 }
		var power, grosses, honor, losses, holdings, previous [4]int
		for day := range 56 {
			w = bots.playDay(t, w, rotation, day, day >= 7 && day < 21, day == 21)
			for i := range bots {
				p := &w.Players[seat(i)]
				power[i], grosses[i], honor[i], losses[i], holdings[i] = p.power(), gross(p), p.Totals.Honor, p.Totals.Lost, w.lands(p)
				if p.Metal != 2400+p.Totals.net() || p.population() > p.capacity() || p.power() > 6*(w.Level-1) || !between(honor[i]-previous[i], 0, dailyHonorLimit) {
					t.Fatalf("accounting/limit failure r%d d%d p%d", rotation, day+1, i)
				}
				previous[i] = honor[i]
				if holdings[i] == 0 {
					bots[i].emptyDays++
				}
			}
			if rotation == 0 && (day%7 == 6 || day == 21) {
				t.Logf("d%02d lv%d power%v gross%v honor%v losses%v land%v", day+1, w.Level, power, grosses, honor, losses, holdings)
			}
			if day == 27 && w.median()-power[3] > 3 {
				t.Errorf("d28 recovery stalled %v", power)
			}
		}
		if power != [4]int{42, 42, 42, 42} || len(w.Archive.Seasons) != 2 {
			t.Fatal("campaign did not complete")
		}
		for i, b := range bots {
			totals.honor[i] += honor[i]
			p := &w.Players[seat(i)]
			if b.visits != [4]int{560, 56, 16, 42}[i] || b.highest > 5 {
				t.Fatal("activity budget changed", i, b)
			}
			if rotation == 0 {
				t.Logf("profile%d visits%d orders%d battles%d pvp%d posts%d swaps%d carrier attempts%d co-op wins%d aid%d empty%d", i, b.visits, b.orders, b.battles, b.attacks, b.posts, b.exchanges, b.missions, p.Totals.JointWins, p.Totals.AidUsed, b.emptyDays)
			}
		}
		for _, week := range w.Archive.Weeks {
			n, old := 0, 0
			for _, row := range week.Rows {
				if row.Honor > 0 && row.Honor == week.Rows[0].Honor {
					old++
				}
				if row.Rank == 1 {
					n++
					shared[(row.ID+4-rotation)%4]++
				}
			}
			if old > 0 {
				originalTies[old-1]++
			}
			if n == 1 {
				solo[(week.Rows[0].ID+4-rotation)%4]++
			}
			if n == 0 {
				leaderless++
			} else {
				topCounts[n-1]++
			}
		}
		worstSpread = max(worstSpread, (slices.Max(grosses[:])-slices.Min(grosses[:]))*10000/slices.Min(grosses[:]))
		if slices.Max(grosses[:])*100 > slices.Min(grosses[:])*110 || slices.Max(holdings[:]) > 18 || slices.Min(honor[:]) < 28*dailyHonorLimit {
			t.Errorf("economic or territorial dominance in this scenario")
		}
		if bots[0].attacks == 0 || rules.exchange && bots[0].exchanges == 0 || w.Players[seat(3)].Totals.AidUsed == 0 {
			t.Errorf("campaign did not exercise combat, trade or recovery")
		}
		t.Logf("r%d gross%v honor%v losses%v land%v", rotation, grosses, honor, losses, holdings)
	}
	t.Logf("32 boards leaders per week %v, honor alone %v, solo %v, first incl ties %v, no winner %d, max income spread %dbp", topCounts, originalTies, solo, shared, leaderless, worstSpread)
	if leaderless != 0 || topCounts[0] < 24 || topCounts[0] <= originalTies[0] || slices.Max(solo[:]) > 28 {
		t.Errorf("too many ties or a single profile dominates in this scenario")
	}
	totals.solo, totals.top, totals.withoutFocus, totals.spread = solo, topCounts, originalTies, worstSpread
	return
}

// The second schedule was particularly unfavorable to the twice-weekly
// player. Run it on every full test, and all seven schedules on demand.
func TestCompetitiveVisitWindows(t *testing.T) {
	if testing.Short() {
		t.Skip("multiplayer campaigns")
	}
	shifts := []int{5}
	strategies := []bool{true}
	if os.Getenv("WGJX_ALL_WINDOWS") == "1" {
		shifts = []int{0, 1, 2, 3, 4, 5, 6}
		strategies = []bool{false, true}
	}
	for _, focus := range strategies {
		t.Run(fmt.Sprintf("priority-%t", focus), func(t *testing.T) {
			var all campaignTotals
			for _, shift := range shifts {
				var window [4]int
				for _, options := range []campaignRules{{}, {exchange: true}, {waive: true}, {exchange: true, waive: true}} {
					options.priority, options.shift = focus, shift
					r := competitiveRotations(t, options)
					for i := range 4 {
						window[i] += r.solo[i]
						all.solo[i] += r.solo[i]
						all.top[i] += r.top[i]
						all.withoutFocus[i] += r.withoutFocus[i]
						all.honor[i] += r.honor[i]
					}
					all.spread = max(all.spread, r.spread)
				}
				t.Logf("schedule %d 128 boards solo %v", shift, window)
				if slices.Min(window[:]) == 0 || slices.Max(window[:]) > 96 {
					t.Errorf("schedule %d leaves a profile without a competitive path", shift)
				}
			}
			t.Logf("combined %d weeks: solo %v, honor %v, top counts %v, honor alone %v, income spread %d bp", 128*len(shifts), all.solo, all.honor, all.top, all.withoutFocus, all.spread)
		})
	}
}
