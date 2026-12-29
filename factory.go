package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"
)

const (
	width        = 27
	height       = 17
	tileMS       = 250
	patrolPeriod = 3
	alarmLimit   = 5
	guards       = 8
)

var floorTiles = [height]string{
	"###########################",
	"#.....#...#.....#...#.....#",
	"#.........#.mmm.#.........#",
	"#.....#.c.#.....#.c.#.....#",
	"###.###.c.........c.###.###",
	"#.........................#",
	"#...cc..mm..vvv..mm..cc...#",
	"#....c..mm..vvv..mm..c....#",
	"####........vvv........####",
	"#....c..mm..vvv..mm..c....#",
	"#...cc..mm..vvv..mm..cc...#",
	"#.........................#",
	"###.###.c.........c.###.###",
	"#.....#.c.#.....#.c.#.....#",
	"#.........#.mmm.#.........#",
	"#.....#...#.....#...#.....#",
	"###########################",
}

func cell(x, y int) int { return y*width + x }
func passable(p int) bool {
	return between(p, 0, width*height-1) && floorTiles[p/width][p%width] == '.'
}
func distance(a, b int) int {
	x, y := a%width-b%width, a/width-b/width
	return x*x + y*y
}

var terminals = [maxPlayers]int{cell(2, 2), cell(24, 2), cell(2, 14), cell(24, 14), cell(2, 5), cell(24, 5), cell(2, 11), cell(24, 11)}
var spawn = [maxPlayers]int{cell(4, 3), cell(22, 3), cell(4, 13), cell(22, 13), cell(5, 1), cell(21, 1), cell(5, 15), cell(21, 15)}

// All clients paint the same occluded light cones that the host uses for
// detection. Routes and ray endpoints are immutable, computed only at boot.
type PatrolFrame struct {
	Cell, Facing int
	Beam         [][2]float64
	visible      [width * height]bool
}
type Item struct {
	Code, Name, Detail string
	Price              int
}
type Plan struct {
	Grid                   [height]string
	Desks, Spawns          [maxPlayers]int
	Routes                 [guards][]PatrolFrame
	Catalog                []Item
	TickMS, Pace, AlertMax int
}

var plant = makePlan()

func clearLine(a, b int) bool {
	ax, ay := float64(a%width)+.5, float64(a/width)+.5
	dx, dy := float64(b%width-a%width), float64(b/width-a/width)
	for n := 1; n < 48; n++ {
		f := float64(n) / 48
		x, y := ax+dx*f, ay+dy*f
		if !passable(cell(int(x), int(y))) {
			return false
		}
		// Check both cells beside a diagonal corner, for either slope.
		if math.Abs(x-math.Round(x)) < .00001 && math.Abs(y-math.Round(y)) < .00001 {
			yOffset := math.Copysign(.001, dx*dy)
			if !passable(cell(int(x-.001), int(y+yOffset))) || !passable(cell(int(x+.001), int(y-yOffset))) {
				return false
			}
		}
	}
	return true
}

func frame(at, next int) PatrolFrame {
	dx, dy := next%width-at%width, next/width-at/width
	a := math.Atan2(float64(dy), float64(dx))
	w := PatrolFrame{Cell: at, Facing: (int(math.Round(a/(math.Pi/2))) + 4) % 4}
	for i := -13; i <= 13; i++ {
		angle := a + float64(i)*.05
		x, y := float64(at%width)+.5, float64(at/width)+.5
		for j := 1; j <= 96; j++ {
			nx, ny := x+math.Cos(angle)*.05, y+math.Sin(angle)*.05
			if !passable(cell(int(nx), int(ny))) {
				break
			}
			x, y = nx, ny
		}
		w.Beam = append(w.Beam, [2]float64{math.Round(x*100) / 100, math.Round(y*100) / 100})
	}
	for p := range w.visible {
		d := distance(at, p)
		projection := (p%width-at%width)*dx + (p/width-at/width)*dy
		if passable(p) && d <= 23 && projection >= 0 && projection*projection*100 >= 64*d && clearLine(at, p) {
			w.visible[p] = true
		}
	}
	return w
}

