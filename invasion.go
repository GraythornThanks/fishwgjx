package main

import (
	"errors"
	"fmt"
)

// Red has one camp network per quadrant. Both its turns and its approaches
// use uptime. Manufacturing and the repair of damaged defenses use world time.
const (
	redInterval = 6 * Hour
	raidCycle   = 5 * redInterval
)

type Frontier struct {
	Strength    int
	ChallengeAt int
	Siege       *Siege
}
type Siege struct {
	March *March
	Fight *Combat
}

// Only the original four mountain stations can be taken by the faction.
// Near stations remain available to newcomers in every quadrant.
func borderSpot(id int) bool { return id >= 6 && id <= 24 && id%6 == 0 }
func (w *World) contested(id int) bool {
	for i := range w.Players {
		m := w.Players[i].March
		if m != nil && m.Kind != "pvp" && m.Target == id {
			return true
		}
	}
	return false
}
func (w *World) suppress(s *Site) {
	if !between(s.ID, 1, 24) {
		return
	}
	f := &w.Fronts[(s.ID-1)/6]
	n := 1
	if s.ID%6 == 5 || borderSpot(s.ID) {
		n = 2
	}
	f.Strength = max(0, f.Strength-n)
}
func (w *World) redTurn() {
	for i := range w.Fronts {
		f := &w.Fronts[i]
		local, base, station := w.site(i*6+2), w.site(i*6+5), w.site(i*6+6)
		if local == nil || base == nil || station == nil {
			continue
		}
		if base.Ready > w.War || local.Ready > w.War || w.contested(local.ID) || w.contested(base.ID) {
			continue
		}
		f.Strength = min(f.Strength+1, 3)
		if station.Owner < 0 && !station.Infested && f.Strength >= 2 && !w.contested(station.ID) {
			station.Infested = true
			for j := range w.Players {
				p := &w.Players[j]
				if p.Seen[station.idx()] != 0 {
					p.log(w.Time, "赤蚀军团已进驻山口雷达 (%d, %d)", station.X, station.Y)
				}
			}
		}
		if w.Operation.QuietUntil > w.War || w.War%raidCycle != 0 || f.Strength < 3 || !station.Infested || w.contested(station.ID) {
			continue
		}
		p := &w.Players[i]
		// A short visit, another seat's socket or a restarted process never
		// exposes this player. A raid that was already announced still finishes.
		if w.Sessions[i] == "" || !w.watching[i] || w.War-w.watchSince[i] < Hour/2 || w.Time-p.Joined < Day || w.protected(p) {
			continue
		}
		if m, err := w.defensePlan(p, 0); err == nil {
			f.Siege = &Siege{March: m}
			f.Strength = 0
			p.log(w.Time, "赤蚀军团空降，已启动家园自动防御")
		}
	}
}

// Zero denotes a natural attack and is never a valid player command.
func (w *World) defensePlan(p *Player, wave int) (*March, error) {
	f := w.Fronts[p.ID]
	if f.Siege != nil {
		return nil, errors.New("家园正在防御")
	}
	if f.ChallengeAt > w.War {
		return nil, errors.New("家园防御冷却中")
	}
	if !between(wave, 0, 3) {
		return nil, errors.New("未知防御难度")
	}
	for i := range w.Players {
		if m := w.Players[i].March; m != nil && m.Enemy == p.ID {
			return nil, errors.New("前线受袭，暂不安排防御挑战")
		}
	}
	// Red deploys on the same side of every home. Mirroring the camp
	// positions alone would silently disadvantage the two southern seats.
	side := 11
	if wave == 0 && w.War/raidCycle%2 == 0 {
		side = -11
	}
	from := p.Home.add(4, side)
	forces := [...]Squad{{2, 4, 1, 1, 2}, {1, 4, 1, 1, 1}, {2, 4, 2, 2, 2}, {2, 4, 3, 3, 2}}
	lv := w.Level - 2
	m := &March{Kind: "siege", Target: wave, TargetAt: p.first("hq").add(1, 1), Start: w.War, Enemy: p.ID,
		Force: forces[wave], Fire: 100 + 3*lv, Armor: 100 + 2*lv, Tactic: balanced}
	if wave == 3 {
		m.Tactic = focusFire
	}
	if err := w.findApproach(4, []Point{from}, m, nil); err != nil {
		return nil, errors.New("赤蚀军团无法抵近指挥中心，请检查周围通道")
	}
	return m, nil
}
func (w *World) issueDefense(p *Player, wave int) (string, error) {
	if !between(wave, 1, 3) {
		return "", errors.New("请选择防御难度")
	}
	m, err := w.defensePlan(p, wave)
	if err != nil {
		return "", err
	}
	w.Fronts[p.ID].Siege = &Siege{March: m}
	p.log(w.Time, "已引来第 %d 档赤蚀攻势，守军将在接敌时自动集结", wave)
	return "已启动基地防御挑战", nil
}
func (w *World) defenseForecast(p *Player, m *March) *Forecast {
	sim := *w
	sim.War = m.Arrive
	// The next specialization may already be booked at contact. Copy just
	// the selected value, without logging or consuming the actual order.
	if p.NextSpecial != 0 && p.SpecialAt <= w.Time+m.Arrive-w.War {
		sim.Players[p.ID].Special = p.NextSpecial
	}
	order := *m
	red := &Player{ID: -1, March: &order}
	sim.intercept(red)
	guard := p.selectGuard(sim.contactGuardLimit(p, m), p.Formation.Guard)
	c := sim.prepareCombat(red, &order, guard)
	c.simulate()
	result := &Forecast{Guard: guard, Won: !c.tookPoint(), Rounds: c.Round}
	for _, u := range c.Units {
		if u.Owner != p.ID {
			continue
		}
		if !result.Won || u.HP < u.MaxHP {
			result.Damaged++
		}
		if u.HP > 0 {
			result.Active++
		}
	}
	return result
}

