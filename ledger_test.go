package main

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func TestReturnBulletinReconciles(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	p.Auto = [3]bool{}
	w.leave(0)
	step(w, Day, false)
	w.resume(0)
	b := p.Report
	if b == nil || b.Changes.Mined != 2400 || b.Paused != Day || b.Before != 2400 || b.After != 4800 || b.Changes.net() != b.After-b.Before {
		t.Fatalf("G01 offline report: %+v", b)
	}
	w.leave(0)
	step(w, 10, true)
	w.resume(0)
	if p.Report != b || p.Metal != 4800 {
		t.Fatal("a quick refresh overwrote the report or awarded currency")
	}

	p.Auto = [3]bool{true, true, true}
	w.leave(0)
	step(w, 2*Hour, true)
	step(w, 3*Week, false)
	step(w, Day, true)
	w.resume(0)
	b = p.Report
	if b.Paused != 3*Week || b.Until-b.From != 3*Week+Day+2*Hour || b.Changes.net() != b.After-b.Before || b.Changes.Completed[0] < 3 || b.Changes.Completed[1] < 3 || b.Changes.Completed[2] != 5 || b.FinalLevel <= b.InitialLevel {
		t.Fatalf("long report after log rotation: %+v", b)
	}
}

func TestReturnBulletinWarehouse(t *testing.T) {
	a, b := startWorld(), startWorld()
	for _, w := range []*World{a, b} {
		p := &w.Players[0]
		p.Auto = [3]bool{}
		p.Metal = Capacity - 10
		w.leave(0)
	}
	step(a, Hour, false)
	for i := 0; i < Hour; i++ {
		step(b, 1, true)
	}
	for _, w := range []*World{a, b} {
		p := &w.Players[0]
		w.resume(0)
		if p.Report.Changes.Mined != 10 || p.Report.Changes.Overflow != 90 || p.Fraction != 0 || p.Waste != 0 {
			t.Fatalf("G04 full warehouse: %+v", p.Report)
		}
		run(t, w, p, Action{Kind: "build", Item: "tower", At: p.Home.add(2, 6)})
		step(w, 35, false)
		if p.Metal != 23940 || p.Totals.Built != 60 {
			t.Fatal("discarded ore leaked back into production")
		}
		step(w, 1, false)
		if p.Metal != 23941 {
			t.Fatal("new production missing")
		}
	}
	if !reflect.DeepEqual(a.Players[0].Totals, b.Players[0].Totals) {
		t.Fatal("sampling interval affected overflow")
	}
}

func TestBeaconGuaranteedRefund(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	p.Auto = [3]bool{}
	p.Metal = Capacity
	for range 2 {
		run(t, w, p, Action{Kind: "donate"})
	}
	if _, err := w.command(p, Action{Kind: "donate"}); err == nil || p.Totals.Donated != 600 {
		t.Fatal("donation cap not enforced")
	}
	w.leave(0)
	step(w, Week, false)
	if p.PendingRefund != 600 || p.Metal != Capacity || p.Totals.Refunded != 0 {
		t.Fatal("B02 lost or duplicated pending funds")
	}
	p.reveal(Point{33, 20}, 5)
	run(t, w, p, Action{Kind: "build", Item: "outpost", At: Point{33, 20}})
	if p.PendingRefund != 300 || p.Metal != Capacity || p.Totals.Refunded != 300 {
		t.Fatal("first automatic refund", p.PendingRefund, p.Metal, p.Totals)
	}
	step(w, Week, false)
	w.resume(0)
	if p.PendingRefund != 300 || p.Report.Changes.net() != p.Metal-p.Report.Before {
		t.Fatal("a second weekly rollover duplicated an unpaid refund")
	}
	run(t, w, p, Action{Kind: "donate"})
	if p.PendingRefund != 0 || p.Metal != Capacity || p.Totals.Refunded != 600 {
		t.Fatal("pending funds did not settle exactly once")
	}
}

func TestOnlyLastTabStartsAbsence(t *testing.T) {
	s := &server{w: startWorld(), speed: 1}
	w := s.w
	w.LastMS = time.Now().UnixMilli()
	s.presence(0, 1)
	s.presence(0, 1)
	s.presence(0, -1)
	step(w, Hour, true)
	if w.Away[0] != nil {
		t.Fatal("second tab still active")
	}
	s.presence(0, -1)
	w.leave(0)
	step(w, Hour, true)
	if w.Away[0] == nil || w.Away[0].Time != Hour {
		t.Fatal("missing absence")
	}
	s.presence(0, 1)
	if b := w.Players[0].Report; b == nil || b.Until-b.From != Hour {
		t.Fatal("wrong interval", b)
	}
	s.presence(0, 1)
	if w.Away[0] != nil || w.Players[1].Report != nil {
		t.Fatal("unrelated seat changed")
	}
}

func TestContinuousAbsenceLimitsLossAcrossReboot(t *testing.T) {
	w := startWorld()
	for i := range w.Keys {
		w.Keys[i] = randomCode(5)
	}
	w.Sites[2].Owner = 0
	w.Sites[5].Owner = 0
	w.leave(0)
	a := &w.Players[1]
	a.reveal(w.Sites[2].Point, 6)
	run(t, w, a, Action{Kind: "dispatch", ID: 3, Force: a.Troops, Confirm: true})
	step(w, a.March.End, true)
	step(w, Week, true)
	data, _ := json.Marshal(w)
	w, _, err := decodeWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	p := &w.Players[0]
	w.leave(0)
	if !w.protected(p) || p.LastRaid > w.War || p.Totals.Lost != 1 || w.Sites[2].Owner != 1 {
		t.Fatal("loss did not survive restart", p.Totals)
	}
	a = &w.Players[1]
	a.reveal(w.Sites[5].Point, 6)
	if err := w.dispatch(a, 6, 0, 0, a.Troops, true); err == nil || a.March != nil {
		t.Fatal("second loss was allowed in one absence")
	}
	w.resume(0)
	if w.protected(p) || p.Report.Changes.Lost != 1 {
		t.Fatal("continuous protection did not end on actual return")
	}
}
