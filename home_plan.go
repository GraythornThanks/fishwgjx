package main

import (
	"errors"
	"fmt"
	"slices"
)

// A home plan references particular, already-owned structures. Never keep
// price, damage or other mutable building state in a pattern. Slots A/B
// are manual. Slot 2 holds the layout just before the last successful swap.
const previousHome = 2
const homeWidth = 2*homeRadius + 1

type HomePiece struct {
	Point
	ID, Dir int
	Kind    string
}
type HomePlan struct {
	Rev, SavedAt int
	Pieces       []HomePiece
}
type HomeSlot struct{ Rev, SavedAt, Count int }
type HomeResult struct {
	Route, Guns             []Point
	Salvos, Damaged, Travel int
	Won                     bool
}
type HomePreview struct {
	Changes           []HomeChange
	Skipped           int
	Current, Proposed *HomeResult
	Note              string `json:",omitempty"`
}
type HomeChange struct {
	HomePiece
	Reason string `json:",omitempty"`
}

func atHome(b Building) bool { return b.Zone == 0 && b.Kind != "outpost" }
func homePiece(b Building) HomePiece {
	return HomePiece{Point: b.Point, ID: b.ID, Dir: b.Dir, Kind: b.Kind}
}
func (w *World) homeSlots(id int) (out [3]HomeSlot) {
	for i, plan := range w.HomePlans[id] {
		out[i] = HomeSlot{Rev: plan.Rev, SavedAt: plan.SavedAt, Count: len(plan.Pieces)}
	}
	return out
}
func (w *World) captureHome(p *Player, index int) int {
	slot := &w.HomePlans[p.ID][index]
	*slot = HomePlan{Rev: slot.Rev + 1, SavedAt: w.Time}
	for _, b := range p.Buildings {
		if atHome(b) {
			slot.Pieces = append(slot.Pieces, homePiece(b))
		}
	}
	return len(slot.Pieces)
}
func (w *World) saveHome(p *Player, a Action) (string, error) {
	if !between(a.Index, 0, previousHome-1) {
		return "", errors.New("请选择家园方案 A 或 B")
	}
	slot := w.HomePlans[p.ID][a.Index]
	if slot.Rev != a.LayoutRev || p.Seq != a.BaseSeq {
		return "", errors.New("家园或方案已更新，请重新确认")
	}
	if slot.Rev != 0 && !a.Confirm {
		return "", errors.New("请确认覆盖这份家园方案")
	}
	count := w.captureHome(p, a.Index)
	msg := fmt.Sprintf("家园方案 %c 已保存 · %d 座建筑", 'A'+a.Index, count)
	p.log(w.Time, "%s", msg)
	return msg, nil
}

func compatiblePiece(old, target string) bool {
	return old == target || (old == "wall" || old == "gate") && (target == "wall" || target == "gate")
}

// Use the same pathfinder, guard selection and simulation as the live base
// challenge. No combat, repair, cooldown, route or loot is committed.
func (w *World) homeResult(p *Player, wave int) (*HomeResult, error) {
	m, err := w.defensePlan(p, wave)
	if err != nil {
		return nil, err
	}
	forecast := w.defenseForecast(p, m)
	out := &HomeResult{Won: forecast.Won, Damaged: forecast.Damaged, Route: m.Route, Travel: m.Arrive - m.Start}
	for _, b := range m.Batteries {
		out.Guns = append(out.Guns, b.Point)
		out.Salvos += b.Shots
	}
	return out, nil
}

