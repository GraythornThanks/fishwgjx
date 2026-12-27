package main

import (
	"errors"
	"fmt"
)

func (w *World) ruin(p *Player, id int) (*Site, error) {
	s := w.site(id)
	if s == nil || s.Kind != "ruin" || p.Seen[s.idx()] == 0 {
		return nil, errors.New("未发现该遗迹")
	}
	if s.Inspected[p.ID] {
		return nil, errors.New("已探索过这处遗迹")
	}
	return s, nil
}

// One explicit destination only. A new move or stop order cancels the
// outstanding interaction and a blocked path never spends the reward.
func (w *World) sendSearch(p *Player, id int) (string, error) {
	s, err := w.ruin(p, id)
	if err != nil {
		return "", err
	}
	if dist(p.Mech, s.Point) <= 2 {
		return w.salvage(p, id, false)
	}
	if p.Metal == Capacity || p.Bonus >= 144 {
		return "", errors.New("仓满或今日回收已达上限，可稍后搜寻")
	}
	path, ok := w.path(p.ID, p.Mech, s.Point, false)
	if !ok {
		return "", errors.New("机甲无法到达这处遗迹")
	}
	p.Route = path
	p.SearchTarget = id
	p.log(w.Time, "派遣机甲探索%s，抵达后自动搜寻", s.Name)
	return "抵达后自动搜寻一次，可切到后台", nil
}

func (w *World) salvage(p *Player, id int, confirm bool) (string, error) {
	s, err := w.ruin(p, id)
	if err != nil {
		return "", err
	}
	if dist(p.Mech, s.Point) > 2 {
		return "", errors.New("请先让机甲靠近遗迹")
	}
	if !confirm && (p.Bonus >= 144 || p.Metal == Capacity) {
		return "", errors.New("仓满或今日回收已达上限，可稍后搜寻")
	}
	if p.SearchTarget == id {
		p.SearchTarget = 0
		p.Route = nil
	}
	s.Inspected[p.ID] = true
	p.Discoveries++
	p.Totals.Discoveries++
	p.reveal(s.Point, 11)
	msg := fmt.Sprintf("遗迹已探索 · 回收 %d 金属，扩展视野", p.earn(120))
	if t := p.Jobs[1]; t != nil {
		saved := min(120, t.End-w.Time-1)
		if saved > 0 {
			t.End -= saved
			msg += fmt.Sprintf("，科研提前 %d 秒", saved)
		}
	}
	p.log(w.Time, "%s", msg)
	return msg, nil
}
