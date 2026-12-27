package main

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
)

const (
	seasonWeeks   = 4
	seasonLength  = seasonWeeks * Week
	recentWeeks   = 8
	recentSeasons = 4
)

// Only publish outcomes. Research queues, metal and remaining army strength
// stay private even after a week is archived.
type Progress [5]int

func (p *Player) career() Progress {
	return Progress{
		p.Totals.Victories + p.Totals.Defended,
		p.Lv[0] + p.Lv[1] + p.Lv[2] - 3,
		bytes.Count(p.Seen, []byte{1}),
		p.Lv[3] + p.Lv[4] + p.Lv[5] - 3,
		p.Totals.Assists + p.Totals.SignalParts + p.Totals.JointWins,
	}
}
func (p Progress) since(base Progress) (result Progress) {
	for i := range p {
		result[i] = max(0, p[i]-base[i])
	}
	return
}

type Medal struct {
	Name        string
	Track, Goal int
}

// Stable one-based IDs. Medals are cosmetic and never grant resources.
var medals = []Medal{
	{"初阵告捷", 0, 1}, {"前线老兵", 0, 20}, {"百战先锋", 0, 100},
	{"拓荒工程师", 1, 1}, {"基地总工", 1, 9}, {"星港筑造师", 1, 21},
	{"踏雾者", 2, 900}, {"原野向导", 2, 2500}, {"星图测绘师", 2, 5000},
	{"首席学徒", 3, 1}, {"技术领航员", 3, 9}, {"首席科学家", 3, 21},
	{"信标伙伴", 4, 1}, {"战地援手", 4, 5}, {"四方守望者", 4, 12},
}

func (p *Player) title() string {
	if !between(p.TitleID, 1, len(medals)) {
		return ""
	}
	return medals[p.TitleID-1].Name
}

func (p *Player) wearTitle(id int) (string, error) {
	if !between(id, 0, len(medals)) {
		return "", errors.New("未知称号")
	}
	if id == 0 {
		p.TitleID = 0
		return "已隐藏称号", nil
	}
	m := medals[id-1]
	if p.career()[m.Track] < m.Goal {
		return "", errors.New("尚未达成这项成就")
	}
	p.TitleID = id
	return "已展示「" + m.Name + "」", nil
}

type Standing struct {
	FocusHours      int
	ID, Rank, Honor int
	Name, Title     string
	Progress        Progress
}
type Board struct {
	Spotlight                    *Spotlight `json:",omitempty"`
	Number, From, Until, Signals int
	Rows                         []Standing
}
type Archive struct {
	Since          int
	Baseline       [4]Progress
	Weeks, Seasons []Board
}
type Records struct {
	CurrentWeek, CurrentSeason Board
	Weeks, Seasons             []Board
	Career                     Progress
	Medals                     []Medal
}

func (w *World) beginRecords() {
	w.Archive.Since = w.Time
	for i := range w.Players {
		w.Archive.Baseline[i] = w.Players[i].career()
	}
}

func (b *Board) rank() {
	sort.SliceStable(b.Rows, func(i, j int) bool {
		a, c := b.Rows[i], b.Rows[j]
		if a.Honor == c.Honor {
			if a.FocusHours != c.FocusHours {
				return a.FocusHours > c.FocusHours
			}
			return a.ID < c.ID
		}
		return a.Honor > c.Honor
	})
	for i := range b.Rows {
		r := &b.Rows[i]
		r.Rank = 0
		if r.Honor == 0 {
			continue
		}
		r.Rank = i + 1
		if i > 0 && b.Rows[i-1].Honor == r.Honor && b.Rows[i-1].FocusHours == r.FocusHours {
			r.Rank = b.Rows[i-1].Rank
		}
	}
}
func (w *World) weekBoard(n int) Board {
	signal := w.spotlight(n)
	b := Board{Spotlight: &signal, Number: n, From: max(w.Archive.Since, (n-1)*Week), Until: n * Week}
	if w.Beacon == 4 {
		b.Signals = 1
	}
	for id := range w.Players {
		if w.Sessions[id] == "" {
			continue
		}
		p := &w.Players[id]
		delta := p.career().since(w.Archive.Baseline[id])
		if w.Beacon == 4 {
			delta[4] += p.Donations
		}
		b.Rows = append(b.Rows, Standing{ID: id, FocusHours: p.FocusHours, Honor: p.Score, Name: p.Name, Title: p.title(), Progress: delta})
	}
	b.rank()
	return b
}