// Assemble the entire candidate first so buildings can trade places.
// Validation uses the final footprint and the same locks as manual edits.
// Unreferenced additions stay put. Removed or exported assets stay absent.
func (w *World) applyHome(p *Player, a Action, v *Preview) (string, error) {
	if !between(a.Index, 0, previousHome) {
		return "", errors.New("无效的家园方案")
	}
	plan := w.HomePlans[p.ID][a.Index]
	if plan.Rev == 0 {
		return "", errors.New("请先保存一份家园方案")
	}
	if a.LayoutRev != plan.Rev || a.BaseSeq != p.Seq {
		return "", errors.New("家园或方案已更新，请重新预览")
	}
	if w.locked(p, 0) {
		return "", errors.New("家园正在防御，交战结束后可调整布局")
	}
	if v == nil && !a.Confirm {
		return "", errors.New("请先确认家园布局变更")
	}
	quote := &HomePreview{}
	if v != nil {
		if !between(a.Lane, 1, 3) {
			return "", errors.New("请选择防御试算难度")
		}
		v.Home = quote
		current, err := w.homeResult(p, a.Lane)
		if err != nil {
			quote.Note = err.Error()
		} else {
			quote.Current = current
		}
	}
	original := p.Buildings
	candidate := slices.Clone(original)
	indices := make(map[int]int, len(candidate))
	for i, b := range candidate {
		if atHome(b) {
			indices[b.ID] = i
		}
	}
	for _, piece := range plan.Pieces {
		i, exists := indices[piece.ID]
		if !exists {
			quote.Skipped++
			continue
		}
		b := &candidate[i]
		if homePiece(*b) == piece {
			continue
		}
		if !compatiblePiece(b.Kind, piece.Kind) {
			return "", errors.New("方案记录的建筑类型与当前建筑不符")
		}
		b.Point, b.Dir, b.Kind = piece.Point, piece.Dir, piece.Kind
		quote.Changes = append(quote.Changes, HomeChange{HomePiece: piece})
	}
	if v != nil {
		v.Count = len(quote.Changes)
	}
	if len(quote.Changes) == 0 {
		return "", errors.New("没有需要移动或转换的家园建筑")
	}
	p.Buildings = candidate
	committed := false
	defer func() {
		if !committed {
			p.Buildings = original
		}
	}()
	var first error
	for i := range quote.Changes {
		change := &quote.Changes[i]
		j := indices[change.ID]
		old, b := original[j], candidate[j]
		var err error
		switch {
		case old.RepairUntil > w.Time:
			err = errors.New("维修完成后可调整")
		case w.underAttack(p, old):
			err = errors.New("当前阵地正在交战")
		default:
			var zone int
			zone, err = w.checkPlacement(p, b)
			if err == nil && zone != 0 {
				err = errors.New("建筑已超出家园")
			}
		}
		if err != nil {
			change.Reason = err.Error()
			if first == nil {
				first = &blockedTile{b.Point, fmt.Errorf("%s (%d, %d) · %w", catalog[b.Kind].Name, b.X, b.Y, err)}
			}
		}
	}
	if first != nil {
		return "", first
	}
	if err := w.checkAccess(p.ID); err != nil {
		return "", err
	}
	if v != nil {
		if quote.Current != nil {
			out, err := w.homeResult(p, a.Lane)
			if err != nil {
				quote.Note = err.Error()
			} else {
				quote.Proposed = out
			}
		}
		return "", nil
	}
	p.Buildings = original
	w.captureHome(p, previousHome)
	p.Buildings = candidate
	committed = true
	for _, piece := range quote.Changes {
		if piece.Kind == "radar" {
			p.revealRadar(piece.Point)
		}
	}
	msg := fmt.Sprintf("家园调整 %d 处，已保留切换前布局", len(quote.Changes))
	p.log(w.Time, "%s", msg)
	return msg, nil
}

func (w *World) validHomePlan(p *Player, plan HomePlan) bool {
	if plan.Rev == 0 {
		return plan.SavedAt == 0 && len(plan.Pieces) == 0
	}
	if plan.Rev < 0 || !between(plan.SavedAt, 0, w.Time) || !between(len(plan.Pieces), 3, homeWidth*homeWidth) {
		return false
	}
	ids := make(map[int]bool, len(plan.Pieces))
	var occupied [homeWidth][homeWidth]bool
	var hq, mine, barracks int
	for _, b := range plan.Pieces {
		k := catalog[b.Kind].Size
		if !between(b.ID, 1, w.Next) || ids[b.ID] || b.Kind == "outpost" || k == 0 || !between(b.Dir, 0, 3) ||
			!b.Point.valid() || !b.Point.add(k-1, k-1).valid() || dist(b.Point, p.Home) > homeRadius || dist(b.Point.add(k-1, k-1), p.Home) > homeRadius {
			return false
		}
		if live := p.building(b.ID); live != nil && !compatiblePiece(live.Kind, b.Kind) {
			return false
		}
		ids[b.ID] = true
		switch b.Kind {
		case "hq":
			hq++
		case "mine":
			if b.Point != p.Veins[0] && b.Point != p.Veins[1] {
				return false
			}
			mine++
		case "barracks":
			barracks++
		}
		for i := range k {
			for j := range k {
				x, y := b.X+i-p.Home.X+homeRadius, b.Y+j-p.Home.Y+homeRadius
				if occupied[x][y] || ground[b.Y+j][b.X+i] != '.' {
					return false
				}
				occupied[x][y] = true
			}
		}
	}
	return hq == 1 && mine >= 1 && barracks >= 1
}