func (w *World) siegeStep(p *Player) {
	f := &w.Fronts[p.ID]
	siege := f.Siege
	m := siege.March
	red := &Player{ID: -1, March: m}
	w.intercept(red)
	if w.War < m.Arrive {
		return
	}
	if siege.Fight == nil {
		siege.Fight = w.prepareCombat(red, m, w.callGuards(p, m))
		siege.Fight.capture()
	}
	c := siege.Fight
	for !c.over() && w.War >= m.Arrive+(c.Round+1)*volleySeconds {
		c.volley()
	}
	if w.War < m.End {
		return
	}
	fell := c.tookPoint()
	if fell {
		p.Totals.Breached++
		for i := range p.Buildings {
			b := &p.Buildings[i]
			hit := b.Kind == "hq"
			for _, battery := range m.Batteries {
				if b.Kind == "tower" && battery.Point == b.Point {
					hit = true
				}
			}
			if hit {
				b.RepairUntil = w.Time + 600
			}
		}
		p.log(w.Time, "防线失守，指挥中心和参战炮塔自动修复 10 分钟，资源、领地与科研完好")
	} else {
		p.Totals.Repelled++
		p.log(w.Time, "守住家园，击退赤蚀军团")
	}
	w.recordBattle(red, m, c, fell, 0)
	f.Siege = nil
	f.ChallengeAt = w.War + redInterval
}

// An active siege reserves actual units from its defender, just like
// a player assault. Validate its provenance before accepting a save.
func (w *World) checkSieges(reserved *[4]Squad) error {
	for id, f := range w.Fronts {
		invalid := fmt.Errorf("席位 %d 赤蚀战线记录异常", id+1)
		if !between(f.Strength, 0, 3) || !between(f.ChallengeAt, 0, w.War+redInterval) {
			return invalid
		}
		p := &w.Players[id]
		for _, b := range p.Buildings {
			if !between(b.RepairUntil, 0, w.Time+600) || b.RepairUntil != 0 && b.Kind != "hq" && b.Kind != "tower" {
				return invalid
			}
		}
		if f.Siege == nil {
			continue
		}
		m, c := f.Siege.March, f.Siege.Fight
		if m == nil || m.Kind != "siege" || m.Enemy != id || m.TargetAt != p.first("hq").add(1, 1) || !between(m.Target, 0, 3) || m.Support != nil || m.Pilot || m.Infested || !between(m.Fire, 100, 125) || !between(m.Armor, 100, 120) || !validApproach(m, w.War, 15) {
			return invalid
		}
		if (c == nil) != (w.War < m.Arrive) {
			return invalid
		}
		if c == nil {
			continue
		}
		if !validCombat(c) {
			return invalid
		}
		var attackers Squad
		for _, u := range c.Units {
			if u.Side == 0 {
				if u.Owner != -1 || u.Role >= len(units) {
					return invalid
				}
				attackers[u.Role]++
			} else if u.Role < len(units) {
				if u.Owner != id {
					return invalid
				}
				reserved[id][u.Role]++
			} else if u.Owner != -1 || u.Role != gun && u.Role != core {
				return invalid
			}
		}
		if attackers != m.Force {
			return invalid
		}
	}
	return nil
}
