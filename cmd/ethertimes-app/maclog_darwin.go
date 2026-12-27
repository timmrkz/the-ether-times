package main

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"time"
)

// showMacLog has macOS print its log from from to to, a JSON list, into read,
// and says what it complained of. It lets only an administrator of the Mac
// see it.
func showMacLog(ctx context.Context, from, to time.Time, read func(io.Reader) error) (string, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// It takes whole seconds, in the Mac's own time zone.
	const whole = "2006-01-02 15:04:05"
	cmd := exec.CommandContext(ctx, "/usr/bin/log", "show", "--style", "json", "--info", "--debug",
		"--start", from.Local().Format(whole), "--end", to.Local().Add(time.Second).Format(whole))
	var refused bytes.Buffer
	cmd.Stderr = &refused
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	if err := read(out); err != nil {
		// Nobody reads on, so it is ended rather than waited for.
		cancel()
		_ = cmd.Wait()
		return refused.String(), err
	}
	_, _ = io.Copy(io.Discard, out)
	err = cmd.Wait()
	return refused.String(), err
}
