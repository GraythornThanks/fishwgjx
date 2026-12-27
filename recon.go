package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// Bound the order at the API boundary and keep it comparable for receipt
// replays. The wire format is a plain list of one to three coordinates.
const maxStops = 3

type stops struct {
	count  int
	points [maxStops]Point
}

func (s *stops) UnmarshalJSON(data []byte) error {
	var a []Point
	if err := json.Unmarshal(data, &a); err != nil {
		return err
	}
	if !between(len(a), 1, maxStops) {
		return errors.New("请选择一至三处巡察目标")
	}
	*s = stops{count: len(a)}
	copy(s.points[:], a)
	return nil
}
func (s stops) MarshalJSON() ([]byte, error) { return json.Marshal(s.list()) }
func (s stops) list() []Point                { return s.points[:s.count] }

func nearStop(at, target Point) bool {
	return at.area() == target.area() && dist(at, target) <= 3
}
func (w *World) reconTargets(points []Point) error {
	if !between(len(points), 1, maxStops) {
		return errors.New("请选择一至三处巡察目标")
	}
	for i, pt := range points {
		if !pt.valid() || !w.areaOpen(pt) {
			return fmt.Errorf("第 %d 处不在已开放战区内", i+1)
		}
		if slices.Contains(points[:i], pt) {
			return errors.New("巡察目标不能重复")
		}
	}
	return nil
}

// Freeze sight at the real starting location for all legs. Searching from
// a hypothetical later stop must not expose obstacles hidden by the fog.
func reconPath(p *Player, g *lanes, points []Point) ([]Point, error) {
	var path []Point
	at := p.Mech
	var f flood
	for i, pt := range points {
		if nearStop(at, pt) {
			continue
		}
		dest, ok := f.reach(g, p.ID, []Point{at}, func(stop Point) bool { return nearStop(stop, pt) })
		if !ok {
			return nil, fmt.Errorf("无法接近第 %d 处，请调整路线", i+1)
		}
		path = append(path, f.path(dest)[1:]...)
		at = dest
	}
	if len(path) == 0 {
		return nil, errors.New("机甲已在所选目标附近")
	}
	return path, nil
}
func (w *World) planRecon(p *Player, targets []Point) ([]Point, error) {
	if err := w.pilotAvailable(p); err != nil {
		return nil, err
	}
	if len(p.Route) > 0 {
		return nil, errors.New("机甲正在移动，请先停止当前任务")
	}
	if err := w.reconTargets(targets); err != nil {
		return nil, err
	}
	g := w.knownGrid(p)
	return reconPath(p, &g, targets)
}
func (w *World) recon(p *Player, a Action) (string, error) {
	points := a.Waypoints.list()
	path, err := w.planRecon(p, points)
	if err != nil {
		return "", err
	}
	p.setRoute(path, "recon")
	p.Waypoints = points
	p.observeStops(w.Time)
	return fmt.Sprintf("机甲已出发 · 巡察 %d 处", len(p.Waypoints)), nil
}
func (p *Player) observeStops(now int) {
	for len(p.Waypoints) > 0 && nearStop(p.Mech, p.Waypoints[0]) {
		t := p.Waypoints[0]
		p.Waypoints = p.Waypoints[1:]
		p.log(now, "已巡察 (%d, %d) · 剩余 %d 处", t.X, t.Y, len(p.Waypoints))
	}
}
func (w *World) validRecon(p *Player) bool {
	if p.Mission != "recon" {
		return len(p.Waypoints) == 0
	}
	if len(p.Route) == 0 || p.SearchTarget != 0 || w.reconTargets(p.Waypoints) != nil {
		return false
	}
	targets := p.Waypoints
	prev := p.Mech
	for _, pt := range p.Route {
		var links [4 + len(islands)]Point
		n := neighbors(prev, p.ID, &links)
		if !slices.Contains(links[:n], pt) || !pass(pt) || len(targets) == 0 {
			return false
		}
		for len(targets) > 0 && nearStop(pt, targets[0]) {
			targets = targets[1:]
		}
		prev = pt
	}
	return len(targets) == 0
}
