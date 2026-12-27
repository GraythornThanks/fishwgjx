package main

// Each side fires simultaneously. All calculations use integers and stable
// unit order so the same orders replay identically across hosts and restarts.
const (
	scout = iota
	assault
	tank
	artillery
	drone
	gun
	core
	pilot
	carrier
)
const (
	balanced = iota
	focusFire
	guarded
)
const combatRounds = 9
const volleySeconds = 10

type unitStats struct{ Life, Hit, Reach, Move, Start int }

var chassis = [...]unitStats{
	{25, 6, 4, 4, 2},   // scout: spots targets for the entire formation
	{36, 9, 3, 3, 2},   // assault: mobile, strong against lightly armoured units
	{52, 10, 3, 2, 3},  // tank: screens direct attacks
	{25, 13, 7, 1, 0},  // artillery: ignores armour and prioritises structures
	{27, 8, 4, 4, 2},   // drone: hunts backline artillery
	{37, 9, 12, 0, 1},  // fixed tower covering the approach
	{53, 6, 6, 0, 0},   // defended capture point
	{43, 9, 5, 3, 2},   // pilot
	{108, 12, 8, 0, 0}, // exposed engine of the carrier
}

type Fighter struct {
	Role, Side, Owner    int // owner -1 belongs to the local AI or a structure
	X, HP, MaxHP, Attack int
}
type Strike struct{ From, To, Damage int }
type Round struct {
	HP, Alive, Damage [2]int
	Tactic            [2]int
}
type Combat struct {
	Trace   []ReplayFrame `json:",omitempty"`
	Units   []Fighter
	Orders  [2]int
	Summary []Round
	Shots   []Strike
	Round   int
}

func (c *Combat) add(role, side, owner, fire, armor int) {
	u := chassis[role]
	x := u.Start
	if side == 1 {
		x = 12 - x
	}
	life := (u.Life*armor + 50) / 100
	c.Units = append(c.Units, Fighter{Role: role, Side: side, Owner: owner, X: x, HP: life, MaxHP: life, Attack: (u.Hit*fire + 50) / 100})
}
func (c *Combat) deploy(force Squad, side, owner, fire, armor int) {
	for _, i := range []int{tank, assault, scout, drone, artillery} {
		for range force[i] {
			c.add(i, side, owner, fire, armor)
		}
	}
}
func (c *Combat) describe() Round {
	var r Round
	r.Tactic = c.Orders
	for _, u := range c.Units {
		if u.HP > 0 {
			r.Alive[u.Side]++
			r.HP[u.Side] += u.HP
		}
	}
	for _, h := range c.Shots {
		r.Damage[c.Units[h.From].Side] += h.Damage
	}
	return r
}
func (c *Combat) over() bool {
	if c.Round >= combatRounds {
		return true
	}
	if len(c.Summary) == 0 {
		return false
	}
	a := c.Summary[len(c.Summary)-1].Alive
	return a[0] == 0 || a[1] == 0
}
func (c *Combat) tookPoint() bool {
	if len(c.Summary) == 0 {
		return false
	}
	a := c.Summary[len(c.Summary)-1].Alive
	return a[0] > 0 && a[1] == 0
}

func (c *Combat) spotters() (hasScout, hasTank [2]bool) {
	for _, u := range c.Units {
		if u.HP <= 0 {
			continue
		}
		if u.Role == scout {
			hasScout[u.Side] = true
		}
		if u.Role == tank {
			hasTank[u.Side] = true
		}
	}
	return
}
func contactRange(u Fighter, spots [2]bool) int {
	r := chassis[u.Role].Reach
	if spots[u.Side] && u.Role < gun {
		r++
	}
	return r
}
func (c *Combat) advanceLines(spots [2]bool) {
	var moves [48]int
	for i, u := range c.Units {
		if u.HP == 0 || chassis[u.Role].Move == 0 {
			continue
		}
		gap := 13
		for _, v := range c.Units {
			if v.Side != u.Side && v.HP > 0 {
				gap = min(gap, abs(v.X-u.X))
			}
		}
		speed := chassis[u.Role].Move
		if c.Orders[u.Side] == guarded && u.Role != tank {
			speed = max(1, speed-1)
		}
		// Stop one cell short of the opposing line even for a fast vehicle.
		moves[i] = (1 - u.Side*2) * min(speed, max(0, gap-contactRange(u, spots)))
	}
	for i := range c.Units {
		c.Units[i].X += moves[i]
	}
}

