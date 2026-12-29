package main

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"
)

// Offline recovery requires control of the host and a private terminal. Passwords
// never appear in command-line arguments, the startup banner or the service log.
func (o hostOptions) resetAccount() error {
	w, _, err := inspectFile(o.path)
	if err != nil {
		return err
	}
	id := o.setAccount - 1
	if !w.reserved(id) {
		return errors.New("该位置尚未注册，请在网页上注册新账号")
	}
	if other := w.lookup(o.username); other >= 0 && other != id {
		return errors.New("用户名已被使用")
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return errors.New("请在交互式终端中设置密码")
	}
	fmt.Printf("为 %d 号位置「%s」设置账号 %s，原登录将失效。\n新密码：", o.setAccount, w.Players[id].Name, o.username)
	first, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return err
	}
	c := credentials{o.username, string(first)}
	if err := c.validate(); err != nil {
		return err
	}
	fmt.Print("确认新密码：")
	second, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return err
	}
	if string(second) != c.Password {
		return errors.New("两次密码不一致，未修改账号")
	}
	s, err := openServer(o.path, 0)
	if err != nil {
		return err
	}
	defer s.db.Close()
	if !s.w.reserved(id) || (s.w.lookup(c.Username) >= 0 && s.w.lookup(c.Username) != id) {
		return errors.New("位置或账号已变动，请重新确认")
	}
	a := &s.w.Accounts[id]
	a.replaceCredentials(newAccount(c))
	if err := s.save(); err != nil {
		return err
	}
	fmt.Println("账号已更新，请正常开服。")
	return nil
}
