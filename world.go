package main

import (
	"fmt"
	"math"
	"sort"
)

const (
	saveVersion  = 27
	defaultSpeed = 30
	maxSpeed     = 120
	N            = 128
	Hour         = 3600
	Day          = 24 * Hour
	Week         = 7 * Day
	Capacity     = 24000
	homeRadius   = 10
	towerRadius  = 5
	radarRadius  = 10
)

type Point struct{ X, Y int }

func (a Point) add(x, y int) Point { return Point{a.X + x, a.Y + y} }
func (a Point) valid() bool        { return a.X >= 0 && a.Y >= 0 && a.X < N && a.Y < N }
func (a Point) idx() int           { return a.Y*N + a.X }
func dist(a, b Point) int          { return max(abs(a.X-b.X), abs(a.Y-b.Y)) }
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
func between(v, a, b int) bool { return v >= a && v <= b }

var homes = [4]Point{{17, 17}, {62, 17}, {62, 62}, {17, 62}}
var names = [4]string{"青岚", "赤霞", "紫鸢", "金穗"}
var directions = []Point{{0, 1}, {-1, 0}, {1, 0}, {0, -1}}
var levels = []string{"指挥中心", "采矿站", "兵营", "采掘技术", "火控技术", "装甲技术"}
var units = []string{"侦察车", "突击机甲", "重型坦克", "自行火炮", "无人机"}
var training = [5]int{30, 60, 180, 240, 120}
var unitCost = [5]int{25, 45, 90, 105, 60}
var durations = [7]int{300, 1800, 3600, 7200, 14400, 21600, 28800}

// The six introductory upgrades are affordable on day one. Across the
// following six tiers upgrades leave 35–40% of mining income for other choices.
var costs = [7]int{300, 1400, 1600, 1850, 2000, 2200, 2350}

type Spec struct {
	Name        string
	Size, Price int
}

var catalog = map[string]Spec{
	"hq": {"指挥中心", 3, 0}, "mine": {"采矿站", 2, 0}, "barracks": {"兵营", 2, 150},
	"outpost": {"前哨站", 2, 300},
	"wall":    {"围墙", 1, 5}, "gate": {"大门", 1, 5}, "tower": {"炮塔", 1, 60},
	"radar": {"雷达", 1, 80}, "repair": {"维修站", 2, 80},
}

type Building struct {
	RepairUntil int `json:"RepairUntil,omitempty"`
	HeldSince   int `json:"HeldSince,omitempty"`
	Point
	ID        int
	Kind      string
	Paid      int
	Dir, Zone int // Zone is the parent outpost, or 0 at home
}

func (b Building) has(p Point) bool {
	s := catalog[b.Kind].Size
	return between(p.X, b.X, b.X+s-1) && between(p.Y, b.Y, b.Y+s-1)
}

type Site struct {
	Relic     string `json:"Relic,omitempty"`
	Area      int    `json:"Area,omitempty"`
	Facility  string `json:"Facility,omitempty"`
	Infested  bool   `json:"Infested,omitempty"`
	HeldSince int
	Honor     int `json:"Honor,omitempty"`
	Point
	ID         int
	Kind, Name string
	Owner      int // -1 is neutral
	Ready      int
	Inspected  [4]bool
}
type Task struct {
	Index, Start, End int
	// One-based original chassis for refits. Zero is ordinary training.
	Replaced int `json:"Replaced,omitempty"`
}
type Log struct {
	Time int
	Text string
}
type Squad [5]int

func (s Squad) count() int {
	n := 0
	for _, v := range s {
		n += v
	}
	return n
}

