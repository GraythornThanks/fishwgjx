package main

import (
	"errors"
	"slices"
)

// Four bits per cell describe passability for the four seats. Gates allow
// their owner only. Every route and placement uses the same terrain rules.
type lanes [N * N]uint8

func (w *World) grid() lanes { return w.knownGrid(nil) }

// Planning through unexplored areas cannot reveal an opponent's hidden
// structures by probing which target cells would fail pathfinding.
func (w *World) knownGrid(observer *Player) (g lanes) {
	for y, row := range ground {
		for x := range len(row) {
			if row[x] != '~' && w.areaOpen(Point{x, y}) {
				g[y*N+x] = 15
			}
		}
	}
	var sight coverage
	if observer != nil {
		sight = w.sight(observer)
	}
	for id := range w.Players {
		for _, b := range w.Players[id].Buildings {
			if observer != nil && observer.ID != id && !sight.sees(b.Point) {
				continue
			}
			var mask uint8
			if b.Kind == "gate" {
				mask = 1 << id
			}
			n := catalog[b.Kind].Size
			for dy := range n {
				for dx := range n {
					g[b.Point.add(dx, dy).idx()] = mask
				}
			}
		}
	}
	return g
}

func atIndex(index int) Point { return Point{index % N, index / N} }

// A queue entry carries only a tile index. A cell is visited once and its
// predecessor remains available for backtracking the selected route.
type flood struct {
	prev  [N * N]int16
	queue [N * N]int16
}

func (f *flood) reach(g *lanes, id int, starts []Point, stop func(Point) bool) (Point, bool) {
	for i := range f.prev {
		f.prev[i] = -1
	}
	n := 0
	for _, p := range starts {
		if !p.valid() || g[p.idx()]&(1<<id) == 0 || f.prev[p.idx()] >= 0 {
			continue
		}
		f.queue[n] = int16(p.idx())
		f.prev[p.idx()] = int16(p.idx())
		n++
	}
	for head := 0; head < n; head++ {
		index := f.queue[head]
		cell := atIndex(int(index))
		if stop != nil && stop(cell) {
			return cell, true
		}
		var next [4 + len(islands)]Point
		count := neighbors(cell, id, &next)
		for _, v := range next[:count] {
			if !v.valid() {
				continue
			}
			i := v.idx()
			if f.prev[i] != -1 || g[i]&(1<<id) == 0 {
				continue
			}
			f.prev[i] = index
			f.queue[n] = int16(i)
			n++
		}
	}
	return Point{}, false
}
func (f *flood) path(end Point) []Point {
	var route []Point
	for {
		route = append(route, end)
		k := end.idx()
		if f.prev[k] == int16(k) {
			break
		}
		end = atIndex(int(f.prev[k]))
	}
	slices.Reverse(route)
	return route
}

var crossroads = Point{mainland / 2, mainland / 2}

func (w *World) path(id int, start, end Point, escape bool) ([]Point, bool) {
	if escape {
		end = crossroads
	}
	if !start.valid() || !end.valid() {
		return nil, false
	}
	g := w.grid()
	if g[end.idx()]&(1<<id) == 0 {
		return nil, false
	}
	var f flood
	_, ok := f.reach(&g, id, []Point{start}, func(p Point) bool { return p == end })
	if !ok {
		return nil, false
	}
	return f.path(end)[1:], true
}

func (g *lanes) exits(p *Player) error {
	var f flood
	f.reach(g, p.ID, []Point{crossroads}, nil)
	open := func(pt Point) bool { return pt.valid() && f.prev[pt.idx()] >= 0 }
	// A player may fortify an island but never wall off its only
	// transit pad, a personal ruin or a neutral point from another seat.
	for _, land := range islands {
		pad := land.pad(p.ID)
		if g[pad.idx()] == 0 {
			continue
		}
		if !open(land.Origin.add(15, 15)) {
			return errors.New("请保留通往岛屿遗迹的通道")
		}
		for j := range 4 {
			if !open(land.corner(j, 9)) {
				return errors.New("请保留通往岛屿设施的通道")
			}
		}
	}
	if !open(p.Mech) {
		return errors.New("机甲无法通往中央公共通道")
	}
	for _, b := range p.Buildings {
		if (b.Kind == "barracks" || b.Kind == "hq") && !open(b.exit()) {
			return errors.New(catalog[b.Kind].Name + "出口被堵，请旋转或留出通道")
		}
	}
	return nil
}

func (w *World) canExit(p *Player) bool {
	g := w.grid()
	return g.exits(p) == nil
}

// A wall outside the home perimeter can cut off a completely different
// base. Check all four seats, using the actual gate ownership of each one.
func (w *World) checkAccess(owner int) error {
	g := w.grid()
	if err := g.exits(&w.Players[owner]); err != nil {
		return err
	}
	for i := range w.Players {
		if i != owner && g.exits(&w.Players[i]) != nil {
			return errors.New("请为其他阵营保留公共通道")
		}
	}
	return nil
}
