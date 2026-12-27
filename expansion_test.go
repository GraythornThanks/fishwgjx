package main

import "testing"

func prepareExchange(t *testing.T, w *World) Action {
	t.Helper()
	p := &w.Players[0]
	for _, id := range []int{3, 9, 6} {
		s := w.site(id)
		run(t, w, p, Action{Kind: "explore", At: s.Point})
		step(w, w.travelTime(p), true)
		if p.Seen[s.idx()] == 0 {
			t.Fatal("missing station", id)
		}
		if id == 6 {
			break
		}
		run(t, w, p, Action{Kind: "dispatch", ID: id, Force: p.Troops})
		step(w, 3*Hour, true)
		if s.Owner != 0 {
			t.Fatal("occupation failed", id)
		}
		if id == 3 {
			run(t, w, p, Action{Kind: "build", Item: "outpost", At: Point{33, 20}})
		}
	}
	if w.lands(p) != 3 || w.expansionAt(p) <= w.War || p.LastExpansion <= 0 {
		t.Fatal("missing consolidation window", w.lands(p))
	}
	return Action{Kind: "dispatch", ID: 6, Force: p.Troops, ExpectedOwner: 1, Exchange: 9, ExchangeSince: w.site(9).HeldSince, ConfirmExchange: true}
}

func TestExchangeRequiresAnExplicitFreeStation(t *testing.T) {
	w := frontierWorld()
	a := prepareExchange(t, w)
	p := &w.Players[0]
	until := w.expansionAt(p)
	ap := p.AP
	verify := func(test Action) {
		t.Helper()
		if _, err := w.command(p, test); err == nil || w.site(9).Owner != 0 || w.expansionAt(p) != until || p.March != nil || p.AP != ap {
			t.Fatal("invalid swap accepted or mutated state", test, err)
		}
	}
	for _, change := range []func(*Action){
		func(o *Action) { o.Exchange = 0; o.ConfirmExchange = false },
		func(o *Action) { o.ExchangeSince++ },
		func(o *Action) { o.Exchange = 1 },
		func(o *Action) { o.Exchange = 6 },
		func(o *Action) { o.ID = 2 },
		func(o *Action) { o.ExpectedOwner = 0 },
		func(o *Action) { o.ConfirmExchange = false },
		func(o *Action) { o.Exchange = -1 },
	} {
		b := a
		change(&b)
		verify(b)
	}
	// Incoming attacks and outgoing pledges are mutually exclusive,
	// regardless of which command arrives first.
	other := &w.Players[1]
	attack := Action{Kind: "dispatch", ID: 9, Force: other.Troops, Confirm: true}
	run(t, w, other, attack)
	verify(a)
	run(t, w, other, Action{Kind: "recall"})
	if v := w.preview(0, a); !v.OK || v.March.Exchange != 9 || !v.Forecast.Won || p.ExchangeAt != 0 || p.AP != ap {
		t.Fatal("incorrect swap quote", v.Reason)
	}
	run(t, w, p, a)
	if ok := w.preview(1, attack); ok.OK || ok.Reason != "目标已在交战中" {
		t.Fatal("pledge was targeted", ok)
	}
	run(t, w, p, Action{Kind: "recall"})
	if w.site(9).Owner != 0 || p.ExchangeAt != 0 || w.expansionAt(p) != until {
		t.Fatal("recall released a holding")
	}
	// An unsuccessful assault also retains the station and its existing
	// hour credit. It still spends AP and repairs the defeated unit.
	weak := a
	weak.Force = Squad{1}
	run(t, w, p, weak)
	step(w, p.March.End-w.War, true)
	if p.Battles[0].Won || w.site(9).Owner != 0 || p.ExchangeAt != 0 || w.site(9).HeldSince != a.ExchangeSince || p.Repairing.count() != 1 || w.expansionAt(p) != until {
		t.Fatal("defeat traded a holding")
	}
}

