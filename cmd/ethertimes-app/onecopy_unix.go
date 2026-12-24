//go:build !windows

package main

import (
	"errors"
	"os"
	"syscall"
)

// lockFile locks f for this process until it is closed, or says
// errOpenAlready when it is locked. A program the app starts does not get
// f, so it never holds the lock past the app.
func lockFile(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return errOpenAlready
	}
	return err
}
