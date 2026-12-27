package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func outposts(t *testing.T, w *World) (int, int) {
	t.Helper()
	p := &w.Players[0]
	p.Auto = [3]bool{}
	src, dst := Point{33, 20}, Point{34, 5}
	open := func(at Point) int {
		run(t, w, p, Action{Kind: "explore", At: at.add(1, 4)})
		step(w, 1200, true)
		run(t, w, p, Action{Kind: "build", Item: "outpost", At: at})
		return w.Next
	}
	id := open(src)
	run(t, w, p, Action{Kind: "build", Item: "tower", At: src.add(3, 0), Dir: 1})
	run(t, w, p, Action{Kind: "build", Item: "repair", At: src.add(-2, 0)})
	run(t, w, p, Action{Kind: "build", Item: "wall", At: src.add(-1, 3), To: src.add(2, 3)})
	run(t, w, p, Action{Kind: "convert", ID: w.Next - 2})
	run(t, w, p, Action{Kind: "build", Item: "radar", At: src.add(0, -4)})
	return id, open(dst)
}
func TestLayoutCaptureAndRebuild(t *testing.T) {
	w := frontierWorld()
	src, dst := outposts(t, w)
	p := &w.Players[0]
	money := p.Metal
	save := Action{Kind: "layout", Index: 1, ID: src}
	run(t, w, p, save)
	if len(p.layout(1)) != 7 || p.Metal != money || !validLayout(p.layout(1)) || p.LayoutRev != [3]int{0, 1, 0} {
		t.Fatal("snapshot changed money or omitted an item")
	}
	if _, err := w.command(p, save); err == nil {
		t.Fatal("blind overwrite")
	}
	run(t, w, p, Action{Kind: "layout", Index: 2, ID: src})
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	a := Action{Kind: "rebuild", Index: 1, ID: dst, LayoutRev: 1}
	noChange := func(a Action, expected string) {
		t.Helper()
		b, _ := json.Marshal(w)
		_, err := w.command(p, a)
		c, _ := json.Marshal(w)
		if err == nil || !strings.Contains(err.Error(), expected) || !bytes.Equal(b, c) {
			t.Fatalf("expected rollback %s, got %v", expected, err)
		}
	}
	before, _ := json.Marshal(w)
	v := w.preview(0, a)
	after, _ := json.Marshal(w)
	if !bytes.Equal(before, after) || v.OK || len(v.Layout) != 7 || v.Layout[6].State != "blocked" || v.Cost != 240 || v.Count != 7 || v.Blocked == nil || *v.Blocked != (Point{34, 1}) {
		t.Fatal(v)
	}
	noChange(a, "雷达")
	a.Dir = 1
	v = w.preview(0, a)
	if !v.OK || v.Layout[6].Point != (Point{39, 5}) || v.Layout[0].Point != (Point{35, 8}) || v.Layout[0].Dir != 2 || v.Layout[1].Point != (Point{34, 3}) || v.Cost != 240 {
		t.Fatal(v)
	}
	noChange(a, "预览")
	a.ExpectedCost = 239
	a.Confirm = true
	noChange(a, "复建费用")
	a.ExpectedCost = 240
	p.Metal = 239
	noChange(a, "金属不足")
	p.Metal = money
	run(t, w, p, a)
	end := p.building(w.Next)
	if p.Metal != money-240 || end.Kind != "radar" || end.Zone != dst || end.Paid != 80 || len(p.layout(1)) != 7 || p.layout(1)[0].Dir != 1 {
		t.Fatal("construction, accounting or alias", end)
	}
	if v = w.preview(0, a); v.OK || v.Count != 0 || v.Cost != 0 || v.Layout[2].State != "same" {
		t.Fatal("duplicate bill", v)
	}
	noChange(a, "没有需要")
	run(t, w, p, Action{Kind: "remove", ID: end.ID})
	v = w.preview(0, a)
	if !v.OK || v.Count != 1 || v.Cost != 80 || v.Layout[6].State != "build" {
		t.Fatal("partial reuse not credited", v)
	}
	noChange(a, "费用")
	a.ExpectedCost = 80
	run(t, w, p, a)
	if p.Metal != money-280 {
		t.Fatal("incorrect salvage/rebuild")
	}
	save.Confirm = true
	save.LayoutRev = 1
	run(t, w, p, save)
	noChange(a, "蓝图已更新")
	if p.LayoutRev[2] != 1 || p.LayoutRev[1] != 2 {
		t.Fatal(p.LayoutRev)
	}
	roundTripWorld(t, w)
}
func TestLayoutSelectiveConstruction(t *testing.T) {
	w := frontierWorld()
	src, dst := outposts(t, w)
	p := &w.Players[0]
	run(t, w, p, Action{Kind: "layout", Index: 2, ID: src})
	a := Action{Kind: "rebuild", LayoutRev: 1, Index: 2, ID: dst, Omit: "0000001", Enable: true, Confirm: true, ExpectedCost: 160}
	v := w.preview(0, a)
	if !v.OK || v.Cost != 160 || v.Count != 6 || v.Layout[6].State != "omit" || v.Layout[0].Dir != 3 || v.Layout[0].Point != (Point{32, 5}) || v.Layout[1].Point != (Point{36, 5}) {
		t.Fatal(v)
	}
	expected := p.Metal - v.Cost
	run(t, w, p, a)
	if p.Metal != expected || p.Totals.Built != 1000 || p.building(w.Next).Zone != dst || p.count("radar") != 1 {
		t.Fatal("charge or deselection", p.Totals)
	}
	n := w.Next
	a.Omit = ""
	a.Dir = 2
	if _, err := w.command(p, a); err == nil || w.Next != n || p.Metal != expected {
		t.Fatal("overlapping order not rolled back")
	}
	roundTripWorld(t, w)
}
func TestLayoutPersistenceAndIsolation(t *testing.T) {
	w := frontierWorld()
	src, dst := outposts(t, w)
	p := &w.Players[0]
	for _, a := range []Action{{Kind: "layout", ID: src}, {Kind: "layout", ID: src, Index: 3}, {Kind: "layout", ID: dst, Index: 2}, {Kind: "layout", ID: src + 1, Index: 1}} {
		if _, err := w.command(p, a); err == nil {
			t.Fatal("invalid layout", a)
		}
	}
	run(t, w, p, Action{Kind: "layout", ID: src, Index: 1})
	prior := p.layout(1)[0]
	run(t, w, p, Action{Kind: "remove", ID: src + 1})
	if p.layout(1)[0] != prior {
		t.Fatal("layout aliased active buildings")
	}
	for _, a := range []Action{{Kind: "rebuild", ID: dst, Index: 1, LayoutRev: 1, Dir: 4}, {Kind: "rebuild", ID: dst, Index: 1, LayoutRev: 1, Omit: "000000X"}, {Kind: "rebuild", ID: dst, Index: 1, LayoutRev: 1, Omit: "1"}, {Kind: "rebuild", ID: dst, Index: 1, LayoutRev: 1, Omit: "1111111"}} {
		if w.preview(0, a).OK {
			t.Fatal("invalid selection", a)
		}
	}
	if _, err := w.command(&w.Players[2], Action{Kind: "layout", Index: 1, ID: src}); err == nil {
		t.Fatal("foreign snapshot")
	}
	p.Blueprint = []Building{{Kind: "tower", Point: Point{2, 3}, ID: 208, Zone: 45, Paid: 60, Dir: 2}}
	w.Version = 9
	w = roundTripWorld(t, w)
	p = &w.Players[0]
	if p.LayoutRev[0] != 1 || p.Blueprint[0].Paid != 0 || p.Blueprint[0].ID != 0 || p.Blueprint[0].Zone != 0 || p.Blueprint[0].Dir != 2 {
		t.Fatal("legacy metadata migration")
	}
	for _, b := range []Building{{Kind: "hq", Point: Point{4, 4}}, {Kind: "radar", Point: Point{0, 1}}, {Kind: "tower", Point: Point{-7, 0}}, {Kind: "repair", Point: Point{6, 2}}, {Kind: "wall", Point: Point{5, 1}, Paid: 10}, p.Blueprint[0]} {
		p.Blueprint = append(p.Blueprint, b)
		if w.validate() == nil {
			t.Fatal("malformed saved layout", b)
		}
		p.Blueprint = p.Blueprint[:1]
	}
}

