package main

const (
	aidInterval = 72 // consecutive world hours behind the target
	maxAid      = 6
)

type LevelCheck struct {
	At, Need int
}

// Only the four public development scores and this seat's own jobs are
// considered. The same checks control the midnight tick and the countdown.
type Development struct {
	Median, Target, Pending, Discount, AidAt int
	Checks                                   []LevelCheck
}

func (w *World) levelChecks() []LevelCheck {
	if w.Level >= len(costs)+1 {
		return nil
	}
	// Checks only happen at midnight, including for imported worlds.
	start := (w.LevelAt + Day - 1) / Day * Day
	return []LevelCheck{
		{start + 6*Day, 6 * (w.Level - 1)},
		{start + 7*Day, 6*(w.Level-2) + 2},
		{start + 8*Day, 0},
	}
}

func (w *World) canOpenLevel() bool {
	m := w.median()
	for _, check := range w.levelChecks() {
		if w.Time >= check.At && m >= check.Need {
			return true
		}
	}
	return false
}

func (p *Player) pendingPower() int {
	n := 0
	for _, job := range p.Jobs[:2] {
		if job != nil {
			n++
		}
	}
	return n
}

func (w *World) target(median int) int { return max(6*(w.Level-2), median) }
func discount(gap int) int             { return min(50, gap*5) }

func (w *World) gap(p *Player) int {
	return max(0, w.target(w.median())-p.power()-p.pendingPower())
}

func (w *World) development(p *Player) Development {
	m := w.median()
	gap := w.gap(p)
	d := Development{Median: m, Target: w.target(m), Pending: p.pendingPower(), Discount: discount(gap), Checks: w.levelChecks()}
	if gap > 0 && p.Aid < maxAid {
		d.AidAt = (w.Time/Hour + aidInterval - p.Lag) * Hour
	}
	return d
}