func (c *Combat) choose(i int, pending []int, spots [2]bool) int {
	u := c.Units[i]
	best, score := -1, -100000
	for j, v := range c.Units {
		d := abs(u.X - v.X)
		if v.Side == u.Side || v.HP <= pending[j] || d > contactRange(u, spots) {
			continue
		}
		n := -d * 10
		if v.Role == tank && u.Role != artillery && u.Role != drone {
			n += 28
		}
		if u.Role == artillery && (v.Role == core || v.Role == gun || v.Role == carrier) {
			n += 100
		}
		if u.Role == scout && v.Role == drone {
			n += 42
		}
		if u.Role == drone && v.Role == artillery {
			n += 80
		}
		if c.Orders[u.Side] == focusFire {
			if v.Role == artillery || v.Role == gun {
				n += 90
			}
			n += (v.MaxHP - v.HP + pending[j]) * 40 / v.MaxHP
		}
		if n > score {
			best = j
			score = n
		}
	}
	return best
}
func (c *Combat) hit(u, v Fighter, spots, shield [2]bool) int {
	pct := 100
	switch u.Role {
	case scout:
		if v.Role == drone {
			pct += 95
		}
	case assault:
		if v.Role == scout || v.Role == artillery {
			pct += 35
		}
		if v.Role == drone {
			pct += 15
		}
	case tank:
		if v.Role == drone {
			pct -= 60
		}
		if v.Role == assault {
			pct += 25
		}
	case artillery:
		if v.Role == core || v.Role == gun || v.Role == carrier {
			pct += 55
		}
		if v.Role == tank {
			pct += 45
		}
		if v.Role == drone {
			pct -= 60
		}
		if abs(v.X-u.X) <= 3 {
			pct -= 25
		}
	case drone:
		if v.Role == artillery || v.Role == tank {
			pct += 80
		}
	case gun:
		if v.Role == drone {
			pct += 25
		}
	}
	if v.Role == tank && u.Role != artillery && u.Role != drone {
		pct -= 15
	}
	if shield[v.Side] && v.Role != tank && u.Role != drone && u.Role != artillery && v.Role < gun {
		pct -= 15
	}
	if spots[u.Side] && (v.Role == tank || v.Role == gun) {
		pct += 8
	}
	if c.Orders[u.Side] == guarded {
		pct -= 12
	}
	if c.Orders[v.Side] == guarded {
		pct -= 12
		if u.Role == artillery || u.Role == gun {
			pct -= 17
		}
	}
	return max(1, (u.Attack*pct+50)/100)
}

// Only actual tower locations along a route generate pre-contact salvos.
// Each battery deploys a destructible gun on the defending side.
func (c *Combat) opening(batteries []Battery) {
	first := len(c.Units) - len(batteries)
	var pending [48]int
	spots, shield := c.spotters()
	for k, b := range batteries {
		i := first + k
		for range b.Shots {
			j := c.choose(i, pending[:], spots)
			if j < 0 {
				break
			}
			c.shoot(i, j, pending[:], spots, shield)
		}
	}
	c.apply(pending[:])
}
func (c *Combat) shoot(i, j int, pending []int, spots, shield [2]bool) {
	damage := min(c.Units[j].HP-pending[j], c.hit(c.Units[i], c.Units[j], spots, shield))
	pending[j] += damage
	c.Shots = append(c.Shots, Strike{i, j, damage})
}
func (c *Combat) apply(pending []int) {
	for i := range c.Units {
		c.Units[i].HP -= pending[i]
	}
	c.Summary = append(c.Summary, c.describe())
}
func (c *Combat) volley() {
	if c.over() {
		return
	}
	c.Round++
	c.Shots = c.Shots[:0]
	spots, shield := c.spotters()
	c.advanceLines(spots)
	var pending [48]int
	for i, u := range c.Units {
		if u.HP <= 0 {
			continue
		}
		j := c.choose(i, pending[:], spots)
		if j >= 0 {
			c.shoot(i, j, pending[:], spots, shield)
		}
	}
	c.apply(pending[:])
	if len(c.Trace) > 0 {
		c.capture()
	}
}
func (c *Combat) simulate() {
	for !c.over() {
		c.volley()
	}
}

