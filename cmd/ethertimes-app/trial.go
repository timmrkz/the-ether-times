package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// A build put in place is on trial until it says it started. Wails'
// helper put the build before back only when the new one could not be
// opened at all, and removed it the moment it ran, and the step on quit
// kept nothing. So a build that opened and then crashed, or whose window
// never came up, stayed, and an app that cannot start cannot update
// itself either. Now the step that puts a build in place first starts its
// program once, told to end at once, so a library macOS refuses is seen
// before anything moves. It keeps the build before in update-before in
// the app's folder. The new build says it started once its interface has
// asked where updates stand, and the build before goes. Until then:
//
//   - On Relaunch the step opens the new build and waits a minute for it
//     to say so. When it does not, the step ends it and puts the build
//     before back.
//   - Put in place on quit, the new build is opened later, with nobody
//     waiting, so each of its starts counts itself, and its third start
//     puts the build before back, after two that did not say they
//     started.
//
// The build before is a whole app while it is kept, so macOS can open it
// in place of the new one. It then hands over to the new build and ends,
// see handOver.
//
// The app's files stay as they are: an older build reads them and drops
// only what it does not know. A build that did not start is written down
// in update-failed.json, and the app does not take it again by itself,
// only when its channel is picked again on the Updates page. See
// docs/decisions/2026-11-28-a-build-that-does-not-start-is-undone.md.
const (
	// envLoadCheck asks the program only to be loaded, and to end.
	envLoadCheck = "ETHERTIMES_LOAD_CHECK"
	beforeDir    = "update-before"
	trialName    = "trial.json"
	failedName   = "update-failed.json"
	endedName    = "update-ended.json"
	// startedWithin is how long Relaunch gives the new build to say it
	// started. It opens its window in a second or two, and the first start
	// after an update also has macOS check its signature.
	startedWithin = time.Minute
	// failedStarts is how many starts of a build put in place on quit may
	// not say they started before the next one puts the build before back.
	failedStarts = 2
)

// appFolder is the app's own folder, where its settings, its library and
// what updating keeps lie.
func appFolder() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "The Ether Times")
}

// trial is the build on trial, in update-before/trial.json.
type trial struct {
	// Version is the build put in place, and App the .app it went in.
	Version string `json:"version"`
	App     string `json:"app"`
	// Starts counts the starts of it that have not said they started, and
	// PID is the newest of them, which Relaunch ends when it gives up.
	Starts int `json:"starts"`
	PID    int `json:"pid,omitempty"`
	// Handed counts how often the build before was opened and handed over
	// to this one.
	Handed int `json:"handed,omitempty"`
}

func trialPath(folder string) string { return filepath.Join(folder, beforeDir, trialName) }

func readTrial(folder string) (trial, bool) {
	var t trial
	data, err := os.ReadFile(trialPath(folder))
	if err != nil || json.Unmarshal(data, &t) != nil || t.Version == "" || !filepath.IsAbs(t.App) {
		return trial{}, false
	}
	return t, true
}

// saveFile writes a file of the app's folder whole, the way the store
// writes its own. The step runs before the store is open, so it writes
// through the disk itself.
func saveFile(path string, v any) error {
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return fileio.WriteAtomic(afero.NewOsFs(), path, body)
}

func writeTrial(folder string, t trial) error { return saveFile(trialPath(folder), t) }

// failedBuild is the build that last did not start, empty when none did.
func failedBuild(folder string) string {
	var f struct {
		Version string `json:"version"`
	}
	data, err := os.ReadFile(filepath.Join(folder, failedName))
	if err != nil || json.Unmarshal(data, &f) != nil {
		return ""
	}
	return f.Version
}

func writeFailed(folder, version string) error {
	return saveFile(filepath.Join(folder, failedName), map[string]string{"version": version})
}

// stepEnd is how the last step that puts a build in place ended, in
// update-ended.json. The step runs before the app's log is open, so it
// leaves this in the app's folder, and the app takes it up into its log
// and onto the Updates page, see takeStep in updates.go. A step that went
// right leaves it too, in place of an older one's that nobody took up.
type stepEnd struct {
	// Build is the version it was to put in.
	Build string `json:"build"`
	// NotIn is why the build is not in, in words for the page. Empty when
	// it is in.
	NotIn string `json:"notIn"`
	// Why is all that went wrong, what the system said too, for the log.
	// Empty when nothing did.
	Why string `json:"why"`
}

