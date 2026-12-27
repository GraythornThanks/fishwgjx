package main

import (
	"cmp"
	"slices"
)

// No seat number participates in a tie. Old saves may lack LaunchOrder,
// but two live attacks cannot have the same target.
func (w *World) launchOrder(a, b int) int {
	x, y := w.Players[a].March, w.Players[b].March
	return cmp.Or(cmp.Compare(x.Start, y.Start), cmp.Compare(x.LaunchOrder, y.LaunchOrder),
		cmp.Compare(x.Target, y.Target), cmp.Compare(x.Kind, y.Kind))
}

// Resolve on a common clock. Call in all simultaneous garrisons before
// any point changes hands. Otherwise the first seat can use up the whole
// reserve, then win by resolving before the other attacks even fire.
func (w *World) advanceBattles() {
	var arrived, finished [4]int
	contacts, ends := arrived[:0], finished[:0]
	for id := range w.Players {
		p := &w.Players[id]
		m := p.March
		if m == nil {
			continue
		}
		if m.Enemy >= 0 && (w.protected(&w.Players[m.Enemy]) || w.ally(id) == m.Enemy) {
			w.cancelAttack(p)
			continue
		}
		if len(m.Batteries) > 0 {
			w.intercept(p)
		}
		if w.War >= m.Arrive {
			contacts = append(contacts, id)
		}
	}
	if len(contacts) == 0 {
		return
	}
	var guards [4]Squad
	for defender := range w.Players {
		var incoming [4]int
		group := incoming[:0]
		for _, id := range contacts {
			if w.Fights[id] == nil && w.Players[id].March.Enemy == defender {
				group = append(group, id)
			}
		}
		switch len(group) {
		case 0:
		case 1:
			guards[group[0]] = w.callGuards(&w.Players[defender], w.Players[group[0]].March)
		default:
			slices.SortFunc(group, w.launchOrder)
			w.splitGarrison(&w.Players[defender], group, &guards)
		}
	}
	for _, id := range contacts {
		p := &w.Players[id]
		m, c := p.March, w.Fights[id]
		if c == nil {
			c = w.prepareCombat(p, m, guards[id])
			c.capture()
			w.Fights[id] = c
		}
		for !c.over() && w.War >= m.Arrive+(c.Round+1)*volleySeconds {
			c.volley()
		}
		if w.War >= m.End {
			ends = append(ends, id)
		}
	}
	// A successful breakthrough protects the other fronts immediately.
	// If several units overrun their objectives at the same time, the
	// first successful volley takes precedence, then server acceptance.
	slices.SortFunc(ends, func(a, b int) int {
		return cmp.Or(cmp.Compare(w.breakthrough(a), w.breakthrough(b)), w.launchOrder(a, b))
	})
	for _, id := range ends {
		p := &w.Players[id]
		if p.March != nil {
			w.resolve(p, w.Fights[id])
		}
	}
}
func (w *World) breakthrough(id int) int {
	if c := w.Fights[id]; c.tookPoint() {
		return c.Round
	}
	return combatRounds + 1
}

// Allocate slots in proportion to the number of incoming units. Each front
// keeps its normal guard cap. Cross-products compare successive odd divisors
// exactly, including when two or three equal columns arrive together.
func (w *World) splitGarrison(p *Player, group []int, guards *[4]Squad) {
	var weight, slots, limits [4]int
	total := 0
	for _, id := range group {
		m := w.Players[id].March
		weight[id] = m.Force.count()
		limits[id] = w.contactGuardLimit(p, m)
		total += limits[id]
	}
	total = min(total, p.Troops.count())
	for range total {
		next := -1
		for _, id := range group {
			if slots[id] < limits[id] && (next < 0 || weight[id]*(2*slots[next]+1) > weight[next]*(2*slots[id]+1)) {
				next = id
			}
		}
		slots[next]++
	}
	priority := p.Formation.Guard
	for role := range priority {
		priority[role] *= len(group)
	}
	pool := p.selectGuard(total, priority)
	// Distribute the preferred chassis between fronts, including scarce
	// tanks and artillery. Break ties toward the least filled team.
	for _, role := range []int{tank, artillery, drone, assault, scout} {
		p.Troops[role] -= pool[role]
		p.Guarding[role] += pool[role]
		for range pool[role] {
			next := -1
			for _, id := range group {
				if slots[id] == 0 {
					continue
				}
				if next < 0 || guards[id][role] < guards[next][role] || guards[id][role] == guards[next][role] && guards[id].count() < guards[next].count() {
					next = id
				}
			}
			guards[next][role]++
			slots[next]--
		}
	}
	p.log(w.Time, "%d 处阵地同时接敌，已按来袭规模调配 %d 台驻军", len(group), total)
}
