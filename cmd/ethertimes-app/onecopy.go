package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rs/zerolog"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// One copy of the app runs on the app's folder at a time, issue 561. The
// store reads ethertimes.json once and writes it whole from memory, and
// what is being sent is known only in memory, so a second copy wiped what
// the first saved and could send the same brief. macOS brings the running
// app forward when the same app is opened again, but not when it is
// started from another place, as make run does.
//
// The copy that runs holds a lock on lockName in the folder, which the
// system lets go of however the copy ends, so a crash never leaves the app
// shut. It is taken first of all, before the app's log and the trial of a
// build, which are in the folder too. See
// docs/decisions/2026-12-24-one-copy-of-the-app-on-its-folder.md.
const (
	lockName = "open.lock"
	// appID is the app's bundle identifier, by which a second copy finds
	// the first through Wails.
	appID = "com.ethertimes.app"
	// mainWindow is the name of the app's window, which comes forward for
	// a second copy.
	mainWindow = "app"
)

// errOpenAlready is another copy of the app on the folder.
var errOpenAlready = errors.New("another copy of The Ether Times is open. Quit it before you open this one")

// folderLock is the lock this copy holds on the app's folder. nil is one
// that could not be taken, which holds nothing.
type folderLock struct{ file *os.File }

// lockFolder takes the lock on dir, and answers errOpenAlready when another
// copy has it.
func lockFolder(dir string) (*folderLock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	// The copy before wrote here that it was on its way out, see leaving.
	return &folderLock{f}, f.Truncate(0)
}

// leaving writes that this copy is on its way out, so one opened while it
// still stops its work waits for it to end, see onlyCopy.
func (l *folderLock) leaving() {
	if l != nil {
		_, _ = l.file.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
	}
}

// release lets go of the lock before this copy ends, for the copy it opens.
func (l *folderLock) release() {
	if l != nil {
		_ = l.file.Close()
	}
}

// leavingCopy is the process of the copy that wrote it is on its way out,
// 0 for none.
func leavingCopy(dir string) int {
	f, err := os.Open(filepath.Join(dir, lockName))
	if err != nil {
		return 0
	}
	defer f.Close()
	raw, _ := io.ReadAll(io.LimitReader(f, 32))
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	return max(pid, 0)
}

// onlyCopy takes the lock on dir for as long as this copy runs. A copy that
// is on its way out is waited for by ended, which hears a process end, so
// the app opened right after Cmd+Q opens. Any other copy is
// errOpenAlready. Any other error is a folder that cannot be locked.
func onlyCopy(dir string, ended func(pid int) bool) (*folderLock, error) {
	waited := 0
	for {
		l, err := lockFolder(dir)
		if !errors.Is(err, errOpenAlready) {
			return l, err
		}
		// The process waited for has ended, so a lock still held is that
		// of a third copy, which was quicker.
		pid := leavingCopy(dir)
		if pid == 0 || pid == waited || !ended(pid) {
			return nil, err
		}
		waited = pid
	}
}

// singleCopy is what a copy tells Wails, so a second one is heard by the
// first: front is called in the first.
func singleCopy(front func()) *application.SingleInstanceOptions {
	return &application.SingleInstanceOptions{
		UniqueID:               appID,
		OnSecondInstanceLaunch: func(application.SecondInstanceData) { front() },
	}
}

// comeForward brings the app's window forward, for a second copy that was
// opened and ended.
func comeForward() {
	theLog.line(zerolog.InfoLevel, "app").Msg("a second copy was opened and ended, so this one came forward")
	app := application.Get()
	if app == nil {
		return
	}
	if w, ok := app.Window.GetByName(mainWindow); ok {
		// A window that fills the screen stays as large as it is.
		if w.IsMinimised() {
			w.UnMinimise()
		}
		w.Show()
		w.Focus()
	}
}

// leaveToTheFirst ends this copy, since another has the folder. It writes
// nothing of the app's, not even its log, which the first copy writes.
func leaveToTheFirst() {
	fmt.Fprintln(os.Stderr, errOpenAlready)
	// Wails tells the first copy and ends this one here. It goes on only
	// when the first is not listening, as while it still starts.
	application.New(application.Options{Name: "The Ether Times", SingleInstance: singleCopy(func() {})})
	cannotOpen("The Ether Times is open already", errOpenAlready)
	os.Exit(1)
}