// writeEnded is whole or not at all, since an open app may read it at any
// moment.
func writeEnded(fsys afero.Fs, folder string, end stepEnd) error {
	body, err := json.MarshalIndent(end, "", "  ")
	if err != nil {
		return err
	}
	return fileio.WriteAtomic(fsys, filepath.Join(folder, endedName), body)
}

// takeEnded reads how the last step ended and removes the file, so it is
// said once. One that cannot be removed would be said at every look, so
// it is not said at all.
func takeEnded(fsys afero.Fs, folder string) (end stepEnd, ok bool) {
	path := filepath.Join(folder, endedName)
	body, err := afero.ReadFile(fsys, path)
	if err != nil || fsys.Remove(path) != nil || json.Unmarshal(body, &end) != nil {
		return stepEnd{}, false
	}
	return end, true
}

// undo puts the build before back in place of the build on trial, writes
// that build down as one that did not start, and opens the build before.
// stop ends the build on trial when it still runs, nil when it is the one
// undoing itself. alone holds the app's folder while the bundle is moved,
// see running.go: with another copy open nothing is moved, and the trial
// waits for a later start. put says whether the build before went back.
func undo(folder string, stop func(pid int), alone func() (free func(), ok bool), launch func(app string) error) (put bool, err error) {
	t, ok := readTrial(folder)
	if !ok {
		return false, nil
	}
	if stop != nil && t.PID > 0 {
		stop(t.PID)
		// It may have said it started as it was ended. Then it stays, and
		// is opened again.
		if _, still := readTrial(folder); !still {
			return false, launch(t.App)
		}
	}
	free, ok := alone()
	if !ok {
		return false, errors.New("another copy of the app is open, so the build before was not put back")
	}
	_, gone := os.Stat(t.App)
	if err := putBack(folder, t); err != nil {
		free()
		return false, err
	}
	// The build before holds the lock itself as it opens, so it must not
	// find it held alone.
	free()
	// One put in the Trash is not known to fail.
	if gone != nil {
		return true, launch(t.App)
	}
	return true, errors.Join(writeFailed(folder, t.Version), launch(t.App))
}

// putBack moves the build before into the place of the build on trial.
func putBack(folder string, t trial) error {
	before := filepath.Join(folder, beforeDir)
	old := filepath.Join(before, filepath.Base(t.App))
	if _, err := os.Stat(old); err != nil {
		return fmt.Errorf("the build before is not there to put back: %w", err)
	}
	failed := t.App + ".failed"
	_ = os.RemoveAll(failed)
	// A build on trial that is gone, put in the Trash, leaves its place
	// free.
	if err := os.Rename(t.App, failed); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("the build that did not start could not be moved aside: %w", err)
	}
	if err := move(old, t.App); err != nil {
		if back := os.Rename(failed, t.App); back != nil {
			return fmt.Errorf("the build before did not go back (%w), and the app is %s: %w", err, failed, back)
		}
		return fmt.Errorf("the build before did not go back, the app is as it was: %w", err)
	}
	_ = os.RemoveAll(failed)
	_ = os.RemoveAll(before)
	return nil
}

// setAside says whether app is the build before, opened from where the step
// keeps it. Its place says so, never its version: the two builds can be of
// one commit, one from GitHub and one made here. The folder can be gone
// from under an app that is open, so the path alone is enough.
func setAside(folder, app string) bool {
	if app == "" {
		return false
	}
	in, before := filepath.Dir(app), filepath.Join(folder, beforeDir)
	if in == before {
		return true
	}
	a, err := os.Stat(in)
	if err != nil {
		return false
	}
	b, err := os.Stat(before)
	return err == nil && os.SameFile(a, b)
}

