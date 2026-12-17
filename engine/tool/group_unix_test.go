//go:build unix

package tool

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"ethertimes/internal/standin"
)

// A build is make and what make starts. Killing make alone left its
// compilers running, and they held its output open, so a build that was
// stopped ended only when they did, seconds or minutes later, found by
// the review of the builds made on the Mac. A runner with Group kills the
// whole group: the stand-in starts a program that would run for ten
// minutes and waits for it, and once the work is called off what it was
// running for comes back at once. The runner's wait to leave a program
// behind is never up here, so a child left alive holds the output open
// and the test hangs until go test's own timeout says so.
//
// On the real disk: the stand-in is a program that is run.
func TestAGroupIsStoppedWithAllItStarted(t *testing.T) {
	t.Parallel()
	pipe, hangs := standin.Hangs(t)
	path := filepath.Join(t.TempDir(), "make")
	script := "#!/bin/sh\necho starting\nsleep 600 &\necho hangs > '" + pipe + "'\nwait\n"
	if err := standin.Write(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	never := make(chan time.Time)
	r := Runner{Group: true, Leave: func(time.Duration) <-chan time.Time { return never }}
	ctx, cancel := context.WithCancel(context.Background())
	type ran struct {
		out []byte
		err error
	}
	done := make(chan ran, 1)
	go func() {
		out, err := r.Combined(ctx, "", nil, path)
		done <- ran{out, err}
	}()
	<-hangs
	cancel()
	got := <-done
	if !errors.Is(got.err, context.Canceled) {
		var exit *exec.ExitError
		if !errors.As(got.err, &exit) {
			t.Errorf("a stopped build came back with %v, want it called off", got.err)
		}
	}
	if string(got.out) != "starting\n" {
		t.Errorf("a stopped build said %q, want what it wrote before", got.out)
	}
}

// What a program writes to its output and its errors comes back as one,
// in order, with the error of its exit.
//
// On the real disk: the stand-in is a program that is run.
func TestCombinedGivesBothOutputsAndTheExit(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "make")
	script := "#!/bin/sh\necho \"$GREETING\"\necho broke >&2\nexit 2\n"
	if err := standin.Write(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := Runner{Group: true}.Combined(context.Background(), t.TempDir(), []string{"GREETING=hello"}, path)
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Errorf("a program that exited 2 came back with %v", err)
	}
	if string(out) != "hello\nbroke\n" {
		t.Errorf("it said %q, want both outputs in order", out)
	}
}
