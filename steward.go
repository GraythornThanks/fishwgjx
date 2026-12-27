package main

import (
	"errors"
	"fmt"
	"sort"
)

// A manual order stays ahead of the steward. The HQ is the only dependency
// that can block another project in the same queue.
func (w *World) changeQueue(p *Player, a Action) (string, error) {
	if !between(a.Lane, 0, 2) {
		return "", errors.New("无效队列")
	}
	line := p.Queues[a.Lane]
	if !between(a.Index, 0, len(line)-1) || a.ID != 0 && line[a.Index]+1 != a.ID {
		return "", errors.New("队列已变化，请重新选择")
	}
	item := line[a.Index]
	msg := "已移除待办任务"
	if a.Kind == "prioritize" {
		if a.Lane == 0 && item != 0 && p.Lv[item] >= p.Lv[0] && line[0] == 0 {
			return "", errors.New("该升级依赖指挥中心，请保留当前顺序")
		}
		copy(line[1:a.Index+1], line[:a.Index])
		line[0] = item
		msg = "已移至等待队首"
	} else {
		p.Queues[a.Lane] = append(line[:a.Index], line[a.Index+1:]...)
	}
	w.processJobs(p, false)
	return msg, nil
}

func (p *Player) owned(i int) int {
	n := p.Troops[i] + p.Repairing[i] + p.Guarding[i]
	if m := p.March; m != nil {
		n += m.Force[i]
	}
	if j := p.Jobs[2]; j != nil && j.Index == i {
		n++
	}
	return n
}

func (w *World) reserveFor(p *Player, lane int) int {
	keep := p.Reserve
	for j, line := range p.Queues {
		if len(line) > 0 && j != lane {
			q := w.quote(p, j, line[0])
			if q.Reason == "" {
				keep += q.Cost
			}
		}
	}
	return keep
}

func (w *World) autoChoice(p *Player, lane int) int {
	if lane == 2 {
		for i, n := range p.TrainGoal {
			if p.owned(i) < n {
				return i
			}
		}
		return -1
	}
	order := [6]int{0, 1, 2, 3, 4, 5}
	if p.Focus == 2 {
		order = [6]int{0, 2, 1, 4, 5, 3}
	}
	pick := -1
	for _, i := range order[lane*3 : lane*3+3] {
		if w.quote(p, lane, i).Reason != "" {
			continue
		}
		if pick < 0 || p.Focus == 0 && p.Lv[i] < p.Lv[pick] {
			pick = i
		}
	}
	return pick
}

func (w *World) laneStatus(p *Player, lane int) string {
	if t := p.Jobs[lane]; t != nil {
		if t.Replaced > 0 {
			return units[t.Replaced-1] + "改训为" + units[t.Index]
		}
		return w.quote(p, lane, t.Index).Name + "进行中"
	}
	auto := len(p.Queues[lane]) == 0
	var item int
	if auto {
		if !p.Auto[lane] {
			return "当前队列空闲"
		}
		if w.Time < p.AutoAt {
			return "开局手动安排期"
		}
		item = w.autoChoice(p, lane)
		if item < 0 {
			if lane == 2 {
				return "已达到补兵目标"
			}
			for i := lane * 3; i < lane*3+3; i++ {
				if p.Lv[i] < w.Level {
					return "等待指挥中心升级"
				}
			}
			return "已达世界上限"
		}
	} else {
		item = p.Queues[lane][0]
	}
	q := w.quote(p, lane, item)
	if auto && lane == 2 && p.population() >= p.capacity() && p.AutoRefit {
		if p.surplus() < 0 {
			return "等待多余的在营单位，保留指定驻军"
		}
		q = trainingQuote(p, item)
		q.Name = "改训" + q.Name
	}
	if q.Reason != "" {
		return q.Reason
	}
	need := q.Cost
	if auto && need > 0 {
		need += w.reserveFor(p, lane)
	}
	if need > Capacity {
		return "保留额度过高，无法开工"
	}
	if need > p.Metal {
		return fmt.Sprintf("%s还差 %d 金属", q.Name, need-p.Metal)
	}
	return "即将开始" + q.Name
}

const maxPatrols = 3

func (p *Player) patrolWait() string {
	switch {
	case !p.AutoPatrol:
		return "自动讨伐已关闭"
	case p.Runs >= p.PatrolLimit:
		return "今日次数已用完"
	case p.March != nil:
		return "部队正在执行任务"
	case p.AP == 0:
		return "等待行动点恢复"
	case p.Metal >= Capacity:
		return "仓库已满，暂停出征"
	case p.Bonus >= 144:
		return "已达今日回收上限"
	case p.Troops.count() == 0:
		return "等待部队归队"
	}
	if force, _ := p.patrolTeam(); force.count() == 0 {
		if p.Formation.Patrol {
			return "正在等待常用编队就绪，已保留指定驻军"
		}
		return "在营部队已留守，暂无可派单位"
	}
	return ""
}

func campPower(s *Site) int {
	if s.Name == "赤蚀前锋" {
		return 140
	}
	return 95
}

// The steward can only attack scouted neutral camps. Sorting by proximity
// avoids a hidden advantage for the first player's corner of the world.
func (w *World) patrol(p *Player) {
	if p.patrolWait() != "" {
		return
	}
	force, first := p.patrolTeam()

	var options []*Site
	for i := range w.Sites {
		s := &w.Sites[i]
		if s.Kind == "camp" && s.Owner < 0 && p.Seen[s.idx()] > 0 && s.Ready <= w.War {
			options = append(options, s)
		}
	}
	sort.SliceStable(options, func(i, j int) bool { return dist(p.Home, options[i].Point) < dist(p.Home, options[j].Point) })
	for _, s := range options {
		m := &March{Kind: "camp", Threat: w.Level, Target: s.ID, TargetAt: s.Point, Enemy: -1, Force: force}
		// Never rely on paper strength for an automatic sortie. Test all
		// three stances without moving, claiming a target or spending AP.
		tactic := -1
		for _, order := range []int{first, (first + 1) % 3, (first + 2) % 3} {
			m.Tactic = order
			test := w.prepareCombat(p, m, Squad{})
			test.simulate()
			if test.tookPoint() {
				tactic = order
				break
			}
		}
		if tactic >= 0 && w.deploy(p, Action{ID: s.ID, Force: force, Tactic: tactic}) == nil {
			p.Runs++
			p.PatrolNote = ""
			return
		}
	}
	p.PatrolNote = "等待可通行且有把握的敌营"
}

func (p *Player) patrolStatus() string {
	if why := p.patrolWait(); why != "" {
		return why
	}
	if p.PatrolNote != "" {
		return p.PatrolNote
	}
	return "下个巡逻点检查附近敌营"
}
