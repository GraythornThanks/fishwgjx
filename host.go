package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
)

type hostOptions struct {
	path, addr, restore, username, admin string
	setAccount, speed                    int
	version, check, doctor               bool
}

func parseHost(exe string, args []string, stderr io.Writer) (hostOptions, error) {
	var opts hostOptions
	flags := flag.NewFlagSet(filepath.Base(exe), flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&opts.addr, "addr", ":17840", "监听地址")
	flags.StringVar(&opts.admin, "admin", "", "独立管理页，指定 socket 或 127.0.0.1:端口，默认关闭")
	flags.StringVar(&opts.path, "db", filepath.Join(filepath.Dir(exe), "data", "world.db"), "SQLite 存档位置")
	speed := flags.Int("speed", defaultSpeed, "世界倍率（1 至 120，已有存档默认沿用上次倍率）")
	flags.BoolVar(&opts.doctor, "doctor", false, "开服前自检网页、端口、存档、写入与备份，检查后退出")
	flags.BoolVar(&opts.version, "version", false, "显示主机程序和存档版本后退出")
	flags.BoolVar(&opts.check, "check", false, "只读检查 -db 指定的存档后退出")
	flags.StringVar(&opts.restore, "restore-from", "", "从备份恢复到 -db 指定的新文件并打开")
	flags.Bool("require-code", false, "兼容旧启动脚本，所有玩家均需注册或登录")
	flags.IntVar(&opts.setAccount, "set-account", 0, "停服后为已有角色设置账号和新密码（1 至 4），完成后退出")
	flags.StringVar(&opts.username, "username", "", "与 -set-account 一同指定登录用户名")
	if err := flags.Parse(args); err != nil {
		return opts, err
	}
	if flags.NArg() != 0 {
		return opts, errors.New("无法识别额外参数。请用 -db 指定存档，或用 -help 查看所有选项")
	}
	if opts.version && flags.NFlag() != 1 {
		return opts, errors.New("请单独使用 -version")
	}
	if !between(*speed, 1, maxSpeed) {
		return opts, fmt.Errorf("倍率应在 1 至 %d 之间", maxSpeed)
	}
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "speed" {
			opts.speed = *speed
		}
	})
	if !between(opts.setAccount, 0, 4) {
		return opts, errors.New("请指定 1 至 4 号席位")
	}
	opts.username = strings.TrimSpace(opts.username)
	if (opts.setAccount != 0) != (opts.username != "") || opts.setAccount != 0 && (opts.restore != "" || opts.speed != 0 || !validUsername(opts.username)) {
		return opts, errors.New("请将 -set-account 与有效的 -username 配合使用，不可同时恢复或改速")
	}
	if opts.check && opts.doctor || (opts.check || opts.doctor) && (opts.restore != "" || opts.setAccount != 0) {
		return opts, errors.New("自检、存档检查与会修改存档的操作请分开执行")
	}
	if strings.TrimSpace(opts.path) == "" || opts.path == ":memory:" {
		return opts, errors.New("请用 -db 指定可保存到磁盘的文件名")
	}
	if !opts.check && !opts.version && strings.TrimSpace(opts.addr) == "" {
		return opts, errors.New("请用 -addr 指定主机监听地址")
	}
	return opts, nil
}

func buildLabel() string {
	revision := "本地开发版"
	if b, ok := debug.ReadBuildInfo(); ok {
		modified := false
		for _, s := range b.Settings {
			switch s.Key {
			case "vcs.revision":
				revision = s.Value[:min(12, len(s.Value))]
			case "vcs.modified":
				modified = s.Value == "true"
			}
		}
		if modified {
			revision += "+本地改动"
		}
	}
	return fmt.Sprintf("星野前哨 · %s · %s/%s · 存档 v%d", revision, runtime.GOOS, runtime.GOARCH, saveVersion)
}

func listenHost(addr string) (net.Listener, error) {
	ln, err := net.Listen("tcp", addr)
	if err == nil {
		return ln, nil
	}
	if errors.Is(err, portInUse) {
		return nil, fmt.Errorf("端口已占用（%s）。如已开服，请保留原窗口。要另开世界，请同时用 -addr 和 -db 指定不同的端口与存档。%w", addr, err)
	}
	return nil, fmt.Errorf("无法监听 %s，请检查本机网卡地址、端口和权限。%w", addr, err)
}

func directoryError(path string, err error) error {
	return fmt.Errorf("无法使用存档目录 %s。请将程序与完整的 data 目录一起放到可写位置。%w", filepath.Dir(path), err)
}
func storageError(path string, err error) error {
	if errors.Is(err, os.ErrPermission) || errors.Is(err, diskFull) || errors.Is(err, writeProtected) {
		return directoryError(path, err)
	}
	return fmt.Errorf("无法打开存档 %s，请先关闭占用该档的主机并保留原文件，可用 -check 检查独立备份。%w", path, err)
}

func inspectSummary(path string) (string, error) {
	w, version, err := inspectFile(path)
	if err != nil {
		return "", storageError(path, err)
	}
	speed := fmt.Sprintf("上次 %d 倍速", w.Speed)
	if version < 26 {
		speed = "旧档未记录倍率，升级时请用 -speed 指定原倍率"
	}
	return fmt.Sprintf("存档检查通过 · 版本 %d · 第 %d 天 · 世界等级 %d · %s", version, w.Time/Day+1, w.Level, speed), nil
}
