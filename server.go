package main

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type server struct {
	boot        string
	stop        <-chan struct{}
	sockets     sync.WaitGroup
	requireCode bool
	mu          sync.Mutex
	storage
	w      *World
	speed  int
	rev    int64
	online [4]int
}

func randomCode(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf)
}
func (s *server) tick() {
	if s.failed {
		return
	}
	now := time.Now().UnixMilli()
	before := s.w.Time
	s.w.advance(now, s.speed, now-s.w.LastMS < 5000)
	if s.w.Time != before {
		s.rev++
	}
}
func (s *server) run(stop <-chan struct{}) {
	timer := time.NewTicker(160 * time.Millisecond)
	defer timer.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-timer.C:
			s.mu.Lock()
			s.pulse(now)
			s.mu.Unlock()
		}
	}
}

type Peer struct {
	CanInvite                  bool `json:",omitempty"`
	InviteAt                   int  `json:",omitempty"`
	FocusHours                 int
	Title                      string
	ID, Power, Score, Shield   int
	Name                       string
	Online, Claimed, Protected bool
	Home                       *Point
	Mech                       *Point
	Buildings                  []Building
	Incoming                   *March
}
type View struct {
	Development                                                                                     Development
	Signals                                                                                         []Signal
	SignalAt                                                                                        int
	HomePlans                                                                                       [3]HomeSlot
	Duel                                                                                            *DuelView
	InField                                                                                         bool
	Sight                                                                                           coverage
	HomeGuardLimit, GuardSlots                                                                      int
	Blocker                                                                                         *Blocker
	NextSpotlight                                                                                   Spotlight
	Spotlight                                                                                       Spotlight
	ExpansionAt                                                                                     int
	Leader                                                                                          int
	Operation                                                                                       OperationView
	Garrison                                                                                        Squad
	GuardLimit                                                                                      int
	Islands                                                                                         []IslandView
	Area                                                                                            int
	Frontier                                                                                        Frontier
	NextHonor                                                                                       int
	TravelTime                                                                                      int
	PactAt                                                                                          int
	Alerts                                                                                          []AidAlert
	Fights                                                                                          [4]*Combat
	LaneStatus                                                                                      [3]string
	PatrolStatus                                                                                    string
	Boot                                                                                            string
	Paused, BackupWarning                                                                           bool
	Me                                                                                              *Player
	Rev                                                                                             int64
	Time, War, Level, Speed, Rate, Gap, Land, Population, Capacity, Beacon, Buff, Ally, AlliedUntil int
	Quotes                                                                                          [6]Quote
	Train                                                                                           [5]Quote
	Sites                                                                                           []Site
	Peers                                                                                           [4]Peer
}

