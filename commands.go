package main

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Action struct {
	AvoidFire                              bool   `json:",omitempty"`
	BaseSeq                                int    `json:",omitempty"`
	ExpectedThreat                         int    `json:",omitempty"`
	Waypoints                              stops  `json:",omitzero"`
	Exchange                               int    `json:",omitempty"`
	ExchangeSince                          int    `json:",omitempty"`
	ConfirmExchange                        bool   `json:",omitempty"`
	WaiveUntil                             int    `json:",omitempty"`
	Flank                                  bool   `json:",omitempty"`
	Omit                                   string `json:"Omit,omitempty"`
	LayoutRev                              int    `json:"LayoutRev,omitempty"`
	ExpectedCost                           int    `json:"ExpectedCost,omitempty"`
	Operation                              int    `json:"Operation,omitempty"`
	Pilot                                  bool
	Tactic, ExpectedOwner, ExpectedArrival int
	Request                                string
	Seat                                   int
	Kind, Item, Name                       string
	At, To                                 Point
	ID, Enemy, Index, Lane, Dir, Seq       int
	Force                                  Squad
	Enable, Confirm                        bool
}

func (w *World) locked(p *Player, zone int) bool {
	if zone == 0 {
		return w.Fronts[p.ID].Siege != nil
	}
	for _, other := range w.Players {
		m := other.March
		if m != nil && m.Kind == "pvp" && m.Enemy == p.ID && m.Target == zone {
			return true
		}
	}
	return false
}
func (w *World) underAttack(p *Player, b Building) bool {
	if b.Kind != "outpost" && p.zone(b.Point) == 0 && w.Fronts[p.ID].Siege != nil {
		return true
	}
	for i := range w.Players {
		m := w.Players[i].March
		if m != nil && m.Enemy == p.ID && m.defendedBy(b) {
			return true
		}
	}
	return false
}
func (w *World) checkPlacement(p *Player, b Building) (int, error) {
	spec, ok := catalog[b.Kind]
	if !ok || !b.Point.valid() {
		return 0, errors.New("无效建筑或位置")
	}
	if !w.areaOpen(b.Point) {
		return 0, errors.New("这片区域尚未开放")
	}
	zone := p.zone(b.Point)
	if b.Kind == "outpost" {
		// Check discovery before separation. Otherwise a free request
		// anywhere on the map doubles as a 13-tile enemy outpost scan.
		for dx := range spec.Size {
			for dy := range spec.Size {
				cell := b.Point.add(dx, dy)
				if !cell.valid() || p.Seen[cell.idx()] == 0 {
					return 0, errors.New("需要先探索这片区域")
				}
			}
		}
		if area := b.Point.area(); area > 0 && w.War-w.OpenedAt[area-1] < 3*Day {
			return 0, errors.New("新岛前三日暂不开放前哨建设")
		}
		zone = 0
		for _, other := range w.Players {
			if dist(other.Home, b.Point) < 14 {
				return 0, errors.New("前哨站请建在安全区外，距基地中心至少 14 格")
			}
			for _, old := range other.Buildings {
				if old.Kind == "outpost" && old.ID != b.ID && dist(b.Point, old.Point) < 13 {
					return 0, errors.New("附近已有前哨站，请间隔 13 格")
				}
			}
		}
	} else if zone < 0 {
		return 0, errors.New("超出领地，请先建前哨站")
	}
	if (b.Kind != "outpost" && w.locked(p, zone)) || w.underAttack(p, b) {
		return 0, errors.New("交战中，阵地已锁定")
	}
	if zone > 0 && (b.Kind == "hq" || b.Kind == "mine" || b.Kind == "barracks") {
		return 0, errors.New("只能建在家园内")
	}
	if b.Kind == "mine" && b.Point != p.Veins[0] && b.Point != p.Veins[1] {
		return 0, errors.New("请选择自家的空矿脉")
	}
	for y := b.Y; y < b.Y+spec.Size; y++ {
		for x := b.X; x < b.X+spec.Size; x++ {
			at := Point{x, y}
			if !at.valid() || ground[y][x] != '.' {
				return 0, errors.New("不能建在水面、桥梁或地图外")
			}
			if p.Seen[at.idx()] == 0 {
				return 0, errors.New("需要先探索这片区域")
			}
			if b.Kind != "outpost" && p.zone(at) != zone {
				return 0, errors.New("建筑必须完整落在同一领地内")
			}
			if islandRoad(at) {
				return 0, errors.New("请保留岛屿公共通道和登陆点")
			}
			if at.area() == 0 && (x == mainland/2 || y == mainland/2) {
				return 0, errors.New("请保留中央公共通道")
			}
			for _, s := range w.Sites {
				if dist(at, s.Point) <= 1 {
					return 0, errors.New("特殊设施旁需留出通道")
				}
			}
			for i := range w.Players {
				other := &w.Players[i]
				if other.ID != p.ID && dist(at, other.Home) <= 11 {
					return 0, errors.New("其他玩家的家园外围是禁止建设的缓冲区")
				}
				if at == other.Mech {
					return 0, errors.New("机甲占用中，请先移开")
				}
				for _, v := range other.Veins {
					if b.Kind != "mine" && between(x, v.X, v.X+1) && between(y, v.Y, v.Y+1) {
						return 0, errors.New("矿脉只能建采矿站")
					}
				}
				for _, old := range other.Buildings {
					if b.ID != old.ID && old.has(at) {
						return 0, fmt.Errorf("第 %d 列 %d 行有建筑", x, y)
					}
				}
			}
		}
	}
	return zone, nil
}
func (b Building) exit() Point {
	size := catalog[b.Kind].Size
	return []Point{b.Point.add(size/2, size), b.Point.add(-1, size/2), b.Point.add(size/2, -1), b.Point.add(size, size/2)}[b.Dir]
}

