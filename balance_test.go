package main

import (
	"fmt"
	"reflect"
	"testing"
)

type balanceDay struct {
	Level                                                   int
	Points, Gross, Waste, Stock, Honor, Runs, Grants, Spent [4]int
}

func gross(p *Player) int { return p.Totals.Mined + p.Totals.Overflow + p.Totals.Loot }

// Each rotation puts the most and least frequent operators in a different
// corner. Presence never sends a command. Only the deliberate two-week
// suspension changes an order, so this isolates the effect of logging in.
func campaign(t *testing.T, rotation int, suspend, second, patrol bool) [56]balanceDay {
	t.Helper()
	w := startWorld()
	seat := func(profile int) int { return (profile + rotation) % 4 }
	for i := range w.Players {
		p := &w.Players[i]
		w.Keys[i] = randomCode(5)
		if second {
			run(t, w, p, Action{Kind: "build", Item: "mine", At: p.Veins[1]})
		}
		run(t, w, p, Action{Kind: "auto", Lane: 2, Enable: true})
		if patrol {
			run(t, w, p, Action{Kind: "patrol", Index: 2})
		}
		w.leave(i)
	}
	var result [56]balanceDay
	for d := range result {
		if suspend && (d == 7 || d == 21) {
			for lane := 0; lane < 2; lane++ {
				run(t, w, &w.Players[seat(3)], Action{Kind: "auto", Lane: lane, Enable: d == 21})
			}
		}
		for visit := range 10 {
			present := [4]bool{true, visit == 0, visit == 0 && (d%7 == 0 || d%7 == 3), visit == 0 && (d < 7 || d >= 21)}
			for profile, open := range present {
				if open {
					w.resume(seat(profile))
				}
			}
			step(w, 5*60, true)
			for profile, open := range present {
				if open {
					w.leave(seat(profile))
				}
			}
			step(w, Day/10-5*60, true)
		}
		if d == 27 {
			w = roundTripWorld(t, w)
		}
		m := &result[d]
		m.Level = w.Level
		for profile := range 4 {
			p := &w.Players[seat(profile)]
			if p.Metal != 2400+p.Totals.net() || !between(p.Metal, 0, Capacity) || p.power() > 6*(w.Level-1) || p.population() > p.capacity() || p.Totals.Honor > (d+1)*24 {
				t.Fatalf("d%d profile%d: invariant violation %+v", d+1, profile, p.Totals)
			}
			m.Points[profile] = p.power()
			m.Gross[profile] = gross(p)
			m.Stock[profile] = p.Metal
			m.Waste[profile] = p.Totals.Overflow
			m.Honor[profile] = p.Totals.Honor
			m.Runs[profile] = p.Totals.Victories
			m.Grants[profile] = p.Totals.AidGranted
			m.Spent[profile] = p.Totals.AidUsed
			if profile != 0 && (profile != 3 || !suspend) {
				if m.Points[profile] != m.Points[0] || m.Gross[profile] != m.Gross[0] || m.Stock[profile] != m.Stock[0] || m.Runs[profile] != m.Runs[0] {
					t.Fatalf("d%d visit frequency changed economy or patrols: %+v", d+1, m)
				}
			}
		}
		if d == 27 && w.median()-m.Points[3] > 3 {
			t.Fatalf("still behind seven days after return: %+v", m.Points)
		}
	}
	if len(w.Archive.Seasons) != 2 || len(w.Archive.Weeks) != 8 || w.Level != 8 {
		t.Fatal("56 day archive")
	}
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestBalanceEightWeeks(t *testing.T) {
	control := campaign(t, 0, false, true, true)
	paused := campaign(t, 0, true, true, true)
	for _, suspend := range []bool{false, true} {
		for rotation := 1; rotation < 4; rotation++ {
			t.Run(fmt.Sprintf("rotation%d-pause%t", rotation, suspend), func(t *testing.T) {
				got := campaign(t, rotation, suspend, true, true)
				want := control
				if suspend {
					want = paused
				}
				for d := range got {
					if got[d] != want[d] {
						t.Fatalf("corner or order bias on day %d: got %+v want %+v", d+1, got[d], want[d])
					}
				}
			})
		}
	}
	for i, m := range paused {
		if (i+1)%7 == 0 || i == 21 {
			t.Logf("d%02d lv%d power=%v gross=%v waste=%v stock=%v victories=%v aid=%v used=%v", i+1, m.Level, m.Points, m.Gross, m.Waste, m.Stock, m.Runs, m.Grants, m.Spent)
		}
	}
	if paused[20].Points[3] >= paused[20].Points[0] || paused[21].Points[3] != paused[21].Points[0] || paused[55].Points[3] != 42 {
		t.Fatal("suspension did not create a real gap or fully recover")
	}
}

func TestMineAndActiveAdvantage(t *testing.T) {
	one := campaign(t, 0, false, false, false)
	two := campaign(t, 0, false, true, false)
	regular := 0
	for _, n := range costs[1:] {
		regular += 6 * n
	}
	for i, baseline := range [][56]balanceDay{one, two} {
		gross := baseline[41].Gross[0] - baseline[5].Gross[0]
		t.Logf("mines=%d, regular cost %d of %d mined (%.2f%%)", i+1, regular, gross, 100*float64(regular)/float64(gross))
		if regular*100 < 60*gross || regular*100 > 65*gross {
			t.Fatal("regular upgrade cost outside the 60-65% budget")
		}
	}
	for _, day := range []int{1, 7, 14, 21, 28, 35, 42, 49, 56} {
		a, b := one[day-1], two[day-1]
		t.Logf("d%02d one/two: power %d/%d gross %d/%d", day, a.Points[0], b.Points[0], a.Gross[0], b.Gross[0])
		if b.Gross[0]*100 > a.Gross[0]*110 || abs(a.Points[0]-b.Points[0]) > 3 {
			t.Fatal("second mine compounded beyond threshold")
		}
	}
	w := startWorld()
	p := &w.Players[0]
	for _, site := range w.Sites {
		if site.Kind == "relay" {
			w.site(site.ID).Owner = p.ID
		}
	}
	for mineLevel := 1; mineLevel <= 8; mineLevel++ {
		for science := 1; science <= 8; science++ {
			for spec := 0; spec <= 3; spec++ {
				p.Lv[1], p.Lv[3], p.Special = mineLevel, science, spec
				base := 100 + 3*(mineLevel-1) + 2*(science-1)
				if spec == 1 {
					base += 4
				}
				p.Metal, p.Bonus = 0, 0
				for range 20 {
					p.earn(120)
				}
				if p.Metal != 144 || 100*(w.rate(p)*24+p.Metal) > 110*base*24 {
					t.Fatal("manual income exceeded 10% ceiling")
				}
			}
		}
	}
}

func TestBudgetDuringHostOutages(t *testing.T) {
	for _, days := range []int{1, 7, 30} {
		t.Run(fmt.Sprintf("%dd", days), func(t *testing.T) {
			a := startWorld()
			for i := range a.Players {
				a.Keys[i] = randomCode(5)
				p := &a.Players[i]
				run(t, a, p, Action{Kind: "auto", Lane: 2, Enable: true})
				a.leave(i)
			}
			b := roundTripWorld(t, a)
			step(a, days*Day, true)
			step(b, days*Day, false)
			if a.Level != b.Level || b.War != 0 || a.War != days*Day {
				t.Fatal("clocks")
			}
			for i := range a.Players {
				p, q := a.Players[i], b.Players[i]
				if p.Lv != q.Lv || p.Totals != q.Totals || p.Metal != q.Metal || p.Troops != q.Troops || !reflect.DeepEqual(p.Jobs, q.Jobs) || p.Fraction != q.Fraction || p.Waste != q.Waste {
					t.Fatal("shutdown changed economic result", days, i, p.Totals, q.Totals)
				}
			}
		})
	}
}

func BenchmarkThirtyDayOutage(b *testing.B) {
	for b.Loop() {
		w := startWorld()
		step(w, 30*Day, false)
	}
}
