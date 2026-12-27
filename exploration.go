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
	path, ok := w.planWalk(p, pointGoal(s.Point, false))
	if !ok {
		return "", errors.New("机甲无法到达这处遗迹")
	}
	p.setRoute(path, "ruin")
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
		p.stop()
	}
	s.Inspected[p.ID] = true
	p.Discoveries++
	p.Totals.Discoveries++
	p.reveal(s.Point, 11)
	msg := fmt.Sprintf("遗迹已探索 · 回收 %d 金属，扩展视野", p.earn(120))
	if s.ruinFeature() == "sensor" {
		msg += "，已修复个人侦察站"
	} else {
		msg += "，已修复通往中央信标的矿道"
	}
	if used := p.study(w.Time); used > 0 {
		msg += fmt.Sprintf("，科研提前 %d 秒", used)
	}
	if p.ResearchLead > 0 {
		msg += fmt.Sprintf("，后续科研可再抵扣 %d 秒", p.ResearchLead)
	}
	p.log(w.Time, "%s", msg)
	return msg, nil
}

const researchPerRuin = 120

func (s Site) ruinFeature() string {
	if s.Kind != "ruin" {
		return ""
	}
	if s.ID <= 24 && s.ID%6 == 4 {
		return "tunnel"
	}
	return "sensor"
}

func (p *Player) researchPossible() bool {
	for _, lv := range p.Lv[3:] {
		if lv < len(costs)+1 {
			return true
		}
	}
	return false
}
func (p *Player) study(now int) int {
	if !p.researchPossible() {
		return 0
	}
	p.ResearchLead += researchPerRuin
	if t := p.Jobs[1]; t != nil {
		used := min(p.ResearchLead, max(0, t.End-now-1))
		t.End -= used
		p.ResearchLead -= used
		p.Totals.ResearchSeconds += used
		return used
	}
	return 0
}

// The shafts are a personal shortcut between a repaired entrance and the
// public beacon. Ordinary military pathfinding and access checks ignore them.
func (w *World) tunnel(p *Player, a Action) (string, error) {
	from, to := w.site(a.Index), w.site(a.ID)
	if from == nil || to == nil || from == to || from.Kind != "beacon" && to.Kind != "beacon" {
		return "", errors.New("矿道仅往返于已修复的矿洞和中央信标")
	}
	shaft := from
	if from.Kind == "beacon" {
		shaft = to
	}
	if shaft.ruinFeature() != "tunnel" || !shaft.Inspected[p.ID] {
		return "", errors.New("请先亲自探索并修复这处矿洞")
	}
	if len(p.Route) > 0 || dist(p.Mech, from.Point) > 2 || p.Seen[from.idx()] == 0 {
		return "", errors.New("请让机甲停在入口 2 格内")
	}
	if p.RecallAt > w.War {
		return "", errors.New("快速调动还在冷却")
	}
	if w.blocked(p, to.Point) {
		return "", errors.New("矿道出口受阻")
	}
	p.stop()
	p.Mech = to.Point
	p.reveal(to.Point, 7)
	p.RecallAt = w.War + Hour
	msg := fmt.Sprintf("穿过矿道，机甲已到达%s (%d, %d)", to.Name, to.X, to.Y)
	p.log(w.Time, "%s", msg)
	return msg, nil
}
