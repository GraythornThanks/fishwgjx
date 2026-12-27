package main

// An interception is recorded at the tile's actual arrival time. A tactical
// change affects future rounds only, including if the order is given mid-route.
type Interception struct {
	At, Battery, Target, Damage int
}

func (m *March) nextSalvo() (index, when int) {
	index = -1
	for i, b := range m.Batteries {
		n := 0
		for _, hit := range m.Hits {
			if hit.Battery == i {
				n++
			}
		}
		if n < b.Shots && (index < 0 || b.At[n] < when) {
			index, when = i, b.At[n]
		}
	}
	return
}

func (m *March) attackers(p *Player) *Combat {
	fire, armor := m.Fire, m.Armor
	if fire == 0 {
		fire, armor = p.modifiers()
	}
	c := &Combat{Orders: [2]int{m.Tactic, balanced}}
	c.deploy(m.Force, 0, p.ID, fire, armor)
	for _, hit := range m.Hits {
		if hit.Target < 0 {
			continue
		}
		u := &c.Units[hit.Target]
		u.HP = max(0, u.HP-hit.Damage)
	}
	return c
}
func (w *World) intercept(p *Player) {
	m := p.March
	for {
		idx, at := m.nextSalvo()
		if idx < 0 || at > w.War {
			return
		}
		c := m.attackers(p)
		fire, armor := w.Players[m.Enemy].modifiers()
		c.add(gun, 1, -1, fire, armor)
		i := len(c.Units) - 1
		spots, shield := c.spotters()
		var pending [48]int
		j := c.choose(i, pending[:], spots)
		h := Interception{At: at, Battery: idx, Target: j}
		if j >= 0 {
			h.Damage = min(c.Units[j].HP, c.hit(c.Units[i], c.Units[j], spots, shield))
		}
		m.Hits = append(m.Hits, h)
	}
}
func (w *World) recall(p *Player) {
	w.returnAid(p.March)
	if len(p.March.Hits) == 0 {
		p.returnUnits()
		return
	}
	for _, u := range p.March.attackers(p).Units {
		w.recoverUnit(p, u, true)
	}
	p.March = nil
}