func (s *server) view(id int) View {
	w := s.w
	p := &w.Players[id]
	sight := w.sight(p)
	v := View{
		Development: w.development(p),
		Signals:     w.signalsFor(id), SignalAt: w.SignalAt[id],
		HomePlans: w.homeSlots(id),
		Duel:      w.duelView(id), InField: inField(p.Mech),
		Sight: sight, Boot: s.boot, Paused: s.failed, BackupWarning: s.backupWarning, Rev: s.rev,
		Time: w.Time, War: w.War, Level: w.Level, Speed: s.speed,
		Me: p, Rate: w.rate(p), Gap: w.gap(p), Land: w.lands(p),
		Population: p.population(), Capacity: p.capacity(), Blocker: w.blocker(p),
		GuardSlots: p.guardSlots(), HomeGuardLimit: w.homeGuardLimit(p),
		Garrison: w.garrison(p), GuardLimit: w.guardLimit(p), Frontier: w.Fronts[id].live(),
		ExpansionAt: w.expansionAt(p), Leader: w.territorialLeader(),
		Area: p.Mech.area(), Islands: w.charts(p), Operation: w.operationView(),
		Spotlight: w.spotlight(1 + w.Time/Week), NextSpotlight: w.spotlight(2 + w.Time/Week),
		Beacon: w.Beacon, Buff: w.TeamBuff, Ally: w.ally(id), AlliedUntil: w.AlliedUntil,
	}
	if p.March != nil && p.March.Enemy >= 0 {
		me := *p
		me.March = p.March.scoutingReport(sight)
		v.Me = &me
	}
	if w.PactAt > w.Time && (w.PactCandidates[0] == id || w.PactCandidates[1] == id) {
		v.PactAt = w.PactAt
	}
	v.TravelTime = w.travelTime(p)
	v.NextHonor = w.honorAt(p, w.Time-w.Time%Hour+Hour)
	v.PatrolStatus = p.patrolStatus()
	for i := range v.LaneStatus {
		v.LaneStatus[i] = w.laneStatus(p, i)
	}
	for i := range v.Quotes {
		v.Quotes[i] = w.quote(p, i/3, i)
	}
	for i := range v.Train {
		v.Train[i] = w.quote(p, 2, i)
	}
	for _, site := range w.Sites {
		if p.Seen[site.idx()] == 0 {
			continue
		}
		site.Honor = stationHonor(site, w.Time)
		site.Relic = site.ruinFeature()
		visited := site.Inspected[id]
		site.Inspected = [4]bool{}
		site.Inspected[id] = visited
		v.Sites = append(v.Sites, site)
	}
	for i := range w.Players {
		o := &w.Players[i]
		if a := w.aidAlert(p, i); a != nil {
			if a.Ready {
				// Only the ETA and proposed units are needed before sending.
				// The route could reveal a third player's undiscovered base.
				a.Plan.Route = nil
			}
			v.Alerts = append(v.Alerts, *a)
		}
		if o.March != nil && (o.March.Enemy == id || i == id || o.March.Support != nil && o.March.Support.Owner == id) {
			v.Fights[i] = w.Fights[i].live()
		}
		peer := Peer{FocusHours: o.FocusHours, Title: o.title(), ID: i, Name: o.Name, Online: s.online[i] > 0, Protected: w.protected(o), Claimed: w.Sessions[i] != "", Score: o.Score, Power: o.power(), Shield: max(o.Shield, o.LastRaid)}
		if i == id || p.Seen[o.Home.idx()] != 0 {
			peer.Home = &o.Home
		}
		if i != id {
			if until := w.InviteAt[id][i]; until > w.War {
				peer.InviteAt = until
			}
			if sight.sees(o.Mech) {
				peer.Mech = &o.Mech
				peer.CanInvite = w.canInvite(p, o)
			}
			for _, b := range o.Buildings {
				if sight.sees(b.Point) {
					peer.Buildings = append(peer.Buildings, b)
				}
			}
			if o.March != nil && o.March.Enemy == id {
				peer.Incoming = w.warning(p, o.March)
			}
		}
		v.Peers[i] = peer
	}
	return v
}
func (s *server) seat(r *http.Request) int {
	cookie, err := r.Cookie("wgjx")
	if err == nil && cookie.Value != "" {
		for id, t := range s.w.Sessions {
			if t == cookie.Value {
				return id
			}
		}
	}
	return -1
}
func sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}
func jsonResponse(rw http.ResponseWriter, status int, v any) {
	rw.Header().Set("Content-Type", "application/json; charset=UTF-8")
	rw.Header().Set("Cache-Control", "no-store")
	rw.WriteHeader(status)
	json.NewEncoder(rw).Encode(v)
}
func reject(rw http.ResponseWriter, status int, msg string) {
	jsonResponse(rw, status, map[string]string{"error": msg})
}

var upgrade = websocket.Upgrader{CheckOrigin: sameOrigin, EnableCompression: true}

// A seat is present until its last visible tab closes. Only the server
// records boundaries, never an elapsed time supplied by a browser.
func (s *server) presence(id, delta int) {
	if s.stopping() {
		return
	}
	s.tick()
	s.online[id] += delta
	if !s.failed {
		if s.online[id] == 0 {
			s.w.leave(id)
		} else if delta > 0 && s.online[id] == 1 {
			s.w.resume(id)
		}
	}
	s.rev++
}

