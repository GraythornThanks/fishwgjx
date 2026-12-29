package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Browser tests can begin after weeks of ordinary simulation without adding
// time controls or a privileged endpoint to the distributed game.
func TestBrowserFixture(t *testing.T) {
	folder := os.Getenv("WGJX_FIXTURE_DIR")
	if folder == "" {
		t.Skip("only used by tests/harness.mjs")
	}
	w := startWorld()
	for id := range w.Players {
		w.Sessions[id] = randomCode(24)
		w.Keys[id] = randomCode(5)
	}
	switch os.Getenv("WGJX_FIXTURE_KIND") {
	case "progress", "final-tier":
		w.Players[3].Auto = [3]bool{}
		if os.Getenv("WGJX_FIXTURE_KIND") == "progress" {
			step(w, 10*Day+Hour/2, true)
		} else {
			step(w, 43*Day, true)
		}
	case "special":
		run(t, w, &w.Players[0], Action{Kind: "special", Index: 0})
		step(w, Day-480, true)
	case "spotlight":
		for id := range 2 {
			p := &w.Players[id]
			for _, target := range []int{3 + 6*id, 6 + 6*id} {
				p.reveal(w.site(target).Point, 1)
				run(t, w, p, Action{Kind: "dispatch", ID: target, Force: p.Troops})
				step(w, Hour, true)
				if w.site(target).Owner != id {
					t.Fatal("spotlight station capture failed", target)
				}
			}
		}
		step(w, 16*Hour-w.Time, true)
		if w.Players[0].Score != 24 || w.Players[1].Score != 24 || w.Players[0].FocusHours != 15 {
			t.Fatal("spotlight standings")
		}
	case "expansion":
		matureFront(t, w)
	case "exchange":
		prepareExchange(t, w)
	case "line":
		step(w, Day, true)
		p, other := &w.Players[0], &w.Players[1]
		run(t, w, p, Action{Kind: "dispatch", Force: p.Troops, ID: 3})
		run(t, w, other, Action{Kind: "explore", At: w.site(3).Point})
		step(w, 3*Hour, true)
		if w.site(3).Owner != 0 || p.Lv[2] < 2 || other.Seen[w.site(3).idx()] == 0 {
			t.Fatal("forward station not ready")
		}
	case "fronts":
		coArrival(t, w, [4]int{2, 0, 1, 3}, [3]Squad{})
		step(w, 420, true)
	case "protection":
		counterattack(t, w)
	case "flank":
		extendFront(t, w)
	case "approach":
		approachExample(t, w)
	case "honor":
		outposts(t, w)
		p := &w.Players[0]
		run(t, w, p, Action{Kind: "dispatch", ID: 3, Force: p.Troops})
		step(w, 12*Hour-w.Time, true)
		if p.Daily != 24 || p.HonorToday.Points[3] != 16 || p.HonorToday.Points[0] != 8 {
			t.Fatal("honor scenario changed", p.Daily, p.HonorToday)
		}
	case "layout":
		outposts(t, w)
	case "barracks":
		p := &w.Players[0]
		p.Auto = [3]bool{}
		for range 6 {
			run(t, w, p, Action{Kind: "enqueue", Lane: 2, Index: scout})
			step(w, training[scout], true)
		}
	case "islands":
		step(w, 42*Day, true)
		p := &w.Players[0]
		for _, area := range []int{2, 5} {
			run(t, w, p, Action{Kind: "expedition", Index: area})
			step(w, w.travelTime(p), true)
			target := oldSites + (area-1)*islandSites + 1
			run(t, w, p, Action{Kind: "dispatch", ID: target, Force: p.Troops})
			step(w, 3*Hour, true)
			if w.site(target).Owner != 0 {
				t.Fatal("fixture could not capture station")
			}
		}
		run(t, w, p, Action{Kind: "home"})
		step(w, w.travelTime(p), true)
	case "discovery":
		step(w, 6*Day, true)
	case "incursion":
		step(w, raidCycle-35*60, true)
		w.Players[0].reveal(w.site(6).Point, 2)
	case "archive":
		for i := range w.Players {
			p := &w.Players[i]
			run(t, w, p, Action{Kind: "build", Item: "mine", At: p.Veins[1]})
			if i < 3 {
				run(t, w, p, Action{Kind: "dispatch", ID: 6*i + 3, Force: p.Troops})
			}
		}
		for week := range 8 {
			if week%3 != 0 {
				for i := range w.Players {
					run(t, w, &w.Players[i], Action{Kind: "donate"})
				}
			}
			step(w, Week, true)
		}
		step(w, Day+120, true)
		run(t, w, &w.Players[1], Action{Kind: "rename", Name: "临时调来的指挥官"})
		run(t, w, &w.Players[1], Action{Kind: "title", ID: 4})
	default:
		t.Fatal("unknown fixture")
	}
	w.LastMS = time.Now().UnixMilli()
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(folder, "test.db")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	db, err := openDB(path, false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = createWorld(db, w, nil); err != nil {
		t.Fatal(err)
	}
}
