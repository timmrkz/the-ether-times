//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
)

// noWait is a wait for a copy that is not on its way out, which nothing asks
// for.
func noWait(t *testing.T) func(int) bool {
	return func(pid int) bool {
		t.Errorf("waited for process %d to end", pid)
		return false
	}
}

// On the real disk, the lock being the system's. A second copy of the app
// is refused the folder while the first is open, and gets it once the first
// has ended. Before, both opened, and each save of one wiped what the other
// had saved, issue 561.
func TestASecondCopyIsRefusedTheFolder(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "The Ether Times")
	first, err := onlyCopy(dir, noWait(t))
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if l, err := onlyCopy(dir, noWait(t)); !errors.Is(err, errOpenAlready) || l != nil {
			t.Fatalf("a second copy was given %v, %v, want errOpenAlready", l, err)
		}
	}
	first.release()
	if _, err := onlyCopy(dir, noWait(t)); err != nil {
		t.Fatalf("the folder stayed locked after its copy ended: %v", err)
	}
}

// On the real disk, the lock being the system's. The app opened again while
// the first copy is still on its way out waits for it to end and then opens,
// rather than leave the user with no app at all.
func TestACopyOpenedWhileTheFirstLeavesWaitsForIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first, err := onlyCopy(dir, noWait(t))
	if err != nil {
		t.Fatal(err)
	}
	first.leaving()
	waited := []int{}
	second, err := onlyCopy(dir, func(pid int) bool {
		waited = append(waited, pid)
		first.release()
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(waited) != 1 || waited[0] != os.Getpid() {
		t.Errorf("waited for %v, want once for %d", waited, os.Getpid())
	}
	// What the first copy wrote on its way out is not said of the second.
	if _, err := onlyCopy(dir, noWait(t)); !errors.Is(err, errOpenAlready) {
		t.Errorf("a third copy answered %v, want errOpenAlready", err)
	}
	_ = second
}

// On the real disk, the lock being the system's. When two copies wait for
// one to leave, one gets the folder and the other is refused, and never
// waits for a process that has ended over and over.
func TestOfTwoCopiesWaitingOneOpens(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first, err := onlyCopy(dir, noWait(t))
	if err != nil {
		t.Fatal(err)
	}
	first.leaving()
	waits := 0
	_, err = onlyCopy(dir, func(int) bool {
		waits++
		return true // Ended, and the lock is a quicker copy's, which has not cleared the file yet.
	})
	if !errors.Is(err, errOpenAlready) || waits != 1 {
		t.Errorf("the slower copy answered %v after %d waits, want errOpenAlready after 1", err, waits)
	}
}

// On the real disk, the lock being the system's. A copy that is killed, as
// by a crash, leaves nothing behind that keeps the app from opening.
func TestACrashLetsGoOfTheFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	copied := exec.Command(os.Args[0], "-test.run=^$")
	copied.Env = append(os.Environ(), holdFolder+"="+dir)
	out, err := copied.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	// It stays for as long as this is open.
	if _, err := copied.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := copied.Start(); err != nil {
		t.Fatal(err)
	}
	said := make([]byte, 4)
	if _, err := out.Read(said); err != nil || string(said) != "held" {
		t.Fatalf("the other copy said %q, %v", said, err)
	}
	if _, err := onlyCopy(dir, noWait(t)); !errors.Is(err, errOpenAlready) {
		t.Errorf("with the other copy open the folder answered %v, want errOpenAlready", err)
	}
	if err := copied.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = copied.Wait()
	if _, err := onlyCopy(dir, noWait(t)); err != nil {
		t.Errorf("after the other copy was killed the folder answered %v", err)
	}
}

// On the real disk, the lock being the system's. A folder that cannot be
// locked is not said to be open in another copy, so the app opens on it.
func TestAFolderThatTakesNoLockIsNotOpenAlready(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := afero.WriteFile(afero.NewOsFs(), filepath.Join(dir, "file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := onlyCopy(filepath.Join(dir, "file"), noWait(t))
	if err == nil || errors.Is(err, errOpenAlready) {
		t.Fatalf("a folder that cannot be locked answered %v", err)
	}
	// What main does with it either way.
	l.leaving()
	l.release()
}
