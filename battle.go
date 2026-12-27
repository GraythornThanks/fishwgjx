package main

import (
	"errors"
	"sort"
)

var strength = Squad{6, 10, 18, 19, 12}

func (p *Player) forcePower(force Squad) int {
	n := 0
	for i, v := range force {
		n += v * strength[i]
	}
	pct := 100 + (p.Lv[4]-1)*4 + (p.Lv[5]-1)*3
	if p.Special == 2 {
		pct += 6
	}
	return n * pct / 100
}

func (w *World) updateAlliance() {
	if w.AlliedUntil > w.Time {
		return
	}
	w.AlliedUntil = 0
	var ids []int
	for i := range w.Players {
		if w.Sessions[i] != "" {
			ids = append(ids, i)
		}
	}
	if len(ids) < 4 {
		return
	}
	sort.SliceStable(ids, func(i, j int) bool { return w.Players[ids[i]].power() < w.Players[ids[j]].power() })
	if 4*(w.Players[ids[1]].power()+6) < 3*(w.Players[ids[2]].power()+6) {
		w.Allies = [2]int{ids[0], ids[1]}
		w.AlliedUntil = w.Time + Day
		for _, id := range w.Allies {
			w.Players[id].log(w.Time, "两支落后阵营自动结盟，24 小时内互不进攻，前线防御加强")
		}
	}
}
func (w *World) ally(id int) int {
	if w.AlliedUntil > w.Time {
		for k, v := range w.Allies {
			if v == id {
				return w.Allies[1-k]
			}
		}
	}
	return -1
}
func (w *World) defense(id int, at Point) int {
	p := &w.Players[id]
	n := 55 + p.forcePower(defaultSquad(p.Troops))/3
	turrets, walls := 0, 0
	for _, b := range p.Buildings {
		if dist(at, b.Point) > 5 {
			continue
		}
		switch b.Kind {
		case "tower":
			turrets++
		case "wall", "gate":
			walls++
		}
	}
	if w.ally(id) >= 0 {
		n += 13
	}
	if p.Special == 3 {
		n += 8
	}
	return n + min(2, turrets)*12 + min(10, walls)
}

func (w *World) dispatch(p *Player, id, enemy, index int, force Squad, confirm bool) error {
	if p.March != nil {
		return errors.New("已有部队出征")
	}
	if p.AP <= 0 {
		return errors.New("行动点不足，每 4 小时恢复 1 点")
	}
	for i, n := range force {
		if n < 0 || n > p.Troops[i] {
			return errors.New("可用兵力不足")
		}
	}
	if !between(force.count(), 1, 12) {
		return errors.New("请选择 1 至 12 个单位")
	}
	var dest Point
	m := &March{Force: force, Power: p.forcePower(force), Target: id, Enemy: -1, Start: w.War}
	if id != 0 {
		s := w.site(id)
		if s == nil || p.Seen[s.idx()] == 0 || s.Kind != "camp" && s.Kind != "relay" {
			return errors.New("没有找到这个目标")
		}
		if s.Owner == p.ID {
			return errors.New("已由我方控制")
		}
		if s.Ready > w.War {
			return errors.New("敌营正在恢复")
		}
		dest = s.Point
		m.Kind = s.Kind
		m.Enemy = s.Owner
		if s.Kind == "camp" {
			m.Resist = 95
			if s.Name == "赤蚀前锋" {
				m.Resist = 140
			}
		} else {
			m.Resist = 80
		}
	} else {
		if !between(enemy, 0, 3) || enemy == p.ID {
			return errors.New("目标无效")
		}
		b := w.Players[enemy].building(index)
		if b == nil || b.Kind != "outpost" || !p.visible(b.Point) {
			return errors.New("前哨站已离开视野")
		}
		dest = b.Point
		m.Kind = "pvp"
		m.Target = index
		m.Enemy = enemy
	}
	for _, other := range w.Players {
		if a := other.March; a != nil && (m.Kind == "pvp") == (a.Kind == "pvp") && a.Target == m.Target {
			return errors.New("目标已在交战中")
		}
	}
	if m.Enemy >= 0 {
		other := &w.Players[m.Enemy]
		if !confirm {
			return errors.New("进攻其他玩家前请确认")
		}
		if w.protected(other) {
			return errors.New("对方处于战败保护期")
		}
		if w.ally(p.ID) == other.ID {
			return errors.New("互助盟约期间不能攻击盟友")
		}
		if p.Cooldown[other.ID] > w.War {
			return errors.New("对该玩家的进攻仍在冷却")
		}
		m.Resist = w.defense(other.ID, dest)
	}
	var origin Point
	for _, b := range p.Buildings {
		if b.Kind == "barracks" {
			origin = b.exit()
		}
	}
	var route []Point
	found := false
	for r := 0; r <= 3 && !found; r++ {
		for x := -r; x <= r && !found; x++ {
			for y := -r; y <= r; y++ {
				pt := dest.add(x, y)
				if dist(dest, pt) != r {
					continue
				}
				route, found = w.path(p.ID, origin, pt, false)
				if found {
					break
				}
			}
		}
	}
	if !found {
		return errors.New("没有可以通行的路线")
	}
	m.Route = append([]Point{origin}, route...)
	travel := max(75, len(route)*8)
	if m.Enemy >= 0 {
		travel = max(600, travel)
		p.Cooldown[m.Enemy] = w.War + 6*Hour
		p.Shield = 0
		w.Players[m.Enemy].log(w.Time, "警报！%s 正向 (%d, %d) 进军", p.Name, dest.X, dest.Y)
	}
	m.Arrive = w.War + travel
	m.End = m.Arrive + 90
	p.AP--
	p.March = m
	for i, n := range force {
		p.Troops[i] -= n
	}
	p.log(w.Time, "已派出 %d 个单位，战力 %d，对方预估 %d", force.count(), m.Power, m.Resist)
	return nil
}

