package main

import (
	"container/heap"
	"errors"
	"sort"
)

type Battery struct {
	At [3]int
	Point
	First, Shots int // world-war time of first coverage, number of salvos
}

type tileCost struct{ index, cost, seq int }
type frontier []tileCost

func (q frontier) Len() int { return len(q) }
func (q frontier) Less(i, j int) bool {
	if q[i].cost == q[j].cost {
		return q[i].seq < q[j].seq
	}
	return q[i].cost < q[j].cost
}
func (q frontier) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *frontier) Push(x any)   { *q = append(*q, x.(tileCost)) }
func (q *frontier) Pop() any     { n := len(*q) - 1; x := (*q)[n]; *q = (*q)[:n]; return x }

// Search simultaneously from every usable barracks exit. Travel time, not
// building order, chooses the starting point. A defended wall is passable
// only by a declared enemy at the contested front, with a breach delay.
func (w *World) marchPath(p *Player, m *March, observer *Player) error {
	if m.Flank {
		return w.findApproach(p.ID, []Point{p.Mech}, m, observer)
	}
	var origins []Point
	for _, b := range p.Buildings {
		if b.Kind == "barracks" {
			origins = append(origins, b.exit())
		}
	}
	if a := m.TargetAt.area(); a > 0 && w.owns(p, "rift") {
		pad := islands[a-1].pad(p.ID)
		if p.Seen[pad.idx()] != 0 {
			origins = append(origins, pad)
		}
	}
	return w.findApproach(p.ID, origins, m, observer)
}

// Preflight may be repeated for free. It may use only structures known to
// the viewer, including when the goal is neutral or a third seat blocks a
// shortcut. Committed marches use the real map and may encounter an ambush.
func (w *World) findApproach(id int, origins []Point, m *March, observer *Player) error {
	const structureDelay = 65
	var penalty [N * N]int
	grid := w.knownGrid(observer)
	var sight coverage
	if observer != nil {
		sight = w.sight(observer)
	}
	if m.Kind == "siege" {
		// The landing zone and its entire approach lie inside the unbuildable buffer.
		// Other players' undiscovered buildings cannot leak through a forecast.
		for i, mask := range grid {
			at := atIndex(i)
			if !pass(at) || dist(at, w.Players[m.Enemy].Home) > 11 {
				continue
			}
			grid[i] |= 1 << id
			// A solid ring of non-wall structures can slow a wave but cannot
			// make the headquarters immune. Only walls give a breach bonus.
			if mask != 15 {
				penalty[i] = structureDelay
			}
		}
	}
	if m.Enemy >= 0 {
		for _, b := range w.Players[m.Enemy].Buildings {
			if (b.Kind != "wall" && b.Kind != "gate") || (b.Zone == 0 && m.Kind != "siege") {
				continue
			}
			if !m.defendedBy(b) || sight != nil && !sight.sees(b.Point) {
				continue
			}
			grid[b.idx()] |= 1 << id
			penalty[b.idx()] = max(14, 50-12*m.Force[3])
		}
	}
	st := 8
	if m.Force[0] > 0 {
		st--
	}
	if m.Force[2]+m.Force[3] == 0 {
		st -= 2
	}
	base := pointGoal(m.TargetAt, m.Kind == "pvp")
	if m.Kind == "siege" {
		base = func(at Point) bool { return dist(m.TargetAt, at) == 2 }
	}
	// The heap orders by the planning score. Record elapsed time separately
	// so longer but less exposed approaches still move at normal speed.
	var exposure []int
	if m.AvoidFire {
		exposure = w.exposure(&w.Players[id], m)
	}
	var trace flood
	var cost [N * N]int
	for i := range trace.prev {
		trace.prev[i] = -1
	}
	q := make(frontier, 0, 128)
	seq := 0
	for _, pt := range origins {
		if !pt.valid() || grid[pt.idx()]&(1<<id) == 0 {
			continue
		}
		i := pt.idx()
		trace.prev[i] = int16(i)
		if exposure != nil {
			cost[i] = exposure[i]
		}
		heap.Push(&q, tileCost{i, cost[i], seq})
		seq++
	}
	for len(q) > 0 {
		tile := heap.Pop(&q).(tileCost)
		if tile.cost != cost[tile.index] {
			continue
		}
		pt := atIndex(tile.index)
		if base(pt) {
			m.Route = trace.path(pt)
			elapsed := tile.cost
			if exposure != nil {
				// Positive edge weights make every prefix optimal. Strip
				// the risk component from each timestamp in route order.
				extra := 0
				for _, pt := range m.Route {
					extra += exposure[pt.idx()]
					cost[pt.idx()] -= extra
				}
				elapsed -= extra
			}
			travel := max(75, elapsed)
			if m.Enemy >= 0 && m.Kind != "siege" {
				travel = max(600, travel)
			} else if m.Kind == "siege" && m.Target == 0 {
				travel += 600
			}
			m.Arrive = m.Start + travel
			m.End = m.Arrive + 90
			m.Times = make([]int, len(m.Route))
			for i, r := range m.Route {
				if ground[r.Y][r.X] == '=' {
					m.Bridges++
				}
				if penalty[r.idx()] > 0 && penalty[r.idx()] != structureDelay {
					m.Breaches++
				}
				m.Times[i] = m.Start + cost[r.idx()]*travel/max(1, elapsed)
			}
			if m.Enemy >= 0 {
				m.Batteries = w.batteries(m, sight)
			}
			return nil
		}
		var adjacent [4 + len(islands)]Point
		n := neighbors(pt, id, &adjacent)
		for _, next := range adjacent[:n] {
			if !next.valid() {
				continue
			}
			i := next.idx()
			if grid[i]&(1<<id) == 0 {
				continue
			}
			val := tile.cost + st + penalty[i]
			if exposure != nil {
				val += exposure[i]
			}
			if dist(pt, next) > 1 {
				val += 45
			}
			if ground[next.Y][next.X] == '=' && m.Force[4] < m.Force.count() {
				val += 4
			}
			if trace.prev[i] != -1 && cost[i] <= val {
				continue
			}
			cost[i] = val
			trace.prev[i] = int16(tile.index)
			heap.Push(&q, tileCost{i, val, seq})
			seq++
		}
	}
	return errors.New("未找到可通行的出兵路线")
}

