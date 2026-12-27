package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func homeSetup(t *testing.T) (*World, Action) {
	t.Helper()
	w := frontierWorld()
	p := &w.Players[0]
	p.Seq = 7
	run(t, w, p, Action{Kind: "saveHome", Index: 0, BaseSeq: p.Seq})
	// Exchange the two towers, flip a wall, add a new paid gun and leave a
	// repair running on an unchanged tile. Both placements must be atomic.
	a, b := p.Buildings[3], p.Buildings[4]
	run(t, w, p, Action{Kind: "relocate", ID: a.ID, At: p.Home.add(5, 3)})
	run(t, w, p, Action{Kind: "relocate", ID: b.ID, At: a.Point, Dir: 1})
	run(t, w, p, Action{Kind: "relocate", ID: a.ID, At: b.Point, Dir: 2})
	run(t, w, p, Action{Kind: "convert", ID: p.Buildings[5].ID})
	run(t, w, p, Action{Kind: "build", Item: "tower", At: p.Home.add(4, 6)})
	p.Buildings[0].RepairUntil = 600
	run(t, w, p, Action{Kind: "saveHome", Index: 1, BaseSeq: p.Seq})
	return w, Action{Kind: "applyHome", Index: 0, LayoutRev: 1, Lane: 2, BaseSeq: p.Seq, Confirm: true}
}

func TestHomePlanSwapsAndUndo(t *testing.T) {
	w, a := homeSetup(t)
	w = roundTripWorld(t, w)
	p := &w.Players[0]
	s := server{w: w}
	if s.view(1).HomePlans != ([3]HomeSlot{}) || s.view(0).HomePlans[0].Count != len(p.Buildings)-1 {
		t.Fatal("private layouts leaked or wrong slot")
	}
	orig := slices.Clone(p.Buildings)
	oldLv, cost, next := p.Lv, p.Metal, w.Next
	before, _ := json.Marshal(w)
	q := w.preview(0, a)
	after, _ := json.Marshal(w)
	if !q.OK || q.Count != 3 || q.Cost != 0 || q.Home == nil || q.Home.Skipped != 0 || q.Home.Current == nil || q.Home.Proposed == nil || !bytes.Equal(before, after) {
		t.Fatalf("bad preview %+v", q)
	}
	expected, _ := w.homeResult(p, a.Lane)
	if !reflect.DeepEqual(q.Home.Current, expected) {
		t.Fatal("incorrect before defense")
	}
	run(t, w, p, a)
	out, _ := w.homeResult(p, a.Lane)
	if !reflect.DeepEqual(q.Home.Proposed, out) {
		t.Fatal("challenge forecast did not match resulting layout")
	}
	if p.Lv != oldLv || p.Metal != cost || w.Next != next || p.Buildings[3].Point != orig[4].Point || p.Buildings[3].Dir != 0 || p.Buildings[5].Kind != "wall" || p.Buildings[0].RepairUntil != 600 || p.Buildings[len(orig)-1].Paid != 60 {
		t.Fatal("restored stale state or lost a purchase")
	}
	if !slices.Equal(w.HomePlans[0][1].Pieces, w.HomePlans[0][previousHome].Pieces) {
		t.Fatal("wrong undo checkpoint")
	}
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	rejectOrder(t, w, 0, a)
	a.Index = previousHome
	run(t, w, p, a)
	if !slices.Equal(orig, p.Buildings) || p.Metal != cost || w.HomePlans[0][2].Rev != 2 {
		t.Fatal("undo did not reverse the swap")
	}
	rejectOrder(t, w, 0, a)
	run(t, w, p, Action{Kind: "remove", ID: next})
	if p.Metal != cost+30 {
		t.Fatal("building refund was lost")
	}
	roundTripWorld(t, w)
}

func TestHomePlanConflictRollbackAndLock(t *testing.T) {
	for _, mode := range []string{"repair", "locked", "stale", "structure", "blocked", "dismantled", "other", "confirm", "gate", "forward"} {
		t.Run(mode, func(t *testing.T) {
			w, a := homeSetup(t)
			p := &w.Players[0]
			switch mode {
			case "repair":
				p.Buildings[4].RepairUntil = w.Time + 1
			case "locked":
				run(t, w, p, Action{Kind: "defense", Index: 1})
			case "stale":
				a.BaseSeq--
			case "structure":
				a.LayoutRev++
			case "blocked", "other", "dismantled", "forward":
				old := p.Buildings[3]
				if mode == "forward" {
					src, _ := outposts(t, w)
					run(t, w, p, Action{Kind: "relocate", ID: old.ID, At: p.building(src).Point.add(2, 2)})
				} else {
					run(t, w, p, Action{Kind: "remove", ID: old.ID})
				}
				switch mode {
				case "blocked":
					run(t, w, p, Action{Kind: "build", Item: "radar", At: old.Point})
				case "other":
					w.Players[1].Mech = old.Point
				case "dismantled", "forward":
					price := p.Metal
					if q := w.preview(0, a); !q.OK || q.Home.Skipped != 1 {
						t.Fatal("wrong skipped count", q.Reason)
					}
					run(t, w, p, a)
					b := p.building(old.ID)
					if mode == "dismantled" && b != nil || mode == "forward" && (b == nil || b.Zone == 0) || p.Metal != price {
						t.Fatal("recreated or imported structure")
					}
					roundTripWorld(t, w)
					return
				}
			case "confirm":
				a.Confirm = false
			case "gate":
				p.Mech = p.Buildings[5].Point
			}
			before, _ := json.Marshal(w)
			q := w.preview(0, a)
			if mode != "confirm" && q.OK {
				t.Fatal("unsafe change preview")
			}
			rejectOrder(t, w, 0, a)
			after, _ := json.Marshal(w)
			if !bytes.Equal(before, after) {
				t.Fatal("partial layout or checkpoint change")
			}
		})
	}
}

func TestHomePlanValidateAndAccess(t *testing.T) {
	w, a := homeSetup(t)
	p := &w.Players[0]
	for _, x := range []Action{
		{Kind: "saveHome", Index: previousHome, BaseSeq: 7},
		{Kind: "saveHome", Index: 0, LayoutRev: 1, BaseSeq: 7},
		{Kind: "saveHome", Index: 0, LayoutRev: 0, BaseSeq: 7, Confirm: true},
		{Kind: "applyHome", Index: 4, BaseSeq: 7},
	} {
		rejectOrder(t, w, 0, x)
	}
	for _, damage := range []func(*HomePlan){
		func(h *HomePlan) { h.Pieces[0].X = 0 },
		func(h *HomePlan) { h.Pieces[1].Dir = 4 },
		func(h *HomePlan) { h.Pieces[2].Kind = "outpost" },
		func(h *HomePlan) { h.Pieces[3].ID = h.Pieces[4].ID },
		func(h *HomePlan) { h.Pieces[4].Point = h.Pieces[3].Point },
		func(h *HomePlan) { h.SavedAt++ },
		func(h *HomePlan) { h.Pieces = nil },
	} {
		bad := roundTripWorld(t, w)
		damage(&bad.HomePlans[0][0])
		if bad.validate() == nil {
			t.Fatal("corrupt plan accepted")
		}
	}
	// Move an unrelated wall onto the HQ exit in a valid-looking target.
	// No footprint overlaps, but the change must still be rejected.
	w.HomePlans[0][0].Pieces[3].Point = p.hqExit()
	p.Mech = p.Home.add(2, 2)
	q := w.preview(0, a)
	if q.OK || !strings.Contains(q.Reason, "出口") {
		t.Fatal(q.Reason)
	}
	rejectOrder(t, w, 0, a)
}
