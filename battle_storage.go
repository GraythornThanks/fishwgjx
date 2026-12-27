package main

import "fmt"

// Preserve old ETAs and AP costs when upgrading a live march. Existing routes
// were uniformly timed. Old hosts had no combat state until the final tick.
func (w *World) migrateMarch() {
	for i := range w.Players {
		m := w.Players[i].March
		if m == nil || !between(m.Enemy, -1, 3) {
			continue
		}
		if m.Kind == "pvp" && m.Enemy >= 0 {
			if b := w.Players[m.Enemy].building(m.Target); b != nil {
				m.TargetAt = b.Point
			}
		} else if s := w.site(m.Target); s != nil {
			m.TargetAt = s.Point
		}
		m.Fire, m.Armor = w.Players[i].modifiers()
		m.Times = make([]int, len(m.Route))
		for j := range m.Route {
			m.Times[j] = m.Start + (m.Arrive-m.Start)*j/max(1, len(m.Route)-1)
		}
		if m.Enemy >= 0 {
			m.Batteries = w.batteries(m)
		}
	}
}

func (w *World) checkFights() error {
	var reserved [4]Squad
	for i, c := range w.Fights {
		m := w.Players[i].March
		if m != nil {
			if m.Pilot && (m.Enemy >= 0 || w.Players[i].PilotRepair > w.Time || len(w.Players[i].Route) > 0 || dist(w.Players[i].Mech, m.TargetAt) > 3) {
				return fmt.Errorf("席位 %d 机甲参战记录异常", i+1)
			}
			if m.Enemy == i || !m.TargetAt.valid() || !between(m.Tactic, 0, 2) || !between(m.Force.count(), 1, 12) ||
				len(m.Route) != len(m.Times) || m.Start > m.Arrive || m.Arrive >= m.End || len(m.Batteries) > 2 {
				return fmt.Errorf("席位 %d 进军参数异常", i+1)
			}
			for k, pt := range m.Route {
				if !pt.valid() || !between(m.Times[k], m.Start, m.Arrive) || k > 0 && m.Times[k] < m.Times[k-1] {
					return fmt.Errorf("席位 %d 出征路径异常", i+1)
				}
			}
			for _, n := range m.Force {
				if !between(n, 0, 12) {
					return fmt.Errorf("席位 %d 编队异常", i+1)
				}
			}
			if m.Enemy < 0 && len(m.Batteries) > 0 || len(m.Hits) > 6 {
				return fmt.Errorf("席位 %d 迎击方异常", i+1)
			}
			for _, hit := range m.Hits {
				if !between(hit.Battery, 0, len(m.Batteries)-1) || !between(hit.Target, -1, m.Force.count()-1) || !between(hit.Damage, 0, 2000) {
					return fmt.Errorf("席位 %d 拦截伤害异常", i+1)
				}
			}
			for _, b := range m.Batteries {
				if !b.Point.valid() || !between(b.Shots, 1, 3) || !between(b.First, m.Start, m.Arrive) {
					return fmt.Errorf("席位 %d 炮塔拦截记录异常", i+1)
				}
			}
		}
		if m != nil && m.Support != nil {
			a := m.Support
			if !between(a.Owner, 0, 3) || m.Enemy < 0 || a.Owner == m.Enemy || a.Owner == i || !between(a.Force.count(), 1, 4) || len(a.Route) == 0 || len(a.Route) > N*N || !between(a.Start, m.Start, w.War) || !between(a.Arrive, a.Start, m.Arrive) || !pointGoal(m.TargetAt, m.Kind == "pvp")(a.Route[len(a.Route)-1]) {
				return fmt.Errorf("席位 %d 增援记录异常", i+1)
			}
			for _, pt := range a.Route {
				if !pt.valid() {
					return fmt.Errorf("席位 %d 增援路线异常", i+1)
				}
			}
			for k, n := range a.Force {
				if !between(n, 0, 4) {
					return fmt.Errorf("席位 %d 增援兵力异常", i+1)
				}
				if c == nil {
					reserved[a.Owner][k] += n
				}
			}
		}
		if c == nil {
			continue
		}
		if m == nil || m.Arrive > w.War || !validCombat(c) {
			return fmt.Errorf("席位 %d 交火状态异常", i+1)
		}
		var attackers, support Squad
		pilots := 0
		for _, u := range c.Units {
			if u.Role == pilot {
				if u.Owner != i || u.Side != 0 {
					return fmt.Errorf("席位 %d 机甲来源异常", i+1)
				}
				pilots++
			}
			if u.Owner < 0 || u.Role >= len(units) {
				continue
			}
			if u.Side == 1 {
				if m.Support != nil && u.Owner == m.Support.Owner {
					support[u.Role]++
				} else if u.Owner != m.Enemy {
					return fmt.Errorf("席位 %d 守军来源异常", i+1)
				}
				reserved[u.Owner][u.Role]++
			} else if u.Owner == i {
				attackers[u.Role]++
			}
		}
		if (pilots == 1) != m.Pilot || pilots > 1 || attackers != m.Force || m.Support != nil && m.Support.Force != support {
			return fmt.Errorf("席位 %d 出征单位不一致", i+1)
		}
	}
	for i, n := range reserved {
		p := &w.Players[i]
		if n != p.Guarding || !between(p.DefenseOrder, 0, 2) {
			return fmt.Errorf("席位 %d 驻防状态异常", i+1)
		}
		var damaged Squad
		for _, r := range p.Recovery {
			damaged[r.Index] += r.Count
		}
		if p.Repairing != damaged {
			return fmt.Errorf("席位 %d 维修数目异常", i+1)
		}
		for j, n := range p.Troops {
			if !between(n, 0, p.capacity()) || !between(p.Repairing[j], 0, p.capacity()) {
				return fmt.Errorf("席位 %d 兵力异常", i+1)
			}
		}
	}
	return nil
}
func validCombat(c *Combat) bool {
	if !between(len(c.Units), 1, 48) || !between(c.Round, 0, combatRounds) || len(c.Summary) != c.Round+1 {
		return false
	}
	for _, u := range c.Units {
		if !between(u.Owner, -1, 3) || !between(u.Role, 0, len(chassis)-1) || !between(u.Side, 0, 1) || !between(u.X, 0, 12) || !between(u.MaxHP, 1, 2000) || !between(u.HP, 0, u.MaxHP) || !between(u.Attack, 1, 2000) {
			return false
		}
	}
	return true
}
