package main

import (
	"errors"
	"fmt"
)

// Keep the original 80x80 continent and its coordinates. Six separate
// 32x32 charts are separated by deep water, linked only by beacon transit.
const (
	mainland    = 80
	islandWidth = 32
	oldSites    = 25
	islandSites = 5
)

type Island struct {
	Origin                           Point
	Name, Facility, Landmark, Effect string
}

var islands = [...]Island{
	{Point{88, 4}, "雾海岛", "array", "雷达阵列", "持续侦察设施周围 13 格"},
	{Point{88, 44}, "折光岛", "rift", "折跃门", "机甲和军队可从已知岛屿的登陆点直接部署"},
	{Point{0, 88}, "静默岛", "archive", "研究阵列", "新开工的科研耗时减少 5%"},
	{Point{32, 88}, "铸潮岛", "dock", "维修中枢", "送修时间再减去基础时长的 1/8"},
	{Point{64, 88}, "环星岛", "uplink", "卫星站", "每 6 小时可扫描一片区域，持续 10 分钟"},
	{Point{96, 88}, "锚点岛", "fort", "中央要塞", "完整持有一小时获得 2 点荣誉"},
}

// Index zero denotes the original continent. The rest of the sea has
// no playable tiles. Using a table keeps per-tile visibility checks cheap.
var areaIndex = func() [N * N]int8 {
	var result [N * N]int8
	for i := range result {
		p := atIndex(i)
		if p.X < mainland && p.Y < mainland {
			continue
		}
		result[i] = -1
		for k, land := range islands {
			a := land.Origin
			if between(p.X, a.X, a.X+islandWidth-1) && between(p.Y, a.Y, a.Y+islandWidth-1) {
				result[i] = int8(k + 1)
				break
			}
		}
	}
	return result
}()

func (p Point) area() int {
	if !p.valid() {
		return -1
	}
	return int(areaIndex[p.idx()])
}
func (i Island) corner(id, margin int) Point {
	x, y := margin, margin
	if id == 1 || id == 2 {
		x = islandWidth - 1 - margin
	}
	if id == 2 || id == 3 {
		y = islandWidth - 1 - margin
	}
	return i.Origin.add(x, y)
}
func (i Island) pad(id int) Point { return i.corner(id, 5) }
func (i Island) local(at Point) (int, int) {
	x, y := at.X-i.Origin.X, at.Y-i.Origin.Y
	return min(x, islandWidth-1-x), min(y, islandWidth-1-y)
}
func islandTile(pt Point) byte {
	n := pt.area()
	if n <= 0 {
		return '~'
	}
	x, y := islands[n-1].local(pt)
	if min(x, y) < 2 || x+y < 7 || min(x, y) == 2 && (x+y+n)%5 < 2 {
		return '~'
	}
	// Preserve an unbroken public circuit between all four landing pads.
	if x == 5 || y == 5 {
		return '.'
	}
	// Each island has a different crossable river, inlet or crater.
	wet := false
	switch n {
	case 1:
		wet = x == 12 && y < 14
	case 2:
		wet = y == 11 && x < 14 || x == 11 && y == 12
	case 3:
		wet = x+y == 17 && min(x, y) < 7 || x == 13 && y > 8 || y == 13 && x > 8
	case 4:
		wet = x == 7 && y > 6 || y == 7 && x > 6
	case 5:
		wet = min(x, y) == 11 || x == 14 && y < 6
	case 6:
		wet = x == 12 && y >= 6 || y == 12 && x >= 6 || min(x, y) == 7
	}
	if wet {
		if x == 9 || y == 9 || x == 15 || y == 15 {
			return '='
		}
		return '~'
	}
	return '.'
}
func islandRoad(pt Point) bool {
	if n := pt.area(); n > 0 {
		x, y := islands[n-1].local(pt)
		return x == 5 || y == 5 || x == 15 || y == 15
	}
	return false
}

