package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/rs/zerolog"
)

// Every open app holds running.lock in the app's folder, shared, from its
// start until its process ends, and whatever moves the app's bundle holds
// it alone while it does. So a bundle is never moved from under a copy of
// the app that runs, however that copy was opened. The step that puts a
// build in place waited only for the copy that quit, and one opened again
// right after had its bundle swapped under it. The system lets go of the
// lock when a process ends, also one that crashed, so nothing has to be
// cleared. See
// docs/decisions/2026-12-24-no-update-goes-in-under-an-open-app.md.
const runningName = "running.lock"

// errHeld is a lock another copy holds.
var errHeld = errors.New("another copy of the app holds it")

// openHold is one copy's hold on the lock.
type openHold struct {
	file *os.File
	// shared is set while it is held the way an open app holds it.
	shared bool
	// waits is told when share has to wait, and may be nil.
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
// called. It does not wait: with another copy of the app open it says no,
// and holds the lock shared if it did before. A disk that knows no locks
// says nothing about other copies, and the bundle is moved all the same,
// or no update would ever go in there.
func (r *openHold) alone() (free func(), ok bool) {
	if err := lockFile(r.file, true, false); errors.Is(err, errHeld) {
		// Asking for it alone may let go of the shared hold.
		if r.shared {
			_, _ = r.share()
		}
		return nil, false
	}
	r.shared = false
	return func() { _ = unlockFile(r.file) }, true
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

// sayRunning holds the lock for this app. It says whether the app has to
// end, because a build went in while it was starting: it runs from the
// bundle moved aside then, so it has opened the one that is in its place.
func sayRunning() (replaced bool) {
	r, err := openLock(appFolder())
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "updates").Err(err).Msg("the app could not say it is open")
		return false
	}
	theHold = r
	r.waits = func() {
		theLog.line(zerolog.InfoLevel, "updates").Msg("a build is being put in place, so this start waits for it")
	}
	waited, err := r.share()
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "updates").Err(err).Msg("the app could not say it is open")
	}
	app := runningApp()
	if !waited || app == "" {
		return false
	}
	if err := launchApp(app); err != nil {
		theLog.line(zerolog.ErrorLevel, "updates").Err(err).Msg("the build put in place could not be opened, so this one goes on")
		return false
	}
	return true
}

// aloneHere is alone for this app, which holds the lock shared.
func aloneHere() (free func(), ok bool) {
	if theHold == nil {
		return func() {}, true
	}
	return theHold.alone()
}
