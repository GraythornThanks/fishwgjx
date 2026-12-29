package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
)

type apiRequest struct {
	Order
	credentials
}
type reply struct {
	status int
	data   []byte
	cookie *http.Cookie
}

func answer(status int, v any) reply {
	data, err := json.Marshal(v)
	if err != nil {
		return reply{status: 500, data: []byte(`{"error":"无法生成工厂状态"}`)}
	}
	return reply{status: status, data: data}
}
func failure(status int, msg string) reply {
	return answer(status, map[string]string{"error": msg})
}
func (s *server) api(rw http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		reject(rw, 403, "请求来源不匹配")
		return
	}
	var req apiRequest
	if r.Method == "POST" {
		if !strings.EqualFold(strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0]), "application/json") {
			reject(rw, 400, "需要 JSON 请求")
			return
		}
		b, err := io.ReadAll(http.MaxBytesReader(rw, r.Body, 4096))
		if err != nil || json.Unmarshal(b, &req) != nil {
			reject(rw, 400, "命令格式错误")
			return
		}
	}
	// Neither a slow request body nor a slow response reader can stall the
	// world's clock or the other players. Snapshot bytes are immutable.
	writeReply(rw, s.handle(r, req))
}

func writeReply(rw http.ResponseWriter, out reply) {
	if out.cookie != nil {
		http.SetCookie(rw, out.cookie)
	}
	rw.Header().Set("Content-Type", "application/json; charset=UTF-8")
	rw.Header().Set("Cache-Control", "no-store")
	rw.WriteHeader(out.status)
	rw.Write(out.data)
}