func makePlan() Plan {
	p := Plan{Grid: floorTiles, Desks: terminals, Spawns: spawn, TickMS: tileMS, Pace: patrolPeriod, AlertMax: alarmLimit, Catalog: []Item{
		{"smoke", "烟雾弹", "立刻隐身 8 秒，可从任意方向击杀。", 2000},
		{"pulse", "脉冲器", "击杀 4 格内无遮挡的最近白帽子。", 3000},
		{"lock", "工位锁", "挡下一次入侵并保护 15 秒。每局限装一次。", 4000},
	}}
	for i := range guards {
		var route []int
		x1, x2, y1, y2 := 3, 7, 2, 5
		if i >= 4 {
			x1, x2, y1, y2 = 11, 15, 4, 12
		}
		for x := x1; x < x2; x++ {
			route = append(route, cell(x, y1))
		}
		for y := y1; y < y2; y++ {
			route = append(route, cell(x2, y))
		}
		for x := x2; x > x1; x-- {
			route = append(route, cell(x, y2))
		}
		for y := y2; y > y1; y-- {
			route = append(route, cell(x1, y))
		}
		if i >= 6 {
			route = []int{cell(4, 8), cell(5, 8), cell(6, 8), cell(6, 7), cell(6, 6), cell(7, 6), cell(7, 7), cell(7, 8), cell(7, 9), cell(7, 10), cell(6, 10), cell(6, 9), cell(6, 8), cell(5, 8)}
		}
		for j, c := range route {
			x, y := c%width, c/width
			if i == 1 || i == 3 || i == 7 {
				x = width - 1 - x
			}
			if i == 2 || i == 3 || i == 7 {
				y = height - 1 - y
			}
			route[j] = cell(x, y)
		}
		for k := range route {
			j := (k + [guards]int{10, 2, 2, 10, 1, 13, 7, 7}[i]) % len(route)
			if !passable(route[j]) {
				panic("invalid patrol route")
			}
			p.Routes[i] = append(p.Routes[i], frame(route[j], route[(j+1)%len(route)]))
		}
	}
	return p
}

// The server finds the shortest walking route. Clicks never set coordinates.
func pathTo(start, end int) []int {
	if start == end || !passable(end) {
		return nil
	}
	var visited [width * height]int
	queue := []int{start}
	visited[start] = -1
	dx, dy := 1, width
	if start%width > width/2 {
		dx = -dx
	}
	if start/width > height/2 {
		dy = -dy
	}
	for k := 0; k < len(queue); k++ {
		pos := queue[k]
		for _, next := range [4]int{pos + dx, pos - dx, pos + dy, pos - dy} {
			if !passable(next) || visited[next] != 0 {
				continue
			}
			visited[next] = pos
			if next == end {
				var path []int
				for n := next; n != start; n = visited[n] {
					path = append(path, n)
				}
				slices.Reverse(path)
				return path
			}
			queue = append(queue, next)
		}
	}
	return nil
}

type Runner struct {
	Cell, Alert, Kills         int
	Path                       []int
	Smokes, Pulses             int
	Hidden, Stunned, Protected int
	Locked, Installed          bool
	Raided                     [maxPlayers]bool
	Messages                   []string
	Serial                     int
}

func (a *Runner) note(text string) {
	a.Messages = append([]string{text}, a.Messages[:min(len(a.Messages), 5)]...)
}
func (a *Runner) hits() int {
	n := 0
	for _, flag := range a.Raided {
		if flag {
			n++
		}
	}
	return n
}
func (a *Runner) home(id int) {
	a.Cell = spawn[id]
	a.Path = nil
	a.Alert = 0
	a.Hidden = 0
}

type Factory struct {
	Last   int64
	Tick   int
	Down   [guards]int
	Agents [maxPlayers]Runner
	Rev    int
}

func newFactory() Factory {
	var f Factory
	for i := range f.Agents {
		f.Agents[i].home(i)
	}
	return f
}
func (f *Factory) hat(i int) *PatrolFrame {
	r := plant.Routes[i]
	return &r[(f.Tick/patrolPeriod)%len(r)]
}
func (f *Factory) exposure(pos, from int) int {
	danger := 0
	for i, down := range f.Down {
		if down > f.Tick {
			continue
		}
		guard := f.hat(i)
		if guard.Cell == pos {
			return alarmLimit
		}
		if guard.Cell == from && pos != from {
			r := plant.Routes[i]
			if r[((f.Tick-1)/patrolPeriod)%len(r)].Cell == pos {
				return alarmLimit
			}
		}
		if guard.visible[pos] {
			danger = 1
		}
	}
	return danger
}
func (f *Factory) strike(a *Runner, ranged bool) int {
	target, limit := -1, 2
	if ranged {
		limit = 16
	}
	for i, down := range f.Down {
		g := f.hat(i)
		d := distance(a.Cell, g.Cell)
		if down > f.Tick || d > limit || !clearLine(a.Cell, g.Cell) {
			continue
		}
		dot := (a.Cell%width-g.Cell%width)*[4]int{1, 0, -1, 0}[g.Facing] + (a.Cell/width-g.Cell/width)*[4]int{0, 1, 0, -1}[g.Facing]
		if ranged || a.Hidden > f.Tick || dot < 0 {
			target, limit = i, d
		}
	}
	return target
}

