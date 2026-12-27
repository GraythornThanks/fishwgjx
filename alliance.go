package main

import (
	"errors"
	"sort"
)

type Support struct {
	Owner, Start, Arrive int
	Force                Squad
	Route                []Point
}

// Alerts convey only an attacker's identity, target and deadline. The ally
// never receives the other player's stockpile, fog, reserve or queue.
type AidAlert struct {
	Attacker, Defender, Target, Arrive, End, Deadline int
	At                                                Point
	Ready                                             bool
	Reason                                            string
	Plan                                              *Support
}

// Recheck after every completed upgrade as well as on the hourly clock.
// A one-off burst of upgrades shouldn't lock friends out of a fight for a day.
func (w *World) observePact() {
	ids := []int{0, 1, 2, 3}
	for i := range w.Players {
		if w.Sessions[i] == "" {
			w.PactAt = 0
			return
		}
	}
	sort.SliceStable(ids, func(i, j int) bool { return w.Players[ids[i]].power() < w.Players[ids[j]].power() })
	if 4*(w.Players[ids[1]].power()+6) >= 3*(w.Players[ids[2]].power()+6) {
		w.PactAt = 0
		return
	}
	pair := [2]int{min(ids[0], ids[1]), max(ids[0], ids[1])}
	if w.PactCandidates != pair || w.PactAt == 0 {
		w.PactAt = w.Time + Day
		w.PactCandidates = pair
	}
	for _, id := range pair {
		w.PactAt = max(w.PactAt, w.Players[id].NoPactUntil)
	}
}

func (w *World) updateAlliance() {
	w.observePact()
	if w.AlliedUntil > w.Time {
		return
	}
	old := w.Allies
	expired := w.AlliedUntil > 0
	w.AlliedUntil = 0
	pair := w.PactCandidates
	if w.PactAt > 0 && w.PactAt <= w.Time {
		w.Allies = pair
		w.AlliedUntil = w.Time + Day
		if expired && (pair == old || pair == [2]int{old[1], old[0]}) {
			return
		}
		for _, id := range pair {
			w.Players[id].log(w.Time, "与%s结成 24 小时互助盟约，互不进攻、共享预警，可派援军", w.Players[w.ally(id)].Name)
		}
	}
	if expired {
		for _, id := range old {
			other := old[0] + old[1] - id
			w.Players[id].log(w.Time, "与%s的互助盟约已到期", w.Players[other].Name)
		}
	}
}
func (w *World) ally(id int) int {
	if w.AlliedUntil > w.Time {
		for k, v := range w.Allies {
			if v == id {
				return w.Allies[1-k]
			}
		}
	}
	return -1
}
func (w *World) leavePact(p *Player, a Action) (string, error) {
	id := w.ally(p.ID)
	if id < 0 || !a.Confirm || a.Index != id || a.ID != w.AlliedUntil {
		return "", errors.New("请确认退出当前盟约")
	}
	other := &w.Players[id]
	p.NoPactUntil = w.Time + Day
	w.AlliedUntil = 0
	w.observePact()
	p.Cooldown[id] = max(p.Cooldown[id], w.War+6*Hour)
	other.Cooldown[p.ID] = max(other.Cooldown[p.ID], w.War+6*Hour)
	p.log(w.Time, "已退出盟约，24 小时内不自动结盟")
	other.log(w.Time, "%s已退出盟约，双方 6 小时内不能互相进攻", p.Name)
	return "已退出盟约，已派出的援军会完成当前任务", nil
}

func (w *World) supportRoute(p *Player, m *March) []Point {
	g := w.grid()
	var starts []Point
	for _, b := range p.Buildings {
		if b.Kind == "barracks" {
			starts = append(starts, b.exit())
		}
	}
	for _, b := range w.Players[m.Enemy].Buildings {
		if b.Kind == "gate" {
			g[b.idx()] |= 1 << p.ID
		}
	}
	var f flood
	dest, ok := f.reach(&g, p.ID, starts, pointGoal(m.TargetAt, m.Kind == "pvp"))
	if !ok {
		return nil
	}
	return f.path(dest)
}

