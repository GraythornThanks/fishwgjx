package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func armyTrial(w *World, force Squad, batteries []Battery, tactic int) *Combat {
	p := &w.Players[1]
	m := &March{Kind: "pvp", Enemy: 0, Force: force, Batteries: batteries, Tactic: tactic}
	c := w.prepareCombat(p, m, w.garrison(&w.Players[0]))
	c.simulate()
	return c
}
func TestFormationAndOrdersMatter(t *testing.T) {
	w := startWorld()
	batteries := []Battery{{Shots: 3}, {Shots: 3}}
	light := Squad{0, 4, 0, 4, 4}
	if armyTrial(w, light, batteries, balanced).tookPoint() || !armyTrial(w, light, batteries, guarded).tookPoint() {
		t.Fatal("a covered advance should be meaningful under crossfire")
	}
	if !armyTrial(w, Squad{0, 4, 4, 0, 4}, batteries, balanced).tookPoint() {
		t.Fatal("a spearhead with armor should survive")
	}
}

func TestTemporalCombatReplay(t *testing.T) {
	w := startWorld()
	for i := range w.Keys {
		w.Keys[i] = randomCode(5)
	}
	a := &w.Players[1]
	site := w.site(3)
	site.Owner = 0
	a.reveal(site.Point, 6)
	run(t, w, a, Action{Kind: "dispatch", ID: site.ID, Force: a.Troops, Confirm: true})
	step(w, a.March.Arrive+25, true)
	c := w.Fights[1]
	if c == nil || c.Round != 2 || w.Players[0].Guarding.count() == 0 {
		t.Fatal("troops never engaged")
	}
	if w.Players[0].population() != 12 || a.population() != 12 {
		t.Fatal("troops counted twice")
	}
	run(t, w, a, Action{Kind: "tactic", ID: site.ID, Tactic: focusFire})
	data, _ := json.Marshal(w)
	b, _, err := decodeWorld(data)
	if err != nil {
		t.Fatal(err)
	}
	step(w, Day, false)
	step(b, Day, false)
	if w.Fights[1].Round != 2 {
		t.Fatal("war advanced with host closed")
	}
	step(w, 65, true)
	for range 65 {
		step(b, 1, true)
	}
	if !reflect.DeepEqual(w, b) {
		t.Fatal("different combat when replayed in one-second steps")
	}
	if w.Fights[1] != nil || w.Players[0].Guarding.count() != 0 || len(a.Battles) != 1 || a.population() != 12 || w.Players[0].population() != 12 {
		t.Fatal("unit conservation or duplicate report")
	}
	step(w, 2*Hour, false)
	if a.Troops.count() != 12 || w.Players[0].Troops.count() != 12 {
		t.Fatal("permanent damage")
	}
}

func spar(a, b Squad, order int) *Combat {
	c := &Combat{Orders: [2]int{order, balanced}}
	c.deploy(a, 0, 0, 100, 100)
	c.deploy(b, 1, 1, 100, 100)
	c.opening(nil)
	c.simulate()
	return c
}
func TestUnitCountersAndSymmetry(t *testing.T) {
	for _, pair := range [][2]int{{scout, drone}, {assault, scout}, {tank, assault}, {artillery, tank}, {drone, artillery}, {drone, tank}} {
		var a, b Squad
		a[pair[0]] = 12
		b[pair[1]] = 12
		won := spar(a, b, balanced)
		lost := spar(b, a, balanced)
		if !won.tookPoint() || lost.tookPoint() || won.Round != lost.Round {
			t.Fatalf("counter no longer works: %v", pair)
		}
		for i, r := range won.Summary {
			other := lost.Summary[i]
			if r.HP[0] != other.HP[1] || r.HP[1] != other.HP[0] {
				t.Fatal("seat ordering biased a volley", pair)
			}
		}
	}
}
func TestBatteriesOnlyFireAlongTheApproach(t *testing.T) {
	for _, pos := range []Point{{36, 20}, {28, 26}} {
		w := startWorld()
		def, att := &w.Players[0], &w.Players[1]
		q := Point{33, 20}
		def.reveal(q, 12)
		run(t, w, def, Action{Kind: "build", Item: "outpost", At: q})
		id := w.Next
		run(t, w, def, Action{Kind: "build", Item: "tower", At: pos})
		att.Mech = q.add(0, 3)
		a := Action{Kind: "dispatch", Index: id, Enemy: 0, Confirm: true, Force: Squad{2, 3, 2, 1, 2}}
		view := w.preview(att.ID, a)
		if !view.OK || view.Forecast != nil || att.AP != 6 || att.March != nil {
			t.Fatal("pvp preview", view)
		}
		run(t, w, att, a)
		m := att.March
		if !reflect.DeepEqual(view.March, m) {
			t.Fatal("moving target without any world changes")
		}
		if pos.X == 36 {
			first := m.Batteries[0].First
			step(w, first-1, true)
			if len(m.Hits) != 0 {
				t.Fatal("fired before route reached range")
			}
			step(w, 1, true)
			if len(m.Hits) != 1 || m.Hits[0].Damage < 1 {
				t.Fatal("no damage at first intercept")
			}
		}
		step(w, m.End-w.War, true)
		r := att.Battles[0]
		t.Log("tower", pos, "first shot", r.FirstShot, "salvos", r.Salvos, "attack capture", r.Won)
		if pos.X == 36 {
			if r.Salvos < 1 || r.Towers != 1 || r.FirstShot <= 0 || r.FirstShot >= m.Arrive || r.Won {
				t.Fatal("correctly positioned tower failed to defend")
			}
		} else if r.Salvos != 0 || !r.Won {
			t.Fatal("tower outside path provided defense")
		}
	}
}

