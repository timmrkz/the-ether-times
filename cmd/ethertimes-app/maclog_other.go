//go:build !darwin

package main

import (
	"context"
	"io"
	"time"
)

// showMacLog has nothing to show away from macOS.
func showMacLog(context.Context, time.Time, time.Time, func(io.Reader) error) (string, error) {
	return "", errNoMacLog
}
