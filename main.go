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
	speed := flag.Int("speed", 30, "时间倍率（1 至 120）")
	flag.Parse()
	if !between(*speed, 1, 120) {
		log.Fatal("倍率应在 1 至 120 之间")
	}
	if err := os.MkdirAll(filepath.Dir(*path), 0700); err != nil {
		log.Fatal(err)
	}
	site, err := fs.Sub(assets, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	if _, err := fs.Stat(site, "index.html"); err != nil {
		log.Fatal("请先构建客户端 pnpm --dir web run build")
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	s, err := openServer(*path, *speed)
	if err != nil {
		log.Fatal(err)
	}
	defer s.db.Close()
	s.show(ln.Addr().String(), *path)
	h := &http.Server{Handler: s.routes(http.FileServer(http.FS(site))), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second}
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
	s.tick()
	if err := s.save(); err != nil {
		log.Print(err)
	}
}
