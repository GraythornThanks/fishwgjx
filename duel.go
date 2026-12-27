package main

import (
	"errors"
	"fmt"
)

// A challenge only commits the challenger's intent. Neither pilot nor escort
// is reserved until both players explicitly accept the same invitation.
const (
	inviteDuration = 2 * Hour
	inviteCooldown = 6 * Hour
	duelInterval   = 60
	maxEscort      = 4
)

type Duel struct {
	ID, Host, Guest int
	Start           int // invitation time until accepted, then first contact
	Force           Squad
	Tactic          int
	Fight           *Combat
}
type DuelView struct {
	ID, Host, Guest int
	Next, Size      int
	Force           *Squad `json:",omitempty"`
	Tactic          *int   `json:",omitempty"`
	Fight           *Combat
}

func (d *Duel) next() int {
	if d.Fight == nil {
		return d.Start + inviteDuration
	}
	return d.Start + (d.Fight.Round+1)*duelInterval
}

func (w *World) duelFor(id int) *Duel {
	for _, d := range w.Duels {
		if d != nil && (d.Host == id || d.Guest == id) {
			return d
		}
	}
	return nil
}

func (w *World) duelView(id int) *DuelView {
	d := w.duelFor(id)
	if d == nil {
		return nil
	}
	v := &DuelView{ID: d.ID, Host: d.Host, Guest: d.Guest, Size: d.Force.count(), Next: d.next(), Fight: d.Fight.live()}
	if id == d.Host && d.Fight == nil {
		v.Force, v.Tactic = &d.Force, &d.Tactic
	}
	return v
}

func inField(at Point) bool {
	for _, h := range homes {
		if dist(h, at) <= homeRadius {
			return false
		}
	}
	return true
}

func (w *World) fieldReady(p *Player) bool {
	return len(p.Route) == 0 && (p.March == nil || !p.March.Pilot) && p.PilotRepair <= w.Time && inField(p.Mech)
}

func (w *World) together(p, q *Player) bool {
	return p.ID != q.ID && p.Mech.area() == q.Mech.area() && withinRadius(p.Mech, q.Mech, 7) &&
		w.fieldReady(p) && w.fieldReady(q)
}

func (w *World) canInvite(p, q *Player) bool {
	return w.InviteAt[p.ID][q.ID] <= w.War && w.watching[p.ID] && w.watching[q.ID] &&
		w.Sessions[p.ID] != "" && w.Sessions[q.ID] != "" && w.together(p, q) &&
		w.duelFor(p.ID) == nil && w.duelFor(q.ID) == nil
}

func validEscort(force Squad, tactic int) bool {
	for _, n := range force {
		if !between(n, 0, maxEscort) {
			return false
		}
	}
	return force.count() <= maxEscort && between(tactic, balanced, guarded)
}
func hasEscort(p *Player, force Squad) bool {
	for i, n := range force {
		if n > p.Troops[i] {
			return false
		}
	}
	return true
}

func (w *World) cancelInvitation(d *Duel) {
	w.Duels[d.Host] = nil
	for _, id := range []int{d.Host, d.Guest} {
		w.Players[id].log(w.Time, "野外约战邀请已结束，双方未交火")
	}
}

// Recheck after other commands and automatic orders. Losing the offered
// escort or walking away can never silently substitute another squad.
func (w *World) refreshInvitations() {
	for _, d := range w.Duels {
		if d == nil || d.Fight != nil {
			continue
		}
		host, guest := &w.Players[d.Host], &w.Players[d.Guest]
		if w.War >= d.next() || !w.together(host, guest) || !hasEscort(host, d.Force) {
			w.cancelInvitation(d)
		}
	}
}

