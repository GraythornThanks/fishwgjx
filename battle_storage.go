package main

import (
	"fmt"
	"slices"
)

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
			m.Batteries = w.batteries(m, nil)
		}
	}
}

func validApproach(m *March, war, limit int) bool {
	if m.AvoidFire && (m.Enemy < 0 || m.Kind != "relay" && m.Kind != "pvp") ||
		!between(m.LaunchOrder, 0, 2) || !between(m.Enemy, -1, 3) || !m.TargetAt.valid() || !between(m.Tactic, 0, 2) || !between(m.Force.count(), 1, limit) ||
		!between(len(m.Route), 1, N*N) || len(m.Route) != len(m.Times) || m.Start < 0 || m.Start > war || m.Start > m.Arrive || m.Arrive >= m.End || m.End <= war || len(m.Batteries) > 2 ||
		m.Enemy < 0 && len(m.Batteries) > 0 || len(m.Hits) > 6 {
		return false
	}
	for k, pt := range m.Route {
		if !pt.valid() || !between(m.Times[k], m.Start, m.Arrive) || k > 0 && m.Times[k] < m.Times[k-1] {
			return false
		}
	}
	for _, n := range m.Force {
		if !between(n, 0, limit) {
			return false
		}
	}
	for _, b := range m.Batteries {
		if !b.Point.valid() || !between(b.Shots, 1, 3) || !between(b.First, m.Start, m.Arrive) || b.First != b.At[0] {
			return false
		}
		for j := range b.Shots {
			if !between(b.At[j], m.Start, m.Arrive) || j > 0 && b.At[j] < b.At[j-1] {
				return false
			}
		}
	}
	var taken [2]int
	for _, hit := range m.Hits {
		if !between(hit.Battery, 0, len(m.Batteries)-1) || !between(hit.Target, -1, m.Force.count()-1) || !between(hit.Damage, 0, 2000) || hit.At > war {
			return false
		}
		b := m.Batteries[hit.Battery]
		j := taken[hit.Battery]
		if j >= b.Shots || hit.At != b.At[j] {
			return false
		}
		taken[hit.Battery]++
	}
	return true
}

func (w *World) checkFights() error {
	var reserved [4]Squad
	if err := w.checkDuels(&reserved); err != nil {
		return err
	}
	if err := w.checkSieges(&reserved); err != nil {
		return err
	}
	for i, c := range w.Fights {
		m := w.Players[i].March
		if m != nil {
			if m.Enemy < 0 && !between(m.Threat, 2, w.Level) || m.Enemy >= 0 && m.Threat != 0 {
				return fmt.Errorf("席位 %d 的守军等级异常", i+1)
			}
			if m.Pilot && (m.Enemy >= 0 || w.Players[i].PilotRepair > w.Time || len(w.Players[i].Route) > 0 || dist(w.Players[i].Mech, m.TargetAt) > 3) {
				return fmt.Errorf("席位 %d 机甲参战记录异常", i+1)
			}
			if m.Enemy == i || !validApproach(m, w.War, 12) {
				return fmt.Errorf("席位 %d 进军参数异常", i+1)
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
		pilots, engines := 0, 0
		for _, u := range c.Units {
			if u.Role == carrier {
				if u.Side != 1 || u.Owner != -1 {
					return fmt.Errorf("席位 %d 母舰单位异常", i+1)
				}
				engines++
			}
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
		if (engines == 1) != (m.Kind == "carrier") || engines > 1 || (pilots == 1) != m.Pilot || pilots > 1 || attackers != m.Force || m.Support != nil && m.Support.Force != support {
			return fmt.Errorf("席位 %d 出征单位不一致", i+1)
		}
	}
	for i, n := range reserved {
		p := &w.Players[i]
		if p.population()+len(p.Queues[2]) > p.capacity() {
			return fmt.Errorf("席位 %d 兵位超过兵营上限", i+1)
		}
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
	if !between(c.Orders[0], 0, 2) || !between(c.Orders[1], 0, 2) || len(c.Shots) > 48 {
		return false
	}
	if len(c.Trace) > 0 {
		if !validFrames(rosterOf(c), c.Trace, c.Summary) {
			return false
		}
		last := c.Trace[len(c.Trace)-1]
		if !slices.Equal(last.Shots, c.Shots) {
			return false
		}
		for i, u := range c.Units {
			if last.Lines[i] != ([2]int{u.X, u.HP}) {
				return false
			}
		}
	}
	for _, hit := range c.Shots {
		if !between(hit.From, 0, len(c.Units)-1) || !between(hit.To, 0, len(c.Units)-1) || !between(hit.Damage, 0, 2000) {
			return false
		}
	}
	return true
}