func TestShortestDepartureAndPreview(t *testing.T) {
	w := startWorld()
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "build", Item: "barracks", At: p.Home.add(7, 5)})
	closer := p.building(w.Next).exit()
	run(t, w, p, Action{Kind: "build", Item: "barracks", At: p.Home.add(-7, -7)})
	a := Action{Kind: "dispatch", ID: 2, Force: p.Troops}
	v := w.preview(p.ID, a)
	if !v.OK || v.March.Route[0] != closer || v.Forecast == nil || !v.Forecast.Won || v.March.Arrive < 75 {
		t.Fatal("departure", v)
	}
	run(t, w, p, a)
	step(w, p.March.End, true)
	r := p.Battles[0]
	if r.Won != v.Forecast.Won || r.Damaged.count() != v.Forecast.Damaged || len(r.Rounds) != v.Forecast.Rounds+1 {
		t.Fatal("forecast mismatch")
	}
}

func TestSimultaneousRaidsStopAfterFirstLoss(t *testing.T) {
	w := startWorld()
	for _, id := range []int{3, 6, 9} {
		w.site(id).Owner = 0
	}
	for i, id := range []int{3, 6, 9} {
		p := &w.Players[i+1]
		p.reveal(w.site(id).Point, 6)
		run(t, w, p, Action{Kind: "dispatch", ID: id, Force: p.Troops, Confirm: true})
	}
	step(w, 2*Hour, true)
	def := &w.Players[0]
	if w.lands(def) != 2 || def.Totals.Lost != 1 || def.Guarding.count() != 0 {
		t.Fatal("multiple losses", def.Totals)
	}
	refunded := 0
	for i := 1; i <= 3; i++ {
		p := &w.Players[i]
		if p.AP == 6 {
			refunded++
		}
		if p.March != nil || w.Fights[i] != nil || p.population() != 12 {
			t.Fatal("stranded reserved units")
		}
	}
	if refunded != 2 {
		t.Fatal("expected both other raids to abort immediately", refunded)
	}
}

func TestTransferWhileChoosingTarget(t *testing.T) {
	w := startWorld()
	s := w.site(3)
	p := &w.Players[0]
	a := Action{Kind: "dispatch", ID: s.ID, Force: p.Troops, ExpectedOwner: 1, Confirm: true}
	if !w.preview(0, a).OK {
		t.Fatal("neutral preview rejected")
	}
	s.Owner = 1
	if _, err := w.command(p, a); err == nil || p.March != nil || p.AP != 6 {
		t.Fatal("attacked a new owner without reconfirmation")
	}
}

func TestMarchMigrationAndRecovery(t *testing.T) {
	w := startWorld()
	for i := range w.Keys {
		w.Keys[i] = randomCode(5)
	}
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "dispatch", ID: 2, Force: p.Troops})
	m := p.March
	step(w, m.Arrive+31, true)
	w.Version = 3
	m.Times = nil
	m.TargetAt = Point{}
	w.Fights[0] = nil
	data, _ := json.Marshal(w)
	migrated, version, err := decodeWorld(data)
	if err != nil || version != 3 {
		t.Fatal(version, err)
	}
	next := &migrated.Players[0]
	if next.March.End != m.End || next.March.TargetAt != w.site(2).Point {
		t.Fatal("changed legacy ETA or destination")
	}
	step(migrated, m.End-w.War, true)
	if next.March != nil || next.population() != 12 || next.AP != 5 {
		t.Fatal("lost a legacy deployment")
	}
}