func (s *server) socket(rw http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	id := s.seat(r)
	s.mu.Unlock()
	if id < 0 {
		reject(rw, 401, "席位无效")
		return
	}
	c, err := upgrade.Upgrade(rw, r, nil)
	if err != nil {
		return
	}
	s.mu.Lock()
	if s.stopping() {
		s.mu.Unlock()
		_ = c.Close()
		return
	}
	s.sockets.Add(1)
	defer s.sockets.Done()
	defer c.Close()
	s.presence(id, 1)
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.presence(id, -1); s.mu.Unlock() }()
	c.SetReadLimit(1024)
	c.SetReadDeadline(time.Now().Add(45 * time.Second))
	c.SetPongHandler(func(string) error { return c.SetReadDeadline(time.Now().Add(45 * time.Second)) })
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()
	ticker := time.NewTicker(160 * time.Millisecond)
	defer ticker.Stop()
	var last int64
	var sent time.Time
	incremental := r.URL.Query().Get("changes") == "1"
	var stream streamBase
	for {
		select {
		case <-s.stop:
			_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseGoingAway, "主机关闭"), time.Now().Add(250*time.Millisecond))
			return
		case <-done:
			return
		case <-heartbeat.C:
			if c.WriteControl(websocket.PingMessage, nil, time.Now().Add(3*time.Second)) != nil {
				return
			}
		case <-ticker.C:
			s.mu.Lock()
			animate := s.w.Fronts[id].Siege != nil
			for i := range s.w.Players {
				p := &s.w.Players[i]
				m := p.March
				moving := len(p.Route) > 0 && (i == id || s.w.sees(&s.w.Players[id], p.Mech))
				fighting := m != nil && (i == id || m.Enemy == id || m.Support != nil && m.Support.Owner == id) && m.Arrive-s.w.War <= s.speed*2
				if moving || fighting {
					animate = true
					break
				}
			}
			if s.rev == last || (!animate && time.Since(sent) < 750*time.Millisecond) {
				s.mu.Unlock()
				continue
			}
			data, err := json.Marshal(s.view(id))
			last = s.rev
			boot := s.boot
			s.mu.Unlock()
			if err == nil && incremental {
				data, err = stream.encode(boot, last, data)
			}
			if err != nil {
				return
			}
			sent = time.Now()
			c.SetWriteDeadline(sent.Add(5 * time.Second))
			if c.WriteMessage(websocket.TextMessage, data) != nil {
				return
			}
		}
	}
}
func (s *server) routes(static http.Handler) http.Handler {
	mux := http.NewServeMux()
	for _, route := range []string{"GET /api/map", "GET /api/state", "GET /api/records", "GET /api/replay", "POST /api/join", "POST /api/command", "POST /api/preview", "POST /api/outlook"} {
		mux.HandleFunc(route, s.api)
	}
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/ws", s.socket)
	mux.Handle("GET /", static)
	return mux
}

func (s *server) show(addr string, path string) {
	host, port, _ := net.SplitHostPort(addr)
	fmt.Printf("\n星野前哨  ·  WGJX    %d 倍速\n存档  %s\n", s.speed, path)
	if host == "" || host == "0.0.0.0" || host == "::" {
		fmt.Printf("本机  http://127.0.0.1:%s/\n", port)
		addrs, _ := net.InterfaceAddrs()
		for _, a := range addrs {
			if i, ok := a.(*net.IPNet); ok && i.IP.To4() != nil && i.IP.IsPrivate() {
				fmt.Printf("局域网  http://%s:%s/\n", i.IP, port)
			}
		}
	} else {
		fmt.Println("访问  http://" + addr + "/")
	}
	fmt.Println("\n每位玩家使用自己的席位码，换浏览器时可重新输入。")
	for i, k := range s.w.Keys {
		fmt.Printf("  %d  %s    %s\n", i+1, s.w.Players[i].Name, k)
	}
	fmt.Println("\n请保持此窗口开启。按 Ctrl+C 保存并关闭。")
}
