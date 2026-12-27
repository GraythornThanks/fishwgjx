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
	mu sync.Mutex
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
	ID, Power, Score, Shield int
	Name                     string
	Online, Claimed          bool
	Home                     Point
	Mech                     *Point
	Buildings                []Building
	Incoming                 *March
}
type View struct {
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
	v := View{Paused: s.failed, BackupWarning: s.backupWarning, Me: p, Rev: s.rev, Time: w.Time, War: w.War, Level: w.Level, Speed: s.speed, Rate: w.rate(p), Gap: w.gap(p), Land: w.lands(p), Population: p.population(), Capacity: p.capacity(), Beacon: w.Beacon, Buff: w.TeamBuff, Ally: w.ally(id), AlliedUntil: w.AlliedUntil}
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
		visited := site.Inspected[id]
		site.Inspected = [4]bool{}
		site.Inspected[id] = visited
		v.Sites = append(v.Sites, site)
	}
	for i := range w.Players {
		o := &w.Players[i]
		peer := Peer{ID: i, Name: o.Name, Online: s.online[i] > 0, Claimed: w.Sessions[i] != "", Home: o.Home, Score: o.Score, Power: o.power(), Shield: max(o.Shield, o.LastRaid)}
		if i != id {
			if p.visible(o.Mech) {
				peer.Mech = &o.Mech
			}
			for _, b := range o.Buildings {
				if p.visible(b.Point) {
					peer.Buildings = append(peer.Buildings, b)
				}
			}
			if o.March != nil && o.March.Enemy == id {
				peer.Incoming = o.March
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
func (s *server) join(rw http.ResponseWriter, r *http.Request) {
	var req struct{ Code string }
	if json.NewDecoder(r.Body).Decode(&req) != nil {
		reject(rw, 400, "请提供席位码")
		return
	}
	code := strings.ToUpper(strings.TrimSpace(req.Code))
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if code == "" {
		if id := s.seat(r); id >= 0 {
			jsonResponse(rw, 200, s.view(id))
			return
		}
		// A restored world invalidates earlier cookies. Never silently assign the
		// returning player a different seat on the same computer.
		if _, err := r.Cookie("wgjx"); err == nil || s.w.RequireCode {
			jsonResponse(rw, 200, map[string]bool{"needCode": true})
			return
		}
	}
	id := -1
	for i, key := range s.w.Keys {
		if code == key || code == "" && net.ParseIP(host).IsLoopback() && s.w.Sessions[i] == "" {
			id = i
			break
		}
	}
	if id < 0 {
		if code == "" {
			jsonResponse(rw, 200, map[string]bool{"needCode": true})
			return
		}
		reject(rw, 401, "请输入主机窗口显示的 8 位席位码")
		return
	}
	p := &s.w.Players[id]
	if s.w.Sessions[id] == "" {
		if s.w.LastMS == 0 {
			s.w.LastMS = time.Now().UnixMilli()
			for i := range s.w.Players {
				s.w.Players[i].AutoAt = max(300, 120*s.speed)
			}
		}
		p.Joined = s.w.Time
		p.AutoAt = p.Joined + max(300, 120*s.speed)
		s.w.Sessions[id] = randomCode(24)
		if !s.commit(rw) {
			return
		}
	}
	http.SetCookie(rw, &http.Cookie{Name: "wgjx", Value: s.w.Sessions[id], HttpOnly: true, Path: "/", SameSite: http.SameSiteStrictMode, MaxAge: 365 * 86400})
	jsonResponse(rw, 200, s.view(id))
}
func (s *server) commit(rw http.ResponseWriter) bool {
	if err := s.save(); err != nil {
		s.pauseWrites(err)
		reject(rw, 500, "本次操作未保存，请检查主机磁盘")
		return false
	}
	s.rev++
	return true
}

func (s *server) api(rw http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		reject(rw, 403, "请求来源不匹配")
		return
	}
	r.Body = http.MaxBytesReader(rw, r.Body, 4096)
	if r.Method == "POST" && !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		reject(rw, 400, "需要 JSON 请求")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tick()
	if s.failed && r.Method == "POST" {
		reject(rw, 503, "主机存档暂停，请稍后重试")
		return
	}
	if r.URL.Path == "/api/join" {
		s.join(rw, r)
		return
	}
	id := s.seat(r)
	if id < 0 {
		reject(rw, 401, "请输入席位码")
		return
	}
	if r.URL.Path == "/api/map" {
		jsonResponse(rw, 200, map[string]any{"Ground": ground, "Catalog": catalog, "Strength": strength})
		return
	}
	if r.URL.Path == "/api/state" {
		jsonResponse(rw, 200, s.view(id))
		return
	}
	var action Action
	if json.NewDecoder(r.Body).Decode(&action) != nil {
		reject(rw, 400, "命令格式错误")
		return
	}
	p := &s.w.Players[id]
	if action.Seq != p.Seq+1 {
		jsonResponse(rw, 409, map[string]any{"error": "进度有变化，已同步，请重新操作", "state": s.view(id)})
		return
	}
	msg, err := s.w.command(p, action)
	if err != nil {
		reject(rw, 422, err.Error())
		return
	}
	p.Seq++
	if !s.commit(rw) {
		return
	}
	jsonResponse(rw, 200, map[string]any{"message": msg, "state": s.view(id)})
}

var upgrade = websocket.Upgrader{CheckOrigin: sameOrigin, EnableCompression: true}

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
	defer c.Close()
	s.mu.Lock()
	s.online[id]++
	s.rev++
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.online[id]--; s.rev++; s.mu.Unlock() }()
	c.SetReadLimit(1024)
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
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			s.mu.Lock()
			animate := false
			for i := range s.w.Players {
				if len(s.w.Players[i].Route) > 0 {
					animate = true
				}
			}
			if s.rev == last || (!animate && time.Since(sent) < 750*time.Millisecond) {
				s.mu.Unlock()
				continue
			}
			data, err := json.Marshal(s.view(id))
			last = s.rev
			s.mu.Unlock()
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
	for _, route := range []string{"GET /api/map", "GET /api/state", "POST /api/join", "POST /api/command"} {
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
