package main

import "errors"

const mechStep = 6

// The pilot uses the same uptime clock as deployed units. Manual key repeats
// replace the next destination, never the clock, and cannot speed up travel.
func (w *World) walking() bool {
	for i := range w.Players {
		if len(w.Players[i].Route) > 0 {
			return true
		}
	}
	return false
}

func (w *World) travelTime(p *Player) int {
	if len(p.Route) == 0 {
		return 0
	}
	return len(p.Route)*mechStep - w.War%mechStep
}

func (p *Player) stop() {
	p.Route = nil
	p.Waypoints = nil
	p.Avoid = nil
	p.Mission = ""
	p.ScoutSeat = 0
	p.SearchTarget = 0
}

func (p *Player) setRoute(path []Point, mission string) {
	p.stop()
	if len(path) > 0 {
		p.Route = path
		p.Mission = mission
	}
}

func (w *World) planWalk(p *Player, goal func(Point) bool) ([]Point, bool) {
	g := w.knownGrid(p)
	return routeFrom(p, &g, goal)
}

func routeFrom(p *Player, g *lanes, goal func(Point) bool) ([]Point, bool) {
	var f flood
	dest, ok := f.reach(g, p.ID, []Point{p.Mech}, goal)
	if !ok {
		return nil, false
	}
	return f.path(dest)[1:], true
}

func (w *World) contactGoal(id int) func(Point) bool {
	home := w.Players[id].Home
	return func(pt Point) bool { return withinRadius(home, pt, 7) }
}

func (w *World) navigate(p *Player, a Action) (string, error) {
	var goal func(Point) bool
	var msg, mission string
	switch a.Kind {
	case "survey":
		goal = func(pt Point) bool { return p.Seen[pt.idx()] == 0 }
		mission = "survey"
		msg = "自动探索一次，抵达未勘探区域后停下"
	case "scout":
		if !between(a.Index, 0, 3) || p.ID == a.Index {
			return "", errors.New("请选择要侦察的阵营")
		}
		goal = w.contactGoal(a.Index)
		mission = "scout"
		msg = "机甲将循信号侦察，不会发起进攻"
	case "home":
		at := p.hqExit()
		if a.Enable {
			if w.Level < 4 {
				return "", errors.New("世界 4 级开放快速返航")
			}
			if w.War < p.RecallAt {
				return "", errors.New("快速返航还在冷却")
			}
			if p.Mech == at {
				return "", errors.New("机甲已在基地")
			}
			p.stop()
			p.Mech = at
			p.RecallAt = w.War + Hour
			p.reveal(at, 7)
			p.log(w.Time, "机甲已快速返回指挥中心")
			return "机甲已返回基地", nil
		}
		goal = pointGoal(at, false)
		mission = "home"
		msg = "机甲正在返回基地"
	default:
		at := a.At
		if a.Kind == "step" {
			mission = "step"
			if !between(a.Dir, 0, 3) {
				return "", errors.New("方向无效")
			}
			d := directions[a.Dir]
			at = p.Mech.add(d.X, d.Y)
		}
		if !at.valid() {
			return "", errors.New("超出地图范围")
		}
		goal = pointGoal(at, false)
		if a.Kind == "explore" {
			msg = "已派遣机甲"
		}
	}
	path, ok := w.planWalk(p, goal)
	if !ok || a.Kind == "step" && len(path) != 1 {
		if a.Kind == "survey" {
			return "", errors.New("可达地区已探索完毕")
		}
		return "", errors.New("机甲无法到达")
	}
	p.setRoute(path, mission)
	if p.Mission == "scout" {
		p.ScoutSeat = a.Index
	}
	if len(path) == 0 {
		return "机甲已在目标附近", nil
	}
	return msg, nil
}

func (p *Player) hqExit() Point {
	for _, b := range p.Buildings {
		if b.Kind == "hq" {
			return b.exit()
		}
	}
	return p.Home
}

func (w *World) blocked(p *Player, at Point) bool {
	if !pass(at) || !w.areaOpen(at) {
		return true
	}
	for j := range w.Players {
		for _, b := range w.Players[j].Buildings {
			if b.has(at) && !(p.ID == j && b.Kind == "gate") {
				return true
			}
		}
	}
	return false
}

