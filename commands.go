package main

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Action struct {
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
		return false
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
	zone := p.zone(b.Point)
	if b.Kind == "outpost" {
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
	if w.locked(p, zone) || w.underAttack(p, b) {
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
			if x == N/2 || y == N/2 {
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
	if a.Kind != "remove" && (kind == "radar" || kind == "outpost") {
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
	switch a.Kind {
	case "rename":
		n := strings.TrimSpace(a.Name)
		if n == "" || utf8.RuneCountInString(n) > 8 || strings.IndexFunc(n, unicode.IsControl) >= 0 {
			return "", errors.New("名称需为 1 至 8 个字符")
		}
		p.Name = n
		return "指挥官名称已更新", nil
	case "move", "step":
		dest := a.At
		if a.Kind == "step" {
			if !between(a.Dir, 0, 3) {
				break
			}
			d := directions[a.Dir]
			dest = p.Mech.add(d.X, d.Y)
		}
		path, ok := w.path(p.ID, p.Mech, dest, false)
		if !ok {
			return "", errors.New("无法通行")
		}
		p.SearchTarget = 0
		p.Route = path
		return "", nil
	case "stop":
		p.SearchTarget = 0
		p.Route = nil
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
		return "发展计划已保存", nil
	case "special":
		if !between(a.Index, 0, 2) {
			break
		}
		p.Special = a.Index + 1
		return "专精已调整", nil
	case "explore":
		if a.Enable {
			return w.sendSearch(p, a.ID)
		}
		if !a.At.valid() {
			break
		}
		path, ok := w.path(p.ID, p.Mech, a.At, false)
		if !ok {
			return "", errors.New("无法到达")
		}
		p.SearchTarget = 0
		p.Route = path
		return "已派遣机甲", nil
	case "salvage":
		return w.salvage(p, a.ID, a.Confirm)
	case "rebuild":
		return w.rebuild(p, a.ID)
	case "truce":
		if p.TruceAt > w.War || max(p.Shield, p.LastRaid) > w.War {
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
		for i := range w.Players {
			w.Players[i].log(w.Time, "%s 捐献了 300 金属，信标修复进度 %d/4", p.Name, w.Beacon)
		}
		return "感谢支援中央信标", nil
	case "aid":
		return w.sendAid(p, a)
	case "leavePact":
		return w.leavePact(p, a)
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
func (w *World) walk() bool {
	changed := false
	for i := range w.Players {
		p := &w.Players[i]
		if len(p.Route) == 0 {
			continue
		}
		next := p.Route[0]
		blocked := false
		for j := range w.Players {
			for _, b := range w.Players[j].Buildings {
				if b.has(next) && !(i == j && b.Kind == "gate") {
					blocked = true
					break
				}
			}
		}
		if blocked {
			p.SearchTarget = 0
			p.Route = nil
			p.log(w.Time, "路径已变化，机甲停止移动")
		} else {
			p.Mech = next
			p.Route = p.Route[1:]
			p.reveal(p.Mech, 7)
			if p.SearchTarget != 0 && len(p.Route) == 0 {
				target := p.SearchTarget
				p.SearchTarget = 0
				if _, err := w.salvage(p, target, false); err != nil {
					p.log(w.Time, "自动搜寻暂停，遗迹已保留 · %s", err)
				}
			}
		}
		changed = true
	}
	return changed
}

// A captured base leaves a relative layout. Restoring it validates and charges
// the entire layout as a single edit, even if the last tile is obstructed.
func (w *World) rebuild(p *Player, id int) (string, error) {
	base := p.building(id)
	if base == nil || base.Kind != "outpost" || len(p.Blueprint) == 0 {
		return "", errors.New("请选择前哨站和可用的蓝图")
	}
	original, next := p.Buildings, w.Next
	p.Buildings = append([]Building(nil), original...)
	rollback := func(err error) (string, error) { p.Buildings = original; w.Next = next; return "", err }
	cost := 0
	for _, b := range p.Blueprint {
		b.Point = base.Point.add(b.X, b.Y)
		b.ID = 0
		zone, err := w.checkPlacement(p, b)
		if err != nil {
			return rollback(err)
		}
		if zone != id {
			return rollback(errors.New("蓝图已超出领地"))
		}
		b.Paid = catalog[b.Kind].Price
		cost += b.Paid
		if cost > p.Metal {
			return rollback(errors.New("金属不足，无法完整复建"))
		}
		w.Next++
		b.ID = w.Next
		b.Zone = zone
		p.Buildings = append(p.Buildings, b)
	}
	if err := w.checkAccess(p.ID); err != nil {
		return rollback(err)
	}
	for _, b := range p.Buildings {
		if b.Zone == id && b.Kind == "radar" {
			p.reveal(b.Point, 11)
		}
	}
	p.spend(cost, &p.Totals.Built)
	p.log(w.Time, "复建 %d 处工事，消耗 %d 金属", len(p.Blueprint), cost)
	return "工事复建完成", nil
}
