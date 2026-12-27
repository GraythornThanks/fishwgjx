package main

import (
	"context"
	"embed"
	"errors"
	"flag"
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
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	addr := flag.String("addr", ":17840", "监听地址")
	path := flag.String("db", filepath.Join(filepath.Dir(exe), "data", "world.db"), "SQLite 存档位置")
	speed := flag.Int("speed", defaultSpeed, "时间倍率（1 至 120，已有存档默认沿用上次倍率）")
	check := flag.Bool("check", false, "检查 -db 指定的存档并退出")
	restore := flag.String("restore-from", "", "从备份恢复到 -db 指定的新文件并打开")
	requireCode := flag.Bool("require-code", false, "本机首次登录也需席位码")
	renew := flag.Int("renew-seat", 0, "开服时重发指定席位的代码（1 至 4），原会话失效")
	flag.Parse()
	if !between(*renew, 0, 4) {
		log.Fatal("请指定 1 至 4 号席位")
	}
	if *check {
		if *restore != "" {
			log.Fatal("检查与恢复请分开执行")
		}
		w, version, err := inspectFile(*path)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("存档检查通过 · 版本 %d · 第 %d 天 · 世界等级 %d", version, w.Time/Day+1, w.Level)
		return
	}
	if !between(*speed, 1, maxSpeed) {
		log.Fatal("倍率应在 1 至 120 之间")
	}
	requestedSpeed := 0
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "speed" {
			requestedSpeed = *speed
		}
	})
	if err := os.MkdirAll(filepath.Dir(*path), 0700); err != nil {
		log.Fatal(err)
	}
	site, err := fs.Sub(assets, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	static, err := staticSite(site)
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	if *restore != "" {
		if err := restoreFile(*restore, *path, requestedSpeed); err != nil {
			log.Fatal(err)
		}
		log.Println("存档已恢复至新文件，原有玩家请使用席位码重新登录")
	}
	s, err := openServer(*path, requestedSpeed)
	if err != nil {
		log.Fatal(err)
	}
	defer s.db.Close()
	s.requireCode = *requireCode
	if *renew != 0 {
		if err := s.renewSeat(*renew - 1); err != nil {
			log.Fatal(err)
		}
		log.Printf("已重新生成 %d 号席位码，原码与会话已失效", *renew)
	}
	s.show(ln.Addr().String(), *path)
	h := &http.Server{Handler: s.routes(static), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go s.run(ctx.Done())
	go func() {
		if err := h.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
			cancel()
		}
	}()
	<-ctx.Done()
	shutdown, stop := context.WithTimeout(context.Background(), 4*time.Second)
	defer stop()
	h.Shutdown(shutdown)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		return
	}
	s.tick()
	if err := s.save(); err != nil {
		log.Print(err)
	}
}
