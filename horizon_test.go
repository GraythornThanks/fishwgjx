package main

import (
	"fmt"
	"os"
	"slices"
	"testing"
)

// A two-month absence covers the entire technology curve. Start from an
// actual new world, turn off only the two upgrade lanes in the selected
// seats, and restart them through the same commands a player would use.
func TestLongAbsenceRecovery(t *testing.T) {
	for _, paused := range []int{1, 2, 3, 4} {
		t.Run(fmt.Sprintf("paused%d", paused), func(t *testing.T) {
			w := startWorld()
			for i := range w.Players {
				w.Keys[i] = randomCode(5)
				p := &w.Players[i]
				run(t, w, p, Action{Kind: "build", Item: "mine", At: p.Veins[1]})
				if i < paused {
					for k := range 2 {
						run(t, w, p, Action{Kind: "auto", Lane: k, Enable: false})
					}
				}
				w.leave(i)
			}
			step(w, 56*Day, true)
			w = roundTripWorld(t, w)
			if w.Level != 8 {
				t.Fatal("world failed to progress with inactive seats")
			}
			for i := range paused {
				w.resume(i)
				p := &w.Players[i]
				if p.power() != 0 || p.Aid != 6 || p.Metal != Capacity {
					t.Fatalf("unexpected absence %d %d %d", p.power(), p.Aid, p.Metal)
				}
				for k := range 2 {
					run(t, w, p, Action{Kind: "auto", Lane: k, Enable: true})
				}
				w.leave(i)
			}
			var firstMax [4]int
			var dayPoints []int
			for h := 1; h <= 8*24; h++ {
				step(w, Hour, true)
				if h%24 == 0 {
					dayPoints = append(dayPoints, w.Players[0].power())
				}
				for id := range paused {
					p := &w.Players[id]
					if p.power() == 42 && firstMax[id] == 0 {
						firstMax[id] = h
					}
					if p.Metal != 2400+p.Totals.net() || p.power() > 6*(w.Level-1) || p.Aid > 6 {
						t.Fatal("invalid budget or cap")
					}
					if p.power() != w.Players[0].power() {
						t.Fatal("seat order changed the recovery pace")
					}
				}
			}
			t.Logf("paused=%d after return daily development=%v reached 42 by hour=%v grants used=%d", paused, dayPoints, firstMax, w.Players[0].Totals.AidUsed)
			if slices.Min(firstMax[:paused]) <= 0 || slices.Max(firstMax[:paused]) > 7*24 {
				t.Fatal("recovery stalled")
			}
			roundTripWorld(t, w)
		})
	}
}

// Thirteen four-week seasons. Score weeks 13–24 and 33–52, excluding
// the opening, both absences and recovery windows. That leaves eight
// full seasons with every player present and at the technology cap.
type yearSample struct {
	week, season, tiedWeek, tiedSeason            [4]int
	attacks, landDays, noLand, honor              [4]int
	worlds, maxLand, maxSpread, peakRun, recovery int
}

func recordLeaders(t *testing.T, b Board, rotation int, solo, leaders *[4]int) int {
	t.Helper()
	if len(b.Rows) != 4 || b.Rows[0].Rank != 1 {
		t.Fatal("no ranked standings")
	}
	n := 0
	for _, row := range b.Rows {
		if row.Rank == 1 {
			n++
		}
	}
	leaders[n-1]++
	if n == 1 {
		profile := (b.Rows[0].ID + 4 - rotation) % 4
		solo[profile]++
		return profile
	}
	return -1
}

