package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// openCopy is a copy of the app open on folder, as long as the test runs
// or until quit is called.
//
// On the real disk: the lock is the system's, on a file of the app's folder.
func openCopy(t *testing.T, folder string) (hold *openHold, quit func()) {
	t.Helper()
	hold, err := openLock(folder)
	if err != nil {
		t.Fatal(err)
	}
	quit = func() { _ = hold.file.Close() }
	t.Cleanup(quit)
	if waited, err := hold.share(); waited || err != nil {
		t.Fatalf("a copy that opened waited: %v, %v", waited, err)
	}
	return hold, quit
}

// The app opened again right after it quit, while the step still loads
// the new build, keeps the bundle it runs from: the step waited only for
// the copy that quit, and swapped the bundle under the one that was open.
// On Relaunch no second app is opened beside it either. The build goes in
// once that copy quits, since the app finds it again.
//
// On the real disk: an update moves a bundle, and the lock is a file.
func TestAnAppOpenedAgainIsNotReplacedUnderItself(t *testing.T) {
	for name, relaunch := range map[string]bool{"on quit": false, "on Relaunch": true} {
		t.Run(name, func(t *testing.T) {
			target, from := twoBuilds(t)
			s := testStep(t, target, from, quitAt)
			s.open = relaunch
			var quit func()
			s.loads = func(string) error { _, quit = openCopy(t, s.folder); return nil }
			if err := s.run(); err == nil {
				t.Error("the step said nothing of an app that was open")
			}
			if says(t, target) != "old" {
				t.Errorf("the app says %q", says(t, target))
			}
			for _, left := range []string{filepath.Dir(from), filepath.Join(s.folder, beforeDir)} {
				if _, err := os.Stat(left); !os.IsNotExist(err) {
					t.Errorf("%s is there: %v", left, err)
				}
			}
			if failedBuild(s.folder) != "" {
				t.Errorf("written down as failed: %q", failedBuild(s.folder))
			}
			quit()
			bundle(t, from, "new")
			next := testStep(t, target, from, quitAt)
			if err := next.run(); err != nil || says(t, target) != "new" {
				t.Errorf("once it quit the app says %q, %v", says(t, target), err)
			}
		})
	}
}

// A build that does not load is not put in, and Relaunch opens the app
// again only when nobody has.
//
// On the real disk: an update would move a bundle, and the lock is a file.
func TestRelaunchOpensNoSecondAppAfterABuildThatDoesNotLoad(t *testing.T) {
	target, from := twoBuilds(t)
	s := testStep(t, target, from, quitAt)
	s.open = true
	s.loads = func(string) error { openCopy(t, s.folder); return os.ErrInvalid }
	if err := s.run(); err == nil {
		t.Error("no error")
	}
	if says(t, target) != "old" {
		t.Errorf("the app says %q", says(t, target))
	}
}

// The step lets go of the lock before it opens the new build, which would
// take a lock still held for a build going in, and open itself once more.
//
// On the real disk: an update moves a bundle, and the lock is a file.
func TestTheBuildRelaunchOpensDoesNotWait(t *testing.T) {
	s, opened, _ := relaunched(t, func(s installStep) {
		openCopy(t, s.folder)
		if err := endTrial(s.folder, s.version); err != nil {
			t.Fatal(err)
		}
	})
	if err := s.run(); err != nil || len(*opened) != 1 {
		t.Errorf("opened %v, %v", *opened, err)
	}
}

