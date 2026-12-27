package main

import (
	"errors"
	"fmt"
)

// Slot zero always holds the most recent lost outpost. Manual slots
// survive losses independently. Only relative geometry is kept.
const outpostRadius = 6
const layoutWidth = 2*outpostRadius + 1
const maxLayout = layoutWidth*layoutWidth - 4

func shape(b Building, origin Point) Building {
	return Building{Point: b.Point.add(-origin.X, -origin.Y), Kind: b.Kind, Dir: b.Dir}
}
func (p *Player) layout(slot int) []Building {
	if slot == 0 {
		return p.Blueprint
	}
	if !between(slot, 1, len(p.Layouts)) {
		return nil
	}
	return p.Layouts[slot-1]
}
func validLayout(layout []Building) bool {
	if len(layout) > maxLayout {
		return false
	}
	occupied := map[Point]bool{{0, 0}: true, {0, 1}: true, {1, 0}: true, {1, 1}: true}
	for _, b := range layout {
		switch b.Kind {
		case "wall", "gate", "tower", "radar", "repair":
		default:
			return false
		}
		if b != shape(b, Point{}) || !between(b.Dir, 0, 3) || !between(b.X, -outpostRadius, outpostRadius) || !between(b.Y, -outpostRadius, outpostRadius) {
			return false
		}
		size := catalog[b.Kind].Size
		for y := range size {
			for x := range size {
				at := b.Point.add(x, y)
				if occupied[at] || dist(at, Point{}) > outpostRadius {
					return false
				}
				occupied[at] = true
			}
		}
	}
	return true
}
func (p *Player) checkLayouts() error {
	for i, rev := range p.LayoutRev {
		plan := p.layout(i)
		if !validLayout(plan) || rev < 0 || (rev == 0) != (len(plan) == 0) {
			return fmt.Errorf("席位 %d 第 %d 份前哨蓝图异常", p.ID+1, i)
		}
	}
	return nil
}
func (w *World) saveLayout(p *Player, a Action) (string, error) {
	base := p.building(a.ID)
	if base == nil || base.Kind != "outpost" || !between(a.Index, 1, len(p.Layouts)) {
		return "", errors.New("请选择自己的前哨站和手动蓝图位置")
	}
	if p.LayoutRev[a.Index] != a.LayoutRev {
		return "", errors.New("该蓝图已更新，请重新确认")
	}
	if len(p.layout(a.Index)) != 0 && !a.Confirm {
		return "", errors.New("该位置已有蓝图，请确认覆盖")
	}
	var blueprint []Building
	for _, b := range p.Buildings {
		if b.Zone == a.ID {
			blueprint = append(blueprint, shape(b, base.Point))
		}
	}
	if len(blueprint) == 0 {
		return "", errors.New("这座前哨尚无工事")
	}
	if !validLayout(blueprint) {
		return "", errors.New("请检查前哨的工事范围")
	}
	p.Layouts[a.Index-1] = blueprint
	p.LayoutRev[a.Index]++
	text := fmt.Sprintf("已保存蓝图 %c · %d 处工事", 'A'+a.Index-1, len(blueprint))
	p.log(w.Time, "%s", text)
	return text, nil
}

// Rotate around the geometric center of the 2x2 outpost. The upper-left
// corner of a k-by-k footprint needs a 2-k offset after each rotation.
func transformPiece(b Building, turns int, mirror bool, at Point) Building {
	size := catalog[b.Kind].Size
	if mirror {
		b.X = 2 - size - b.X
		b.Dir = (4 - b.Dir) % 4
	}
	for range turns {
		b.X, b.Y = 2-size-b.Y, b.X
		b.Dir = (b.Dir + 1) % 4
	}
	b.Point = at.add(b.X, b.Y)
	return b
}

type LayoutPiece struct {
	Point
	Dir         int
	Kind, State string
	Reason      string `json:"Reason,omitempty"`
}

