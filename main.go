package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

//go:embed all:web/dist
var assets embed.FS

func main() {
	if err := launch(); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		log.Println(err)
		holdLaunchError()
		os.Exit(1)
	}
}

func launch() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	opts, err := parseHost(exe, os.Args[1:], os.Stderr)
	if err != nil {
		return err
	}
	if opts.version {
		fmt.Println(buildLabel())
		return nil
	}
	if opts.check {
		message, err := inspectSummary(opts.path)
		if err == nil {
			fmt.Println(message)
		}
		return err
	}
	if opts.setAccount != 0 {
		return opts.resetAccount()
	}
	site, err := fs.Sub(assets, "web/dist")
	if err != nil {
		return err
	}
	static, err := staticSite(site)
	if err != nil {
		return fmt.Errorf("内嵌网页不可用，请重新构建或更换完整的主机程序。%w", err)
	}
	if opts.doctor {
		return opts.diagnose(os.Stdout)
	}
	// Reserve the port before creating or changing any save.
	ln, err := listenHost(opts.addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	if err := os.MkdirAll(filepath.Dir(opts.path), 0700); err != nil {
		return directoryError(opts.path, err)
	}
	if opts.restore != "" {
		if err := restoreFile(opts.restore, opts.path, opts.speed); err != nil {
			return err
		}
		log.Println("存档已恢复至新文件，原有玩家请使用账号重新登录")
	}
	s, err := openServer(opts.path, opts.speed)
	if err != nil {
		return storageError(opts.path, err)
	}
	defer s.db.Close()
	if opts.admin != "" {
		s.admin, err = openAdmin(s, opts.admin)
		if err != nil {
			return fmt.Errorf("管理入口启动失败: %w", err)
		}
		defer s.admin.listener.Close()
		fmt.Printf("管理入口  %s  /admin\n", s.admin.listener.Addr())
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	s.show(ln.Addr().String(), opts.path)
	return s.serve(ctx, ln, static)
}

func (s *server) serve(parent context.Context, ln net.Listener, static http.Handler) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	s.stop = ctx.Done()
	// Only the private listener is wired to the administration handlers.
	type endpoint struct {
		ln   net.Listener
		http *http.Server
	}
	endpoints := []endpoint{{ln, &http.Server{Handler: s.routes(static)}}}
	if s.admin != nil {
		endpoints = append(endpoints, endpoint{s.admin.listener, &http.Server{Handler: s.admin.routes(static)}})
	}
	simDone := make(chan struct{})
	go func() { defer close(simDone); s.run(ctx.Done()) }()
	served := make(chan error, len(endpoints))
	for _, ep := range endpoints {
		h := ep.http
		h.ReadHeaderTimeout, h.ReadTimeout, h.WriteTimeout = 5*time.Second, 10*time.Second, 15*time.Second
		go func() {
			err := h.Serve(ep.ln)
			if errors.Is(err, http.ErrServerClosed) {
				err = nil
			}
			served <- err
			cancel()
		}()
	}
	<-ctx.Done()
	shutdown, stop := context.WithTimeout(context.Background(), 4*time.Second)
	defer stop()
	var shutdownErr error
	for _, ep := range endpoints {
		if err := ep.http.Shutdown(shutdown); err != nil {
			_ = ep.http.Close()
			shutdownErr = errors.Join(shutdownErr, err)
		}
		shutdownErr = errors.Join(shutdownErr, <-served)
	}
	<-simDone
	// HTTP shutdown excludes upgraded sockets. saveAndStop takes the same
	// lock as socket registration, and no new socket can join after stop.
	saveErr := s.saveAndStop()
	s.sockets.Wait()
	return errors.Join(shutdownErr, saveErr)
}

// Stop accepting mutations before the last snapshot. Neither a hanging
// HTTP body nor a hijacked websocket may move the clock after this point.
func (s *server) stopping() bool {
	select {
	case <-s.stop:
		return true
	default:
		return false
	}
}

func (s *server) saveAndStop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		return errors.New("写入暂停期间关闭了主机。已保留上一次成功保存的进度，请检查磁盘空间和目录权限")
	}
	s.tick()
	for i := range s.w.Players {
		s.w.leave(i)
	}
	if err := s.save(); err != nil {
		return fmt.Errorf("关闭前存档写入失败，请保留数据目录并检查可用空间。%w", err)
	}
	return nil
}
