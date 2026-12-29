package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

// Receipts are stored with the mutation. A retry can return the original
// result and a current view even if other orders have since finished.
type Receipt struct {
	Order   Action
	Message string
}

const receiptCount = 16

type apiRequest struct {
	Action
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
		return reply{status: 500, data: []byte(`{"error":"无法生成世界状态"}`)}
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
		if err != nil || json.Unmarshal(b, &req) != nil || len(req.Request) > 64 {
			reject(rw, 400, "命令格式错误")
			return
		}
	}
	// Neither a slow request body nor a slow response reader can stall the
	// world's clock or the other three players. Snapshot bytes are immutable.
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
	if r.URL.Path == "/api/outlook" {
		return s.outlook(r, req.Action)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping() {
		return failure(503, "主机正在关闭，请稍后重连")
	}
	s.tick()
	if s.failed && r.Method == "POST" {
		return failure(503, "主机暂时无法保存，请稍后重试")
	}
	switch r.URL.Path {
	case "/api/session":
		return s.sessionInfo(r)
	case "/api/logout":
		return s.logout(r)
	}
	id := s.seat(r)
	if id < 0 {
		return failure(401, "登录已失效，请重新登录")
	}
	switch r.URL.Path {
	case "/api/replay":
		n, err := strconv.Atoi(r.URL.Query().Get("id"))
		if err != nil || n < 1 {
			return failure(400, "请选择战斗记录")
		}
		if r.URL.Query().Get("seat") != strconv.Itoa(id+1) {
			return failure(401, "席位已改变，请重新登录")
		}
		film := s.w.replay(id, n)
		if film == nil {
			return failure(404, "这场战斗已不在最近八场记录内")
		}
		return answer(200, film)
	case "/api/records":
		return answer(200, s.w.records(id))
	case "/api/map":
		return answer(200, map[string]any{
			"Regions": atlas(), "Ground": ground, "Catalog": catalog, "Strength": strength,
			"Ranges": map[string]int{"home": homeRadius, "outpost": outpostRadius, "radar": radarRadius, "tower": towerRadius},
		})
	case "/api/state":
		return answer(200, s.view(id))
	case "/api/preview":
		return answer(200, s.w.preview(id, req.Action))
	case "/api/command":
		return s.issue(id, req.Action)
	default:
		return failure(404, "接口不存在")
	}
}

func (s *server) commit() bool {
	if err := s.save(); err != nil {
		s.pauseWrites(err)
		return false
	}
	s.rev++
	return true
}

func (s *server) issue(id int, a Action) reply {
	p := &s.w.Players[id]
	if a.Seat != 0 && a.Seat != id+1 {
		return failure(401, "席位已改变，请重新登录")
	}
	receipts := s.w.Receipts[id]
	if a.Request != "" {
		for j := len(receipts) - 1; j >= 0; j-- {
			previous := receipts[j]
			if previous.Order.Request != a.Request {
				continue
			}
			if previous.Order != a {
				return answer(409, map[string]any{"error": "请求编号已使用，请重新确认", "state": s.view(id)})
			}
			return answer(200, map[string]any{"message": previous.Message, "replayed": true, "state": s.view(id)})
		}
	}
	if a.Seq != p.Seq+1 {
		return answer(409, map[string]any{"error": "进度有变化，已同步，请重新操作", "state": s.view(id)})
	}
	msg, err := s.w.command(p, a)
	if err != nil {
		return failure(422, err.Error())
	}
	p.Seq++
	if a.Request != "" {
		receipts = append(receipts, Receipt{Order: a, Message: msg})
		s.w.Receipts[id] = receipts[max(0, len(receipts)-receiptCount):]
	}
	if !s.commit() {
		return failure(500, "本次操作未保存，请检查主机磁盘")
	}
	return answer(200, map[string]any{"message": msg, "state": s.view(id)})
}