// handOver is the start of the build before: it opens the build on trial,
// which took its place, and ends. It took the trial for another build's,
// removed update-before and with it itself, and ran on from a place that
// was gone. The app opened on 28 December 2026 could then neither build
// nor put in an update.
//
// A build on trial that is gone, or still has not said it started after
// failedStarts of these, is undone. That also ends two builds opening each
// other for good. left says whether this copy has to end. With no trial
// there is nothing to hand over to, and with a build that macOS did not
// open this once the next start tries again: the app goes on from here, and
// Updates says that it cannot update itself.
func handOver(folder string, alone func() (free func(), ok bool), launch func(app string) error) (left bool, err error) {
	t, ok := readTrial(folder)
	if !ok {
		return false, nil
	}
	if _, err := os.Stat(t.App); err != nil || t.Handed >= failedStarts {
		return undo(folder, nil, alone, launch)
	}
	t.Handed++
	if err := writeTrial(folder, t); err != nil {
		return false, err
	}
	err = launch(t.App)
	return err == nil, err
}

// startTrial is the first thing a start does once its log is open, before
// it reads the app's files. When this build is on trial it counts the
// start, and on the start after failedStarts that did not say they
// started it puts the build before back, and the app ends. A build that
// could not be put back goes on starting, since ending it would leave no
// app that opens at all. A trial of another build is over: whatever undid
// it already ran. app is the .app that starts, and the build before only
// hands over.
func startTrial(folder, app, version string, pid int, alone func() (free func(), ok bool), launch func(app string) error) (left bool, err error) {
	if setAside(folder, app) {
		return handOver(folder, alone, launch)
	}
	t, ok := readTrial(folder)
	if !ok {
		return false, nil
	}
	if t.Version != version {
		return false, os.RemoveAll(filepath.Join(folder, beforeDir))
	}
	if t.Starts >= failedStarts {
		return undo(folder, nil, alone, launch)
	}
	t.Starts++
	t.PID = pid
	return false, writeTrial(folder, t)
}

// endTrial is the build on trial saying it started: the build before
// goes. Any other build has nothing to end, the build before least of all.
func endTrial(folder, app, version string) error {
	t, ok := readTrial(folder)
	if !ok || setAside(folder, app) || t.Version != version {
		return nil
	}
	return os.RemoveAll(filepath.Join(folder, beforeDir))
}

// saysStarted waits until the build on trial said it started, or the
// time is up. It looks four times a second: it runs in the step, after
// the app has quit, where nothing else would tell it.
func saysStarted(folder string, within time.Duration) bool {
	deadline := time.Now().Add(within)
	for {
		if _, err := os.Stat(trialPath(folder)); errors.Is(err, fs.ErrNotExist) {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// loads starts a program told only to be loaded and to end, so the
// system loads it and every library it links. A library macOS refuses
// under the hardened runtime ends a program before any of our code runs,
// so only another program can see it.
func loads(program string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program)
	cmd.Env = append(os.Environ(), envLoadCheck+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if len(out) > 600 {
			out = out[:600]
		}
		return fmt.Errorf("%w: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// launchApp opens an app the way Finder does, as a new instance.
func launchApp(app string) error {
	return exec.Command("open", "-n", app).Run()
}

// leftToTrial is startTrial for main, in the app's folder, which this copy
// holds alone already, and says whether this copy has to end. The app it
// opens waits for that.
func leftToTrial(lock *folderLock, app string, launch func(app string) error) bool {
	alone := func() (func(), bool) { return func() {}, true }
	left, err := startTrial(appFolder(), app, runningVersion(), os.Getpid(), alone, func(app string) error {
		lock.says(leavingApp)
		err := launch(app)
		if err != nil {
			lock.says(openApp)
		}
		return err
	})
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "updates").Err(err).Msg("the build on trial could not be counted, opened or put back")
	}
	said := ""
	// The trial goes on after a hand-over, and ends with an undo.
	t, on := readTrial(appFolder())
	switch {
	case left && on:
		said = "this is the build before, which the last update set aside, so the build in its place was opened"
	case left:
		said = "the build on trial is gone or did not say it started, so the build before it was put back"
	case setAside(appFolder(), app):
		said = "this is the build before, which goes on from where the last update set it aside, so it cannot update itself"
	default:
		return false
	}
	theLog.line(zerolog.WarnLevel, "updates").Str("build", runningVersion()).
		Str("trial", t.Version).Int("starts", t.Starts).Int("handed", t.Handed).Msg(said)
	return left
}