// Each seat has a symmetrical landing pad on each island. The same edges
// are used for the pilot, troop travel, emergency rerouting and exit checks.
// A locked island has a zero passability mask, including its pads.
func neighbors(pt Point, id int, buf *[4 + len(islands)]Point) int {
	for i, d := range directions {
		buf[i] = pt.add(d.X, d.Y)
	}
	if id < 0 || id >= 4 {
		return 4
	}
	if pt == crossroads {
		for k, land := range islands {
			buf[4+k] = land.pad(id)
		}
		return len(buf)
	}
	if a := pt.area(); a > 0 && pt == islands[a-1].pad(id) {
		buf[4] = crossroads
		return 5
	}
	return 4
}
func (w *World) areaOpen(at Point) bool {
	n := at.area()
	return n == 0 || n > 0 && n+2 <= w.Level
}
func (w *World) chart(level int) {
	// Stable IDs: five consecutive sites per island, even for a save
	// upgraded several world levels after these islands were introduced.
	for k, land := range islands {
		if k+3 > level || len(w.Sites) != oldSites+k*islandSites {
			continue
		}
		w.OpenedAt[k] = w.War
		for j := range 4 {
			w.Sites = append(w.Sites, Site{ID: len(w.Sites) + 1, Point: land.corner(j, 9), Area: k + 1, Facility: land.Facility, Kind: "relay", Name: land.Landmark, Owner: -1})
		}
		w.Sites = append(w.Sites, Site{ID: len(w.Sites) + 1, Point: land.Origin.add(15, 15), Area: k + 1, Kind: "ruin", Name: land.Name + "遗迹", Owner: -1})
		for j := range w.Players {
			w.Players[j].log(w.Time, "%s信号已接入，首日仅开放探索", land.Name)
		}
	}
}
func (w *World) migrateIslands() error {
	for j := range w.Players {
		p := &w.Players[j]
		if len(p.Seen) == N*N {
			continue
		}
		if len(p.Seen) != mainland*mainland {
			return errors.New("旧地图视野尺寸异常")
		}
		next := make([]byte, N*N)
		for y := range mainland {
			copy(next[y*N:y*N+mainland], p.Seen[y*mainland:(y+1)*mainland])
		}
		p.Seen = next
		for k, at := range p.Avoid {
			if !between(at, 0, mainland*mainland-1) {
				return errors.New("旧地图路径障碍异常")
			}
			p.Avoid[k] = (at/mainland)*N + at%mainland
		}
	}
	w.chart(w.Level)
	return nil
}
func (w *World) owns(p *Player, ability string) bool {
	for _, s := range w.Sites {
		if s.Facility == ability && s.Owner == p.ID {
			return true
		}
	}
	return false
}
func (w *World) controlled(p *Player, id int) int {
	n := 0
	for _, s := range w.Sites {
		if s.Area == id && s.Owner == p.ID {
			n++
		}
	}
	return n
}
func (w *World) claimAllowed(p *Player, s *Site) error {
	if s.Area == 0 {
		return nil
	}
	age := w.War - w.OpenedAt[s.Area-1]
	if age < Day {
		return errors.New("新岛探索期内不可占领设施")
	}
	if age < 3*Day && w.controlled(p, s.Area) > 0 {
		return errors.New("初期每席只可控制本岛一处设施")
	}
	return nil
}
func (w *World) sees(p *Player, at Point) bool {
	if p.visible(at) {
		return true
	}
	if p.ScanUntil > w.War && p.Scan.area() == at.area() && withinRadius(p.Scan, at, 10) {
		return true
	}
	for _, s := range w.Sites {
		if s.Area != at.area() {
			continue
		}
		if s.Inspected[p.ID] && s.ruinFeature() == "sensor" && withinRadius(s.Point, at, 6) {
			return true
		}
		if s.Owner == p.ID && s.Facility == "array" && withinRadius(s.Point, at, 13) {
			return true
		}
	}
	return false
}

type IslandView struct {
	ID, Level, OpenedAt, Owned       int
	Name, Facility, Landmark, Effect string
	Landing                          Point
	Visited                          bool
}

