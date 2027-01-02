package main

import (
	"sync"
	"time"
)

// quitAgain is how long the second Cmd+Q has to come after the first. The
// interface shows the question for as long.
const quitAgain = 3 * time.Second

// leaving decides what Cmd+Q, Quit in the menu and closing the app's window
// do, and it is where Wails asks, ShouldQuit.
//
// Stopping everything the app started takes a moment: an ask has to let
// go of the model and llama-server has to go. On macOS Wails runs its
// shutdown hooks on the main thread, so doing it there froze the app with
// the spinning wheel for as long as it took, and nothing said the key had
// been heard. So the first answer is always no. The app says at once what
// is happening, stops everything on a goroutine of its own, and then quits
// for real, which Wails asks about again and this time hears yes.
//
// The first Cmd+Q only asks, the way Chrome does, and the second within
// quitAgain quits. Always, on every page, whether work runs or not. It
// asked only while work ran, which in the workspace is nearly always and
// on the settings page nearly never, so one page took two presses and the
// other quit on the first, and a key that does not do the same thing
// twice is a key nobody can trust.
type leaving struct {
	mu      sync.Mutex
	askedAt time.Time
	going   bool
	gone    bool
	// windowGone is set once the app's window is closing. Nobody can press
	// Cmd+Q a second time into a window that is no longer there.
	windowGone bool
	// waits says a Publish waits out its countdown in the window, which a
	// window that closed would drop without a word.
	waits bool

	// asked says whether the quitting was asked for in the app already, by
	// Relaunch on the Updates page, which quits into the new build and has
	// nothing to ask about.
	asked func() bool
	// say tells the interface: "ask" for the question, "going" once the app
	// is on its way out.
	say func(string)
	// stop stops everything the app started, and quit quits for real.
	stop func()
	quit func()
}

func (l *leaving) shouldQuit() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case l.gone:
		return true
	case l.going:
		return false
	case !l.windowGone && !l.asked() && time.Since(l.askedAt) > quitAgain:
		l.askedAt = time.Now()
		l.say("ask")
		return false
	}
	l.going = true
	l.say("going")
	// No recover: stop has its own, so a fault in it still quits, see main.
	go func() {
		l.stop()
		l.mu.Lock()
		l.gone = true
		l.mu.Unlock()
		l.quit()
	}()
	return false
}

// stay is the question taken away, with Escape or a click. The next Cmd+Q
// asks again. It did not: the question went from the screen and the press
// still counted, so Cmd+Q, Escape, a click on Settings and Cmd+Q there
// quit on what looked like the first press.
func (l *leaving) stay() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.going {
		l.askedAt = time.Time{}
	}
}

// publishWaits is the window saying that a Publish waits out its countdown,
// or no more.
func (l *leaving) publishWaits(on bool) {
	l.mu.Lock()
	l.waits = on
	l.mu.Unlock()
}

// closing is the app's window about to close, and says whether it may. The
// app quits after it without asking. Only while a Publish waits out its
// countdown it asks first, as Cmd+Q does, and the second try closes it:
// whoever presses Publish and closes the window believes the brief is out.
func (l *leaving) closing() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.waits && !l.going && !l.asked() && time.Since(l.askedAt) > quitAgain {
		l.askedAt = time.Now()
		l.say("ask")
		return false
	}
	l.windowGone = true
	return true
}

// closeDown is the one way the app stops everything it started, on the
// way out: a Collect and Find, a recording, the models, the downloads, the
// looks for a newer build and a build in hand on this Mac, research on
// a Relaunch, and then a build that is ready goes in place. main runs it as the shutdown hook and as what Cmd+Q stops, and
// the walks' bridge runs it on the app it closes. A part that is to stop
// on the way out stops here, so the bridge stops it too. It says whether
// everything stopped in time.
func (s *EtherTimes) closeDown() bool {
	// The app opened again from here on waits for this one to end. On
	// Relaunch the new build is opened as this one ends, so one opened by
	// hand meanwhile leaves the folder to it.
	if !s.updates.relaunchingNow() {
		s.lock.says(leavingApp)
	}
	// Both runs are stopped before either is waited for, so neither
	// asks a source or pays Exa while the other writes.
	s.collecting.stop()
	s.finding.close()
	s.laboratory.stop()
	s.CancelListening()
	// A Collect writes what it read into the brief once a round of
	// sources is read, and Find what it found as its run ends,
	// asking the models until then, so each is given the moment its
	// stop takes to write, before the models go.
	s.collecting.written()
	s.finding.ended()
	// A test of the Laboratory keeps what its learners learned as it
	// stops, so a quit loses none of it.
	s.laboratory.runs.Wait()
	// Research a Relaunch ends starts again as the app comes back, as
	// Tim asked on 21 December 2026. A quit by hand ends it for good.
	if s.updates.relaunchingNow() {
		s.relaunched(time.After(relaunchWait))
	}
	s.redrafts.quit()
	s.store.machine.CloseModels()
	s.downloads.cancel(kindSpeech)
	s.downloads.cancel(kindLanguage)
	s.updates.quitting()
	return true
}
