package main

import (
	"fmt"
	"slices"
)

// A record belongs to a single seat. Neither its ID nor its availability
// tells another seat how many battles happened outside their sight.
type BattleReplay struct {
	ID, Attacker, Defender int
	Units                  []ReplayUnit
	Frames                 []ReplayFrame
}
type ReplayUnit struct{ Role, Side, Owner, MaxHP int }
type ReplayFrame struct {
	// Positions and remaining health after this volley, in stable roster order.
	Lines [][2]int
	Shots []Strike
}

// These snapshots are captured from live volleys, not forecasts. Keep the
// recorded data stable when the next volley reuses c.Shots' backing array.
func (c *Combat) capture() {
	f := ReplayFrame{Lines: make([][2]int, len(c.Units)), Shots: slices.Clone(c.Shots)}
	for i, u := range c.Units {
		f.Lines[i] = [2]int{u.X, u.HP}
	}
	c.Trace = append(c.Trace, f)
}
func (c *Combat) live() *Combat {
	if c == nil || len(c.Trace) == 0 {
		return c
	}
	copy := *c
	copy.Trace = nil
	return &copy
}
func (f Frontier) live() Frontier {
	if f.Siege != nil && f.Siege.Fight != nil {
		s := *f.Siege
		s.Fight = s.Fight.live()
		f.Siege = &s
	}
	return f
}
func rosterOf(c *Combat) []ReplayUnit {
	units := make([]ReplayUnit, len(c.Units))
	for i, u := range c.Units {
		units[i] = ReplayUnit{u.Role, u.Side, u.Owner, u.MaxHP}
	}
	return units
}

func (w *World) saveBattle(p *Player, r BattleRecord, c *Combat, attacker, defender int) {
	films := w.Replays[p.ID]
	if len(c.Trace) > 0 {
		r.ReplayID = 1
		if len(films) > 0 {
			r.ReplayID = films[0].ID + 1
		}
		film := BattleReplay{ID: r.ReplayID, Attacker: attacker, Defender: defender, Units: rosterOf(c), Frames: c.Trace}
		films = append([]BattleReplay{film}, films...)
	}
	p.record(r)
	// Migrated records, including fights already in progress during an update,
	// have a summary only. Do not invent missing positions or retain old clips.
	n := 0
	for _, b := range p.Battles {
		if b.ReplayID > 0 {
			n++
		}
	}
	w.Replays[p.ID] = films[:n]
}
func (w *World) replay(seat, id int) *BattleReplay {
	for i := range w.Replays[seat] {
		f := &w.Replays[seat][i]
		if f.ID == id {
			return f
		}
	}
	return nil
}

// Validate recorded facts against the saved summaries. Never re-simulate
// using today's balance constants when reading a historical engagement.
func validFrames(units []ReplayUnit, frames []ReplayFrame, rounds []Round) bool {
	if !between(len(units), 1, 48) || !between(len(frames), 1, combatRounds+1) || len(frames) != len(rounds) {
		return false
	}
	var hp [48]int
	for i, u := range units {
		if !between(u.Owner, -1, 3) || !between(u.Side, 0, 1) || !between(u.Role, 0, len(chassis)-1) || !between(u.MaxHP, 1, 2000) {
			return false
		}
		hp[i] = u.MaxHP
	}
	for i, f := range frames {
		if len(f.Lines) != len(units) || len(f.Shots) > 48 {
			return false
		}
		r := Round{Tactic: rounds[i].Tactic}
		if !between(r.Tactic[0], 0, 2) || !between(r.Tactic[1], 0, 2) {
			return false
		}
		var hits [48]int
		for _, s := range f.Shots {
			if !between(s.From, 0, len(units)-1) || !between(s.To, 0, len(units)-1) || units[s.From].Side == units[s.To].Side || hp[s.From] == 0 || !between(s.Damage, 0, hp[s.To]-hits[s.To]) {
				return false
			}
			hits[s.To] += s.Damage
			r.Damage[units[s.From].Side] += s.Damage
		}
		for k, line := range f.Lines {
			hp[k] -= hits[k]
			if !between(line[0], 0, 12) || line[1] != hp[k] {
				return false
			}
			side := units[k].Side
			if hp[k] > 0 {
				r.HP[side] += hp[k]
				r.Alive[side]++
			}
		}
		if r != rounds[i] {
			return false
		}
	}
	return true
}

func (w *World) checkReplays() error {
	for seat, films := range w.Replays {
		reports := w.Players[seat].Battles
		if len(reports) > 8 || len(films) > len(reports) {
			return fmt.Errorf("席位 %d 战斗记录过多", seat+1)
		}
		next := 0
		for _, report := range reports {
			if report.Draw && report.Kind != "duel" || report.Kind == "duel" && report.ReplayID == 0 {
				return fmt.Errorf("席位 %d 约战记录无效", seat+1)
			}
			if report.ReplayID == 0 {
				continue
			}
			if next >= len(films) {
				return fmt.Errorf("席位 %d 缺少回放", seat+1)
			}
			f := &films[next]
			if f.ID != report.ReplayID || f.ID <= 0 || next > 0 && f.ID >= films[next-1].ID ||
				!between(f.Attacker, -1, 3) || !between(f.Defender, -1, 3) || f.Attacker == f.Defender ||
				!report.Defense && (f.Attacker != seat || f.Defender != report.Enemy) ||
				report.Defense && (f.Attacker != report.Enemy || !report.Assisted && f.Defender != seat) ||
				!validFrames(f.Units, f.Frames, report.Rounds) {
				return fmt.Errorf("席位 %d 战斗回放 %d 不完整", seat+1, f.ID)
			}
			if report.Assisted && !slices.ContainsFunc(f.Units, func(u ReplayUnit) bool { return u.Owner == seat && u.Side == 1 }) {
				return fmt.Errorf("席位 %d 回放没有对应援军", seat+1)
			}
			if report.Kind == "duel" && !validDuelReport(report, f) {
				return fmt.Errorf("席位 %d 约战记录与回放不符", seat+1)
			}
			next++
		}
		if next != len(films) {
			return fmt.Errorf("席位 %d 存在未关联的回放", seat+1)
		}
	}
	return nil
}
