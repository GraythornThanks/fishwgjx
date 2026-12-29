package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Accounts live alongside the simulation, never in Player or a public view.
// Signing out ends one browser session, not the commander's ownership.
type account struct {
	Username          string
	Salt, Hash        []byte
	Browsers          []browserSession
	Disabled, Pending bool
	LastLogin         int64
	Revision          uint64
	// Only a pre-v28 browser may bind this reserved commander, once.
	Legacy string `json:",omitempty"`
}

type browserSession struct {
	Digest  string
	Expires int64
}

type credentials struct {
	Username, Password string
}

const (
	maxBrowsers    = 8
	sessionSeconds = 30 * 86400
)

// A pre-created account reserves a slot but does not participate in the
// simulation or start the clock until its owner logs in for the first time.
func (w *World) claimed(id int) bool {
	return w.reserved(id) && !w.Accounts[id].Pending
}

func (w *World) reserved(id int) bool {
	a := &w.Accounts[id]
	return a.Username != "" || a.Legacy != ""
}

func (w *World) lookup(name string) int {
	for i, a := range w.Accounts {
		if name != "" && strings.EqualFold(name, a.Username) {
			return i
		}
	}
	return -1
}

func validUsername(name string) bool {
	if !between(utf8.RuneCountInString(name), 2, 20) {
		return false
	}
	for _, ch := range name {
		if !unicode.IsLetter(ch) && !unicode.IsDigit(ch) && ch != '_' && ch != '-' {
			return false
		}
	}
	return true
}

func (c credentials) validate() error {
	if !validUsername(c.Username) {
		return errors.New("用户名需为 2 至 20 个字符，可用汉字、字母、数字、下划线和短横线")
	}
	if !between(utf8.RuneCountInString(c.Password), 8, 128) || strings.TrimSpace(c.Password) == "" {
		return errors.New("密码需为 8 至 128 个字符，不能全为空格")
	}
	return nil
}

func (w *World) checkAccounts() error {
	seen := map[string]bool{}
	for i, a := range w.Accounts {
		if a.Username == "" {
			if a.Disabled || a.Pending || a.LastLogin != 0 || len(a.Salt)+len(a.Hash)+len(a.Browsers) != 0 || a.Legacy != "" && (len(a.Legacy) != 64 || seen[a.Legacy]) {
				return errors.New("未绑定角色的账号信息异常")
			}
			seen[a.Legacy] = true
			continue
		}
		if a.LastLogin < 0 || (a.Disabled || a.Pending) && len(a.Browsers) != 0 || a.Pending && a.LastLogin != 0 {
			return errors.New("账号登录状态异常")
		}
		if !validUsername(a.Username) || w.lookup(a.Username) != i || len(a.Salt) != 16 || len(a.Hash) != 32 || a.Legacy != "" || len(a.Browsers) > maxBrowsers {
			return errors.New("账号信息异常")
		}
		for _, b := range a.Browsers {
			if b.Expires <= 0 || len(b.Digest) != 64 || seen[b.Digest] {
				return errors.New("账号会话异常")
			}
			seen[b.Digest] = true
		}
	}
	return nil
}

// v28 password format: Argon2id, 19 MiB, two passes and one lane.
func passwordHash(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
}

func newAccount(c credentials) account {
	salt := make([]byte, 16)
	rand.Read(salt)
	return account{Username: c.Username, Salt: salt, Hash: passwordHash(c.Password, salt)}
}

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func browserDigest(r *http.Request) string {
	if c, err := r.Cookie("wgjx"); err == nil && c.Value != "" {
		return digest(c.Value)
	}
	return ""
}

func (s *server) seat(r *http.Request) int {
	key := browserDigest(r)
	if key != "" {
		now := time.Now().Unix()
		for i, a := range s.w.Accounts {
			if a.Disabled || a.Pending {
				continue
			}
			for _, b := range a.Browsers {
				if b.Digest == key && b.Expires > now {
					return i
				}
			}
		}
	}
	return -1
}

func (w *World) legacySeat(key string) int {
	for i, a := range w.Accounts {
		if key != "" && key == a.Legacy {
			return i
		}
	}
	return -1
}

func (s *server) sessionInfo(r *http.Request) reply {
	name := ""
	if id := s.seat(r); id >= 0 {
		name = s.w.Accounts[id].Username
	}
	free := 0
	for i := range s.w.Accounts {
		if !s.w.reserved(i) {
			free++
		}
	}
	return answer(200, map[string]any{"username": name, "available": free, "closed": s.w.RegistrationClosed, "bind": s.w.legacySeat(browserDigest(r)) >= 0})
}

func sessionCookie(r *http.Request, token string, age int) *http.Cookie {
	return &http.Cookie{Name: "wgjx", Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: age}
}

