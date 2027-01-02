package main

import (
	"path/filepath"

	"ethertimes/internal/review"
)

// What the Go side tells the window by itself, without being asked. Each
// event is heard by its name in lib/api.ts, with the data it carries there,
// and the names are written here and nowhere else on the Go side. The walks'
// bridge tells the window through the same events and the same wiring,
// tellWindow, so a name or a part left unwired here is one the walks see.
// TestEveryEventIsHeardAndEveryHeardEventIsSent holds the names to
// lib/api.ts both ways, and TestTheInterfaceReadsTheFieldsGoSends what
// each carries.

// emitter is what tells the window: Wails' app.Event in the app, the
// bridge's bus in the walks.
type emitter interface {
	Emit(name string, data ...any) bool
}

// emitterFunc is a function that tells the window.
type emitterFunc func(name string, data ...any) bool

func (f emitterFunc) Emit(name string, data ...any) bool { return f(name, data...) }

// event is something the window is told, by the name it hears it on, with
// the data it carries.
type event[T any] string

// to tells w, when there is one.
func (e event[T]) to(w emitter, data T) {
	if w != nil {
		w.Emit(string(e), data)
	}
}

// cue is something the window is told that carries nothing.
type cue string

// to tells w, when there is one.
func (s cue) to(w emitter) {
	if w != nil {
		w.Emit(string(s))
	}
}

// Every event, in the order lib/api.ts hears them.
const (
	chromeAppEvent        event[Chrome]         = "chrome"
	chromeReportEvent     event[Chrome]         = "chrome-report"
	undoEvent             event[string]         = "undo"
	quitEvent             event[string]         = "quit"
	acknowledgementsEvent cue                   = "acknowledgements"
	loudnessEvent         event[Loudness]       = "loudness"
	dictationEvent        event[Dictation]      = "dictation"
	appLogEvent           event[LogStatus]      = "applog"
	reportWindowEvent     event[bool]           = "report-window"
	reportDraftEvent      event[ReportDraft]    = "report-draft"
	modelsEvent           event[ModelsState]    = "models"
	updatesEvent          event[UpdateState]    = "updates"
	showUpdatesEvent      cue                   = "show-updates"
	collectingEvent       event[Collecting]     = "collecting"
	findingEvent          event[SourceFinding]  = "finding"
	laboratoryEvent       event[Laboratory]     = "laboratory"
	todayEvent            event[review.Today]   = "today"
	previewEvent          event[review.Preview] = "preview"
	researchEvent         event[Researching]    = "research"
	draftingEvent         event[Drafting]       = "drafting"
	keysEvent             event[[]KeyState]     = "keys"
	setupEvent            event[Setup]          = "setup"
	damagedEvent          event[string]         = "damaged"
	sendStoppedEvent      event[string]         = "send-stopped"
	sendNewsEvent         event[string]         = "send-news"
	timedEvent            cue                   = "timed"
	workingEvent          event[Works]          = "working"
)

// tellWindow hands every part of the Go side that tells the window by
// itself what it tells it through, w, and keeps w for the rest: a
// recording, the report window and the models all tell it from here. The
// report comes before it.
func (s *EtherTimes) tellWindow(w emitter) {
	s.tell = w
	s.listening.say = quietly(func(d Dictation) { dictationEvent.to(w, d) })
	s.listening.loud = quietly(func(n Loudness) { loudnessEvent.to(w, n) })
	// The report window and its draft, see bugs.go.
	s.report.told = func(open bool) { reportWindowEvent.to(w, open) }
	s.report.said = func(d ReportDraft) { reportDraftEvent.to(w, d) }
	// A download of a model, as it goes, see models.go.
	if s.setup.models == nil {
		s.setup.models = s.modelsNow
	}
	s.downloads.changed = func() {
		modelsEvent.to(w, s.modelsNow())
		s.lookAtSetup()
	}
	// The work after an act waits while something it needs is missing, see
	// setup.go.
	s.collecting.held = s.held
	// A collection, as it goes, see collecting.go.
	s.collecting.told = func(c Collecting) { collectingEvent.to(w, c) }
	// Find, as it goes, see finding.go.
	s.finding.told = func(f SourceFinding) { findingEvent.to(w, f) }
	// The tests of the Laboratory, as they go, see laboratory.go.
	s.laboratory.told = func(l Laboratory) { laboratoryEvent.to(w, l.filled()) }
	// A brief that is damaged, as it is found, see damaged.go.
	s.damage.tell = func(text string) { damagedEvent.to(w, text) }
	s.store.data.HearDamage(s.damage.heard)
	// A run began or ended, for Performance, see timings.go.
	theLog.hearRuns(func() { timedEvent.to(w) })
	// What the app works on now, whatever it is, see working.go, which
	// macOS hears too, see fullspeed.go.
	theWork.tell(func(works Works) {
		s.speed.while(len(works.Now) > 0)
		workingEvent.to(w, works)
	})
}

// quietly is fn, or nothing when fn is nil, so a part of the app made
// without a window tells nobody.
func quietly[T any](fn func(T)) func(T) {
	if fn == nil {
		return func(T) {}
	}
	return fn
}

// newReport makes the report window's part of the app, with its draft
// beside the settings, see bugs.go.
func (s *EtherTimes) newReport() {
	s.report = newReporting(s.store.machine.Files, filepath.Join(s.store.dir, "report"))
	s.report.stop = s.CancelListening
}
