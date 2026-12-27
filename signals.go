package main

import (
	"errors"
	"fmt"
)

// A signal carries a voluntary coordinate, never the author's map, troops,
// live position, route, target owner, or other scouting information.
const (
	signalLife  = 3 * Day
	signalDelay = 600
	everyone    = -1
)

type Signal struct {
	ID, From, To int
	At           Point
	Kind         string
	Until        int
	Ack          [4]bool
}

func (m *Signal) visible(id int) bool {
	return m != nil && (m.From == id || m.To == id || m.To == everyone)
}
func (w *World) signalsFor(id int) []Signal {
	var out []Signal
	for _, m := range w.Signals {
		if !m.visible(id) {
			continue
		}
		view := *m
		if id != m.From {
			view.Ack = [4]bool{}
			view.Ack[id] = m.Ack[id]
		}
		out = append(out, view)
	}
	return out
}
func (w *World) signalExpired(m *Signal) bool {
	switch m.Kind {
	case "beacon":
		return w.Time >= m.Until || w.Beacon >= 4
	case "carrier":
		return w.War >= m.Until || w.Operation.count() >= 4
	default:
		return w.War >= m.Until
	}
}
func (w *World) expireSignals() {
	for id, m := range w.Signals {
		if m != nil && w.signalExpired(m) {
			w.Signals[id] = nil
		}
	}
}
func (w *World) signalCommand(p *Player, a Action) (string, error) {
	if a.Item == "ack" || a.Item == "cancel" || a.Item == "travel" {
		if !between(a.Enemy, 0, 3) {
			return "", errors.New("请选择有效的协作标记")
		}
		m := w.Signals[a.Enemy]
		if !m.visible(p.ID) || m.ID != a.ID || w.signalExpired(m) {
			return "", errors.New("标记已更新或撤回")
		}
		switch a.Item {
		case "ack":
			if m.From == p.ID {
				return "", errors.New("不能回应自己的标记")
			}
			m.Ack[p.ID] = a.Enable
			if a.Enable {
				return "已告知对方收到标记", nil
			}
			return "已取消回应", nil
		case "cancel":
			if m.From != p.ID {
				return "", errors.New("只能撤回自己的标记")
			}
			w.Signals[p.ID] = nil
			return "标记已撤回", nil
		case "travel":
			if !a.Confirm || a.At != m.At {
				return "", errors.New("请核对标记坐标")
			}
			return w.recon(p, Action{Waypoints: stops{count: 1, points: [maxStops]Point{m.At}}})
		}
	}

	if !a.Confirm || w.Sessions[p.ID] == "" || !between(a.Index, everyone, 3) || a.Index == p.ID || a.Index != everyone && w.Sessions[a.Index] == "" {
		return "", errors.New("请确认坐标并选择全员或一位已加入的同事")
	}
	if old := w.Signals[p.ID]; old == nil && a.ID != 0 || old != nil && a.ID != old.ID {
		return "", errors.New("原标记已更新，请重新确认")
	}
	if w.SignalAt[p.ID] > w.War {
		return "", errors.New("请稍后再发布标记")
	}
	if !a.At.valid() || !w.areaOpen(a.At) {
		return "", errors.New("坐标不在已开放战区")
	}
	m := &Signal{ID: w.War + 1, From: p.ID, To: a.Index, Kind: a.Item, At: a.At}
	switch m.Kind {
	case "meet", "scout", "watch":
		if p.Seen[a.At.idx()] == 0 {
			return "", errors.New("请先探索这里再分享坐标")
		}
		m.Until = w.War + signalLife
	case "beacon":
		if a.At != crossroads || w.Beacon >= 4 {
			return "", errors.New("请检查本周信标位置与进度")
		}
		m.Until = (w.Time/Week + 1) * Week
	case "carrier":
		if a.At != crossroads || w.Operation.count() >= 4 {
			return "", errors.New("请检查本轮联合行动")
		}
		m.Until = (w.War/Week + 1) * Week
	default:
		return "", errors.New("请选择协作目的")
	}
	w.Signals[p.ID] = m
	w.SignalAt[p.ID] = w.War + signalDelay
	if m.To != everyone {
		return "已单独发送标记", nil
	}
	return "已向全员发布标记", nil
}

func (w *World) checkSignals() error {
	for id, at := range w.SignalAt {
		invalid := fmt.Errorf("席位 %d 的协作标记异常", id+1)
		if at != 0 && (!between(at, signalDelay, w.War+signalDelay) || w.Sessions[id] == "") {
			return invalid
		}
		m := w.Signals[id]
		if m == nil {
			continue
		}
		if at == 0 || m.ID != at-signalDelay+1 || m.From != id || !between(m.To, everyone, 3) || m.To == id ||
			m.To != everyone && w.Sessions[m.To] == "" || !m.At.valid() || !w.areaOpen(m.At) || w.signalExpired(m) {
			return invalid
		}
		for j, acked := range m.Ack {
			if acked && (j == id || w.Sessions[j] == "" || !m.visible(j)) {
				return invalid
			}
		}
		switch m.Kind {
		case "meet", "scout", "watch":
			if m.Until != m.ID-1+signalLife || w.Players[id].Seen[m.At.idx()] == 0 {
				return invalid
			}
		case "beacon":
			if m.At != crossroads || m.Until != (w.Time/Week+1)*Week {
				return invalid
			}
		case "carrier":
			if m.At != crossroads || m.Until != (w.War/Week+1)*Week {
				return invalid
			}
		default:
			return invalid
		}
	}
	return nil
}
