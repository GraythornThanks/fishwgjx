package main

import "fmt"

// Lanes 0/1/2 are construction, research, and training. Costs and deadlines
// are quoted by the same function for both manual orders and the steward.
type Quote struct {
	Name           string
	Cost, Duration int
	Reason         string
}

func (w *World) quote(p *Player, lane, i int) Quote {
	if lane == 2 {
		q := Quote{Name: units[i], Cost: unitCost[i], Duration: training[i] * 100 / (100 + min(40, (p.Lv[2]-1)*6+10*(p.count("barracks")-1)))}
		if p.population() >= p.capacity() {
			q.Reason = "兵营已满"
		}
		return q
	}
	lv := p.Lv[i]
	q := Quote{Name: levels[i]}
	if lv >= w.Level {
		q.Reason = "已达世界上限"
		return q
	}
	if i != 0 && lv >= p.Lv[0] {
		q.Reason = "需先升级指挥中心"
	}
	gap := w.gap(p)
	pct := 100 - min(50, gap*5)
	q.Cost = (costs[lv-1]*pct + 99) / 100
	q.Duration = (durations[lv-1]*pct + 99) / 100
	if gap > 0 && p.Aid > 0 {
		q.Cost = 0
		q.Duration = min(q.Duration, 60)
	}
	return q
}
func (w *World) start(p *Player, lane, i int, auto bool) bool {
	q := w.quote(p, lane, i)
	if q.Reason != "" || q.Cost > p.Metal {
		return false
	}
	if auto {
		keep := p.Reserve
		for j, line := range p.Queues {
			if len(line) > 0 && j != lane {
				h := w.quote(p, j, line[0])
				if h.Reason == "" {
					keep += h.Cost
				}
			}
		}
		if q.Cost != 0 && p.Metal-q.Cost < keep {
			return false
		}
	}
	if q.Cost == 0 && p.Aid > 0 {
		p.Aid--
		p.Totals.AidUsed++
	}
	p.spend(q.Cost, &p.Totals.Spent[lane])
	p.Jobs[lane] = &Task{i, w.Time, w.Time + q.Duration}
	return true
}
func (w *World) processJobs(p *Player, auto bool) {
	for lane, queue := range p.Queues {
		for len(queue) > 0 && p.Jobs[lane] == nil {
			i := queue[0]
			if lane == 2 || p.Lv[i] < w.Level {
				if !w.start(p, lane, i, false) {
					break
				}
			}
			queue = queue[1:]
		}
		p.Queues[lane] = queue
	}
	if !auto || w.Time < p.AutoAt {
		return
	}
	// A manual building order may need a higher HQ level. The steward
	// can satisfy this prerequisite without removing the player's order.
	if p.Auto[0] && p.Jobs[0] == nil && len(p.Queues[0]) > 0 {
		first := p.Queues[0][0]
		if first != 0 && p.Lv[first] >= p.Lv[0] {
			w.start(p, 0, 0, true)
		}
	}
	// Never change layouts or start hostilities on behalf of a player.
	for _, lane := range []int{0, 1, 2} {
		if p.Jobs[lane] != nil || len(p.Queues[lane]) > 0 || !p.Auto[lane] {
			continue
		}
		if lane == 2 {
			for i, n := range p.TrainGoal {
				have := p.Troops[i] + p.Repairing[i]
				if p.March != nil {
					have += p.March.Force[i]
				}
				if have < n {
					w.start(p, lane, i, true)
					break
				}
			}
			continue
		}
		order := []int{0, 1, 2, 3, 4, 5}
		if p.Focus == 2 {
			order = []int{0, 2, 1, 4, 5, 3}
		}
		pick := -1
		for _, i := range order {
			if i/3 != lane || w.quote(p, lane, i).Reason != "" {
				continue
			}
			if pick == -1 || p.Lv[i] < p.Lv[pick] && p.Focus == 0 {
				pick = i
			}
		}
		if pick != -1 {
			w.start(p, lane, pick, true)
		}
	}
}
func (w *World) finish(p *Player) bool {
	completed := false
	for lane, t := range p.Jobs {
		if t == nil || t.End > w.Time {
			continue
		}
		p.Jobs[lane] = nil
		completed = true
		p.Totals.Completed[lane]++
		i := t.Index
		if lane < 2 {
			p.Lv[i]++
			p.log(w.Time, "%s已升至 %d 级", levels[i], p.Lv[i])
		} else {
			p.Troops[i]++
			p.log(w.Time, "%s训练完成", units[i])
		}
	}
	if len(p.Recovery) == 0 {
		return completed
	}
	remain := p.Recovery[:0]
	p.Repaired = [5]int{}
	for _, r := range p.Recovery {
		i := r.Index
		if r.End <= w.Time {
			p.Troops[i] += r.Count
			p.Totals.Repaired += r.Count
			p.Repairing[i] -= r.Count
			p.log(w.Time, "%s × %d 维修完成", units[i], r.Count)
		} else {
			remain = append(remain, r)
			if p.Repaired[i] == 0 || r.End < p.Repaired[i] {
				p.Repaired[i] = r.End
			}
		}
	}
	p.Recovery = remain
	return completed
}
func (w *World) hour() {
	w.updateAlliance()
	for i := range w.Players {
		p := &w.Players[i]
		if w.Time%(4*Hour) == 0 {
			p.AP = min(6, p.AP+1)
		}
		if w.gap(p) == 0 {
			p.Lag = 0
			p.Aid = 0
		} else {
			p.Lag++
			if p.Lag == 72 {
				p.Lag = 0
				if p.Aid < 6 {
					p.Aid++
					p.Totals.AidGranted++
					p.log(w.Time, "追赶补助到账，下一项落后升级免费")
				}
			}
		}
		if w.Sessions[i] != "" && p.Daily < 24 {
			gain := min(24-p.Daily, w.lands(p))
			p.Daily += gain
			p.Score += gain
			p.Totals.Honor += gain
		}
	}
	if w.Time%Day != 0 {
		return
	}
	for i := range w.Players {
		p := &w.Players[i]
		p.Daily = 0
		p.Runs = 0
		p.Bonus = 0
	}
	if w.Time%Week == 0 {
		w.TeamBuff = 0
		if w.Beacon == 4 {
			w.TeamBuff = 1
		}
		for i := range w.Players {
			p := &w.Players[i]
			if w.TeamBuff == 0 {
				p.refund(p.Donations * 300)
			}
			p.log(w.Time, "上周荣誉 %d · 信标%s", p.Score, []string{"未完成，已返还捐献", "已修复，本周维修加速"}[w.TeamBuff])
			p.Donations = 0
			p.Score = 0
		}
		w.Beacon = 0
	}
	days := (w.Time - w.LevelAt) / Day
	// Six days for a fast group, seven normally, eight at the latest.
	if w.Level < 8 && (days >= 8 || days >= 7 && w.median() >= 6*(w.Level-2)+2 || days >= 6 && w.median() >= 6*(w.Level-1)) {
		w.Level++
		w.LevelAt = w.Time
		for i := range w.Players {
			w.Players[i].log(w.Time, "世界开放至 %d 级", w.Level)
		}
	}
}

