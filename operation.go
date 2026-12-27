package main

import "errors"

// One section of the carrier per seat. Cleared sections survive logouts.
// The objective and its reward share the uptime clock with natural raids.
type Operation struct {
	Cleared    [4]bool
	QuietUntil int
}

func (o Operation) count() int {
	n := 0
	for _, done := range o.Cleared {
		if done {
			n++
		}
	}
	return n
}

type OperationView struct {
	Operation
	Number, Ends, Count, Variant, Site int
	At                                 Point
	Escort                             Squad
}

var escorts = [...]Squad{
	{1, 3, 2, 2, 2}, // mixed screen
	{3, 2, 0, 1, 5}, // drone wings
	{1, 2, 3, 2, 1}, // armored escort
}

func variant(number int) int { return (number - 1) % len(escorts) }
func (w *World) operationView() OperationView {
	number := w.War/Week + 1
	return OperationView{
		Operation: w.Operation, Number: number, Ends: number * Week, Count: w.Operation.count(),
		Variant: variant(number), Site: oldSites, At: w.site(oldSites).Point, Escort: escorts[variant(number)],
	}
}

func (w *World) carrierPlan(p *Player, a Action, m *March) error {
	op := w.operationView()
	switch {
	case a.ID != op.Site || a.Operation != op.Number:
		return errors.New("联合行动已轮换，请查看新目标")
	case op.Cleared[p.ID]:
		return errors.New("本轮已击破本方目标，请等待其他指挥官")
	case p.Seen[op.At.idx()] == 0:
		return errors.New("请先派机甲侦察中央信标")
	}
	m.Kind = "carrier"
	m.TargetAt = op.At
	m.Operation = op.Number
	// Lock the tier at dispatch. A late joiner faces at most one tier
	// above their combat research, regardless of the other seats.
	m.Threat = min(w.Level, 1+(p.Lv[4]+p.Lv[5])/2)
	m.Resist = 140 + 4*(m.Threat-2)
	return nil
}
func (w *World) breakSection(p *Player) {
	o := &w.Operation
	if o.Cleared[p.ID] {
		return
	}
	o.Cleared[p.ID] = true
	n := o.count()
	if n >= 2 {
		hours := 12
		if n == 2 {
			hours = 30
		}
		o.QuietUntil = max(w.War, o.QuietUntil) + hours*Hour
	}
	for i := range w.Players {
		player := &w.Players[i]
		player.log(w.Time, "%s 击破赤蚀母舰分区，联合行动 %d/4", p.Name, n)
		if n < 2 {
			continue
		}
		if i == p.ID || n == 2 && o.Cleared[i] {
			player.Totals.JointWins++
			player.log(w.Time, "联合行动成功，合作记录 +1")
		}
		player.log(w.Time, "全员暂免新的赤蚀突袭，剩余 %d 个世界小时", (o.QuietUntil-w.War+Hour-1)/Hour)
	}
}
func (w *World) rotateOperation() {
	n := w.Operation.count()
	if n > 0 {
		for i := range w.Players {
			w.Players[i].log(w.Time, "赤蚀母舰换防，上轮击破 %d 个分区。新一轮联合行动已开放", n)
		}
	}
	w.Operation.Cleared = [4]bool{}
}
func (w *World) checkOperation() error {
	s := w.site(oldSites)
	if s == nil || s.Kind != "beacon" || s.Owner != -1 || s.Point != (Point{40, 40}) || !between(w.Operation.QuietUntil, 0, w.War+108*Hour) {
		return errors.New("联合行动状态异常")
	}
	op := w.operationView()
	for i := range w.Players {
		p := &w.Players[i]
		m := p.March
		if m != nil && m.Kind != "carrier" && (m.Operation != 0 || m.Threat != 0) {
			return errors.New("普通出征包含联合行动记录")
		}
		if m == nil || m.Kind != "carrier" {
			continue
		}
		if m.Enemy != -1 || m.Target != op.Site || m.TargetAt != op.At || m.Operation != op.Number || m.Start < op.Ends-Week || m.End > op.Ends || !between(m.Threat, 2, w.Level) || op.Cleared[i] || p.Seen[op.At.idx()] == 0 || m.Infested || len(m.Route) == 0 || m.Route[len(m.Route)-1] != op.At {
			return errors.New("联合行动出征记录异常")
		}
	}
	return nil
}