// Keep observed obstacles for this trip so rounding the corner of a large
// wall cannot make the pilot turn back to a previously blocked tile.
func (w *World) detour(p *Player, goal func(Point) bool) ([]Point, bool) {
	g := w.knownGrid(p)
	sight := w.sight(p)
	var blocked [N * N]bool
	for _, cell := range p.Avoid {
		if !sight.sees(atIndex(cell)) {
			blocked[cell] = true
		}
	}
	for i := range w.Players {
		if i == p.ID {
			continue
		}
		for _, b := range w.Players[i].Buildings {
			if !sight.sees(b.Point) {
				continue
			}
			for y := range catalog[b.Kind].Size {
				for x := range catalog[b.Kind].Size {
					blocked[b.Point.add(x, y).idx()] = true
				}
			}
		}
	}
	p.Avoid = p.Avoid[:0]
	for cell, avoid := range blocked {
		if avoid {
			p.Avoid = append(p.Avoid, cell)
			g[cell] = 0
		}
	}
	if p.Mission == "recon" {
		route, err := reconPath(p, &g, p.Waypoints)
		return route, err == nil
	}
	return routeFrom(p, &g, goal)
}

func (w *World) walk() bool {
	changed := false
	for i := range w.Players {
		p := &w.Players[i]
		if len(p.Route) == 0 {
			continue
		}
		changed = true
		if w.blocked(p, p.Route[0]) {
			dest := p.Route[len(p.Route)-1]
			// Re-plan only with current visibility. Even the endpoint may be
			// blocked, so a recon mission seeks another vantage point.
			goal := pointGoal(dest, false)
			if p.Mission == "scout" {
				goal = w.contactGoal(p.ScoutSeat)
			}
			path, ok := w.detour(p, goal)
			if !ok || len(path) == 0 {
				p.stop()
				p.log(w.Time, "路径已变化，机甲停止移动")
				continue
			}
			p.Route = path
			p.log(w.Time, "前方有障碍，机甲已重新规划路线")
		}
		p.Mech = p.Route[0]
		p.Route = p.Route[1:]
		var newContacts []int
		for j := range w.Players {
			o := &w.Players[j]
			if i != j && p.Seen[o.Home.idx()] == 0 && dist(o.Home, p.Mech) <= 7 {
				newContacts = append(newContacts, j)
			}
		}
		p.reveal(p.Mech, 7)
		p.observeStops(w.Time)
		for _, j := range newContacts {
			o := &w.Players[j]
			if p.Seen[o.Home.idx()] != 0 {
				p.log(w.Time, "已定位%s的家园 (%d, %d)", o.Name, o.Home.X, o.Home.Y)
			}
		}
		if len(p.Route) > 0 {
			continue
		}
		target, mission := p.SearchTarget, p.Mission
		p.stop()
		if target != 0 {
			if _, err := w.salvage(p, target, false); err != nil {
				p.log(w.Time, "自动搜寻暂停，遗迹已保留 · %s", err)
			}
		} else if mission == "island" && p.Mech.area() > 0 {
			p.log(w.Time, "机甲已抵达%s，可继续勘探", islands[p.Mech.area()-1].Name)
		} else if mission == "survey" {
			p.log(w.Time, "勘探完成，机甲停驻 (%d, %d)", p.Mech.X, p.Mech.Y)
		} else if mission == "scout" {
			p.log(w.Time, "信号侦察完成，机甲已就位")
		}
	}
	return changed
}

func (w *World) pilotAvailable(p *Player) error {
	if d := w.duelFor(p.ID); d != nil && d.Fight != nil {
		return errors.New("机甲正在野外约战，可继续建设和指挥军队")
	}
	if p.March != nil && p.March.Pilot {
		return errors.New("机甲正在参战，可继续建设和指挥军队")
	}
	if p.PilotRepair > w.Time {
		return errors.New("机甲正在指挥中心维修，可继续建设和指挥军队")
	}
	return nil
}

// The pilot never occupies an army slot. It joins at contact on site,
// independently of the units on their way from the barracks.
func (w *World) pilotOutcome(p *Player, r *BattleRecord, u Fighter) {
	r.Pilot = true
	p.Totals.PilotFights++
	if (r.Won || r.Draw) && u.HP > 0 {
		p.log(w.Time, "机甲协同作战完成，仍在原地待命")
		return
	}
	p.Totals.PilotLosses++
	p.stop()
	p.Mech = p.hqExit()
	p.PilotRepair = w.Time + 300
	r.PilotDown = true
	p.log(w.Time, "机甲受损，已返回指挥中心，5 分钟后可再次行动")
}