func (w *World) duelCommand(p *Player, a Action) (string, error) {
	if !between(a.Enemy, 0, 3) || a.Enemy == p.ID {
		return "", errors.New("请选择另一位指挥官")
	}
	q := &w.Players[a.Enemy]
	if a.Item == "offer" || a.Item == "accept" {
		if !a.Confirm {
			return "", errors.New("请确认野外约战与维修规则")
		}
		if !validEscort(a.Force, a.Tactic) || !hasEscort(p, a.Force) {
			return "", errors.New("请从待命部队中选择至多 4 台随行单位和有效战术")
		}
	}
	if a.Item == "offer" {
		if !w.canInvite(p, q) {
			return "", errors.New("暂时无法约战，须双方在线并在野外 7 格内停稳")
		}
		w.InviteAt[p.ID][q.ID] = w.War + inviteCooldown
		w.Duels[p.ID] = &Duel{
			ID: w.War*4 + p.ID + 1, Host: p.ID, Guest: q.ID, Start: w.War, Force: a.Force, Tactic: a.Tactic,
		}
		p.log(w.Time, "已向%s发起野外约战，等待对方应战", q.Name)
		q.log(w.Time, "%s邀请你野外约战，可前往四方势力应战或婉拒", p.Name)
		return "邀请已发出", nil
	}

	d := w.duelFor(p.ID)
	if d == nil || d.ID != a.ID || (d.Host != a.Enemy && d.Guest != a.Enemy) {
		return "", errors.New("这次约战已结束")
	}
	if d.Fight != nil {
		if a.Item != "tactic" || !between(a.Tactic, balanced, guarded) {
			return "", errors.New("已经交火，仅能调整己方战术")
		}
		side := 0
		if p.ID == d.Guest {
			side = 1
		}
		d.Fight.Orders[side] = a.Tactic
		return "已调整约战战术", nil
	}
	switch {
	case a.Item == "withdraw" && p.ID == d.Host:
		w.cancelInvitation(d)
		return "已撤回约战邀请", nil
	case a.Item == "decline" && p.ID == d.Guest:
		w.cancelInvitation(d)
		return "已婉拒约战", nil
	case a.Item == "accept" && p.ID == d.Guest:
		if !w.watching[p.ID] || !w.watching[q.ID] || !w.together(p, q) || w.War >= d.next() || !hasEscort(q, d.Force) {
			return "", errors.New("约战条件已改变，双方未交火")
		}
		if a.Force.count() != d.Force.count() {
			return "", fmt.Errorf("本次约战双方各需 %d 台随行单位", d.Force.count())
		}
		c := &Combat{Orders: [2]int{d.Tactic, a.Tactic}}
		for side, owner := range []*Player{q, p} {
			force := [2]Squad{d.Force, a.Force}[side]
			for i, n := range force {
				owner.Troops[i] -= n
				owner.Guarding[i] += n
			}
			fire, armor := owner.modifiers()
			c.deploy(force, side, owner.ID, fire, armor)
			c.add(pilot, side, owner.ID, fire, armor)
			owner.log(w.Time, "双方已确认野外约战，各带 %d 台，离线后沿用最后战术", force.count())
		}
		c.Summary = append(c.Summary, c.describe())
		c.capture()
		d.Start, d.Fight = w.War, c
		return "约战开始", nil
	}
	return "", errors.New("约战操作无效")
}

func (w *World) advanceDuels() {
	for _, d := range w.Duels {
		if d == nil || d.Fight == nil || w.War < d.next() {
			continue
		}
		c := d.Fight
		c.volley()
		if !c.over() {
			continue
		}
		hp := c.Summary[c.Round].HP
		ids := [2]int{d.Host, d.Guest}
		at := w.Players[d.Host].Mech
		for side, id := range ids {
			p := &w.Players[id]
			r := BattleRecord{
				Kind: "duel", Time: w.Time, At: at,
				Defense: side == 1, Enemy: ids[1-side], Rounds: c.Summary,
				Won: hp[side] > hp[1-side], Draw: hp[0] == hp[1],
			}
			for _, u := range c.Units {
				if u.Side != side {
					continue
				}
				if u.Role == pilot {
					w.pilotOutcome(p, &r, u)
					continue
				}
				r.Troops[u.Role]++
				p.Guarding[u.Role]--
				if w.recoverUnit(p, u, r.Won || r.Draw) {
					r.Damaged[u.Role]++
				}
			}
			w.saveBattle(p, r, c, d.Host, d.Guest)
			result := "失利"
			if r.Draw {
				result = "平局"
			} else if r.Won {
				result = "胜利"
			}
			p.log(w.Time, "野外约战%s · %d 轮，随行部队送修 %d 台", result, c.Round, r.Damaged.count())
		}
		w.Duels[d.Host] = nil
	}
}