func (p *Player) matchingPiece(b Building) bool {
	for _, old := range p.Buildings {
		if old.Zone == b.Zone && old.Kind == b.Kind && b.Point == old.Point && old.Dir == b.Dir {
			return true
		}
	}
	return false
}

// Compute placement and price from the server's stored pattern. The browser
// may rotate, mirror or deselect pieces, never specify new ones or a price.
// Check all tiles and every player's path before charging or revealing fog.
func (w *World) rebuild(p *Player, a Action, v *Preview) (msg string, err error) {
	base := p.building(a.ID)
	plan := p.layout(a.Index)
	if base == nil || base.Kind != "outpost" || len(plan) == 0 {
		return "", errors.New("请选择前哨站和可用的蓝图")
	}
	// The oldest clients could only request a complete, unrotated loss recovery.
	legacy := a.Index == 0 && a.LayoutRev == 0 && a.Dir == 0 && !a.Enable && a.Omit == ""
	if !legacy && a.LayoutRev != p.LayoutRev[a.Index] {
		return "", errors.New("蓝图已更新，请重新预览")
	}
	if !between(a.Dir, 0, 3) || a.Omit != "" && len(a.Omit) != len(plan) {
		return "", errors.New("无效的蓝图朝向或选择")
	}
	for _, ch := range a.Omit {
		if ch != '0' && ch != '1' {
			return "", errors.New("无效的工事选择")
		}
	}
	if w.locked(p, a.ID) {
		return "", errors.New("交战中，阵地已锁定")
	}
	original, next := p.Buildings, w.Next
	p.Buildings = append([]Building(nil), original...)
	defer func() {
		if err != nil {
			p.Buildings = original
			w.Next = next
		}
	}()
	var first error
	var pending []Building
	cost := 0
	for i, old := range plan {
		b := transformPiece(old, a.Dir, a.Enable, base.Point)
		b.Zone = a.ID
		b.Paid = catalog[b.Kind].Price
		part := LayoutPiece{Point: b.Point, Kind: b.Kind, Dir: b.Dir, State: "build"}
		switch {
		case p.matchingPiece(b):
			part.State = "same"
		case a.Omit != "" && a.Omit[i] == '1':
			part.State = "omit"
		default:
			cost += b.Paid
			zone, conflict := w.checkPlacement(p, b)
			if conflict == nil && zone != a.ID {
				conflict = errors.New("蓝图已超出当前前哨领地")
			}
			if conflict != nil {
				part.State, part.Reason = "blocked", conflict.Error()
				if first == nil {
					first = &blockedTile{b.Point, fmt.Errorf("%s (%d, %d) · %w", catalog[b.Kind].Name, b.X, b.Y, conflict)}
				}
			} else {
				w.Next++
				b.ID = w.Next
				p.Buildings = append(p.Buildings, b)
				pending = append(pending, b)
			}
		}
		if v != nil {
			v.Layout = append(v.Layout, part)
			if part.State == "build" || part.State == "blocked" {
				v.Count++
			}
		}
	}
	if v != nil {
		v.Cost = cost
	}
	if first != nil {
		return "", first
	}
	if len(pending) == 0 {
		return "", errors.New("没有需要新建的工事")
	}
	if v == nil && !legacy && (!a.Confirm || a.ExpectedCost != cost) {
		return "", errors.New("复建费用有变化，请重新预览")
	}
	if p.Metal < cost {
		return "", errors.New("金属不足，请减少复建项目")
	}
	if err = w.checkAccess(p.ID); err != nil {
		return "", err
	}
	for _, b := range pending {
		if b.Kind == "radar" {
			p.revealRadar(b.Point)
		}
	}
	p.spend(cost, &p.Totals.Built)
	msg = fmt.Sprintf("复建 %d 处工事，消耗 %d 金属", len(pending), cost)
	p.log(w.Time, "%s", msg)
	return msg, nil
}
