package main

import "errors"

type BattleRecord struct {
	Flank                                                      bool `json:",omitempty"`
	Pilot, PilotDown                                           bool
	Time, Enemy                                                int
	Defense, Won, Assisted                                     bool
	Kind                                                       string
	At                                                         Point
	Troops, Damaged                                            Squad
	Travel, Towers, Salvos, Bridges, Breaches, FirstShot, Loot int
	Rounds                                                     []Round
}

func (p *Player) record(r BattleRecord) {
	p.Battles = append([]BattleRecord{r}, p.Battles...)
	if len(p.Battles) > 8 {
		p.Battles = p.Battles[:8]
	}
}

func (w *World) nextCombat(p *Player) int {
	return w.nextVolley(p.March, w.Fights[p.ID])
}
func (w *World) nextVolley(m *March, c *Combat) int {
	if w.War < m.Arrive {
		if idx, at := m.nextSalvo(); idx >= 0 {
			return min(m.Arrive, max(w.War+1, at))
		}
		return m.Arrive
	}
	if c == nil {
		return min(w.War+1, m.End)
	} else if !c.over() {
		return min(m.End, m.Arrive+(c.Round+1)*volleySeconds)
	}
	return m.End
}

func (w *World) fightStep(p *Player) {
	m := p.March
	if m.Enemy >= 0 && (w.protected(&w.Players[m.Enemy]) || w.ally(p.ID) == m.Enemy) {
		w.cancelAttack(p)
		return
	}
	if len(m.Batteries) > 0 {
		w.intercept(p)
	}
	if w.War < m.Arrive {
		return
	}
	c := w.Fights[p.ID]
	if c == nil {
		var guard Squad
		if m.Enemy >= 0 {
			other := &w.Players[m.Enemy]
			guard = w.callGuards(other)
		}
		c = w.prepareCombat(p, m, guard)
		w.Fights[p.ID] = c
	}
	for !c.over() && w.War >= m.Arrive+(c.Round+1)*volleySeconds {
		c.volley()
	}
	if w.War >= m.End {
		w.resolve(p, c)
	}
}

func (w *World) callGuards(p *Player) Squad {
	guard := w.garrison(p)
	for i, n := range guard {
		p.Troops[i] -= n
		p.Guarding[i] += n
	}
	return guard
}
func (w *World) cancelAttack(p *Player) {
	w.returnAid(p.March)
	if c := w.Fights[p.ID]; c != nil {
		for _, u := range c.Units {
			if u.Side == 1 && u.Owner == p.March.Enemy && u.Owner >= 0 && u.Role < len(units) {
				o := &w.Players[u.Owner]
				o.Guarding[u.Role]--
				o.Troops[u.Role]++
			}
		}
		w.Fights[p.ID] = nil
	}
	p.AP = min(6, p.AP+1)
	p.returnUnits()
	p.log(w.Time, "目标进入保护或结盟，部队自动返回，已退还行动点")
}

// Injured units repair in parallel. Every defeated unit is recoverable.
func (w *World) recoverUnit(p *Player, u Fighter, won bool) bool {
	wait := 0
	switch {
	case !won || u.HP == 0:
		wait = 2 * Hour
	case u.HP*3 < u.MaxHP:
		wait = Hour
	case u.HP*4 < u.MaxHP*3:
		wait = Hour / 2
	case u.HP < u.MaxHP:
		wait = 600
	default:
		p.Troops[u.Role]++
		return false
	}
	pct := 8
	if p.count("repair") > 0 {
		pct -= 2
	}
	if w.owns(p, "dock") {
		pct--
	}
	if w.TeamBuff == 1 {
		pct--
	}
	end := w.Time + wait*pct/8
	p.Repairing[u.Role]++
	if p.Repaired[u.Role] == 0 || p.Repaired[u.Role] > end {
		p.Repaired[u.Role] = end
	}
	for i := range p.Recovery {
		r := &p.Recovery[i]
		if r.Index == u.Role && r.End == end {
			r.Count++
			return true
		}
	}
	p.Recovery = append(p.Recovery, Recovery{u.Role, 1, end})
	return true
}

func (w *World) accountBattle(p *Player, c *Combat, won bool, loot int) {
	w.recordBattle(p, p.March, c, won, loot)
	w.Fights[p.ID] = nil
	p.March = nil
}

func (w *World) recordBattle(p *Player, m *March, c *Combat, won bool, loot int) {
	var report [4]BattleRecord
	for i := range report {
		r := &report[i]
		r.Time = w.Time
		r.At = m.TargetAt
		r.Flank = m.Flank
		r.Enemy = m.Enemy
		r.Kind = m.Kind
		r.Won = won
		if i != p.ID {
			r.Defense = true
			r.Won = !won
			r.Enemy = p.ID
		} else {
			r.Loot = loot
		}
		r.Travel = m.Arrive - m.Start
		r.Bridges = m.Bridges
		r.Breaches = m.Breaches
		r.Towers = len(m.Batteries)
		for _, b := range m.Batteries {
			if r.Salvos == 0 || r.FirstShot > b.First-m.Start {
				r.FirstShot = b.First - m.Start
			}
			r.Salvos += b.Shots
		}
		r.Rounds = c.Summary
	}
	for _, u := range c.Units {
		if u.Role == pilot && u.Owner == p.ID {
			w.pilotOutcome(p, &report[p.ID], u)
			continue
		}
		if u.Owner < 0 || u.Role >= len(units) {
			continue
		}
		o := &w.Players[u.Owner]
		r := &report[u.Owner]
		r.Troops[u.Role]++
		if u.Side == 1 {
			o.Guarding[u.Role]--
		}
		if w.recoverUnit(o, u, r.Won) {
			r.Damaged[u.Role]++
		}
	}
	for id, r := range report {
		if r.Troops.count() == 0 && id != m.Enemy {
			continue
		}
		o := &w.Players[id]
		if m.Support != nil && m.Support.Owner == id {
			o.Totals.Assists++
			r.Assisted = true
		}
		o.record(r)
		result := "战败"
		if r.Won {
			result = "胜利"
		}
		o.log(w.Time, "%s · 交火 %d 轮，参战 %d 台，送修 %d 台", result, c.Round, r.Troops.count(), r.Damaged.count())
	}
}

func (w *World) tactics(p *Player, a Action) (string, error) {
	if !between(a.Tactic, 0, 2) || !between(a.Lane, 0, 1) {
		return "", errors.New("战术参数无效")
	}
	if a.Lane == 1 {
		p.DefenseOrder = a.Tactic
		if raid := w.Fronts[p.ID].Siege; raid != nil && raid.Fight != nil {
			raid.Fight.Orders[1] = a.Tactic
		}
		for i := range w.Players {
			m := w.Players[i].March
			if m != nil && m.Enemy == p.ID && w.Fights[i] != nil {
				w.Fights[i].Orders[1] = a.Tactic
			}
		}
		return "已调整自动防御战术", nil
	}
	if p.March == nil || p.March.Target != a.ID {
		return "", errors.New("出征已结束")
	}
	if c := w.Fights[p.ID]; c != nil {
		if c.over() {
			return "", errors.New("交火已结束")
		}
		c.Orders[0] = a.Tactic
	}
	p.March.Tactic = a.Tactic
	return "已调整本次进攻战术", nil
}
