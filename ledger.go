package main

// Ledger counts actual changes since this seat was created (or migrated).
// A snapshot diff survives log rotation, midnight resets and long host outages.
type Ledger struct {
	ResearchSeconds                                                                                 int
	JointWins                                                                                       int
	Refits                                                                                          int
	Repelled, Breached                                                                              int
	SignalParts                                                                                     int
	PilotFights, PilotLosses                                                                        int
	Assists                                                                                         int
	Mined, Overflow, Loot, Refunded                                                                 int
	Built, Donated                                                                                  int
	Spent, Completed                                                                                [3]int
	Repaired, Discoveries, Victories, Defeats, Defended, Captured, Lost, AidGranted, AidUsed, Honor int
}

func (a Ledger) since(b Ledger) Ledger {
	d := Ledger{
		ResearchSeconds: a.ResearchSeconds - b.ResearchSeconds,
		JointWins:       a.JointWins - b.JointWins,
		Refits:          a.Refits - b.Refits,
		Repelled:        a.Repelled - b.Repelled, Breached: a.Breached - b.Breached,
		SignalParts: a.SignalParts - b.SignalParts,
		PilotFights: a.PilotFights - b.PilotFights, PilotLosses: a.PilotLosses - b.PilotLosses,
		Assists: a.Assists - b.Assists,
		Mined:   a.Mined - b.Mined, Overflow: a.Overflow - b.Overflow,
		Loot: a.Loot - b.Loot, Refunded: a.Refunded - b.Refunded, Built: a.Built - b.Built, Donated: a.Donated - b.Donated,
		Repaired: a.Repaired - b.Repaired, Discoveries: a.Discoveries - b.Discoveries,
		Victories: a.Victories - b.Victories, Defeats: a.Defeats - b.Defeats, Defended: a.Defended - b.Defended,
		Captured: a.Captured - b.Captured, Lost: a.Lost - b.Lost,
		AidGranted: a.AidGranted - b.AidGranted, AidUsed: a.AidUsed - b.AidUsed, Honor: a.Honor - b.Honor,
	}
	for i := range d.Spent {
		d.Spent[i] = a.Spent[i] - b.Spent[i]
		d.Completed[i] = a.Completed[i] - b.Completed[i]
	}
	return d
}

func (d Ledger) net() int {
	return d.Mined + d.Loot + d.Refunded - d.Built - d.Donated - d.Spent[0] - d.Spent[1] - d.Spent[2]
}

type Absence struct {
	Special                 int
	Time, War, Metal, Level int
	Totals                  Ledger
}
type Bulletin struct {
	NewSpecial                                                   int `json:",omitempty"`
	From, Until, Paused, Before, After, InitialLevel, FinalLevel int
	Changes                                                      Ledger
}

func (w *World) leave(id int) {
	w.watching[id] = false
	if d := w.duelFor(id); d != nil && d.Fight == nil {
		w.cancelInvitation(d)
	}
	if w.Players[id].Mission == "step" {
		w.Players[id].stop()
	}
	if w.Sessions[id] == "" || w.Away[id] != nil {
		return
	}
	p := &w.Players[id]
	w.Away[id] = &Absence{Special: p.Special, Time: w.Time, War: w.War, Metal: p.Metal, Level: w.Level, Totals: p.Totals}
}

func (w *World) resume(id int) {
	if !w.watching[id] {
		w.watching[id] = true
		w.watchSince[id] = w.War
	}
	absence := w.Away[id]
	if absence == nil {
		return
	}
	w.Away[id] = nil
	p := &w.Players[id]
	d := p.Totals.since(absence.Totals)
	elapsed := w.Time - absence.Time
	// Brief connection interruptions must not bury the last real report.
	if elapsed < 300 && p.Special == absence.Special && d.Completed == [3]int{} && d.ResearchSeconds+d.Repelled+d.Breached+d.Repaired+d.Discoveries+d.Victories+d.Defeats+d.Lost+d.Defended+d.Assists+d.JointWins+d.SignalParts+d.PilotFights+d.AidGranted+d.Refunded == 0 {
		return
	}
	p.Report = &Bulletin{
		From: absence.Time, Until: w.Time, Paused: elapsed - (w.War - absence.War),
		Before: absence.Metal, After: p.Metal, InitialLevel: absence.Level, FinalLevel: w.Level, Changes: d,
	}
	if p.Special != absence.Special {
		p.Report.NewSpecial = p.Special
	}
}

// At most one holding may change hands during a single absence. This stacks
// with the ordinary cooldown, including across reboots and week boundaries.
func (w *World) protected(p *Player) bool {
	return w.shieldUntil(p) != 0 || w.absenceProtected(p)
}

func (w *World) shieldUntil(p *Player) int {
	if until := max(p.Shield, p.LastRaid); until > w.War {
		return until
	}
	return 0
}

func (w *World) absenceProtected(p *Player) bool {
	a := w.Away[p.ID]
	return a != nil && p.Totals.Lost > a.Totals.Lost
}

// Never retain a usable fractional unit when the warehouse fills. Carry
// discarded fractions separately so the reported loss is independent of
// how often the server samples the clock.
func (p *Player) accountOverflow() {
	if p.Metal == Capacity {
		p.Waste += p.Fraction
		p.Fraction = 0
		p.Totals.Overflow += p.Waste / Hour
		p.Waste %= Hour
	}
}
func (p *Player) produce(raw int) {
	raw += p.Fraction
	p.Fraction = raw % Hour
	n := min(Capacity-p.Metal, raw/Hour)
	p.Metal += n
	p.Totals.Mined += n
	p.Totals.Overflow += raw/Hour - n
	p.accountOverflow()
}

// Guaranteed refunds may have to wait for space. They settle automatically
// after spending, without raising the warehouse cap or generating income.
func (p *Player) refund(amount int) {
	p.PendingRefund += amount
	n := min(Capacity-p.Metal, p.PendingRefund)
	p.PendingRefund -= n
	p.Metal += n
	p.Totals.Refunded += n
	p.accountOverflow()
}
func (p *Player) spend(n int, counter *int) {
	if n < 0 {
		p.refund(-n)
		return
	}
	p.Metal -= n
	*counter += n
	if p.PendingRefund > 0 {
		p.refund(0)
	}
}