// Idle patrols are a function of the round clock. Jump over elapsed time
// without simulating each frame when every player is safe at their own desk.
func (m *Match) walk(now int64) {
	f := &m.Floor
	if f.Last == 0 || now <= f.Last {
		return
	}
	count := int((now - f.Last) / tileMS)
	f.Last += int64(count) * tileMS
	for count > 0 {
		active := false
		for i, a := range f.Agents {
			if len(a.Path) > 0 || a.Cell != spawn[i] {
				active = true
				break
			}
		}
		if !active {
			f.Tick += count
			break
		}
		f.Tick++
		count--
		for i := range f.Agents {
			a := &f.Agents[i]
			oldAlert := a.Alert
			from := a.Cell
			if len(a.Path) > 0 {
				a.Cell = a.Path[0]
				a.Path = a.Path[1:]
				f.Rev++
			}
			danger := 0
			if a.Cell != spawn[i] && a.Hidden <= f.Tick {
				danger = f.exposure(a.Cell, from)
			}
			if danger > 0 {
				a.Alert += danger
			} else {
				a.Alert = 0
			}
			if a.Alert >= alarmLimit {
				a.home(i)
				a.Stunned = f.Tick + 12
				a.note("被白帽子发现，已送回工位。休整 3 秒。")
				f.Rev++
			}
			if oldAlert != a.Alert {
				f.Rev++
			}
		}
	}
}

func (b *Wallet) availableProfit() int { return min(b.Cash, max(0, b.Realized)) }
func (f *Factory) near(p int) int {
	for i, desk := range terminals {
		if distance(p, desk) <= 2 && clearLine(p, desk) {
			return i
		}
	}
	return -1
}

func (m *Match) act(id int, o Order) string {
	f := &m.Floor
	a := &f.Agents[id]
	b := &m.Books[id]
	if o.Serial != a.Serial+1 {
		return "位置或道具已更新，请重试"
	}
	if a.Stunned > f.Tick {
		return "被发现后需休整 3 秒"
	}
	switch o.Kind {
	case "stop":
		a.Path = nil
	case "move":
		if o.To == nil || !passable(*o.To) {
			return "请点击可通行的地面"
		}
		path := pathTo(a.Cell, *o.To)
		if *o.To != a.Cell && len(path) == 0 {
			return "此处无法到达"
		}
		a.Path = path
	case "strike", "pulse":
		ranged := o.Kind == "pulse"
		if ranged && a.Pulses < 1 {
			return "请先购入脉冲器"
		}
		h := f.strike(a, ranged)
		if h < 0 {
			return "未找到可击杀的白帽子"
		}
		if ranged {
			a.Pulses--
		}
		f.Down[h] = f.Tick + 80
		a.Kills++
		a.Alert = 0
		a.note(fmt.Sprintf("击杀 %d 号白帽子，20 秒后补岗。", h+1))
	case "smoke":
		if a.Smokes < 1 || a.Hidden > f.Tick {
			return "烟雾弹不足或仍在隐身中"
		}
		a.Smokes--
		a.Hidden = f.Tick + 32
		a.Alert = 0
		a.note("烟雾生效，8 秒内不会被发现。")
	case "shop":
		index := slices.IndexFunc(plant.Catalog, func(it Item) bool { return it.Code == o.Item })
		if index < 0 {
			return "没有这种道具"
		}
		it := plant.Catalog[index]
		if b.availableProfit() < it.Price {
			return "可用收益不足，卖出盈利的股票后再来"
		}
		switch it.Code {
		case "smoke":
			if a.Smokes >= 3 {
				return "最多携带 3 枚烟雾弹"
			}
			a.Smokes++
		case "pulse":
			if a.Pulses >= 2 {
				return "最多携带 2 个脉冲器"
			}
			a.Pulses++
		case "lock":
			if a.Installed {
				return "本局已安装过工位锁"
			}
			a.Locked, a.Installed = true, true
		}
		b.Cash -= it.Price
		b.Realized -= it.Price
		b.Seq++
		a.note("已购买" + it.Name)
	case "steal", "liquidate":
		if msg := m.raid(id, o); msg != "" {
			return msg
		}
	default:
		return "没有这项行动"
	}
	a.Serial++
	f.Rev++
	return ""
}

// Use net equity, so buying gold or borrowing for a position cannot
// temporarily lower a player's wealth. Preview and settlement share this rule.
func (m *Match) loot(id, target int) (amount, bps int) {
	q := m.prices()
	gap := m.Books[target].value(q) - m.Books[id].value(q)
	// Equal wealth: 25%. A $1,000 gap changes that by 15 percentage points.
	bps = min(4000, max(1000, 2500+gap*1500/100000))
	return min(32000, m.Books[target].availableProfit()) * bps / 10000, bps
}

