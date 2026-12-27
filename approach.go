package main

import "errors"

func (w *World) activeBattery(m *March, b Building, sight coverage) bool {
	return b.Kind == "tower" && b.RepairUntil <= w.Time && m.defendedBy(b) && (sight == nil || sight.sees(b.Point))
}

// Route selection may use only the attacker's visible towers, even on the
// paid march. An undiscovered gun can fire, but cannot guide pathfinding.
func (w *World) exposure(p *Player, m *March) []int {
	costs := make([]int, N*N)
	sight := w.sight(p)
	for _, b := range w.Players[m.Enemy].Buildings {
		if !w.activeBattery(m, b, sight) {
			continue
		}
		for y := max(b.Y-towerRadius, 0); y <= min(b.Y+towerRadius, N-1); y++ {
			for x := max(b.X-towerRadius, 0); x <= min(b.X+towerRadius, N-1); x++ {
				// A planning weight equivalent to a minute per covered
				// tile. It never becomes actual travel or warning time.
				costs[y*N+x] += 60
			}
		}
	}
	return costs
}

func (m *March) salvos() int {
	n := 0
	for _, b := range m.Batteries {
		n += b.Shots
	}
	return n
}

// Fewer covered tiles do not necessarily imply fewer salvos. Offer a
// detour only when the normal salvo schedule confirms a real improvement.
func (w *World) coveredAlternative(p *Player, fast *March) *March {
	if fast.Enemy < 0 || fast.AvoidFire || fast.salvos() == 0 {
		return nil
	}
	next := *fast
	next.AvoidFire = true
	next.Bridges, next.Breaches = 0, 0
	if err := w.marchPath(p, &next, p); err != nil || next.salvos() >= fast.salvos() {
		return nil
	}
	return &next
}

func (w *World) planApproach(p *Player, m *March, avoid, preview bool) error {
	if !avoid {
		if preview {
			return w.marchPath(p, m, p)
		}
		return w.marchPath(p, m, nil)
	}
	if m.Enemy < 0 {
		return errors.New("只有进攻其他玩家的阵地时可以绕开炮塔")
	}
	// Revalidate against the same information as an unpaid preview. Do
	// not let a rejection signal the presence of a hidden wall or tower.
	known := *m
	if err := w.marchPath(p, &known, p); err != nil {
		return err
	}
	next := w.coveredAlternative(p, &known)
	if next == nil {
		return errors.New("当前视野下没有能减少拦截的绕行路线，请重新选择")
	}
	if preview {
		*m = *next
		return nil
	}
	m.AvoidFire = true
	return w.marchPath(p, m, nil)
}
