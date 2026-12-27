package main

import "errors"

// The current frontier determines recovery. A shrinking frontier becomes
// ready sooner, even while its owner is offline. No territorial hard cap.
func expansionDelay(holdings int) int {
	return min(7, max(0, holdings-2)) * Day
}

func (w *World) expansionAt(p *Player) int {
	if p.LastExpansion == 0 {
		return 0
	}
	return p.LastExpansion + expansionDelay(w.lands(p))
}

func (w *World) exchangeFree(p *Player, id int) bool {
	s := w.site(id)
	if s == nil || s.Owner != p.ID || s.Kind != "relay" {
		return false
	}
	for i := range w.Players {
		if m := w.Players[i].March; m != nil && m.Kind == "relay" && m.Target == id {
			return false
		}
	}
	return true
}

// The pledge only changes hands on a successful attack. It is a capturable
// station, never a player-built outpost. An explicit choice cannot silently
// turn into an ordinary attack (or the reverse) if the field changes.
func (w *World) expansionPlan(p *Player, a Action, m *March, preview bool) error {
	needed := (m.Kind == "relay" || m.Kind == "pvp") && w.expansionAt(p) > w.War
	if !needed {
		if a.Exchange != 0 || a.ConfirmExchange {
			return errors.New("当前无需换防，请重新确认出征")
		}
		return nil
	}
	if m.Kind != "relay" || m.Enemy >= 0 && w.territorialLeader() != m.Enemy {
		return errors.New("战线整备中，只能换防中立设施或领地明显领先者的设施")
	}
	if p.ExchangeAt > w.War {
		return errors.New("战线正在整备，换防仍在冷却")
	}
	if a.Exchange == 0 {
		return errors.New("战线整备中，请先选择要换出的设施")
	}
	if !w.exchangeFree(p, a.Exchange) || w.site(a.Exchange).HeldSince != a.ExchangeSince {
		return errors.New("原设施归属已变或正在交战，请重新选择")
	}
	if a.ExpectedOwner == 0 || (!preview && !a.ConfirmExchange) {
		return errors.New("请确认目标与胜利后要交出的设施")
	}
	m.Exchange = a.Exchange
	return nil
}

func (w *World) consolidate(p *Player, m *March) {
	if m.Exchange == 0 {
		p.LastExpansion = w.War
		return
	}
	previous := w.site(m.Exchange)
	previous.Owner = -1
	previous.HeldSince = 0
	if previous.Facility == "uplink" && !w.owns(p, "uplink") {
		p.ScanUntil = 0
	}
	p.ExchangeAt = w.War + Day
	p.log(w.Time, "换防完成，%s (%d, %d) 已归还中立守军", previous.Name, previous.X, previous.Y)
}