func pointGoal(at Point, outpost bool) func(Point) bool {
	if !outpost {
		return func(p Point) bool { return p == at }
	}
	return func(p Point) bool { return between(p.X, at.X-1, at.X+2) && between(p.Y, at.Y-1, at.Y+2) }
}

func (m *March) defendedBy(b Building) bool {
	if m.Kind == "siege" {
		return b.Zone == 0 && b.Kind != "outpost"
	}
	if m.Kind == "pvp" {
		return b.Zone == m.Target || b.ID == m.Target
	}
	return dist(m.TargetAt, b.Point) <= 6
}

func (w *World) batteries(m *March, sight coverage) []Battery {
	var hits []Battery
	for _, b := range w.Players[m.Enemy].Buildings {
		if !w.activeBattery(m, b, sight) {
			continue
		}
		var times [3]int
		first, count := 0, 0
		for k, pt := range m.Route {
			if dist(pt, b.Point) > towerRadius {
				continue
			}
			if count == 0 {
				first = m.Times[k]
			}
			if count%3 == 0 && count < 9 {
				times[count/3] = m.Times[k]
			}
			count++
		}
		if count > 0 {
			hits = append(hits, Battery{At: times, Point: b.Point, First: first, Shots: min(3, 1+(count-1)/3)})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Shots != hits[j].Shots {
			return hits[i].Shots > hits[j].Shots
		}
		return hits[i].First < hits[j].First
	})
	return hits[:min(2, len(hits))]
}