// A desk interaction is resolved atomically. Only a sale chosen at the
// terminal can affect another book. Neither sale proceeds nor gold transfer.
func (m *Match) raid(id int, o Order) string {
	f := &m.Floor
	a := &f.Agents[id]
	v := f.near(a.Cell)
	if !m.active(v) || v == id || o.Target != v+1 {
		return "请先走到对方工位旁"
	}
	if a.Raided[v] {
		return "本局已成功潜入过该工位"
	}
	t := &f.Agents[v]
	if t.Protected > f.Tick {
		return "该工位暂时受保护"
	}
	victim := &m.Books[v]
	amount, _ := m.loot(id, v)
	stock, n := 0, 0
	if o.Kind == "steal" {
		if amount == 0 {
			return "对方暂无可偷取的已实现利润"
		}
	} else {
		if o.Asset == nil || !between(*o.Asset, 0, assetCount-1) || *o.Asset == gold {
			return "只能卖出股票"
		}
		stock = *o.Asset
		n = (victim.Held[stock] + 3) / 4
		if n == 0 {
			return "对方未持有这只股票"
		}
	}
	if t.Locked {
		t.Locked = false
		t.Protected = f.Tick + 60
		t.note("工位锁挡下一次入侵。")
		a.note("对方的工位锁触发，已返回起点。")
		a.home(id)
		return ""
	}
	if o.Kind == "steal" {
		victim.Realized -= amount
		victim.Cash -= amount
		victim.Seq++
		m.Books[id].Cash += amount
		m.Books[id].Realized += amount
		m.Books[id].Seq++
		a.note(fmt.Sprintf("从 %d 号工位偷取 $%.2f，潜入得 1 分。", v+1, float64(amount)/100))
		t.note(fmt.Sprintf("%d 号玩家偷走 $%.2f 收益。", id+1, float64(amount)/100))
	} else {
		if err := victim.trade(m.prices(), m.Step, stock, n, "sell"); err != nil {
			return err.Error()
		}
		victim.Fills[0].Forced = true
		a.note(fmt.Sprintf("已卖出对方 %d 股%s，潜入得 1 分。", n, assetsList[stock].Name))
		t.note(fmt.Sprintf("%d 号玩家卖出你的 %d 股%s，款项已入账。", id+1, n, assetsList[stock].Name))
	}
	a.Raided[v] = true
	t.Protected = f.Tick + 80
	a.home(id)
	return ""
}

func (f *Factory) validate() error {
	if f.Tick < 0 || f.Last < 0 {
		return errors.New("工厂时钟异常")
	}
	for i, a := range f.Agents {
		if !passable(a.Cell) || !between(a.Alert, 0, alarmLimit-1) || !between(a.Smokes, 0, 3) || !between(a.Pulses, 0, 2) || a.Raided[i] || len(a.Messages) > 5 || len(a.Path) > width*height || a.Locked && !a.Installed {
			return errors.New("工厂位置或道具异常")
		}
		p := a.Cell
		for _, next := range a.Path {
			if !passable(next) || distance(p, next) != 1 {
				return errors.New("行走路径异常")
			}
			p = next
		}
	}
	return nil
}

type Actor struct{ Cell, Alert, Hidden, Stunned, Hits, Kills int }
type FactoryView struct {
	Tick, Partial                 int
	Down                          [guards]int
	Players                       [maxPlayers]Actor
	Self                          Runner
	Profit                        int
	Nearby, Stealable, Protection int
	StealBps                      int
	Stock                         [assetCount]int
}

func (m *Match) factoryView(id int, watching bool) FactoryView {
	f := &m.Floor
	v := FactoryView{Tick: f.Tick, Down: f.Down, Nearby: -1}
	if m.Phase == "live" {
		v.Partial = int(max(0, min(tileMS-1, time.Now().UnixMilli()-f.Last)))
	}
	for i, a := range f.Agents {
		v.Players[i] = Actor{a.Cell, a.Alert, a.Hidden, a.Stunned, a.hits(), a.Kills}
	}
	if watching {
		return v
	}
	v.Self = f.Agents[id]
	v.Profit = m.Books[id].availableProfit()
	v.Nearby = f.near(v.Self.Cell)
	if !m.active(v.Nearby) {
		v.Nearby = -1
	}
	if i := v.Nearby; i >= 0 && i != id {
		v.Protection = f.Agents[i].Protected
		if !v.Self.Raided[i] {
			v.Stealable, v.StealBps = m.loot(id, i)
			for j := range v.Stock {
				if j != gold {
					v.Stock[j] = (m.Books[i].Held[j] + 3) / 4
				}
			}
		}
	}
	return v
}
