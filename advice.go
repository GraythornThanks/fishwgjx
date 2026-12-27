package main

// These are situations where waiting for income or for troops to return
// cannot by itself start the next job. The client owns the wording and links.
// Show the highest-priority cause once, even if it blocks more than one lane.
type Blocker struct {
	Kind        string
	Lane, Index int
	Limit       int `json:",omitempty"`
}

func (w *World) blocker(p *Player) *Blocker {
	// A queued or active HQ already resolves the dependency. If automatic
	// upgrades are allowed, check the budget for that prerequisite below.
	upgrading := p.Jobs[0] != nil && p.Jobs[0].Index == 0
	queued := len(p.Queues[0]) > 0 && p.Queues[0][0] == 0
	for lane, line := range p.Queues {
		if p.Jobs[lane] != nil {
			continue
		}
		auto := len(line) == 0
		if auto && !p.Auto[lane] {
			continue
		}
		index := -1
		if auto {
			index = w.autoChoice(p, lane)
		} else {
			index = line[0]
		}
		if lane < 2 {
			blocked := -1
			if index >= 0 {
				if index != 0 && p.Lv[index] >= p.Lv[0] && p.Lv[index] < w.Level {
					blocked = index
				}
			} else {
				for i := lane * 3; i < lane*3+3; i++ {
					if p.Lv[i] < w.Level {
						blocked = i
						break
					}
				}
			}
			if blocked >= 0 {
				if upgrading || queued {
					continue
				}
				if !p.Auto[0] {
					return &Blocker{Kind: "hq", Lane: lane, Index: blocked}
				}
				if lane != 0 {
					continue
				}
				index, auto = 0, true
			}
		}
		if index < 0 || !auto {
			continue
		}
		q := w.quote(p, lane, index)
		if lane == 2 && p.population() >= p.capacity() {
			if !p.AutoRefit {
				return &Blocker{Kind: "capacity", Lane: lane, Index: index}
			}
			required := 0
			for i, goal := range p.TrainGoal {
				required += max(goal, min(p.owned(i), p.Formation.Guard[i]))
			}
			if required > p.capacity() {
				return &Blocker{Kind: "guard", Lane: lane, Index: index, Limit: required - p.capacity()}
			}
			q = trainingQuote(p, index)
		}
		// Money reserved by an earlier manual job is temporary. The configured
		// floor persists, so compare only that amount against a full warehouse.
		if q.Reason == "" && q.Cost > 0 && p.Reserve+q.Cost > Capacity {
			return &Blocker{Kind: "reserve", Lane: lane, Index: index, Limit: Capacity - q.Cost}
		}
	}
	return nil
}