func (s *server) logout(r *http.Request) reply {
	if id := s.seat(r); id >= 0 {
		a := &s.w.Accounts[id]
		key := browserDigest(r)
		a.Browsers = slices.DeleteFunc(a.Browsers, func(b browserSession) bool { return b.Digest == key })
		if !s.commit() {
			return failure(500, "退出未保存，请稍后重试")
		}
	}
	out := answer(200, map[string]bool{"ok": true})
	out.cookie = sessionCookie(r, "", -1)
	return out
}

// Bound both work and memory before running Argon2, without holding the world lock.
type authAttempts struct {
	until time.Time
	count int
}

func (s *server) allowAuth(host string) bool {
	now := time.Now()
	if s.attempts == nil {
		s.attempts = make(map[string]authAttempts)
	}
	for k, v := range s.attempts {
		if !now.Before(v.until) {
			delete(s.attempts, k)
		}
	}
	a, ok := s.attempts[host]
	if !ok {
		if len(s.attempts) >= 1024 {
			return false
		}
		a.until = now.Add(time.Minute)
	}
	if a.count >= 10 || s.hashing >= 4 {
		return false
	}
	a.count++
	s.attempts[host] = a
	s.hashing++
	return true
}

func (s *server) authenticate(r *http.Request, c credentials, register bool) reply {
	c.Username = strings.TrimSpace(c.Username)
	if err := c.validate(); err != nil {
		return failure(400, err.Error())
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	key := browserDigest(r)
	s.mu.Lock()
	if !s.allowAuth(host) {
		s.mu.Unlock()
		return failure(429, "请求过于频繁，请稍后再试")
	}
	id := s.w.lookup(c.Username)
	legacy := s.w.legacySeat(key)
	var saved account
	if id >= 0 {
		saved = s.w.Accounts[id]
	}
	s.mu.Unlock()

	var created account
	valid := false
	if register {
		created = newAccount(c)
	} else {
		salt := saved.Salt
		if id < 0 {
			salt = make([]byte, 16)
		}
		valid = subtle.ConstantTimeCompare(passwordHash(c.Password, salt), saved.Hash) == 1
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.hashing--
	if s.stopping() || s.failed || r.Context().Err() != nil {
		return failure(503, "主机暂时无法保存，请稍后重试")
	}
	if s.seat(r) >= 0 {
		return failure(409, "已登录，请先退出当前账号")
	}
	s.tick()
	if register {
		if s.w.lookup(c.Username) >= 0 {
			return failure(409, "用户名已被使用，请换一个或直接登录")
		}
		if s.w.RegistrationClosed && legacy < 0 {
			return failure(403, "管理员已暂停注册，已有账号可直接登录")
		}
		id = legacy
		if id >= 0 {
			if s.w.legacySeat(key) != id {
				return failure(409, "原角色已经绑定账号，请登录")
			}
		} else {
			for i := range s.w.Accounts {
				if !s.w.reserved(i) {
					id = i
					break
				}
			}
			if id < 0 {
				return failure(409, "这个世界的四个角色均已注册，请使用已有账号登录")
			}
		}
		created.Revision = s.w.Accounts[id].Revision + 1
		s.w.Accounts[id] = created
		if legacy < 0 {
			s.startPlayer(id)
		}
	} else if !valid || id < 0 || s.w.lookup(c.Username) != id || saved.Revision != s.w.Accounts[id].Revision || subtle.ConstantTimeCompare(saved.Hash, s.w.Accounts[id].Hash) != 1 {
		return failure(401, "用户名或密码错误")
	}
	a := &s.w.Accounts[id]
	if a.Disabled {
		return failure(403, "账号已停用，请联系管理员")
	}
	if a.Pending {
		a.Pending = false
		s.startPlayer(id)
	}
	delete(s.attempts, host)
	now := time.Now().Unix()
	a.LastLogin = now
	a.Browsers = slices.DeleteFunc(a.Browsers, func(b browserSession) bool { return b.Expires <= now })
	if len(a.Browsers) >= maxBrowsers {
		a.Browsers = a.Browsers[1:]
	}
	token := randomCode(32)
	a.Browsers = append(a.Browsers, browserSession{digest(token), now + sessionSeconds})
	if !s.commit() {
		return failure(500, "账号未保存，请稍后重试")
	}
	out := answer(200, s.view(id))
	out.cookie = sessionCookie(r, token, sessionSeconds)
	return out
}

func (s *server) startPlayer(id int) {
	w := s.w
	if w.LastMS == 0 {
		w.LastMS = time.Now().UnixMilli()
		for i := range w.Players {
			w.Players[i].AutoAt = max(300, 120*s.speed)
		}
	}
	p := &w.Players[id]
	p.Joined = w.Time
	p.AutoAt = w.Time + max(300, 120*s.speed)
	w.Archive.Baseline[id] = p.career()
	w.observePact()
	w.leave(id)
}
