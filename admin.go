package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// The optional admin listener is independent of the game listener. Neither
// player cookies nor headers sent to the LAN port can grant administrator access.
type adminConsole struct {
	s        *server
	listener net.Listener
	file     string
	mu       sync.Mutex // serialize admin requests, never hold the world lock during hashing
	password adminPassword
	sessions []browserSession
	attempts authAttempts
}

type adminPassword struct {
	Salt, Hash []byte
}

func openAdmin(s *server, addr string) (*adminConsole, error) {
	a := &adminConsole{s: s, file: s.path + ".admin.json"}
	data, err := os.ReadFile(a.file)
	if err == nil {
		if json.Unmarshal(data, &a.password) != nil || len(a.password.Salt) != 16 || len(a.password.Hash) != 32 {
			return nil, errors.New("管理密码文件无效，拒绝重新初始化")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if addr == "socket" {
		// Only clean a stale socket next to the exclusively locked database.
		path := s.path + ".admin.sock"
		if fi, err := os.Lstat(path); err == nil {
			if fi.Mode()&os.ModeSocket == 0 {
				return nil, errors.New("管理套接字路径已被其他文件占用")
			}
			c, err := net.DialTimeout("unix", path, time.Second)
			if err == nil {
				c.Close()
				return nil, errors.New("管理套接字已在使用")
			}
			if !errors.Is(err, syscall.ECONNREFUSED) {
				return nil, err
			}
			if err = os.Remove(path); err != nil {
				return nil, err
			}
		}
		a.listener, err = net.Listen("unix", path)
		if err == nil {
			if err = os.Chmod(path, 0600); err != nil {
				a.listener.Close()
			}
		}
	} else {
		host, _, e := net.SplitHostPort(addr)
		if e != nil || !net.ParseIP(host).IsLoopback() {
			return nil, errors.New("管理端口只允许监听回环 IP")
		}
		a.listener, err = net.Listen("tcp", addr)
	}
	if err != nil {
		return nil, err
	}
	return a, nil
}

// Store administrator credentials separately so restoring an old world cannot
// restore an old administrative password. Sessions only exist in memory.
func (a *adminConsole) savePassword(password string) error {
	c := newAccount(credentials{Password: password})
	next := adminPassword{Salt: c.Salt, Hash: c.Hash}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(a.file), ".admin-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), a.file); err != nil {
		return err
	}
	a.password = next
	a.sessions = nil
	return nil
}

func (a *adminConsole) routes(static http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", http.RedirectHandler("/admin", http.StatusFound))
	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/"
		static.ServeHTTP(w, r)
	})
	mux.Handle("GET /assets/", static)
	mux.Handle("GET /mark.svg", static)
	mux.HandleFunc("GET /api/admin/session", a.api)
	mux.HandleFunc("GET /api/admin/accounts", a.api)
	for _, path := range []string{"setup", "login", "logout", "password", "accounts"} {
		mux.HandleFunc("POST /api/admin/"+path, a.api)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "localhost" && !net.ParseIP(host).IsLoopback() {
			reject(w, 403, "请通过本机管理入口访问")
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		mux.ServeHTTP(w, r)
	})
}

type adminRequest struct {
	Action, Username, Password, Current string
	Seat                                int
	Revision                            *uint64
	Closed                              *bool
}

func (a *adminConsole) api(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-WGJX-Admin") != "1" || !sameOrigin(r) || (r.Method == "POST" && r.Header.Get("Origin") != "http://"+r.Host) {
		reject(w, 403, "请从管理页提交")
		return
	}
	var req adminRequest
	if r.Method == "POST" {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
		if err != nil || strings.TrimSpace(strings.SplitN(r.Header.Get("Content-Type"), ";", 2)[0]) != "application/json" || json.Unmarshal(data, &req) != nil {
			reject(w, 400, "需要有效的 JSON 请求")
			return
		}
	}
	out := a.handle(r, req)
	writeReply(w, out)
}

const administrator = "admin"
const adminCookieName = "wgjx_admin"
const adminLifetime = 3600

func adminCookie(token string, age int) *http.Cookie {
	return &http.Cookie{Name: adminCookieName, Path: "/api/admin/", Value: token, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: age}
}

func (a *adminConsole) handle(r *http.Request, req adminRequest) reply {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.s.stopping() || r.Context().Err() != nil {
		return failure(503, "主机正在关闭")
	}
	now := time.Now()
	a.sessions = slices.DeleteFunc(a.sessions, func(b browserSession) bool { return b.Expires <= now.Unix() })
	var key string
	if cookie, err := r.Cookie(adminCookieName); err == nil {
		key = digest(cookie.Value)
	}
	valid := slices.ContainsFunc(a.sessions, func(b browserSession) bool { return b.Digest == key })
	configured := len(a.password.Hash) > 0
	switch r.URL.Path {
	case "/api/admin/session":
		return answer(200, map[string]bool{"configured": configured, "authenticated": valid})
	case "/api/admin/logout":
		a.sessions = slices.DeleteFunc(a.sessions, func(b browserSession) bool { return b.Digest == key })
		out := answer(200, map[string]bool{"ok": true})
		out.cookie = adminCookie("", -1)
		return out
	case "/api/admin/accounts":
		if !valid {
			return failure(401, "请先登录管理员账号")
		}
		if r.Method == "GET" {
			return a.s.accountList()
		}
		return a.s.manageAccount(req)
	case "/api/admin/password":
		if !valid {
			return failure(401, "请先登录管理员账号")
		}
	case "/api/admin/setup":
		if configured {
			return failure(409, "管理密码已设置，请重新登录")
		}
	case "/api/admin/login":
		if !configured {
			return failure(409, "请先设置管理密码")
		}
	default:
		return failure(404, "没有此操作")
	}
	if configured {
		if !now.Before(a.attempts.until) {
			a.attempts = authAttempts{until: now.Add(time.Minute)}
		}
		if a.attempts.count >= 6 {
			return failure(429, "尝试次数过多，请一分钟后重试")
		}
		check := req.Password
		if r.URL.Path == "/api/admin/password" {
			check = req.Current
		}
		if subtle.ConstantTimeCompare(passwordHash(check, a.password.Salt), a.password.Hash) != 1 || r.URL.Path == "/api/admin/login" && req.Username != administrator {
			a.attempts.count++
			return failure(401, "管理员账号或密码错误")
		}
		a.attempts = authAttempts{}
	}
	if r.URL.Path != "/api/admin/login" {
		if !between(utf8.RuneCountInString(req.Password), 12, 128) || strings.TrimSpace(req.Password) == "" {
			return failure(400, "管理密码需为 12 至 128 个字符，不能全为空格")
		}
		if err := a.savePassword(req.Password); err != nil {
			return failure(500, "管理密码未保存，请检查主机文件权限")
		}
	}
	token := randomCode(32)
	if len(a.sessions) >= 4 {
		a.sessions = a.sessions[1:]
	}
	a.sessions = append(a.sessions, browserSession{digest(token), now.Unix() + adminLifetime})
	out := answer(200, map[string]bool{"authenticated": true})
	out.cookie = adminCookie(token, adminLifetime)
	return out
}