func (w *World) marchPlan(p *Player, a Action, preview bool) (*March, error) {
	if p.March != nil {
		return nil, errors.New("已有部队出征")
	}
	if p.AP <= 0 {
		return nil, errors.New("行动点不足，每 4 小时恢复 1 点")
	}
	if !between(a.Tactic, 0, 2) {
		return nil, errors.New("请选择有效战术")
	}
	for i, n := range a.Force {
		if n < 0 || n > p.Troops[i] {
			return nil, errors.New("可用兵力不足")
		}
	}
	if !between(a.Force.count(), 1, 12) {
		return nil, errors.New("请选择 1 至 12 个单位")
	}
	m := &March{Force: a.Force, Power: p.forcePower(a.Force), Target: a.ID, Enemy: -1, Start: w.War, Tactic: a.Tactic}
	m.Fire, m.Armor = p.modifiers()
	if a.Operation != 0 {
		if err := w.carrierPlan(p, a, m); err != nil {
			return nil, err
		}
	} else if a.ID != 0 {
		s := w.site(a.ID)
		if s == nil || p.Seen[s.idx()] == 0 || s.Kind != "camp" && s.Kind != "relay" {
			return nil, errors.New("没有找到这个目标")
		}
		if s.Owner == p.ID {
			return nil, errors.New("已由我方控制")
		}
		expected := s.Owner + 2
		if s.Infested {
			expected = -1
		}
		if a.ExpectedOwner != 0 && a.ExpectedOwner != expected {
			return nil, errors.New("控制者已变化，请重新确认")
		}
		if err := w.claimAllowed(p, s); err != nil {
			return nil, err
		}
		if s.Ready > w.War {
			return nil, errors.New("敌营正在恢复")
		}
		m.TargetAt = s.Point
		m.Kind = s.Kind
		m.Enemy = s.Owner
		if s.Owner < 0 {
			// Forecast and combat use the same neutral tier even when the world
			// unlocks a new level while the party is on the road or the host is off.
			m.Threat = w.Level
		}
		m.Resist = 80
		m.Infested = s.Infested
		if s.Infested {
			m.Resist = 130
		}
		if s.Kind == "camp" {
			m.Resist = campPower(s)
		}
	} else {
		if !between(a.Enemy, 0, 3) || a.Enemy == p.ID {
			return nil, errors.New("目标无效")
		}
		b := w.Players[a.Enemy].building(a.Index)
		if b == nil || b.Kind != "outpost" || !w.sees(p, b.Point) {
			return nil, errors.New("前哨站已离开视野")
		}
		m.TargetAt = b.Point
		m.Kind = "pvp"
		m.Target = a.Index
		m.Enemy = a.Enemy
	}
	if a.ExpectedThreat != 0 && a.ExpectedThreat != m.Threat {
		return nil, errors.New("守军等级已变化，请重新预演")
	}
	if a.Pilot {
		if m.Enemy >= 0 {
			return nil, errors.New("机甲只可协助讨伐中立据点和敌营")
		}
		if err := w.pilotAvailable(p); err != nil {
			return nil, err
		}
		if len(p.Route) > 0 || dist(p.Mech, m.TargetAt) > 3 {
			return nil, errors.New("机甲须停在目标 3 格内才能参战")
		}
		m.Pilot = true
		m.Power += 12
	}
	for i := range w.Players {
		other := w.Players[i].March
		if other == nil || m.Kind == "carrier" {
			continue
		}
		same := (m.Kind == "pvp") == (other.Kind == "pvp") && m.Target == other.Target
		if same || m.Kind == "relay" && other.Exchange == m.Target {
			return nil, errors.New("目标已在交战中")
		}
	}
	if m.Enemy >= 0 {
		if !a.Confirm && !preview {
			return nil, errors.New("进攻其他玩家前请确认")
		}
		if w.Fronts[m.Enemy].Siege != nil {
			return nil, errors.New("对方正在抵御赤蚀军团，请稍后再试")
		}
		if w.protected(&w.Players[m.Enemy]) {
			return nil, errors.New("对方当前受保护，暂不可进攻")
		}
		if w.ally(p.ID) == m.Enemy {
			return nil, errors.New("互助盟约期间不能攻击盟友")
		}
		if p.Cooldown[m.Enemy] > w.War {
			return nil, errors.New("对该玩家的进攻仍在冷却")
		}
		if w.absenceProtected(p) {
			return nil, errors.New("离线期间已有失地，请先恢复连接并查看战报")
		}
		// A confirmation for an old shield must not waive a newly acquired
		// one. Preview, neutral expeditions and defensive aid never waive it.
		if !preview && a.WaiveUntil != w.shieldUntil(p) {
			return nil, errors.New("请核对当前保护期限，确认解除自身保护后再进攻")
		}
	}
	if err := w.expansionPlan(p, a, m, preview); err != nil {
		return nil, err
	}
	if a.Flank {
		if err := w.flankPlan(p, a.At, m); err != nil {
			return nil, err
		}
	}
	if err := w.planApproach(p, m, a.AvoidFire, preview); err != nil {
		return nil, err
	}
	if m.Operation != 0 && m.End > m.Operation*Week {
		return nil, errors.New("母舰即将换防，来不及完成交火，请等下一轮")
	}
	if m.Enemy >= 0 {
		// A relay's neutral strength no longer applies. The garrison and
		// allied reserves are private until the two armies make contact.
		m.Resist = 0
	}
	return m, nil
}

func (w *World) dispatch(p *Player, id, enemy, index int, force Squad, confirm bool) error {
	return w.deploy(p, Action{ID: id, Enemy: enemy, Index: index, Force: force, Confirm: confirm})
}
func (w *World) deploy(p *Player, a Action) error {
	m, err := w.marchPlan(p, a, false)
	if err != nil {
		return err
	}
	if m.Enemy >= 0 {
		// Preserve acceptance order between the (at most three) sorties
		// launched against this defender in this exact world second.
		for i := range w.Players {
			other := w.Players[i].March
			if other != nil && other.Enemy == m.Enemy && other.Start == m.Start {
				m.LaunchOrder = max(m.LaunchOrder, other.LaunchOrder+1)
			}
		}
		p.Cooldown[m.Enemy] = w.War + 6*Hour
		if a.WaiveUntil > 0 {
			p.log(w.Time, "主动进攻%s，已解除自身保护", w.Players[m.Enemy].Name)
		}
		p.Shield, p.LastRaid = 0, 0
		if ally := w.ally(m.Enemy); ally >= 0 {
			w.Players[ally].log(w.Time, "盟友预警！%s 正在进攻%s的据点，可在前线指挥中派出援军", p.Name, w.Players[m.Enemy].Name)
		}
		w.Players[m.Enemy].log(w.Time, "警报！%s 正向 (%d, %d) 进军", p.Name, m.TargetAt.X, m.TargetAt.Y)
	}
	p.AP--
	p.March = m
	for i, n := range m.Force {
		p.Troops[i] -= n
	}
	if m.Enemy >= 0 {
		p.log(w.Time, "已派出 %d 个单位，战力 %d，接敌后确认守军与援军", m.Force.count(), m.Power)
	} else {
		p.log(w.Time, "已派出 %d 个单位，战力 %d，对方预估 %d", m.Force.count(), m.Power, m.Resist)
	}
	return nil
}
