package main

import (
	"reflect"
	"testing"
)

func TestDisplayedGatesAreActualOpenings(t *testing.T) {
	for level := 2; level <= 8; level++ {
		for power := 0; power <= 6*(level-1); power++ {
			w := startWorld()
			w.Level = level
			w.LevelAt = Week
			w.Time = Week + 2*Hour
			w.chart(level)
			for i := range w.Players {
				p := &w.Players[i]
				p.Auto = [3]bool{}
				for k := range p.Lv {
					p.Lv[k] = 1 + (power+5-k)/6
				}
			}
			d := w.development(&w.Players[0])
			if d.Median != power || d.Target != max(6*(level-2), power) {
				t.Fatalf("bad progress level %d power %d: %+v", level, power, d)
			}
			if level == 8 {
				step(w, 10*Day, false)
				if d.Checks != nil || w.Level != 8 {
					t.Fatal("another tier after max")
				}
				continue
			}
			want := []LevelCheck{{13 * Day, 6 * (level - 1)}, {14 * Day, 6*(level-2) + 2}, {15 * Day, 0}}
			if !reflect.DeepEqual(d.Checks, want) {
				t.Fatalf("level %d: got %+v, want %+v", level, d.Checks, want)
			}
			for _, c := range d.Checks {
				if c.Need > power {
					continue
				}
				step(w, c.At-w.Time-1, false)
				if w.Level != level {
					t.Fatalf("early for level %d, power %d", level, power)
				}
				step(w, 1, false)
				if w.Level != level+1 || w.LevelAt != c.At || w.OpenedAt[level-2] != w.War {
					t.Fatalf("missed level %d at %d, power %d", level, c.At, power)
				}
				break
			}
		}
	}
}

func TestProgressDoesNotCountWaitingOrDisclosePlans(t *testing.T) {
	w := startWorld()
	w.Level = 4
	w.chart(4)
	p := &w.Players[0]
	for i := 1; i <= 3; i++ {
		q := &w.Players[i]
		q.Lv = [6]int{4, 4, 4, 4, 4, 4}
	}
	w.Players[1].Lv[5] = 3
	w.Time = 12*Hour + 900
	p.Lv = [6]int{3, 3, 2, 2, 2, 2}
	p.Queues[0] = []int{2}
	p.Jobs[2] = &Task{End: w.Time + 20}
	p.Auto = [3]bool{}
	first := w.development(p)
	if first.Median != 17 || first.Discount != 45 || first.Pending != 0 || w.gap(p) != 9 || w.quote(p, 0, 0).Cost != 880 {
		t.Fatalf("unexpected initial values: %+v", first)
	}
	w.Players[1].Jobs[1] = &Task{Index: 5, End: w.Time + 400}
	w.Players[2].Queues[0] = []int{2}
	if !reflect.DeepEqual(w.development(p), first) {
		t.Fatal("private jobs changed public progress")
	}
	p.Jobs[0], p.Jobs[1] = &Task{Index: 0, End: w.Time + 120}, &Task{Index: 3, End: w.Time + 75}
	d := w.development(p)
	if d.Pending != 2 || d.Discount != 35 || w.gap(p) != 7 || w.quote(p, 0, 0).Cost != 1040 {
		t.Fatalf("wrong deadline credit: %+v", d)
	}
}

func TestAidCountdownTracksHourBoundariesAndResets(t *testing.T) {
	w := startWorld()
	w.Level = 3
	w.chart(3)
	p := &w.Players[3]
	p.Auto = [3]bool{}
	step(w, 2*Day+113, false)
	d := w.development(p)
	if d.AidAt != 3*Day || p.Aid != 0 || d.Discount != 50 {
		t.Fatalf("first credit: %+v", d)
	}
	step(w, d.AidAt-w.Time-1, false)
	if p.Aid != 0 || w.development(p).AidAt != d.AidAt {
		t.Fatal("aid moved or was granted too early")
	}
	step(w, 1, false)
	if p.Aid != 1 || w.development(p).AidAt != 6*Day || w.quote(p, 0, 0).Cost != 0 || w.quote(p, 0, 0).Duration != 60 {
		t.Fatal("aid not reflected in the quote")
	}
	p.Aid = maxAid
	if w.development(p).AidAt != 0 {
		t.Fatal("promise at cap")
	}
	p.Lv = [6]int{3, 3, 3, 3, 3, 3}
	if w.development(p).AidAt != 0 || w.development(p).Discount != 0 {
		t.Fatal("stale discount or new aid after catching up")
	}
	step(w, Hour, false)
	if p.Aid != 0 || p.Lag != 0 {
		t.Fatal("lost eligibility must reset at next hour")
	}
}