type March struct {
	AvoidFire                 bool `json:",omitempty"`
	Exchange                  int  `json:",omitempty"`
	LaunchOrder               int  `json:",omitempty"`
	Flank                     bool `json:",omitempty"`
	Operation                 int  `json:"Operation,omitempty"`
	Threat                    int  `json:"Threat,omitempty"`
	Infested                  bool `json:"Infested,omitempty"`
	Pilot                     bool
	Support                   *Support
	Fire, Armor               int
	Hits                      []Interception
	TargetAt                  Point
	Times                     []int
	Bridges, Breaches, Tactic int
	Batteries                 []Battery
	Kind                      string
	Target, Enemy             int
	Start, Arrive, End        int
	Route                     []Point
	Force                     Squad
	Power, Resist             int
}
type Recovery struct{ Index, Count, End int }
type Player struct {
	SpecialAt, NextSpecial                                    int
	Waypoints                                                 []Point `json:",omitempty"`
	FocusHours                                                int
	LastExpansion, ExchangeAt                                 int
	HonorToday                                                HonorSources
	ResearchLead                                              int
	Layouts                                                   [2][]Building
	LayoutRev                                                 [3]int
	Formation                                                 Formation
	AutoRefit                                                 bool
	Scan                                                      Point
	ScanAt, ScanUntil                                         int
	TitleID                                                   int
	PilotRepair                                               int
	Avoid                                                     []int
	ScoutSeat                                                 int
	RecallAt                                                  int
	Mission                                                   string
	NoPactUntil                                               int
	Guarding                                                  Squad
	DefenseOrder                                              int
	Battles                                                   []BattleRecord
	PatrolNote                                                string
	SearchTarget                                              int
	Totals                                                    Ledger
	Report                                                    *Bulletin
	Waste, PendingRefund                                      int
	PatrolLimit                                               int
	AutoAt, Bonus, TruceAt                                    int
	Blueprint                                                 []Building
	Recovery                                                  []Recovery
	ID                                                        int
	Name                                                      string
	Home, Mech                                                Point
	Veins                                                     [2]Point
	Buildings                                                 []Building
	Seen                                                      []byte
	Route                                                     []Point
	Metal, Fraction, AP                                       int
	Lv                                                        [6]int
	Jobs                                                      [3]*Task
	Queues                                                    [3][]int
	Auto                                                      [3]bool
	Reserve, Focus, Special                                   int
	Troops, Repairing                                         Squad
	Repaired                                                  [5]int
	March                                                     *March
	TrainGoal                                                 Squad
	AutoPatrol                                                bool
	Joined, Daily, Runs                                       int
	Shield, LastRaid, Aid, Lag, Score, Donations, Discoveries int
	Cooldown                                                  [4]int
	Logs                                                      []Log
	Seq                                                       int
}
type World struct {
	Signals   [4]*Signal
	SignalAt  [4]int
	HomePlans [4][3]HomePlan
	Duels     [4]*Duel
	InviteAt  [4][4]int
	Replays   [4][]BattleReplay
	Operation Operation
	OpenedAt  [len(islands)]int
	// Presence is established by a live socket, never restored from a save.
	watching   [4]bool
	watchSince [4]int
	Fronts     [4]Frontier

	Archive                                           Archive
	PactCandidates                                    [2]int
	PactAt                                            int
	Fights                                            [4]*Combat
	Away                                              [4]*Absence
	Receipts                                          [4][]Receipt
	RequireCode                                       bool
	Speed                                             int
	Version                                           int
	LastMS                                            int64
	Fraction                                          int
	Time, War, Level, LevelAt, Next, Beacon, TeamBuff int
	Allies                                            [2]int
	AlliedUntil                                       int
	Players                                           [4]Player
	Sites                                             []Site
	Keys, Sessions                                    [4]string
}

func (p *Player) log(now int, f string, a ...any) {
	p.Logs = append([]Log{{now, fmt.Sprintf(f, a...)}}, p.Logs...)
	if len(p.Logs) > 60 {
		p.Logs = p.Logs[:60]
	}
}

// At equal technology and mining layouts the active economy adds at most
// 144 from expeditions and 96 from territory per 2,400 base metal per day.
func (p *Player) earn(n int) int {
	n = min(n, 144-p.Bonus, Capacity-p.Metal)
	p.Bonus += n
	p.Metal += n
	p.Totals.Loot += n
	p.accountOverflow()
	return n
}
func (p *Player) building(id int) *Building {
	for i := range p.Buildings {
		if p.Buildings[i].ID == id {
			return &p.Buildings[i]
		}
	}
	return nil
}
func (p *Player) count(kind string) int {
	n := 0
	for _, b := range p.Buildings {
		if b.Kind == kind {
			n++
		}
	}
	return n
}
func (p *Player) first(kind string) Point {
	for _, b := range p.Buildings {
		if b.Kind == kind {
			return b.Point
		}
	}
	return p.Home
}
func (w *World) build(p *Player, kind string, pt Point, dir, zone int) {
	w.Next++
	b := Building{Point: pt, ID: w.Next, Kind: kind, Dir: dir, Zone: zone}
	if kind == "outpost" {
		b.HeldSince = w.Time
	}
	p.Buildings = append(p.Buildings, b)
}
func (p *Player) reveal(at Point, r int) { p.survey(at, r, 0) }

// Radar remembers its original 11-tile survey disk plus each corner of
// the square that can actually see moving units. Both stay on this chart.
func (p *Player) revealRadar(at Point) { p.survey(at, 11, radarRadius) }

func (p *Player) survey(at Point, r, square int) {
	extent := max(r, square)
	for y := max(0, at.Y-extent); y <= min(N-1, at.Y+extent); y++ {
		for x := max(0, at.X-extent); x <= min(N-1, at.X+extent); x++ {
			dx, dy := x-at.X, y-at.Y
			if (dx*dx+dy*dy <= r*r || (abs(dx) <= square && abs(dy) <= square)) && at.area() == (Point{x, y}).area() {
				p.Seen[y*N+x] = 1
			}
		}
	}
}
func withinRadius(a, b Point, r int) bool {
	dx, dy := a.X-b.X, a.Y-b.Y
	return dx*dx+dy*dy <= r*r
}
func (p *Player) zone(at Point) int {
	if dist(at, p.Home) <= homeRadius {
		return 0
	}
	for _, b := range p.Buildings {
		if b.Kind == "outpost" && b.Point.area() == at.area() && dist(b.Point, at) <= outpostRadius {
			return b.ID
		}
	}
	return -1
}

// All clients receive the server's terrain. Only the known cells are drawn.
var ground = terrain()

