package main

import "errors"

// Only the identity of a clear territorial leader is public. Their holdings,
// garrison, buildings and landing routes still require normal reconnaissance.
func (w *World) territorialLeader() int {
	leader, first, second := -1, 0, 0
	for i := range w.Players {
		if w.Sessions[i] == "" {
			continue
		}
		n := w.lands(&w.Players[i])
		if n > first {
			leader, first, second = i, n, first
		} else if n > second {
			second = n
		}
	}
	if first >= 4 && first-second >= 2 {
		return leader
	}
	return -1
}
func flankRange(start, target Point) bool {
	return start.valid() && target.valid() && start.area() == target.area() && between(dist(start, target), 4, 12)
}

// The pilot marks a single drop tile, never joins the fight or adds troops.
// The normal pathfinder applies walls, interception and the minimum warning.
// A stale forecast must not silently fall back to a regular deployment.
func (w *World) flankPlan(p *Player, at Point, m *March) error {
	if m.Enemy < 0 || m.Enemy != w.territorialLeader() {
		return errors.New("仅可侧击领地明显领先的对手")
	}
	if err := w.pilotAvailable(p); err != nil {
		return err
	}
	if len(p.Route) > 0 || p.Mech != at {
		return errors.New("机甲位置有变化，请停稳后重新预检")
	}
	if !flankRange(at, m.TargetAt) {
		return errors.New("请将机甲停在同一战区距目标 4 至 12 格处")
	}
	if w.blocked(p, at) {
		return errors.New("机甲所在格无法部署")
	}
	if err := w.findApproach(p.ID, []Point{at}, m); err != nil {
		return err
	}
	m.Flank = true
	return nil
}
