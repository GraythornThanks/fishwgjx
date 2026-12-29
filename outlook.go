package main

import (
	"net/http"
	"slices"
)

// Projections use the same economic clock as a stopped host. Military actions,
// new orders and other players' private plans are outside this scenario.
type Projection struct {
	Gap, HQ                                              int
	Level, Power, Metal, Rate, Mined, Refunded, Overflow int
	AidUsed, Honor, Refits, PendingRefund, Repaired      int
	Completed, Spent                                     [3]int
	Blocker                                              *Blocker
}

type EconomyPath struct {
	Day, ThreeDays, SevenDays Projection
	Balances                  [169]int // stock now and at each subsequent world hour
}

type Outlook struct {
	Time, Seq int
	Result    EconomyPath
	Current   *EconomyPath `json:",omitempty"`
}

// Make the simulation independent under the world lock. Only public power is
// needed for the three stationary peers (median, catch-up, world unlocks).
// Building this allowlist also keeps private references out of the simulation.
func (w *World) economySnapshot(id int) *World {
	sim := &World{LastMS: 1, Time: w.Time, War: w.War, Level: w.Level, LevelAt: w.LevelAt, Beacon: w.Beacon,
		TeamBuff: w.TeamBuff, OpenedAt: w.OpenedAt, Sites: slices.Clone(w.Sites)}
	for i := range sim.Sites {
		s := &sim.Sites[i]
		s.Inspected = [4]bool{}
		if s.Owner != id {
			s.Owner, s.HeldSince, s.Ready, s.Infested = -1, 0, 0, false
		}
	}
	for i := range sim.Players {
		if i == id {
			continue
		}
		dummy := &sim.Players[i]
		dummy.ID = i
		power := w.Players[i].power()
		for k := range dummy.Lv {
			dummy.Lv[k] = 1 + (power+5-k)/6
		}
	}
	p := &w.Players[id]
	sim.Accounts[id].Username = "forecast"
	q := &sim.Players[id]
	*q = Player{ID: id, Seq: p.Seq, Lv: p.Lv, Buildings: slices.Clone(p.Buildings),
		Troops: p.Troops, Repairing: p.Repairing, Guarding: p.Guarding, Repaired: p.Repaired,
		Recovery: slices.Clone(p.Recovery), TrainGoal: p.TrainGoal, Formation: p.Formation, Auto: p.Auto,
		AutoAt: p.AutoAt, AutoRefit: p.AutoRefit, Reserve: p.Reserve, Focus: p.Focus,
		Special: p.Special, SpecialAt: p.SpecialAt, NextSpecial: p.NextSpecial, ResearchLead: p.ResearchLead,
		Metal: p.Metal, Fraction: p.Fraction, Waste: p.Waste, PendingRefund: p.PendingRefund,
		Joined: p.Joined, Daily: p.Daily, HonorToday: p.HonorToday, Score: p.Score, FocusHours: p.FocusHours,
		AP: p.AP, Aid: p.Aid, Lag: p.Lag, Donations: p.Donations}
	for lane, job := range p.Jobs {
		if job != nil {
			j := *job
			q.Jobs[lane] = &j
		}
		q.Queues[lane] = slices.Clone(p.Queues[lane])
	}
	if p.March != nil {
		q.March = &March{Force: p.March.Force}
	}
	return sim
}

func (w *World) projection(p *Player) Projection {
	d := p.Totals
	return Projection{Gap: w.gap(p), HQ: p.Lv[0], Level: w.Level, Power: p.power(), Metal: p.Metal, Rate: w.rate(p),
		Mined: d.Mined, Refunded: d.Refunded, Overflow: d.Overflow, AidUsed: d.AidUsed, Honor: d.Honor,
		Refits: d.Refits, PendingRefund: p.PendingRefund, Repaired: d.Repaired,
		Completed: d.Completed, Spent: d.Spent, Blocker: w.blocker(p)}
}

func simulateEconomy(sim *World, id int) (path EconomyPath) {
	p := &sim.Players[id]
	path.Balances[0] = p.Metal
	for i := 1; i < len(path.Balances); i++ {
		sim.advance(sim.LastMS+Hour*1000, 1, false)
		path.Balances[i] = p.Metal
		switch i {
		case 24:
			path.Day = sim.projection(p)
		case 72:
			path.ThreeDays = sim.projection(p)
		}
	}
	path.SevenDays = sim.projection(p)
	return
}

func (s *server) outlook(r *http.Request, a Action) reply {
	s.mu.Lock()
	if s.stopping() {
		s.mu.Unlock()
		return failure(503, "主机正在关闭，请稍后重连")
	}
	id := s.seat(r)
	if id < 0 || a.Seat != id+1 {
		s.mu.Unlock()
		return failure(401, "登录已失效，请重新登录")
	}
	if a.Kind != "outlook" && a.Kind != "plan" {
		s.mu.Unlock()
		return failure(400, "仅支持发展计划试算")
	}
	s.tick()
	sim := s.w.economySnapshot(id)
	s.mu.Unlock()

	p := &sim.Players[id]
	out := Outlook{Time: sim.Time, Seq: p.Seq}
	if a.Kind == "plan" {
		current := sim.economySnapshot(id)
		if _, err := sim.command(p, a); err != nil {
			return failure(400, err.Error())
		}
		if p.Reserve != current.Players[id].Reserve || p.Focus != current.Players[id].Focus ||
			p.TrainGoal != current.Players[id].TrainGoal || p.AutoRefit != current.Players[id].AutoRefit {
			path := simulateEconomy(current, id)
			out.Current = &path
		}
	}
	out.Result = simulateEconomy(sim, id)
	return answer(200, out)
}