// An app opened while a build goes in waits until it is in, opens the
// build that went in and ends.
//
// On the real disk: the lock is the system's, on a file of the app's folder.
func TestAnAppOpenedWhileABuildGoesInWaits(t *testing.T) {
	folder := t.TempDir()
	free, ok := aloneIn(folder)
	if !ok {
		t.Fatal("nobody is open, and the step was refused")
	}
	app, err := openLock(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer app.file.Close()
	asked := 0
	// The build is in once the app waits.
	app.waits = func() { asked++; free() }
	var opened []string
	if !app.start("/Applications/The Ether Times.app", func(app string) error { opened = append(opened, app); return nil }) {
		t.Error("it went on from the bundle that was moved aside")
	}
	if asked != 1 || len(opened) != 1 || opened[0] != "/Applications/The Ether Times.app" {
		t.Errorf("waited %d times, opened %v", asked, opened)
	}
	if _, ok := aloneIn(folder); ok {
		t.Error("a build went in under the app that waited")
	}
}

// The third start of a build that did not say it started puts the build
// before back only while no other copy is open. With one open the build
// starts on and keeps its own hold, and the next start tries again.
//
// On the real disk: an update moves a bundle, and the lock is a file.
func TestTheBuildBeforeDoesNotGoBackUnderAnotherCopy(t *testing.T) {
	target, from := twoBuilds(t)
	s := testStep(t, target, from, quitAt)
	if err := s.run(); err != nil {
		t.Fatal(err)
	}
	if err := writeTrial(s.folder, trial{Version: s.version, App: target, Starts: failedStarts}); err != nil {
		t.Fatal(err)
	}
	_, quitOther := openCopy(t, s.folder)
	own, _ := openCopy(t, s.folder)
	var opened []string
	launch := func(app string) error { opened = append(opened, says(t, app)); return nil }
	if undone, err := startTrial(s.folder, s.version, 1, own.alone, launch); undone || err == nil {
		t.Errorf("undone %v, %v", undone, err)
	}
	if says(t, target) != "new" || len(opened) != 0 {
		t.Errorf("the app says %q, opened %v", says(t, target), opened)
	}
	quitOther()
	if _, ok := aloneIn(s.folder); ok {
		t.Error("the app lost its own hold as it asked")
	}
	if undone, err := startTrial(s.folder, s.version, 1, own.alone, launch); !undone || err != nil {
		t.Errorf("with no other copy open, undone %v, %v", undone, err)
	}
	if says(t, target) != "old" || len(opened) != 1 || opened[0] != "old" {
		t.Errorf("the app says %q, opened %v", says(t, target), opened)
	}
}

// A build before that cannot be put back leaves the build on trial
// starting, with its hold on the bundle. It ended every start once, and no
// app opened at all.
//
// On the real disk: an update moves a bundle.
func TestABuildThatCannotBeUndoneStillStarts(t *testing.T) {
	target, from := twoBuilds(t)
	s := testStep(t, target, from, quitAt)
	if err := s.run(); err != nil {
		t.Fatal(err)
	}
	if err := writeTrial(s.folder, trial{Version: s.version, App: target, Starts: failedStarts}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(s.folder, beforeDir, filepath.Base(target))); err != nil {
		t.Fatal(err)
	}
	own, _ := openCopy(t, s.folder)
	launch := func(string) error { t.Error("opened an app"); return nil }
	if undone, err := startTrial(s.folder, s.version, 1, own.alone, launch); undone || err == nil {
		t.Errorf("undone %v, %v", undone, err)
	}
	if _, ok := aloneIn(s.folder); ok {
		t.Error("the app goes on without its hold, so the next build would go in under it")
	}
	if says(t, target) != "new" {
		t.Errorf("the app says %q", says(t, target))
	}
}

// A copy that ended lets go of the lock, so a build goes in after it.
//
// On the real disk: the lock is the system's, on a file of the app's folder.
func TestAnAppThatEndedHoldsNothing(t *testing.T) {
	folder := t.TempDir()
	_, quit := openCopy(t, folder)
	if _, ok := aloneIn(folder); ok {
		t.Error("a build went in under an open app")
	}
	quit()
	free, ok := aloneIn(folder)
	if !ok {
		t.Fatal("nobody is open, and the step was refused")
	}
	free()
}

// An app that starts holds the lock from then on, and one that finds it
// free opens nothing.
//
// On the real disk: the lock is the system's, on a file of the app's folder.
func TestAnAppThatStartsHoldsTheLock(t *testing.T) {
	folder := t.TempDir()
	hold, replaced := sayRunning(folder, "/Applications/The Ether Times.app", func(string) error { t.Error("opened an app"); return nil })
	if hold == nil || replaced {
		t.Fatalf("hold %v, replaced %v", hold, replaced)
	}
	defer hold.file.Close()
	if _, ok := aloneIn(folder); ok {
		t.Error("a build went in under the app that started")
	}
}

// awayFromHome makes the app's folder one of the test's own.
//
// On the real disk: the lock and the bundles are, and they lie in it.
func awayFromHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".state"))
}

// onItsThirdStart is an app whose build, the one the tests are, did not
// say it started twice, with the build before kept.
//
// On the real disk: the build on trial and the one before are bundles.
func onItsThirdStart(t *testing.T) (target string) {
	t.Helper()
	awayFromHome(t)
	target, _ = twoBuilds(t)
	bundle(t, filepath.Join(appFolder(), beforeDir, filepath.Base(target)), "before")
	if err := writeTrial(appFolder(), trial{Version: runningVersion(), App: target, Starts: failedStarts}); err != nil {
		t.Fatal(err)
	}
	return target
}

// The app asks with its own hold, so its undo sees another open copy.
//
// Not parallel, since it changes the environment and theHold.
func TestTheAppUndoesNothingUnderAnotherCopy(t *testing.T) {
	target := onItsThirdStart(t)
	openCopy(t, appFolder())
	theHold, _ = openCopy(t, appFolder())
	t.Cleanup(func() { theHold = nil })
	if undoIfUnstarted() || says(t, target) != "old" {
		t.Errorf("the app says %q", says(t, target))
	}
}

// The program itself takes the lock as it starts. It is started here as an
// app that undoes its build, which ends before it opens a window, and the
// stand-in for macOS's open looks whether the lock is held, see TestMain.
//
// On the real disk: the program is another process, with its own folder.
// Not parallel, since it changes the environment.
func TestTheProgramHoldsTheLock(t *testing.T) {
	target := onItsThirdStart(t)
	tools := t.TempDir()
	if err := os.Symlink(os.Args[0], filepath.Join(tools, "open")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools)
	t.Setenv(runsMain, "1")
	if out, err := exec.Command(os.Args[0]).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if says(t, target) != "before" {
		t.Errorf("the app says %q", says(t, target))
	}
	if got, err := os.ReadFile(filepath.Join(appFolder(), foundLock)); err != nil || string(got) != "held" {
		t.Errorf("as the program ran, the lock was %q, %v", got, err)
	}
}