func (p *Player) returnUnits() {
	for i, n := range p.March.Force {
		p.Troops[i] += n
	}
	p.March = nil
}
func (w *World) resolve(p *Player) {
	m := p.March
	dest := m.Route[len(m.Route)-1]
	s := w.site(m.Target)
	if m.Enemy >= 0 {
		other := &w.Players[m.Enemy]
		if w.protected(other) || w.ally(p.ID) == other.ID {
			p.log(w.Time, "目标进入保护或结盟，部队自动返回，已退还行动点")
			p.AP = min(6, p.AP+1)
			p.returnUnits()
			return
		}
		if m.Kind == "relay" {
			dest = s.Point
		} else {
			dest = other.building(m.Target).Point
		}
		m.Resist = w.defense(other.ID, dest)
	}
	won := m.Power >= m.Resist
	if won {
		switch m.Kind {
		case "camp":
			s.Ready = w.War + 4*Hour
			p.log(w.Time, "击退%s，回收 %d 金属", s.Name, p.earn(60))
		case "relay":
			s.Owner = p.ID
			p.reveal(s.Point, 9)
			p.log(w.Time, "占领%s，开始累计每小时荣誉", s.Name)
		case "pvp":
			other := &w.Players[m.Enemy]
			left := other.Buildings[:0]
			refund := 0
			var blueprint []Building
			for _, b := range other.Buildings {
				if b.ID == m.Target {
					refund += b.Paid / 2
					b.Paid = 0
					p.Buildings = append(p.Buildings, b)
				} else if b.Zone == m.Target {
					refund += b.Paid / 2
					b.Point = b.Point.add(-dest.X, -dest.Y)
					blueprint = append(blueprint, b)
				} else {
					left = append(left, b)
				}
			}
			other.Buildings = left
			if len(blueprint) > 0 {
				other.Blueprint = blueprint
			}
			other.refund(refund)
			other.log(w.Time, "前哨失守，回收 %d 金属，保存了 %d 座工事的布局", refund, len(blueprint))
			p.reveal(dest, 11)
			p.log(w.Time, "夺取前哨站 (%d, %d)，旧防线已拆除", dest.X, dest.Y)
		}
	}
	if m.Enemy >= 0 {
		other := &w.Players[m.Enemy]
		if won {
			other.Totals.Lost++
			other.Shield = w.War + Day
			other.LastRaid = w.War + 3*Day
			other.log(w.Time, "%s 夺取了前线据点，72 小时内不会再失地", p.Name)
		} else {
			other.Totals.Defended++
			other.log(w.Time, "守军击退了 %s 的进攻", p.Name)
		}
	}
	// Every squad member returns, some after parallel repair. No permanent losses.
	damaged := (m.Force.count() + 3) / 4
	if !won {
		damaged = m.Force.count()
	}
	wait := 2 * Hour
	if p.count("repair") > 0 {
		wait -= 1800
	}
	if w.TeamBuff == 1 {
		wait -= 900
	}
	for i, n := range m.Force {
		v := min(n, damaged)
		damaged -= v
		if v > 0 {
			p.Repairing[i] += v
			p.Recovery = append(p.Recovery, Recovery{i, v, w.Time + wait})
			if p.Repaired[i] == 0 || w.Time+wait < p.Repaired[i] {
				p.Repaired[i] = w.Time + wait
			}
			m.Force[i] -= v
		}
	}
	result := "战败"
	if won {
		result = "胜利"
		p.Totals.Victories++
		if m.Kind != "camp" {
			p.Totals.Captured++
		}
	} else {
		p.Totals.Defeats++
	}
	p.log(w.Time, "%s · 战力 %d 对 %d，受损单位已自动送修", result, m.Power, m.Resist)
	p.returnUnits()
}
