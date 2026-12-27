package main

import (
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
func (w *World) defense(m *March) int {
	p := &w.Players[m.Enemy]
	n := 55 + p.forcePower(defaultSquad(p.Troops))/3
	if w.ally(p.ID) >= 0 {
		n += 13
	}
	if p.Special == 3 {
		n += 8
	}
	return n + len(m.Batteries)*12 + min(m.Breaches*5, 10)
}

func (p *Player) returnUnits() {
	for i, n := range p.March.Force {
		p.Troops[i] += n
	}
	p.March = nil
}
func (w *World) resolve(p *Player, c *Combat) {
	m := p.March
	dest := m.TargetAt
	s := w.site(m.Target)
	won := c.tookPoint()
	loot := 0
	if won {
		switch m.Kind {
		case "camp":
			s.Ready = w.War + 4*Hour
			loot = p.earn(60)
			p.log(w.Time, "击退%s，回收 %d 金属", s.Name, loot)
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
			for i := range w.Players {
				third := &w.Players[i]
				if i != p.ID && third.March != nil && third.March.Enemy == other.ID {
					w.cancelAttack(third)
				}
			}
			other.log(w.Time, "%s 夺取了前线据点，72 小时内不会再失地", p.Name)
		} else {
			other.Totals.Defended++
			other.log(w.Time, "守军击退了 %s 的进攻", p.Name)
		}
	}
	if won {
		p.Totals.Victories++
		if m.Kind != "camp" {
			p.Totals.Captured++
		}
	} else {
		p.Totals.Defeats++
	}
	w.accountBattle(p, c, won, loot)
}
