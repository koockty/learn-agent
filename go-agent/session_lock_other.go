//go:build !darwin && !dragonfly && !freebsd && !linux && !netbsd && !openbsd && !illumos && !windows

package main

import (
	"errors"
	"os"
)

func openSessionLock(string) (*os.File, error) {
	return nil, errors.New("persistent sessions are unavailable on this operating system")
}