// Mutate a private copy of the building list. The deferred rollback also covers
// a blocked exit at the end of a valid-looking multi-tile drag.
func (w *World) edit(p *Player, a Action) (msg string, err error) {
	buildings, next := p.Buildings, w.Next
	p.Buildings = append([]Building(nil), buildings...)
	defer func() {
		if err != nil {
			p.Buildings = buildings
			w.Next = next
		}
	}()
	var cost int
	kind := a.Item
	if !between(a.Dir, 0, 3) {
		return "", errors.New("朝向无效")
	}
	if a.Kind == "build" {
		spec, ok := catalog[kind]
		if !ok || kind == "hq" {
			return "", errors.New("该建筑不可重复建造")
		}
		if !a.At.valid() {
			return "", errors.New("坐标无效")
		}
		dx, dy, count := 0, 0, 1
		if kind == "wall" {
			if !a.To.valid() || a.At.X != a.To.X && a.At.Y != a.To.Y {
				return "", errors.New("请选择一条直线")
			}
			count = dist(a.To, a.At) + 1
			if count > 1 {
				dx = (a.To.X - a.At.X) / (count - 1)
				dy = (a.To.Y - a.At.Y) / (count - 1)
			}
		}
		cost = spec.Price * count
		if p.Metal < cost {
			return "", errors.New("金属不足")
		}
		for i := 0; i < count; i++ {
			pos := a.At.add(dx*i, dy*i)
			zone, e := w.checkPlacement(p, Building{Point: pos, Kind: kind})
			if e != nil {
				return "", &blockedTile{pos, e}
			}
			w.build(p, kind, pos, a.Dir, zone)
			p.Buildings[len(p.Buildings)-1].Paid = spec.Price
		}
		msg = spec.Name + "已建成"
		if count > 1 {
			msg = fmt.Sprintf("已建成 %d 格围墙", count)
		}
	} else {
		old := p.building(a.ID)
		if old == nil {
			return "", errors.New("建筑不存在")
		}
		kind = old.Kind
		if old.RepairUntil > w.Time {
			return "", errors.New("工事维修完成后可调整")
		}
		if w.underAttack(p, *old) {
			return "", errors.New("该阵地正在交战")
		}
		if a.Kind == "remove" {
			if kind == "hq" || (kind == "mine" || kind == "barracks") && p.count(kind) <= 1 {
				return "", errors.New("需要保留基础建筑")
			}
			for _, b := range p.Buildings {
				if b.Zone == a.ID {
					return "", errors.New("请先移走前哨区内的工事")
				}
			}
			cost = -old.Paid / 2
			for i, b := range p.Buildings {
				if b.ID == a.ID {
					p.Buildings = append(p.Buildings[:i], p.Buildings[i+1:]...)
					break
				}
			}
			msg = catalog[kind].Name + "已拆除"
		} else if a.Kind == "convert" {
			if kind == "wall" {
				old.Kind = "gate"
			} else if kind == "gate" {
				if old.has(p.Mech) {
					return "", errors.New("请先将机甲移出大门")
				}
				old.Kind = "wall"
			} else {
				return "", errors.New("只能转换墙门")
			}
			msg = "已改为" + catalog[old.Kind].Name
		} else {
			if kind == "outpost" {
				return "", errors.New("前哨站需先拆除")
			}
			old.Point = a.At
			old.Dir = a.Dir
			zone, e := w.checkPlacement(p, *old)
			if e != nil {
				return "", &blockedTile{a.At, e}
			}
			old.Zone = zone
			msg = catalog[kind].Name + "已搬迁"
		}
	}
	// Demolition and opening a gate only improve accessibility, including
	// on imported maps that predate the public corridor rule.
	if a.Kind != "remove" && !(a.Kind == "convert" && kind == "wall") {
		if e := w.checkAccess(p.ID); e != nil {
			return "", e
		}
	}
	if a.Kind != "remove" && kind == "radar" {
		p.revealRadar(a.At)
	} else if a.Kind != "remove" && kind == "outpost" {
		p.reveal(a.At, 11)
	}
	p.spend(cost, &p.Totals.Built)
	if cost != 0 {
		msg += fmt.Sprintf(" · 金属 %+d", -cost)
	}
	p.log(w.Time, "%s", msg)
	return msg, nil
}
func (w *World) command(p *Player, a Action) (string, error) {
	if a.Kind == "duel" {
		return w.duelCommand(p, a)
	}
	if d := w.duelFor(p.ID); d != nil && d.Fight == nil {
		defer w.refreshInvitations()
	}
	switch a.Kind {
	case "tunnel", "step", "move", "scout", "survey", "home", "stop", "explore", "salvage", "expedition":
		if err := w.pilotAvailable(p); err != nil {
			return "", err
		}
	}
	switch a.Kind {
	case "signal":
		return w.signalCommand(p, a)
	case "recon":
		return w.recon(p, a)
	case "tunnel":
		return w.tunnel(p, a)
	case "expedition":
		return w.expedition(p, a)
	case "scan":
		return w.satellite(p, a.At)
	case "title":
		return p.wearTitle(a.ID)
	case "rename":
		n := strings.TrimSpace(a.Name)
		if n == "" || utf8.RuneCountInString(n) > 8 || strings.IndexFunc(n, unicode.IsControl) >= 0 {
			return "", errors.New("名称需为 1 至 8 个字符")
		}
		p.Name = n
		return "指挥官名称已更新", nil
	case "step", "move", "scout", "home", "survey":
		return w.navigate(p, a)
	case "stop":
		p.stop()
		return "机甲已停下", nil
	case "build", "relocate", "convert", "remove":
		return w.edit(p, a)
	case "enqueue":
		if err := w.enqueue(p, a.Lane, a.Index); err != nil {
			return "", err
		}
		return "已安排任务", nil
	case "cancel", "prioritize":
		return w.changeQueue(p, a)
	case "patrol":
		if !between(a.Index, 0, maxPatrols) {
			return "", errors.New("每日最多自动讨伐 3 次")
		}
		p.AutoPatrol = a.Index > 0
		p.PatrolNote = ""
		if p.AutoPatrol {
			p.PatrolLimit = a.Index
			return fmt.Sprintf("每天最多自动讨伐 %d 次", a.Index), nil
		}
		return "已关闭自动讨伐", nil
	case "auto":
		if !between(a.Lane, 0, 3) {
			break
		}
		if a.Lane == 3 {
			p.AutoPatrol = a.Enable
		} else {
			p.Auto[a.Lane] = a.Enable
		}
		return "托管权限已保存", nil
	case "formation":
		return w.formation(p, a)
	case "refit":
		return w.refit(p, a.Index, a.ID, false)
	case "plan":
		if !between(a.Index, 0, 2) || !between(a.ID, 0, Capacity) {
			break
		}
		for _, v := range a.Force {
			if !between(v, 0, p.capacity()) {
				return "", errors.New("数量超出兵营容量")
			}
		}
		if a.Force.count() > p.capacity() {
			return "", errors.New("目标总数超过兵营上限")
		}
		p.Focus = a.Index
		p.Reserve = a.ID
		p.TrainGoal = a.Force
		p.AutoRefit = a.Enable
		return "发展计划已保存", nil
	case "special":
		return w.chooseSpecial(p, a)
	case "explore":
		if a.Enable {
			return w.sendSearch(p, a.ID)
		}
		return w.navigate(p, a)
	case "salvage":
		return w.salvage(p, a.ID, a.Confirm)
	case "saveHome":
		return w.saveHome(p, a)
	case "applyHome":
		return w.applyHome(p, a, nil)
	case "layout":
		return w.saveLayout(p, a)
	case "rebuild":
		return w.rebuild(p, a, nil)
	case "truce":
		if p.TruceAt > w.War || w.protected(p) {
			return "", errors.New("停战保护尚在生效或冷却中")
		}
		if w.gap(p) == 0 {
			return "", errors.New("仅限进度落后的阵营申请")
		}
		for _, o := range w.Players {
			if o.March != nil && (o.March.Enemy == p.ID || o.ID == p.ID && o.March.Enemy >= 0) {
				return "", errors.New("交战中暂时无法申请")
			}
		}
		p.Shield = w.War + 6*Hour
		p.TruceAt = w.War + Day
		p.log(w.Time, "停战保护生效，6 小时内免受攻击")
		return "已申请 6 小时停战保护", nil
	case "donate":
		if p.Donations >= 2 || w.Beacon >= 4 {
			return "", errors.New("本周捐献已达上限")
		}
		if p.Metal < 300 {
			return "", errors.New("需要 300 金属")
		}
		p.spend(300, &p.Totals.Donated)
		p.Donations++
		w.Beacon++
		w.expireSignals()
		for i := range w.Players {
			w.Players[i].log(w.Time, "%s 捐献了 300 金属，信标修复进度 %d/4", p.Name, w.Beacon)
		}
		return "感谢支援中央信标", nil
	case "aid":
		return w.sendAid(p, a)
	case "leavePact":
		return w.leavePact(p, a)
	case "defense":
		return w.issueDefense(p, a.Index)
	case "tactic":
		return w.tactics(p, a)
	case "dispatch":
		if err := w.deploy(p, a); err != nil {
			return "", err
		}
		return "部队已出发，可离线等待结果", nil
	case "recall":
		if p.March == nil || w.War >= p.March.Arrive {
			return "", errors.New("当前无法撤回")
		}
		w.recall(p)
		p.log(w.Time, "部队已撤回")
		return "部队已撤回", nil
	}
	return "", errors.New("无效命令，请刷新重试")
}