func (r *yearSample) run(t *testing.T, rules campaignRules, rotation int) {
	t.Helper()
	w, bots := setupCampaign(t, rules)
	var prevGross, prevHonor, prevAttacks [4]int
	winner, streak := -1, 0
	fullAt := 0
	for day := 1; day <= 52*7; day++ {
		w = bots.playDay(t, w, rotation, day-1, between(day, 8, 63) || between(day, 169, 196), day == 64)
		week := (day-1)/7 + 1
		compare := between(week, 13, 24) || week >= 33
		var earned [4]int
		for i := range bots {
			p := &w.Players[(i+rotation)%4]
			earned[i] = gross(p) - prevGross[i]
			gains := p.Totals.Honor - prevHonor[i]
			if p.Metal != 2400+p.Totals.net() || p.population() > p.capacity() || p.power() > 6*(w.Level-1) ||
				!between(gains, 0, dailyHonorLimit) || p.Totals.Lost-bots[i].lossesAtLogout > 1 {
				t.Fatalf("balance invariant broken day %d seat %d", day, i)
			}
			if i == 3 && p.power() == 42 && fullAt == 0 {
				fullAt = day
			}
			if compare {
				if p.power() != 42 || p.count("mine") != 2 {
					t.Fatalf("unequal economies on day %d seat %d power %d", day, i, p.power())
				}
				r.honor[i] += gains
				r.attacks[i] += bots[i].attacks - prevAttacks[i]
				land := w.lands(p)
				r.landDays[i] += land
				r.maxLand = max(r.maxLand, land)
				if land == 0 {
					r.noLand[i]++
				}
			}
			prevGross[i], prevHonor[i], prevAttacks[i] = gross(p), p.Totals.Honor, bots[i].attacks
		}
		if !compare {
			winner, streak = -1, 0
			continue
		}
		lo, hi := slices.Min(earned[:]), slices.Max(earned[:])
		if lo <= 0 || hi*100 > lo*110 {
			t.Fatalf("daily income spread day %d %v", day, earned)
		}
		r.maxSpread = max(r.maxSpread, (hi-lo)*10000/lo)
		if day%7 != 0 {
			continue
		}
		b := w.Archive.Weeks[0]
		if b.Number != week {
			t.Fatalf("wrong week %d want %d", b.Number, week)
		}
		champ := recordLeaders(t, b, rotation, &r.week, &r.tiedWeek)
		if champ != winner || champ < 0 {
			streak = 0
		}
		winner = champ
		if champ >= 0 {
			streak++
			r.peakRun = max(r.peakRun, streak)
		}
		if week%4 == 0 {
			b := w.Archive.Seasons[0]
			if b.Number != week/4 {
				t.Fatalf("wrong season %d", b.Number)
			}
			recordLeaders(t, b, rotation, &r.season, &r.tiedSeason)
		}
	}
	if len(w.Archive.Weeks) != recentWeeks || len(w.Archive.Seasons) != recentSeasons {
		t.Fatal("unbounded archive")
	}
	if !between(fullAt, 64, 71) {
		t.Fatalf("return day 64 but max level on day %d", fullAt)
	}
	for i, b := range bots {
		if b.visits != [4]int{3640, 364, 104, 280}[i] || b.highest > 5 {
			t.Fatal("activity budget changed", i, b)
		}
	}
	r.recovery = max(r.recovery, fullAt-63)
	r.worlds++
}

func TestThirteenSeasons(t *testing.T) {
	if testing.Short() {
		t.Skip("multiplayer campaigns")
	}
	all := os.Getenv("WGJX_LONG_WORLDS") == "1"
	for _, priority := range []bool{false, true} {
		for _, exchange := range []bool{false, true} {
			for _, waive := range []bool{false, true} {
				// Default run includes the combination that produced the longest lead.
				if !all && (priority || exchange || waive) {
					continue
				}
				t.Run(fmt.Sprintf("focus-%t/exchange-%t/waive-%t", priority, exchange, waive), func(t *testing.T) {
					if all {
						t.Parallel()
					}
					var r yearSample
					for shift := range 7 {
						if !all && shift != 1 {
							continue
						}
						for rotation := range 4 {
							rules := campaignRules{shift: shift, priority: priority, exchange: exchange, waive: waive}
							r.run(t, rules, rotation)
							if !all {
								break
							}
						}
						t.Logf("schedule %d cumulative %d worlds weekly %v seasonal %v", shift, r.worlds, r.week, r.season)
					}
					t.Logf("outcome %+v", r)
					// These are regression bounds for a fixed script, not matchmaking
					// rules. The host never forces a particular winner or seat share.
					if r.peakRun >= 12 || r.maxLand > 18 || slices.Min(r.week[:]) == 0 {
						t.Errorf("one profile can lock out the others for too long")
					}
					if all && (slices.Min(r.season[:]) == 0 || slices.Max(r.season[:]) > 4*r.worlds || slices.Max(r.week[:]) > 16*r.worlds) {
						t.Errorf("season or week monopoly across schedules")
					}
				})
			}
		}
	}
}
