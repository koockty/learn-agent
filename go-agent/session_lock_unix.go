//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd || illumos

package main

import (
	"fmt"
	"os"
	"syscall"
)

func openSessionLock(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, fmt.Errorf("session may already be open: %w", err)
	}
	return file, nil
}
