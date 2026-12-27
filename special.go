package main

import (
	"errors"
	"fmt"
)

var specialNames = [...]string{"未选择", "开采", "突击", "坚守"}

// An explicit selection commits one economic day. A queued replacement
// takes effect once, even during host shutdown. Nothing repeats indefinitely.
func (p *Player) activateSpecial(now, kind int) {
	p.Special = kind
	p.SpecialAt = now + Day
	p.NextSpecial = 0
	p.log(now, "已启用%s专精", specialNames[kind])
}
func (p *Player) settleSpecial(now int) {
	if p.NextSpecial != 0 && p.SpecialAt <= now {
		p.activateSpecial(p.SpecialAt, p.NextSpecial)
	}
}
func (w *World) chooseSpecial(p *Player, a Action) (string, error) {
	if a.Enable {
		// Bind both edits and cancellations to the period the player saw. A
		// delayed cancellation must not undo a later, unrelated reservation.
		if a.ID != p.SpecialAt || p.SpecialAt <= w.Time {
			return "", errors.New("专精已更新，请重新确认")
		}
		if a.Index == -1 && p.NextSpecial != 0 {
			p.NextSpecial = 0
			p.log(w.Time, "已取消专精预约")
			return "已取消专精预约", nil
		}
	}
	if !between(a.Index, 0, 2) {
		return "", errors.New("请选择一种专精")
	}
	kind := a.Index + 1
	if p.Special == kind {
		return "", errors.New("已启用此专精")
	}
	if p.SpecialAt > w.Time {
		if !a.Enable {
			return "", errors.New("专精尚未到期，可以预约下一项")
		}
		p.NextSpecial = kind
		p.log(w.Time, "已预约%s专精，当前专精期满后自动切换", specialNames[kind])
		return fmt.Sprintf("已预约%s专精", specialNames[kind]), nil
	}
	p.activateSpecial(w.Time, kind)
	return fmt.Sprintf("已启用%s专精", specialNames[kind]), nil
}

func (p *Player) validSpecial(now int) bool {
	if !between(p.Special, 0, 3) || !between(p.SpecialAt, 0, now+Day) || !between(p.NextSpecial, 0, 3) {
		return false
	}
	if p.Special == 0 {
		return p.SpecialAt == 0 && p.NextSpecial == 0
	}
	return p.NextSpecial == 0 || p.NextSpecial != p.Special && p.SpecialAt > now
}