func TestRebuildCannotSealAnotherSeatAndCannotIgnoreALock(t *testing.T) {
	w := frontierWorld()
	p := &w.Players[0]
	center := Point{33, 20}
	p.reveal(center, 10)
	run(t, w, p, Action{Kind: "build", Item: "outpost", At: center})
	id := w.Next
	other := &w.Players[1]
	other.Mech = center.add(3, 2)
	other.reveal(other.Mech, 7)
	for _, d := range directions {
		p.Layouts[0] = append(p.Layouts[0], Building{Kind: "wall", Point: Point{3 + d.X, 2 + d.Y}})
	}
	p.LayoutRev[1] = 1
	a := Action{Kind: "rebuild", ID: id, Index: 1, LayoutRev: 1, ExpectedCost: 20, Confirm: true}
	old, _ := json.Marshal(w)
	v := w.preview(0, a)
	_, err := w.command(p, a)
	after, _ := json.Marshal(w)
	if v.OK || !strings.Contains(v.Reason, "公共通道") || err == nil || !bytes.Equal(old, after) {
		t.Fatal("must roll back the entire ring", v.Reason, err)
	}
	a.Omit = "0100"
	a.ExpectedCost = 15
	if v = w.preview(0, a); !v.OK {
		t.Fatal("opening a gap should make the plan valid", v.Reason)
	}
	run(t, w, other, Action{Kind: "dispatch", Enemy: 0, Index: id, Force: other.Troops, Confirm: true})
	if v = w.preview(0, a); v.OK || !strings.Contains(v.Reason, "锁定") {
		t.Fatal("ignored attack lock", v)
	}
	if _, err = w.command(p, a); err == nil || w.Next != id || p.Totals.Built != 300 {
		t.Fatal("ignored siege")
	}
	run(t, w, other, Action{Kind: "recall"})
	run(t, w, p, a)
	if !w.canExit(other) || w.Next != id+3 || p.Totals.Built != 315 {
		t.Fatal("partial plan")
	}
	roundTripWorld(t, w)
}
