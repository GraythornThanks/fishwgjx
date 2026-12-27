package main

import (
	"errors"
	"fmt"
)

// Guard is a priority, not a new pool of units. Only automatic sorties
// hold back these units. A player can always order a full manual sortie.
type Formation struct {
	Guard, Field Squad
	Tactic       int
	Patrol       bool
}

func validSquad(s Squad, limit int) bool {
	for _, n := range s {
		if !between(n, 0, limit) {
			return false
		}
	}
	return s.count() <= limit
}
func (p *Player) guardSlots() int {
	if p.Lv[2] >= 2 {
		return 12
	}
	return 8
}
func (r Formation) valid(slots int) bool {
	return validSquad(r.Guard, slots) && validSquad(r.Field, 12) && between(r.Tactic, 0, 2) && (!r.Patrol || r.Field.count() > 0)
}
func (w *World) formation(p *Player, a Action) (string, error) {
	next := p.Formation
	msg := "常用编队已保存"
	switch a.Lane {
	case 0:
		next.Field, next.Tactic, next.Patrol = a.Force, a.Tactic, a.Enable
		if a.Force.count() == 0 {
			msg = "已恢复自动编队"
		}
	case 1:
		next.Guard = a.Force
		msg = "驻防偏好已更新"
		if a.Force.count() == 0 {
			msg = "已恢复自动驻防"
		}
	default:
		return "", errors.New("未知编队类型")
	}
	if !next.valid(p.guardSlots()) {
		return "", errors.New("请检查驻防和出征的兵种数量")
	}
	p.Formation = next
	p.PatrolNote = ""
	return msg, nil
}

// Return the selected patrol and its first choice of tactic. If that
// exact formation is unavailable, wait instead of weakening the guard.
func (p *Player) patrolTeam() (Squad, int) {
	var free Squad
	for i, n := range p.Troops {
		free[i] = max(0, n-p.Formation.Guard[i])
	}
	if !p.Formation.Patrol {
		return defaultSquad(free), balanced
	}
	for i, n := range p.Formation.Field {
		if n > free[i] {
			return Squad{}, balanced
		}
	}
	return p.Formation.Field, p.Formation.Tactic
}

// The base uses the existing defense challenge budget. Forward positions
// gain mobile reserves from barracks level two. A covering battery takes one
// slot from the reinforced line. Dilution never reduces the original guard.
func (w *World) homeGuardLimit(p *Player) int { return max(4, 8-max(0, w.lands(p)-2)) }
func (w *World) lineLimit(p *Player, batteries int) int {
	if p.Lv[2] < 2 {
		return w.homeGuardLimit(p)
	}
	return max(4, 12-batteries-2*max(0, w.lands(p)-3))
}
func (w *World) guardLimit(p *Player) int { return w.lineLimit(p, 0) }
func (w *World) contactGuardLimit(p *Player, m *March) int {
	if m.Kind == "siege" {
		return w.homeGuardLimit(p)
	}
	return w.lineLimit(p, len(m.Batteries))
}
func (w *World) garrison(p *Player) Squad {
	return p.selectGuard(w.guardLimit(p), p.Formation.Guard)
}
func (p *Player) reserveGuard(limit int) Squad { return p.selectGuard(limit, Squad{}) }
func (p *Player) selectGuard(limit int, priority Squad) (reserve Squad) {
	// First fill the requested roles, then fill missing or unavailable
	// places from the same in-camp stock using a balanced rotation.
	for _, goal := range [2]Squad{priority, p.Troops} {
		for pass := 0; pass < limit; pass++ {
			prior := reserve
			for _, i := range []int{tank, assault, scout, artillery, drone} {
				if reserve[i] < min(goal[i], p.Troops[i]) {
					reserve[i]++
				}
				if reserve.count() == limit {
					return reserve
				}
			}
			if prior == reserve {
				break
			}
		}
	}
	return reserve
}

// A single refit exchanges one idle unit for a new chassis on the training
// lane. The new unit counts against capacity immediately and is charged
// its full training cost. No refund, no queue bypass, no instant repair.
func (w *World) refit(p *Player, from, to int, auto bool) (string, error) {
	if !between(from, 0, len(units)-1) || !between(to, 0, len(units)-1) || from == to {
		return "", errors.New("请选择两种不同的兵种")
	}
	if p.Jobs[2] != nil || len(p.Queues[2]) != 0 {
		return "", errors.New("请等待训练队列清空")
	}
	if p.Troops[from] == 0 {
		return "", errors.New("只能改训在营待命的单位")
	}
	q := trainingQuote(p, to)
	if p.Metal < q.Cost || auto && p.Metal-q.Cost < w.reserveFor(p, 2) {
		return "", errors.New("改训金属不足")
	}
	p.Troops[from]--
	p.spend(q.Cost, &p.Totals.Spent[2])
	p.Jobs[2] = &Task{Index: to, Start: w.Time, End: w.Time + q.Duration, Replaced: from + 1}
	p.log(w.Time, "%s改训为%s，支出 %d 金属", units[from], units[to], q.Cost)
	return fmt.Sprintf("开始改训为%s", q.Name), nil
}

func (p *Player) surplus() int {
	selected, largest := -1, 0
	for i, n := range p.Troops {
		spare := min(p.owned(i)-p.TrainGoal[i], n-p.Formation.Guard[i])
		if spare > largest || (selected >= 0 && spare == largest && unitCost[i] < unitCost[selected]) {
			selected, largest = i, spare
		}
	}
	return selected
}
func trainingQuote(p *Player, i int) Quote {
	return Quote{Name: units[i], Cost: unitCost[i], Duration: training[i] * 100 / (100 + min(40, (p.Lv[2]-1)*6+10*(p.count("barracks")-1)))}
}
