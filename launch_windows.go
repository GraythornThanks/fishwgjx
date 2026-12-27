package main

import (
	"bufio"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	portInUse      = windows.WSAEADDRINUSE
	diskFull       = windows.ERROR_DISK_FULL
	writeProtected = windows.ERROR_WRITE_PROTECT
)

// Only pause when the Explorer launch would close the sole console.
// Terminals, redirected streams and scripted invocations must never block.
func holdLaunchError() {
	var mode uint32
	for _, f := range []*os.File{os.Stdin, os.Stdout, os.Stderr} {
		if len(os.Args) != 1 || windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) != nil {
			return
		}
	}
	list := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleProcessList")
	if list.Find() != nil {
		return
	}
	var pids [2]uint32
	n, _, _ := list.Call(uintptr(unsafe.Pointer(&pids[0])), uintptr(len(pids)))
	if n == 1 && pids[0] == uint32(os.Getpid()) {
		fmt.Fprintln(os.Stderr, "按回车键关闭此窗口。")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
}
