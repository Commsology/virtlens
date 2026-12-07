package main

import "syscall"

func dumpable() int64 {
	d, _, _ := syscall.Syscall(syscall.SYS_PRCTL, 3, 0, 0)
	return int64(d)
}