func (p *Player) modifiers() (fire, armor int) {
	fire = 100 + 4*(p.Lv[4]-1)
	armor = 100 + 3*(p.Lv[5]-1)
	if p.Special == 2 {
		fire += 6
	}
	return
}
func (w *World) neutralGuard(m *March) Squad {
	if m.Kind == "carrier" {
		return escorts[variant(m.Operation)]
	}
	if m.Infested {
		return Squad{2, 3, 2, 1, 2}
	}
	if m.Kind == "relay" {
		return Squad{2, 3, 1, 0, 2}
	}
	if s := w.site(m.Target); s != nil && s.Name == "赤蚀前锋" {
		return Squad{1, 4, 2, 2, 2}
	}
	return Squad{1, 4, 1, 1, 1}
}

func (w *World) prepareCombat(p *Player, m *March, guard Squad) *Combat {
	c := m.attackers(p)
	if m.Pilot {
		c.add(pilot, 0, p.ID, m.Fire, m.Armor)
	}
	if m.Kind == "carrier" {
		lv := m.Threat - 2
		fire, armor := 100+3*lv, 100+2*lv
		c.deploy(w.neutralGuard(m), 1, -1, fire, armor)
		c.add(carrier, 1, -1, fire, armor)
		c.Orders[1] = [3]int{balanced, focusFire, guarded}[variant(m.Operation)]
	} else if m.Enemy < 0 {
		lv := max(0, m.Threat-2)
		c.deploy(w.neutralGuard(m), 1, -1, 100+3*lv, 100+2*lv)
	} else {
		def := &w.Players[m.Enemy]
		fire, armor := def.modifiers()
		if def.Special == 3 {
			armor += 9
		}
		if w.ally(def.ID) >= 0 {
			armor += 9
		}
		c.Orders[1] = def.DefenseOrder
		c.deploy(guard, 1, def.ID, fire, armor)
		if a := m.Support; a != nil {
			ally := &w.Players[a.Owner]
			f, h := ally.modifiers()
			c.deploy(a.Force, 1, a.Owner, f, h)
		}
		c.add(core, 1, -1, fire, armor+min(30, 15*m.Breaches))
		for range m.Batteries {
			c.add(gun, 1, -1, fire, armor)
		}
	}
	if len(m.Hits) > 0 {
		for _, h := range m.Hits {
			if h.Target >= 0 {
				c.Shots = append(c.Shots, Strike{len(c.Units) - len(m.Batteries) + h.Battery, h.Target, h.Damage})
			}
		}
		c.Summary = append(c.Summary, c.describe())
	} else {
		c.opening(m.Batteries)
	}
	return c
}

type Forecast struct {
	PilotDown               bool
	Guard                   Squad
	Won                     bool
	Rounds, Active, Damaged int
}

func (w *World) forecast(p *Player, m *March) *Forecast {
	c := w.prepareCombat(p, m, Squad{})
	c.simulate()
	r := &Forecast{Guard: w.neutralGuard(m), Won: c.tookPoint(), Rounds: c.Round}
	for _, u := range c.Units {
		if u.Side != 0 {
			continue
		}
		if u.Role == pilot {
			r.PilotDown = !r.Won || u.HP == 0
			continue
		}
		if u.HP > 0 {
			r.Active++
		}
		if u.HP < u.MaxHP || !r.Won {
			r.Damaged++
		}
	}
	return r
}