// Add archived weeks to a fresh copy, preserving names, ranks, and players
// who had not joined at the time the older boards were closed.
func (w *World) seasonBoard(latest Board) Board {
	n := (latest.Number-1)/seasonWeeks + 1
	b := Board{Number: n, From: max(w.Archive.Since, (n-1)*seasonLength), Until: n * seasonLength, Signals: latest.Signals, Rows: append([]Standing(nil), latest.Rows...)}
	for _, old := range w.Archive.Weeks {
		if old.Number <= (n-1)*seasonWeeks || old.Number >= latest.Number {
			continue
		}
		b.Signals += old.Signals
		for _, a := range old.Rows {
			for j := range b.Rows {
				v := &b.Rows[j]
				if a.ID != v.ID {
					continue
				}
				v.Honor += a.Honor
				v.FocusHours += a.FocusHours
				for k, n := range a.Progress {
					v.Progress[k] += n
				}
			}
		}
	}
	b.rank()
	return b
}

func retainBoard(old []Board, b Board, limit int) []Board {
	return append([]Board{b}, old[:min(limit-1, len(old))]...)
}

func (w *World) archiveWeek() {
	b := w.weekBoard(w.Time / Week)
	a := &w.Archive
	if b.Number%seasonWeeks == 0 {
		season := w.seasonBoard(b)
		a.Seasons = retainBoard(a.Seasons, season, recentSeasons)
		for _, row := range season.Rows {
			p := &w.Players[row.ID]
			if row.Rank == 0 {
				p.log(w.Time, "第 %d 赛季已归档，继续保留基地、科技和部队", season.Number)
			} else {
				p.log(w.Time, "第 %d 赛季 · 第 %d 名 · %d 荣誉，详情见赛季记录", season.Number, row.Rank, row.Honor)
			}
		}
	}
	a.Weeks = retainBoard(a.Weeks, b, recentWeeks)
	for id := range w.Players {
		p := &w.Players[id]
		if w.Beacon == 4 {
			p.Totals.SignalParts += p.Donations
		}
		a.Baseline[id] = p.career()
	}
}

func (w *World) records(id int) Records {
	current := w.weekBoard(1 + w.Time/Week)
	return Records{current, w.seasonBoard(current), w.Archive.Weeks, w.Archive.Seasons, w.Players[id].career(), medals}
}

func (w *World) checkRecords() error {
	if !between(w.Archive.Since, 0, w.Time) || len(w.Archive.Weeks) > recentWeeks || len(w.Archive.Seasons) > recentSeasons {
		return errors.New("赛季存档时间或长度异常")
	}
	hours := 0
	for _, p := range w.Players {
		hours += p.FocusHours
		if !between(p.FocusHours, 0, w.Time%Week/Hour) || hours > w.Time%Week/Hour {
			return errors.New("本周焦点计时异常")
		}
		if !between(p.TitleID, 0, len(medals)) {
			return fmt.Errorf("席位 %d 称号异常", p.ID+1)
		}
	}
	for k, history := range [][]Board{w.Archive.Weeks, w.Archive.Seasons} {
		period := []int{Week, seasonLength}[k]
		last := w.Time/period + 1
		for _, b := range history {
			if !between(b.Number, 1, last-1) || b.Until != b.Number*period || b.From < 0 || b.From >= b.Until || !between(b.Signals, 0, period/Week) || len(b.Rows) > 4 {
				return errors.New("历史榜单时间异常")
			}
			if s := b.Spotlight; s != nil && (k != 0 || *s != w.spotlight(b.Number)) {
				return errors.New("往期焦点记录异常")
			}
			last = b.Number
			credited := 0
			var used [4]bool
			for _, r := range b.Rows {
				credited += r.FocusHours
				if !between(r.FocusHours, 0, period/Hour) || credited > period/Hour {
					return errors.New("往期焦点计时异常")
				}
				if !between(r.ID, 0, 3) || used[r.ID] || !between(r.Rank, 0, 4) || !between(r.Honor, 0, 24*period/Day) {
					return errors.New("历史排名或席位异常")
				}
				used[r.ID] = true
			}
		}
	}
	return nil
}