func (s *server) handle(r *http.Request, req apiRequest) reply {
	if r.URL.Path == "/api/register" || r.URL.Path == "/api/login" {
		return s.authenticate(r, req.credentials, r.URL.Path == "/api/register")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.stopping() {
		return failure(503, "主机正在关闭，请稍后重连")
	}
	if r.URL.Path == "/api/demo" {
		return s.practice(r, req.Order, now)
	}
	s.tick()
	if s.failed && r.Method == "POST" {
		return failure(503, "主机暂时无法保存，请稍后重试")
	}
	switch r.URL.Path {
	case "/api/session":
		return s.sessionInfo(r)
	case "/api/logout":
		if id := s.seat(r); id >= 0 {
			s.ready[id] = false
			s.seen[id] = time.Time{}
		}
		return s.logout(r)
	}
	id := s.seat(r)
	if id < 0 {
		return failure(401, "登录已失效，请重新登录")
	}
	for i := range s.ready {
		if s.ready[i] && !s.online(i) {
			s.rev++
			s.ready[i] = false
		}
	}
	s.seen[id] = now
	m := &s.w.Market
	if r.URL.Path == "/api/order" {
		if problem := s.execute(m, id, req.Order, false, now.UnixMilli()); problem != "" {
			return failure(409, problem)
		}
		if req.Kind == "ready" || req.Kind == "cancel" || req.Kind == "move" && time.Since(s.flushed) < 3*time.Second {
			s.rev++
		} else if !s.commit() {
			return failure(500, "委托未保存，已恢复上一笔记录")
		}
	}
	var mask int
	for i := range s.seen {
		if s.online(i) {
			mask |= 1 << i
		}
	}
	tag := fmt.Sprintf("%s-%d-%d-%d", s.boot, s.rev, id, mask)
	if r.Method == "GET" && r.URL.Query().Get("since") == tag {
		return reply{status: 204}
	}
	return answer(200, s.view(m, id, false, tag))
}

func (s *server) commit() bool {
	if err := s.save(); err != nil {
		s.pauseWrites(err)
		return false
	}
	s.rev++
	return true
}

type practiceRoom struct {
	Market Match
	Last   time.Time
}

// A guest gets an isolated, expiring practice table. No database account,
// real seat, timer goroutine or writes to the multiplayer world are needed.
func (s *server) practice(r *http.Request, o Order, now time.Time) reply {
	if s.demo == nil {
		s.demo = make(map[string]*practiceRoom)
	}
	key := ""
	if c, err := r.Cookie("practice"); err == nil {
		key = digest(c.Value)
	}
	room := s.demo[key]
	var cookie *http.Cookie
	if room == nil || now.Sub(room.Last) > 30*time.Minute {
		if r.Method != "GET" {
			return failure(409, "练习场已过期，请重新开始")
		}
		for k, v := range s.demo {
			if now.Sub(v.Last) > 30*time.Minute {
				delete(s.demo, k)
			}
		}
		if len(s.demo) >= 128 {
			return failure(503, "练习场暂时已满，请稍后再试")
		}
		token := randomCode(24)
		cookie = &http.Cookie{Name: "practice", Value: token, Path: "/api/demo", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode}
		room = &practiceRoom{Market: newMatch(1, rand.IntN)}
		s.demo[digest(token)] = room
	}
	room.Last = now
	m := &room.Market
	m.advance(now.UnixMilli(), s.speed, rand.IntN)
	if r.Method == "POST" {
		if problem := s.execute(m, 0, o, true, now.UnixMilli()); problem != "" {
			return failure(409, problem)
		}
	}
	tag := fmt.Sprintf("%d-%d-%d-%s-%d-%d", m.Number, m.Round, m.Step, m.Phase, m.Floor.Rev, m.Books[0].Seq)
	if cookie == nil && r.Method == "GET" && r.URL.Query().Get("since") == tag {
		return reply{status: 204}
	}
	out := answer(200, s.view(m, 0, true, tag))
	out.cookie = cookie
	return out
}

func (s *server) execute(m *Match, id int, o Order, practice bool, now int64) string {
	if o.Seat != id+1 || o.Number != m.Number || o.Step != m.Step || o.Round != m.Round {
		return "行情已更新，请核对最新价格"
	}
	available := m.Phase == "waiting" || m.Phase == "done"
	switch o.Kind {
	case "ready", "cancel":
		if practice || !available {
			return "本场已经开始"
		}
		s.ready[id] = o.Kind == "ready"
	case "start":
		if !available {
			return "本场已经开始"
		}
		seats := [maxPlayers]bool{true}
		if !practice {
			seats = s.ready
			for i := range seats {
				if !s.online(i) || s.w.Accounts[i].Disabled {
					seats[i] = false
				}
			}
			if !seats[id] {
				return "请先准备就绪"
			}
			s.ready = [maxPlayers]bool{}
		}
		if m.Phase == "done" {
			*m = newMatch(m.Number+1, rand.IntN)
		}
		m.begin(now, s.speed, seats)
	case "join":
		// Only the authenticated owner can take over this seat. Leave its
		// trades, cooldowns and results intact, including raids against it.
		if practice || m.Phase != "live" || !m.active(id) || m.Human[id] {
			return "当前无法接手人机"
		}
		m.Human[id] = true
	case "confirm", "reopen":
		if practice || m.Phase != "live" || !m.Human[id] {
			return "当前不能确认"
		}
		if o.Seq != m.Books[id].Seq+1 {
			return "持仓已更新，请核对后再确认"
		}
		m.Confirmed[id] = o.Kind == "confirm"
		if m.Confirmed == m.Human {
			m.Until = now
			m.advance(now, s.speed, rand.IntN)
		}
	case "skip":
		if !practice || m.Until == 0 {
			return "仅练习中可提前揭晓"
		}
		m.Until = now
		m.advance(now, s.speed, rand.IntN)
	case "move", "stop", "strike", "shop", "smoke", "pulse", "steal", "liquidate":
		first := practice && m.Phase == "waiting" && o.Kind == "move"
		if !first && (m.Phase != "live" || !m.Human[id] || m.Confirmed[id]) {
			return "当前不能行动，请检查开场与确认状态"
		}
		if message := m.act(id, o); message != "" {
			return message
		}
		if first {
			m.begin(now, s.speed, [maxPlayers]bool{true})
		}
	case "trade":
		if m.Confirmed[id] {
			return "本轮已确认，请先撤回确认"
		}
		first := practice && m.Phase == "waiting"
		if !first && (m.Phase != "live" || !m.Human[id]) {
			return "当前不能交易"
		}
		b := &m.Books[id]
		if o.Seq != b.Seq+1 || o.Asset == nil {
			return "委托已变动，请刷新后重试"
		}
		if err := b.order(m.prices(), m.Step, *o.Asset, o.Units, o.Side, o.Leverage); err != nil {
			return err.Error()
		}
		if first {
			m.begin(now, s.speed, [maxPlayers]bool{true})
		}
	default:
		return "未知操作"
	}
	return ""
}

// The public tape contains score and total equity, never account credentials,
// full rival books, trade records, or random draws for the next period.
// A nearby runner only sees the amounts eligible for their raid.
type SeatView struct {
	Active                        bool
	Name                          string
	Online, Ready, Bot, Confirmed bool
	Equity, Score                 int
}
type Desk struct {
	Floor                                  FactoryView
	Demo, Paused, Watching                 bool
	Tag, Phase, Username                   string
	Number, Round, Step, Me, Steps, Rounds int
	Duration, Remaining                    int64
	Assets                                 [assetCount]Instrument
	Signal                                 Signal
	Quotes                                 []Quote
	Seats                                  [maxPlayers]SeatView
	Wallet                                 Wallet
	Results                                []Result
}

func (s *server) view(m *Match, id int, demo bool, tag string) Desk {
	duration := m.interval()
	if demo {
		duration = practiceMS
	}
	d := Desk{Demo: demo, Paused: !demo && s.failed, Tag: tag, Phase: m.Phase, Number: m.Number, Round: m.Round, Step: m.Step, Me: id, Steps: steps, Rounds: rounds,
		Remaining: max(0, m.Until-time.Now().UnixMilli()), Duration: duration / int64(s.speed), Assets: assetsList, Signal: news[m.Signal], Quotes: m.Quotes, Results: m.Results}
	if !demo {
		d.Username = s.w.Accounts[id].Username
	}
	d.Watching = m.Phase != "waiting" && !m.Human[id]
	d.Floor = m.factoryView(id, d.Watching)
	if !d.Watching {
		d.Wallet = m.Books[id]
	}
	for i, b := range m.Books {
		seat := SeatView{Active: m.active(i), Equity: b.value(m.prices()), Score: m.Score[i]}
		if !seat.Active {
			if !demo && m.Phase == "done" {
				seat.Ready = s.ready[i] && s.online(i)
			}
			d.Seats[i] = seat
			continue
		}
		if demo {
			seat.Name = "我"
			seat.Bot = i != 0
			seat.Online = i == 0
		} else {
			seat.Name = s.w.Accounts[i].Username
			seat.Online = s.online(i)
			seat.Ready = s.ready[i] && seat.Online
			seat.Confirmed = m.Confirmed[i]
			seat.Bot = !m.Human[i]
			if m.Phase == "waiting" {
				seat.Bot = !seat.Online || !s.w.claimed(i) || s.w.Accounts[i].Disabled
			}
		}
		if seat.Bot {
			seat.Name = bots[i]
		}
		d.Seats[i] = seat
	}
	return d
}
