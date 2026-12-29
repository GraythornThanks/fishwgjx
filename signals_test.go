package main

import (
	"bytes"
	"testing"
)

func pin(kind string, at Point, to int) Action {
	return Action{Kind: "signal", Item: kind, At: at, Index: to, Confirm: true}
}
func TestSignalOnlySharesCoordinateWithAddressee(t *testing.T) {
	w := frontierWorld()
	a, b := &w.Players[0], &w.Players[1]
	at := w.Sites[2].Point
	if b.Seen[at.idx()] != 0 {
		t.Fatal("test needs hidden contact")
	}
	before := append([]byte(nil), b.Seen...)
	s := server{w: w}
	old := s.view(1)
	post := pin("scout", at, 1)
	run(t, w, a, post)
	for _, i := range []int{2, 3} {
		other := s.view(i)
		if len(other.Signals) != 0 || other.SignalAt != 0 {
			t.Fatal("unexpected disclosure")
		}
	}
	view := s.view(1)
	if len(view.Signals) != 1 || view.Signals[0].At != at || len(view.Sites) != len(old.Sites) || view.Peers[0].Home != nil || !bytes.Equal(b.Seen, before) || view.SignalAt != 0 {
		t.Fatal("signal revealed scouting data")
	}
	m := view.Signals[0]
	reply := Action{Kind: "signal", Enemy: 0, Item: "ack", ID: m.ID, Enable: true}
	rejectOrder(t, w, 2, reply)
	rejectOrder(t, w, 0, reply)
	rejectOrder(t, w, 1, Action{Kind: "signal", Item: "cancel", Enemy: 0, ID: m.ID})
	run(t, w, b, reply)
	if !s.view(0).Signals[0].Ack[1] || b.AP != 6 || b.Metal != 2400 || len(b.Route) > 0 || len(a.Route) > 0 || !bytes.Equal(before, b.Seen) {
		t.Fatal("reply issued another command")
	}
	step(w, Day, false)
	w = roundTripWorld(t, w)
	a, b = &w.Players[0], &w.Players[1]
	if w.Signals[0] == nil || !w.Signals[0].Ack[1] {
		t.Fatal("unread order lost on shutdown")
	}
	travel := Action{Kind: "signal", Item: "travel", Enemy: 0, ID: m.ID, At: at, Confirm: true}
	rejectOrder(t, w, 3, travel)
	bad := travel
	bad.At.X++
	rejectOrder(t, w, 1, bad)
	run(t, w, b, travel)
	if b.Mission != "recon" || len(b.Waypoints) != 1 || b.Waypoints[0] != at {
		t.Fatal("wrong destination")
	}
	rejectOrder(t, w, 1, travel)
	run(t, w, a, Action{Kind: "signal", Item: "cancel", ID: m.ID, Enemy: 0})
	rejectOrder(t, w, 1, reply)
	rejectOrder(t, w, 1, travel)
	rejectOrder(t, w, 0, post)
	step(w, 3600, true)
	if b.Seen[at.idx()] == 0 || b.March != nil || len(b.Route) > 0 || b.AP != 6 || b.Totals.Victories != 0 {
		t.Fatal("scouting should complete independently and peacefully")
	}
	roundTripWorld(t, w)
}
func TestSignalPublicReplyPrivacyAndReplacement(t *testing.T) {
	w := frontierWorld()
	s := server{w: w}
	p := &w.Players[2]
	a := pin("meet", p.Mech, everyone)
	run(t, w, p, a)
	reply := Action{Kind: "signal", Item: "ack", Enemy: 2, ID: 1, Enable: true}
	for _, i := range []int{0, 1, 3} {
		run(t, w, &w.Players[i], reply)
	}
	if s.view(2).Signals[0].Ack != [4]bool{true, true, false, true} || s.view(1).Signals[0].Ack != [4]bool{false, true, false, false} {
		t.Fatal("response visibility")
	}
	reply.Enable = false
	run(t, w, &w.Players[1], reply)
	if s.view(2).Signals[0].Ack[1] {
		t.Fatal("withdrawn reply still visible")
	}
	a.ID = 1
	a.Index = 0
	step(w, signalDelay-1, true)
	rejectOrder(t, w, 2, a)
	step(w, 1, true)
	other := a
	other.ID = 0
	rejectOrder(t, w, 2, other)
	run(t, w, p, a)
	rejectOrder(t, w, 0, reply)
	if len(s.view(1).Signals) > 0 || w.Signals[2].Ack != [4]bool{} {
		t.Fatal("old scope or response reused")
	}
	step(w, signalLife-1, true)
	if w.Signals[2] == nil {
		t.Fatal("early expiry")
	}
	step(w, 1, true)
	if w.Signals[2] != nil {
		t.Fatal("late expiry")
	}
	roundTripWorld(t, w)
}
func TestSignalWorldAndWarDeadlines(t *testing.T) {
	w := frontierWorld()
	step(w, Week-1, true)
	run(t, w, &w.Players[0], pin("beacon", crossroads, everyone))
	run(t, w, &w.Players[1], pin("carrier", crossroads, 2))
	step(w, 1, false)
	if w.Signals[0] != nil || w.Signals[1] == nil {
		t.Fatal("incorrect clocks")
	}
	step(w, 1, true)
	if w.Signals[1] != nil {
		t.Fatal("old target remained")
	}
	step(w, signalDelay, true)
	run(t, w, &w.Players[2], pin("beacon", crossroads, 1))
	for i := range w.Players {
		run(t, w, &w.Players[i], Action{Kind: "donate"})
	}
	if w.Signals[2] != nil {
		t.Fatal("fulfilled task remained")
	}
	rejectOrder(t, w, 3, pin("beacon", crossroads, 1))
	roundTripWorld(t, w)
}
func TestSignalRejectInvalidScopeAndSave(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	w.Accounts[3] = account{}
	for _, a := range []Action{
		pin("watch", p.Home, -2), pin("watch", p.Home, 0), pin("watch", p.Home, 3), pin("watch", p.Home, 4), pin("bogus", p.Home, 1),
		pin("watch", crossroads, 1), pin("carrier", p.Mech, 1), pin("beacon", p.Home, 2), pin("scout", Point{N, N}, 1),
		{Kind: "signal", Item: "meet", At: p.Home, Index: 1},
	} {
		rejectOrder(t, w, 0, a)
	}
	w.Accounts[3].Legacy = digest(names[3])
	run(t, w, p, pin("watch", p.Home, 1))
	for _, breakIt := range []func(*Signal){
		func(m *Signal) { m.From = 4 }, func(m *Signal) { m.To = 0 }, func(m *Signal) { m.Ack[2] = true },
		func(m *Signal) { m.At = crossroads }, func(m *Signal) { m.At = Point{1, -1} },
		func(m *Signal) { m.ID++ }, func(m *Signal) { m.Until-- }, func(m *Signal) { m.Kind = "unknown" },
	} {
		broken := roundTripWorld(t, w)
		breakIt(broken.Signals[0])
		if broken.validate() == nil {
			t.Fatal("accepted corrupt marker")
		}
	}
}
