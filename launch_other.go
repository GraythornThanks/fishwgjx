//go:build !windows

package main

import "syscall"

const (
	portInUse      = syscall.EADDRINUSE
	diskFull       = syscall.ENOSPC
	writeProtected = syscall.EROFS
)

func holdLaunchError() {}