func TestExchangeSettlementAfterReload(t *testing.T) {
	w := frontierWorld()
	a := prepareExchange(t, w)
	p := &w.Players[0]
	previous := p.LastExpansion
	run(t, w, p, a)
	end := p.March.End
	p.March.Exchange = 6
	if w.validate() == nil {
		t.Fatal("invalid pledge")
	}
	p.March.Exchange = 9
	step(w, p.March.Arrive-w.War+20, true)
	w = roundTripWorld(t, w)
	step(w, 3*Day, false)
	if w.site(9).Owner != 0 || w.site(6).Owner != -1 {
		t.Fatal("host downtime completed exchange")
	}
	step(w, end-w.War, true)
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	if w.site(9).Owner != -1 || w.site(9).HeldSince != 0 || w.site(6).Owner != 0 || w.site(6).HeldSince != w.Time || p.ExchangeAt != w.War+Day || p.LastExpansion != previous || w.lands(p) != 3 || w.protected(p) || p.Totals.Lost != 0 {
		t.Fatal("exchange was not atomic")
	}
	if err := w.validate(); err != nil {
		t.Fatal(err)
	}
}
func TestExpansionClockAndLeader(t *testing.T) {
	w := frontierWorld()
	a := prepareExchange(t, w)
	p := &w.Players[0]
	before := w.expansionAt(p)
	for _, x := range []struct {
		id   int
		wait int
	}{{0, 1}, {15, 2}, {18, 3}, {21, 4}, {24, 5}} {
		if x.id > 0 {
			w.site(x.id).Owner = 0
		}
		if w.expansionAt(p) != p.LastExpansion+x.wait*Day {
			t.Fatal("bad cooldown", x)
		}
	}
	for _, id := range []int{15, 18, 21, 24} {
		w.site(id).Owner = -1
	}
	// Neutral expeditions, construction and manual defense are unaffected.
	camp := Action{Kind: "dispatch", ID: 2, Force: p.Troops}
	if !w.preview(0, camp).OK || !w.preview(0, Action{Kind: "defense", Index: 1}).OK {
		t.Fatal("blocked AI play")
	}
	run(t, w, p, Action{Kind: "build", Item: "tower", At: Point{36, 20}})
	w.site(6).Owner = 1
	a.ExpectedOwner, a.Confirm = 3, true
	if w.preview(0, a).OK {
		t.Fatal("swapped against a small faction")
	}
	for _, id := range []int{12, 15, 18, 21} {
		w.site(id).Owner = 1
	}
	if !w.preview(0, a).OK {
		t.Fatal("leader immune", w.preview(0, a).Reason)
	}
	w.site(21).Owner = -1
	if _, err := w.command(p, a); err == nil {
		t.Fatal("no longer a leader")
	}
	w.site(6).Owner = -1
	a.Confirm, a.ExpectedOwner = false, 1
	step(w, before-w.War-1, true)
	if w.expansionAt(p) != w.War+1 {
		t.Fatal("early expiration")
	}
	step(w, 1, true)
	if _, err := w.command(p, a); err == nil || w.site(9).Owner != 0 {
		t.Fatal("expired order spent station")
	}
	a.Exchange, a.ExchangeSince, a.ConfirmExchange = 0, 0, false
	if w.site(6).Infested {
		a.ExpectedOwner = -1
	}
	run(t, w, p, a)
}

func matureFront(t *testing.T, w *World) {
	t.Helper()
	outposts(t, w)
	p := &w.Players[0]
	for _, id := range []int{6, 9, 12, 15, 18, 21} {
		s := w.site(id)
		p.reveal(s.Point, 9)
		s.Owner = p.ID
	}
}

func TestExpansionDelayForecastAndTime(t *testing.T) {
	for n, days := range []int{0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 7, 7, 7} {
		if expansionDelay(n) != days*Day {
			t.Fatalf("delay at %d holdings", n)
		}
	}
	w := frontierWorld()
	matureFront(t, w)
	p := &w.Players[0]
	a := Action{Kind: "dispatch", ID: 3, Force: p.Troops}
	if v := w.preview(0, a); !v.OK || v.ExpansionDelay != Week || w.expansionAt(p) != 0 {
		t.Fatal("preview changed clock or missed cost", v)
	}
	run(t, w, p, a)
	step(w, Hour, true)
	if w.lands(p) != 9 || w.expansionAt(p) != p.LastExpansion+Week {
		t.Fatal("missing weekly ceiling")
	}
	end := w.expansionAt(p)
	now := w.War
	step(w, Week, false)
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	if w.expansionAt(p) != end || w.War != now {
		t.Fatal("outage counted as military activity")
	}
	// When territory is lost, existing orders, the timestamp and the
	// offline clock are untouched. Recalculate against actual holdings.
	w.site(21).Owner = -1
	if w.expansionAt(p) != end-Day || p.LastExpansion != end-Week {
		t.Fatal("loss did not reduce wait")
	}
	if v := w.preview(0, Action{Kind: "dispatch", ID: 2, Force: p.Troops}); !v.OK || v.ExpansionDelay != 0 {
		t.Fatal("blocked normal camp attack", v)
	}
}

func TestExpansionPreviewExcludesExchange(t *testing.T) {
	w := frontierWorld()
	a := prepareExchange(t, w)
	v := w.preview(0, a)
	if !v.OK || v.ExpansionDelay != 0 || v.March.Exchange != a.Exchange {
		t.Fatal(v)
	}
}
