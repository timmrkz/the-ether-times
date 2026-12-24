package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/rs/zerolog"
)

// Every open app holds open.lock in the app's folder, shared, from its
// start until its process ends, and whatever moves the app's bundle holds
// it alone while it does. So a bundle is never moved from under a copy of
// the app that runs, however that copy was opened. The step that puts a
// build in place waited only for the copy that quit, and one opened again
// right after had its bundle swapped under it. The system lets go of the
// lock when a process ends, also one that crashed, so nothing has to be
// cleared. See
// docs/decisions/2026-12-24-no-update-goes-in-under-an-open-app.md.
const runningName = "open.lock"

// errHeld is a lock another copy holds.
var errHeld = errors.New("another copy of the app holds it")

// openHold is one copy's hold on the lock.
type openHold struct {
	file *os.File
	// shared is set while it is held the way an open app holds it.
	shared bool
	// waits is told when share has to wait, nil but in tests.
	waits func()
}

// theHold is this app's own hold. It is kept here for as long as the
// app runs, because Go closes a file nothing points at any more, and the
// lock would go with it.
var theHold *openHold

// openLock opens the lock, holding nothing yet.
func openLock(folder string) (*openHold, error) {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(folder, runningName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	return &openHold{file: f}, nil
}

// share holds the lock as an open app does, beside any other. While a
// bundle is being moved it waits for that to be done, and says it waited.
func (r *openHold) share() (waited bool, err error) {
	err = lockFile(r.file, false, false)
	if errors.Is(err, errHeld) {
		waited = true
		if r.waits != nil {
			r.waits()
		}
		err = lockFile(r.file, false, true)
	}
	r.shared = err == nil
	return waited, err
}

// alone holds the lock for nobody else, to move the bundle, until free is
// called. An open app then holds it shared again, as before, since it may
// go on running. alone does not wait: with another copy of the app open it
// says no. A disk that knows no locks says nothing about other copies, and
// the bundle is moved all the same, or no update would ever go in there.
// nil is an app that could not open the lock, which is the same to it.
func (r *openHold) alone() (free func(), ok bool) {
	if r == nil {
		return func() {}, true
	}
	shared := r.shared
	if err := lockFile(r.file, true, false); errors.Is(err, errHeld) {
		// Asking for it alone may let go of the shared hold.
		if shared {
			_, _ = r.share()
		}
		return nil, false
	}
	return func() {
		if shared {
			_, _ = r.share()
			return
		}
		_ = unlockFile(r.file)
	}, true
}

// aloneIn is alone for the step, which holds nothing before it.
func aloneIn(folder string) (free func(), ok bool) {
	r, err := openLock(folder)
	if err != nil {
		return func() {}, true
	}
	if _, ok := r.alone(); !ok {
		_ = r.file.Close()
		return nil, false
	}
	// Closing the file lets go of the lock.
	return func() { _ = r.file.Close() }, true
}

// sayRunning holds the lock in folder for the app that starts, which runs
// from the bundle app, empty for none. It says whether the app has to end,
// because a build went in while it was starting: it runs from the bundle
// moved aside then, so it has opened the one that is in its place.
func sayRunning(folder, app string, launch func(app string) error) (hold *openHold, replaced bool) {
	hold, err := openLock(folder)
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "updates").Err(err).Msg("the app could not say it is open")
		return nil, false
	}
	return hold, hold.start(app, launch)
}

// start is sayRunning once the lock is open.
func (r *openHold) start(app string, launch func(app string) error) (replaced bool) {
	waited, err := r.share()
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "updates").Err(err).Msg("the app could not say it is open")
	}
	if !waited || app == "" {
		return false
	}
	theLog.line(zerolog.InfoLevel, "updates").Msg("a build went in while the app started, so the app opens again")
	if err := launch(app); err != nil {
		theLog.line(zerolog.ErrorLevel, "updates").Err(err).Msg("the build put in place could not be opened, so this one goes on")
		return false
	}
	return true
}