func (w *World) charts(p *Player) []IslandView {
	cards := make([]IslandView, 0, len(islands))
	for k, land := range islands {
		card := IslandView{ID: k + 1, Level: k + 3, Name: land.Name, Facility: land.Facility, Landmark: land.Landmark, Effect: land.Effect}
		if w.Level >= card.Level {
			card.OpenedAt = w.OpenedAt[k]
			card.Owned = w.controlled(p, k+1)
			card.Landing = land.pad(p.ID)
			card.Visited = p.Seen[card.Landing.idx()] != 0
		}
		cards = append(cards, card)
	}
	return cards
}
func (w *World) expedition(p *Player, a Action) (string, error) {
	if !between(a.Index, 1, len(islands)) || a.Index+2 > w.Level {
		return "", errors.New("这座岛尚未开放")
	}
	land := islands[a.Index-1]
	at := land.pad(p.ID)
	if p.Mech == at {
		return "", errors.New("机甲已在该登陆点")
	}
	if a.Enable {
		if !w.owns(p, "rift") || p.Seen[at.idx()] == 0 {
			return "", errors.New("需控制折跃门并发现登陆点")
		}
		if p.RecallAt > w.War {
			return "", errors.New("快速调动还在冷却")
		}
		if w.blocked(p, at) {
			return "", errors.New("登陆点暂时无法使用")
		}
		p.stop()
		p.Mech = at
		p.reveal(at, 7)
		p.RecallAt = w.War + Hour
		p.log(w.Time, "机甲已折跃至%s", land.Name)
		return "机甲已抵达登陆点", nil
	}
	path, ok := w.planWalk(p, pointGoal(at, false))
	if !ok {
		return "", errors.New("机甲无法通往该岛")
	}
	p.setRoute(path, "island")
	p.log(w.Time, "已派遣机甲前往%s，途中可下线", land.Name)
	return "机甲已出发", nil
}
func (w *World) satellite(p *Player, at Point) (string, error) {
	if !w.owns(p, "uplink") {
		return "", errors.New("请先控制卫星站")
	}
	if !at.valid() || !w.areaOpen(at) {
		return "", errors.New("请选择已开放区域中的坐标")
	}
	if p.ScanAt > w.War {
		return "", errors.New("卫星站还在冷却")
	}
	p.Scan, p.ScanAt, p.ScanUntil = at, w.War+6*Hour, w.War+600
	p.reveal(at, 10)
	msg := fmt.Sprintf("已扫描 (%d, %d) 周围 10 格，保留 10 分钟实时视野", at.X, at.Y)
	p.log(w.Time, "%s", msg)
	return msg, nil
}

func (w *World) checkCharts() error {
	if len(w.Sites) != oldSites+(w.Level-2)*islandSites {
		return errors.New("岛屿与世界等级不符")
	}
	for i, land := range islands {
		if i+3 > w.Level {
			break
		}
		if !between(w.OpenedAt[i], 0, w.War) {
			return errors.New("岛屿开放时间异常")
		}
		for j := range islandSites {
			s := w.site(oldSites + i*islandSites + j + 1)
			if j == 4 {
				if s.Kind != "ruin" || s.Point != land.Origin.add(15, 15) || s.Owner != -1 {
					return errors.New("岛屿遗迹异常")
				}
			} else if s.Kind != "relay" || s.Point != land.corner(j, 9) || s.Facility != land.Facility {
				return errors.New("岛屿设施异常")
			}
		}
	}
	for i := range w.Players {
		p := &w.Players[i]
		if !between(p.ScanAt, 0, w.War+redInterval) || !between(p.ScanUntil, 0, w.War+600) || p.ScanUntil > w.War && (!w.areaOpen(p.Scan) || !w.owns(p, "uplink")) {
			return errors.New("卫星站记录异常")
		}
	}
	return nil
}

type ChartBounds struct {
	Point
	Width int
}

func atlas() []ChartBounds {
	result := []ChartBounds{{Point{}, mainland}}
	for _, i := range islands {
		result = append(result, ChartBounds{i.Origin, islandWidth})
	}
	return result
}