func terrain() []string {
	rows := make([]string, N)
	for y := range rows {
		line := make([]byte, N)
		for x := range line {
			if x >= mainland || y >= mainland {
				line[x] = islandTile(Point{x, y})
				continue
			}
			u, v := min(x, mainland-1-x), min(y, mainland-1-y)
			t := byte('.')
			if u < 2 || v < 2 {
				t = '~'
			}
			edge := 6 + int(math.Round(1.6*math.Sin(float64(v-13)/4)))
			if v == 18 {
				edge = 7
			}
			if abs(u-edge) <= 1 && v > 1 {
				t = '~'
				if v == 17 || v == 18 || v == 33 || v == 34 {
					t = '='
				}
			}
			if v > 30 && v < 34 && u >= edge && u < 36 {
				t = '~'
				if u == 16 || u == 17 || u == 27 || u == 28 || u == edge && v == 33 {
					t = '='
				}
			}
			line[x] = t
		}
		rows[y] = string(line)
	}
	return rows
}
func pass(pt Point) bool { return pt.valid() && ground[pt.Y][pt.X] != '~' }

func newWorld() *World {
	w := &World{Version: saveVersion, Speed: defaultSpeed, Level: 2, LevelAt: 0}
	addSite := func(at Point, kind, name string) {
		w.Sites = append(w.Sites, Site{ID: len(w.Sites) + 1, Point: at, Kind: kind, Name: name, Owner: -1})
	}
	for id, h := range homes {
		p := &w.Players[id]
		*p = Player{ID: id, Name: names[id], Home: h, Mech: h.add(0, 1), Metal: 2400, AP: 6, PatrolLimit: 2,
			Lv: [6]int{1, 1, 1, 1, 1, 1}, Troops: Squad{2, 5, 2, 1, 2}, Seen: make([]byte, N*N), Auto: [3]bool{true, true, false}, Reserve: 300, AutoAt: 300, TrainGoal: Squad{3, 6, 3, 2, 3},
			Veins: [2]Point{h.add(3, 0), h.add(-5, 1)}}
		put := func(kind string, x, y int) { w.build(p, kind, h.add(x, y), 0, 0) }
		put("hq", -1, -2)
		put("mine", 3, 0)
		put("barracks", -5, -2)
		put("tower", -3, 3)
		put("tower", 3, 3)
		for x := -6; x <= 6; x++ {
			for _, y := range []int{-4, 4} {
				if x == 0 {
					put("gate", x, y)
				} else {
					put("wall", x, y)
				}
			}
		}
		for y := -3; y <= 3; y++ {
			for _, x := range []int{-6, 6} {
				if y != 0 {
					put("wall", x, y)
				}
			}
		}
		p.reveal(h, 15)
		p.log(0, "基地就绪。点击空矿脉可免费增建第二座采矿站。")
		dx, dy := 1, 1
		if h.X > mainland/2 {
			dx = -1
		}
		if h.Y > mainland/2 {
			dy = -1
		}
		addSite(h.add(dx*9, -dy*5), "ruin", "旧世遗迹")
		addSite(h.add(dx*11, dy*6), "camp", "赤蚀巢穴")
		addSite(h.add(dx*14, 0), "relay", "远望哨塔")
		addSite(h.add(0, dy*11), "ruin", "隐秘矿洞")
		addSite(h.add(dx*18, dy*11), "camp", "赤蚀前锋")
		addSite(h.add(dx*10, dy*20), "relay", "山口雷达")
	}
	addSite(Point{40, 40}, "beacon", "中央信标")
	w.beginRecords()
	return w
}
func (w *World) site(id int) *Site {
	if id > 0 && id <= len(w.Sites) {
		return &w.Sites[id-1]
	}
	return nil
}

func (p *Player) power() int {
	n := -6
	for _, v := range p.Lv {
		n += v
	}
	return n
}
func (w *World) median() int {
	a := []int{}
	for i := range w.Players {
		a = append(a, w.Players[i].power())
	}
	sort.Ints(a)
	return (a[1] + a[2]) / 2
}
func (w *World) gap(p *Player) int {
	d := max(6*(w.Level-2), w.median()) - p.power()
	for i := 0; i < 2; i++ {
		if p.Jobs[i] != nil {
			d--
		}
	}
	return max(0, d)
}
func (w *World) lands(p *Player) int {
	n := p.count("outpost")
	for _, s := range w.Sites {
		if s.Owner == p.ID {
			n++
		}
	}
	return n
}
func (w *World) rate(p *Player) int {
	r := 100 + 8*max(0, p.count("mine")-1) + 3*(p.Lv[1]-1) + 2*(p.Lv[3]-1)
	if p.Special == 1 {
		r += 4
	}
	return r + [3]int{0, 3, 4}[min(2, w.lands(p))]
}
func (p *Player) capacity() int { return 18 + 2*(p.Lv[2]-1) }
func (p *Player) population() int {
	total := p.Troops.count() + p.Repairing.count() + p.Guarding.count()
	if p.March != nil {
		total += p.March.Force.count()
	}
	if p.Jobs[2] != nil {
		total++
	}
	return total
}
