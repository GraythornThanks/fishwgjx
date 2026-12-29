package main

import (
	crand "crypto/rand"
	"encoding/base32"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type server struct {
	admin    *adminConsole
	boot     string
	stop     <-chan struct{}
	demo     map[string]*practiceRoom
	seen     [maxPlayers]time.Time
	ready    [maxPlayers]bool
	attempts map[string]authAttempts
	hashing  int
	mu       sync.Mutex
	storage
	w     *World
	speed int
	rev   int64
}

func randomCode(n int) string {
	buf := make([]byte, n)
	if _, err := crand.Read(buf); err != nil {
		panic(err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf)
}
func (s *server) online(id int) bool {
	return time.Since(s.seen[id]) < 14*time.Second
}
func (s *server) tick() {
	if s.failed {
		return
	}
	before := s.w.Market.Floor.Rev
	if s.w.Market.advance(time.Now().UnixMilli(), s.speed, rand.IntN) {
		s.commit()
	} else if before != s.w.Market.Floor.Rev {
		s.rev++
	}
}
func (s *server) run(stop <-chan struct{}) {
	timer := time.NewTicker(500 * time.Millisecond)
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

func (s *server) routes(static http.Handler) http.Handler {
	mux := http.NewServeMux()
	for _, route := range []string{"GET /api/state", "POST /api/order", "GET /api/demo", "POST /api/demo", "GET /api/session", "POST /api/login", "POST /api/register", "POST /api/logout"} {
		mux.HandleFunc(route, s.api)
	}
	mux.HandleFunc("GET /api/health", s.health)
	mux.Handle("GET /", static)
	return mux
}

func (s *server) show(addr string, path string) {
	host, port, _ := net.SplitHostPort(addr)
	fmt.Printf("\n这次真存定期了  ·  WGJX    %d 倍速\n存档  %s\n", s.speed, path)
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
	fmt.Println("\n直接练习，或注册登录参加工厂潜行与模拟炒股。")
	fmt.Println("\n请保持此窗口开启。按 Ctrl+C 保存并关闭。")
}
