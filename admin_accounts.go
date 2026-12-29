package main

import (
	"strings"
	"time"
)

// Keep credential material, browser identifiers and private game state out of
// the console, even if new fields are added to the stored account later.
type adminRow struct {
	Seat                              int
	Username, Commander               string
	Online, Pending, Disabled, Legacy bool
	Sessions                          int
	LastLogin                         int64
	Revision                          uint64
}

type adminList struct {
	Accounts [maxPlayers]adminRow
	Closed   bool
}

func (s *server) accountList() reply {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.accountListLocked()
}

func (s *server) accountListLocked() reply {
	now := time.Now().Unix()
	list := adminList{Closed: s.w.RegistrationClosed}
	for i, a := range s.w.Accounts {
		row := adminRow{Seat: i + 1, Username: a.Username, Commander: s.w.Players[i].Name, Pending: a.Pending, Disabled: a.Disabled, Legacy: a.Legacy != "", LastLogin: a.LastLogin, Revision: a.Revision}
		for _, b := range a.Browsers {
			if b.Expires > now {
				row.Sessions++
			}
		}
		row.Online = row.Sessions > 0 && s.online(i)
		list.Accounts[i] = row
	}
	return answer(200, list)
}

func (a *account) replaceCredentials(next account) {
	next.Pending, next.Disabled, next.LastLogin = a.Pending, a.Disabled, a.LastLogin
	next.Revision = a.Revision + 1
	*a = next
}

func (s *server) manageAccount(req adminRequest) reply {
	// Compute new password hashes without stalling the game or other players.
	name := strings.TrimSpace(req.Username)
	var next account
	switch req.Action {
	case "create", "bind", "reset":
		c := credentials{name, req.Password}
		if err := c.validate(); err != nil {
			return failure(400, err.Error())
		}
		next = newAccount(c)
	case "rename":
		if !validUsername(name) {
			return failure(400, "用户名需为 2 至 20 个字符，可用汉字、字母、数字、下划线和短横线")
		}
	case "enable", "disable", "revoke", "registration":
	default:
		return failure(400, "未知账号操作")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping() || s.failed {
		return failure(503, "主机暂时无法保存，请稍后重试")
	}
	w := s.w
	if req.Action == "registration" {
		if req.Closed == nil {
			return failure(400, "请指定注册状态")
		}
		w.RegistrationClosed = *req.Closed
	} else {
		if !between(req.Seat, 1, len(w.Accounts)) || req.Revision == nil {
			return failure(400, "请选择要管理的账号")
		}
		id := req.Seat - 1
		a := &w.Accounts[id]
		if a.Revision != *req.Revision {
			return failure(409, "账号已变动，请刷新列表后重试")
		}
		if req.Action == "create" || req.Action == "bind" || req.Action == "rename" {
			if other := w.lookup(name); other >= 0 && other != id {
				return failure(409, "用户名已被使用")
			}
		}
		switch req.Action {
		case "create", "bind":
			if w.reserved(id) && req.Action == "create" || a.Legacy == "" && req.Action == "bind" {
				return failure(409, "位置已变动，请刷新列表后重试")
			}
			a.replaceCredentials(next)
			a.Pending = req.Action == "create"
		default:
			if a.Username == "" {
				return failure(409, "此位置尚未绑定账号")
			}
			switch req.Action {
			case "reset":
				if name != a.Username {
					return failure(409, "用户名已变动，请刷新列表后重试")
				}
				a.replaceCredentials(next)
			case "rename", "enable", "disable", "revoke":
				switch req.Action {
				case "rename":
					if name == a.Username {
						return failure(400, "请输入新的用户名")
					}
					a.Username = name
				case "enable", "disable":
					a.Disabled = req.Action == "disable"
				}
				a.Browsers = nil
				a.Revision++
			}
		}
		if w.claimed(id) {
			w.Market.occupy(id, time.Now().UnixMilli())
		}
		s.seen[id] = time.Time{}
	}
	if !s.commit() {
		return failure(500, "更改未保存，请检查主机存储")
	}
	return s.accountListLocked()
}
