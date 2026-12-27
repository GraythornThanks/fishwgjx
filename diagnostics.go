package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Diagnose never starts the simulation or prints invite codes. Keep checking
// independent prerequisites so one failed port does not hide a damaged save.
func (opts hostOptions) diagnose(out io.Writer) error {
	fmt.Fprintln(out, buildLabel())
	fmt.Fprintln(out, "✓ 内嵌网页可用")
	var problems []error
	if ln, err := listenHost(opts.addr); err != nil {
		problems = append(problems, err)
	} else {
		addr := ln.Addr().String()
		_ = ln.Close()
		fmt.Fprintf(out, "✓ 本机可监听 %s\n", addr)
	}
	if _, err := os.Stat(opts.path); os.IsNotExist(err) {
		fmt.Fprintln(out, "· 尚无存档，首次启动将创建", opts.path)
	} else if err != nil {
		problems = append(problems, storageError(opts.path, err))
	} else if summary, err := inspectSummary(opts.path); err != nil {
		problems = append(problems, err)
	} else if f, err := os.OpenFile(opts.path, os.O_RDWR, 0); err != nil {
		problems = append(problems, directoryError(opts.path, err))
	} else {
		_ = f.Close()
		fmt.Fprintln(out, "✓", summary)
	}
	if err := probeStorage(opts.path); err != nil {
		problems = append(problems, err)
	} else {
		fmt.Fprintln(out, "✓ 临时存档写入、备份与读回通过")
	}
	if len(problems) > 0 {
		return errors.Join(problems...)
	}
	fmt.Fprintln(out, "自检通过。尚未开服，其他电脑的网络连通性需开服后验证。")
	return nil
}

// Probe the closest existing parent. Never create the user's actual data or
// backup directories, even when diagnosing a fresh install.
func probeDir(dir string) (string, error) {
	parent, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		info, err := os.Stat(parent)
		if err == nil {
			if !info.IsDir() {
				return "", fmt.Errorf("%s 是文件，无法用作目录", parent)
			}
			return os.MkdirTemp(parent, ".wgjx-check-")
		}
		next := filepath.Dir(parent)
		if !os.IsNotExist(err) || next == parent {
			return "", err
		}
		parent = next
	}
}

func probeStorage(path string) (err error) {
	base, err := probeDir(filepath.Dir(path))
	if err != nil {
		return directoryError(path, err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(base)) }()
	dest := filepath.Join(filepath.Dir(path), "backups", filepath.Base(path))
	backup, err := probeDir(dest)
	if err != nil {
		return fmt.Errorf("备份目录 %s 不可用。%w", dest, err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(backup)) }()
	s, err := openServer(filepath.Join(base, "test.db"), 1)
	if err != nil {
		return directoryError(path, err)
	}
	defer func() { err = errors.Join(err, s.db.Close()) }()
	// The database and backups can be on different volumes. Use both
	// destinations while exercising the real VACUUM and decode checks.
	s.path = filepath.Join(backup, "test.db")
	if err := s.backup("probe.db", s.saved); err != nil {
		return fmt.Errorf("备份写入或校验失败，请检查 %s 的可用空间与权限。%w", dest, err)
	}
	return nil
}