func (w *World) aidAlert(p *Player, attacker int) *AidAlert {
	if !between(attacker, 0, 3) {
		return nil
	}
	m := w.Players[attacker].March
	if m == nil || m.Enemy < 0 || p.ID == attacker || (w.ally(p.ID) != m.Enemy && (m.Support == nil || m.Support.Owner != p.ID)) {
		return nil
	}
	alert := &AidAlert{Attacker: attacker, Defender: m.Enemy, Target: m.Target, At: m.TargetAt, Arrive: m.Arrive, End: m.End}
	switch {
	case m.Support != nil:
		if m.Support.Owner == p.ID {
			alert.Plan = m.Support
			alert.Reason = "已派出援军"
		} else {
			alert.Reason = "已有援军"
		}
	case w.War >= m.Arrive:
		alert.Reason = "已经交火，无法增援"
	case p.AP < 1:
		alert.Reason = "需要 1 行动点"
	case p.Troops.count() == 0:
		alert.Reason = "没有可用部队"
	default:
		path := w.supportRoute(p, m)
		if len(path) == 0 {
			alert.Reason = "没有可用的支援路线"
			return alert
		}
		travel := max(35, (len(path)-1)*4)
		alert.Deadline = m.Arrive - travel
		arrive := w.War + travel
		if arrive > m.Arrive {
			alert.Reason = "来不及在交火前抵达"
			return alert
		}
		force := p.reserveGuard(4)
		alert.Plan = &Support{Force: force, Owner: p.ID, Route: path, Start: w.War, Arrive: arrive}
		alert.Ready = true
	}
	return alert
}
func (w *World) sendAid(p *Player, a Action) (string, error) {
	alert := w.aidAlert(p, a.Enemy)
	if alert == nil || alert.Target != a.ID || alert.Defender != a.Index || alert.Arrive != a.ExpectedArrival {
		return "", errors.New("预警已结束或盟约已变化")
	}
	if !alert.Ready {
		return "", errors.New(alert.Reason)
	}
	m := w.Players[a.Enemy].March
	m.Support = alert.Plan
	for i, n := range m.Support.Force {
		p.Troops[i] -= n
		p.Guarding[i] += n
	}
	p.AP--
	def := &w.Players[m.Enemy]
	p.log(w.Time, "向%s的 (%d, %d) 派出 %d 台援军", def.Name, alert.At.X, alert.At.Y, m.Support.Force.count())
	def.log(w.Time, "%s派出 %d 台援军支援 (%d, %d)", p.Name, m.Support.Force.count(), alert.At.X, alert.At.Y)
	return "援军已出发，交火后归队", nil
}
func (w *World) returnAid(m *March) {
	a := m.Support
	if a == nil {
		return
	}
	p := &w.Players[a.Owner]
	for i, n := range a.Force {
		p.Guarding[i] -= n
		p.Troops[i] += n
	}
	p.AP = min(6, p.AP+1)
	p.log(w.Time, "警报解除，援军已归队，行动点已退回")
	m.Support = nil
}

// The defender always receives the threat and ETA. Their radar reveals
// the column only while it is within range. Never transmit earlier waypoints
// across unseen territory, or an ally's private route from its barracks.
func (w *World) warning(p *Player, m *March) *March {
	war := w.War
	alert := &March{Flank: m.Flank, Kind: m.Kind, Enemy: m.Enemy, Target: m.Target, TargetAt: m.TargetAt, Start: m.Start, Arrive: m.Arrive, End: m.End}
	if m.Support != nil {
		a := *m.Support
		a.Route = nil
		alert.Support = &a
	}
	i := max(0, sort.Search(len(m.Times), func(k int) bool { return m.Times[k] > war })-1)
	sight := w.sight(p)
	if war >= m.Arrive || sight.sees(m.Route[i]) {
		alert.Force, alert.Hits, alert.Batteries, alert.Breaches = m.Force, m.Hits, m.Batteries, m.Breaches
		end := i + 1
		for end < len(m.Route) && sight.sees(m.Route[end]) {
			end++
		}
		alert.Route, alert.Times = m.Route[i:end], m.Times[i:end]
	}
	return alert
}