// Advance through rate changes in order. No per-frame production and no
// bonus for repeatedly reconnecting. Army timers use a separate uptime clock.
func (w *World) advance(nowMS int64, speed int, running bool) {
	if w.LastMS == 0 {
		return
	}
	if nowMS <= w.LastMS {
		return
	}
	elapsed := int(nowMS-w.LastMS)*speed + w.Fraction
	w.LastMS = nowMS
	w.Fraction = elapsed % 1000
	left := elapsed / 1000
	for left > 0 {
		step := min(left, Hour-w.Time%Hour)
		for i := range w.Players {
			p := &w.Players[i]
			for _, t := range p.Jobs {
				if t != nil && t.End > w.Time {
					step = min(step, t.End-w.Time)
				}
			}
			for _, end := range p.Repaired {
				if end > w.Time {
					step = min(step, end-w.Time)
				}
			}
			if p.March != nil && running {
				step = min(step, p.March.End-w.War)
			}
			if w.Time < p.AutoAt {
				step = min(step, p.AutoAt-w.Time)
			}
		}
		// Check auto-spending on minute boundaries. Once all lanes are capped or
		// stocked the hourly clock is enough, including after extended downtime.
		if w.needsBudgetCheck() {
			step = min(step, 60-w.Time%60)
		}
		if step <= 0 {
			step = 1
		}
		for i := range w.Players {
			p := &w.Players[i]
			p.produce(w.rate(p) * step)
		}
		w.Time += step
		left -= step
		if running {
			w.War += step
		}
		if w.Time%Hour == 0 {
			w.hour()
		}
		// Settle all simultaneous upgrades before quoting any follow-up.
		// Otherwise the lower seat numbers can see a different median.
		var completed [4]bool
		for i := range w.Players {
			completed[i] = w.finish(&w.Players[i])
		}
		for i := range w.Players {
			p := &w.Players[i]
			if running && p.March != nil && w.War >= p.March.End {
				w.resolve(p)
			}
		}
		for i := range w.Players {
			p := &w.Players[i]
			if completed[i] || w.Time%60 == 0 {
				w.processJobs(p, w.Time%60 == 0)
			}
			if running && p.AutoPatrol && p.Bonus < 144 && p.March == nil && p.Runs < 2 && p.AP > 0 && w.Time%300 == 0 {
				for _, s := range w.Sites {
					if s.Kind == "camp" && p.Seen[s.idx()] > 0 && s.Ready <= w.War && w.dispatch(p, s.ID, 0, 0, defaultSquad(p.Troops), false) == nil {
						p.Runs++
						break
					}
				}
			}
		}
	}
}
func (w *World) needsBudgetCheck() bool {
	for i := range w.Players {
		p := &w.Players[i]
		for lane, job := range p.Jobs {
			if job != nil {
				continue
			}
			if len(p.Queues[lane]) > 0 {
				return true
			}
			if !p.Auto[lane] {
				continue
			}
			if lane < 2 {
				for j := lane * 3; j < lane*3+3; j++ {
					if p.Lv[j] < w.Level {
						return true
					}
				}
			} else if p.population() < p.capacity() {
				for j, n := range p.TrainGoal {
					if p.Troops[j] < n {
						return true
					}
				}
			}
		}
		if p.AutoPatrol && p.Runs < 2 {
			return true
		}
	}
	return false
}
func defaultSquad(have Squad) (s Squad) {
	for k := 0; k < 12; k++ {
		changed := false
		for i, v := range have {
			if s[i] < v {
				s[i]++
				changed = true
				if s.count() == 12 {
					return
				}
			}
		}
		if !changed {
			return
		}
	}
	return
}

func (w *World) enqueue(p *Player, lane, i int) error {
	if lane < 0 || lane > 2 || i < 0 || lane < 2 && (i > 5 || i/3 != lane) || lane == 2 && i > 4 {
		return fmt.Errorf("项目无效")
	}
	if len(p.Queues[lane]) >= 3 {
		return fmt.Errorf("等待队列已满")
	}
	if lane == 2 && p.population()+len(p.Queues[2]) >= p.capacity() {
		return fmt.Errorf("请先升级兵营")
	}
	if lane < 2 {
		if p.Lv[i] >= w.Level {
			return fmt.Errorf("已达世界等级上限")
		}
		if p.Jobs[lane] != nil && p.Jobs[lane].Index == i {
			return fmt.Errorf("已经在升级")
		}
		for _, v := range p.Queues[lane] {
			if v == i {
				return fmt.Errorf("已在队列中")
			}
		}
	}
	// A queued mine may depend on a later HQ order. Run that prerequisite first.
	if lane == 0 && i == 0 {
		p.Queues[0] = append([]int{0}, p.Queues[0]...)
	} else {
		p.Queues[lane] = append(p.Queues[lane], i)
	}
	w.processJobs(p, false)
	return nil
}