func (w *World) checkDuels(reserved *[4]Squad) error {
	var busy [4]bool
	for i, row := range w.InviteAt {
		for j, until := range row {
			if until != 0 && (i == j || !between(until, inviteCooldown, w.War+inviteCooldown)) {
				return fmt.Errorf("席位 %d 约战冷却异常", i+1)
			}
		}
	}
	for i, d := range w.Duels {
		if d == nil {
			continue
		}
		if d.Host != i || !between(d.Guest, 0, 3) || d.Guest == i || busy[i] || busy[d.Guest] ||
			w.Sessions[i] == "" || w.Sessions[d.Guest] == "" || !validEscort(d.Force, d.Tactic) {
			return fmt.Errorf("席位 %d 约战双方或编队异常", i+1)
		}
		busy[i], busy[d.Guest] = true, true
		host, guest := &w.Players[i], &w.Players[d.Guest]
		sent := w.InviteAt[i][d.Guest] - inviteCooldown
		if sent < 0 || d.ID != sent*4+i+1 || !between(d.Start, sent, min(sent+inviteDuration-1, w.War)) ||
			!w.together(host, guest) {
			return fmt.Errorf("席位 %d 约战时间或地点异常", i+1)
		}
		c := d.Fight
		if c == nil {
			if d.Start != sent || d.next() <= w.War || !hasEscort(host, d.Force) {
				return fmt.Errorf("席位 %d 约战邀请已失效", i+1)
			}
			continue
		}
		if !validCombat(c) || c.over() || len(c.Trace) == 0 || (w.War-d.Start)/duelInterval != c.Round ||
			c.Summary[0].Tactic[0] != d.Tactic {
			return fmt.Errorf("席位 %d 约战进度异常", i+1)
		}
		var pilots [2]int
		var forces [2]Squad
		for _, u := range c.Units {
			if u.Owner != [2]int{i, d.Guest}[u.Side] || (u.Role >= len(units) && u.Role != pilot) {
				return fmt.Errorf("席位 %d 约战单位异常", i+1)
			}
			if u.Role == pilot {
				pilots[u.Side]++
			} else {
				forces[u.Side][u.Role]++
				reserved[u.Owner][u.Role]++
			}
		}
		if pilots != [2]int{1, 1} || forces[0] != d.Force || forces[1].count() != d.Force.count() {
			return fmt.Errorf("席位 %d 约战兵力不符", i+1)
		}
	}
	return nil
}

// Called only after checking the replay's indexes, frames and round totals.
func validDuelReport(r BattleRecord, f *BattleReplay) bool {
	if !r.Pilot || r.Enemy < 0 || r.Assisted || r.Flank || r.Loot != 0 || !r.At.valid() || !inField(r.At) || len(r.Rounds) < 2 {
		return false
	}
	us := 0
	if r.Defense {
		us = 1
	}
	last := len(r.Rounds) - 1
	hp := r.Rounds[last].HP
	if r.Won != (hp[us] > hp[1-us]) || r.Draw != (hp[0] == hp[1]) || last < combatRounds && hp[0] > 0 && hp[1] > 0 {
		return false
	}
	var forces [2]Squad
	var pilots [2]int
	var damaged Squad
	for i, u := range f.Units {
		if u.Owner != [2]int{f.Attacker, f.Defender}[u.Side] {
			return false
		}
		left := f.Frames[last].Lines[i][1]
		defeated := !r.Won && !r.Draw
		switch {
		case u.Role == pilot:
			pilots[u.Side]++
			if u.Side == us && r.PilotDown != (defeated || left == 0) {
				return false
			}
		case u.Role < len(units):
			forces[u.Side][u.Role]++
			if u.Side == us && (defeated || left < u.MaxHP) {
				damaged[u.Role]++
			}
		default:
			return false
		}
	}
	return pilots == [2]int{1, 1} && forces[us] == r.Troops && forces[us].count() <= maxEscort &&
		forces[0].count() == forces[1].count() && damaged == r.Damaged
}
