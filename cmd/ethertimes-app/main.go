// Command app is the desktop app for ethertimes. It drives the same engine as the
// command line.
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rs/zerolog"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"ethertimes/engine"
	"ethertimes/engine/runlog"
	"ethertimes/internal/collect"
	"ethertimes/internal/discover"
	"ethertimes/internal/graph"
	"ethertimes/internal/lab"
	"ethertimes/internal/memory"
	"ethertimes/internal/publish"
	"ethertimes/internal/publish/ghost"
	"ethertimes/internal/quality"
	"ethertimes/internal/research"
	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/data"
	srcevents "ethertimes/internal/sources/events"
	"ethertimes/internal/sources/page"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
	"ethertimes/notices"
	"ethertimes/updates"
)

// dist/app/ holds the interface that make builds from frontend/. It is not
// in the repository. dist/.keep is, so this compiles before the first build.
// dist/licences.json is the licence of every Go module and interface
// package the app is built with, which make has notices/gen write through
// go generate, from the top of the repository, where it reads go.mod and
// the interface. Run through go generate, the release tool sees that the
// app is built with it, see cmd/ethertimes-release/reach.go.
//
//go:generate go -C ../.. run ./notices/gen -built cmd/ethertimes-app/dist/licences.json
//go:embed all:dist
var dist embed.FS

// interfaceHandler serves the built interface, or a page that says how to
// build it.
func interfaceHandler(dist fs.FS, ours pass) http.Handler {
	built, err := fs.Sub(dist, "dist/app")
	if err == nil {
		if _, err = fs.Stat(built, "index.html"); err == nil {
			return ours.page(built, application.AssetFileServerFS(built))
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, notBuiltPage)
	})
}

// windowAssets is all the window asks the app for: the interface in dist,
// whose page alone is given the pass, and the calls of the interface,
// which Wails answers and only that page can make, see ourcalls.go.
func windowAssets(dist fs.FS, report *reporting) application.AssetOptions {
	ours := newPass()
	return application.AssetOptions{
		Handler: interfaceHandler(dist, ours),
		Middleware: func(next http.Handler) http.Handler {
			return recovered(ours.calls(reportMiddleware(report)(next)))
		},
	}
}

const notBuiltPage = `<!DOCTYPE html>
<html lang="en"><head><meta charset="utf-8"><title>The Ether Times</title>
<style>body{font-family:-apple-system,system-ui,sans-serif;background:#16171a;color:#ebe8e3;
margin:0;display:grid;place-items:center;height:100vh}main{max-width:32rem;padding:2rem}
code{background:#262930;padding:2px 6px;border-radius:4px}</style></head>
<body><main><h1>The interface is not built</h1>
<p>This program was built without its interface. Build it with <code>make</code> from the
top of the repository, which builds the interface first, then start <code>bin/ethertimes-app</code>.</p>
</main></body></html>`

func main() {
	mainRan := time.Now()
	// Started by the build before, to see that the system loads this
	// program and every library it links, before it goes in, see
	// trial.go. Getting here is all it asks.
	if os.Getenv(envLoadCheck) == "1" {
		os.Exit(0)
	}
	// Started by the app itself to read one PDF and end, see page.Apart.
	if os.Getenv(envReadPDF) == "1" {
		os.Exit(page.ServePDF(os.Stdin, os.Stdout))
	}
	// macOS wakes what WebKit waits for before it draws the window, see
	// soundparts.go. The step below wakes it for the build it opens.
	sounds := newSoundParts(time.Now, askSounds)
	sounds.wake()
	// Started again to put a new build in place once the app has quit,
	// on quit and on Relaunch, see install.go.
	installIfAsked()
	// One copy at a time from here on, before anything in the app's folder
	// is read or written, see running.go. One opened while a build went in
	// opens that build and ends.
	calls := called()
	program, _ := os.Executable()
	stayed := inPlace(program)
	lock, lockErr := onlyCopy(appFolder(), func(pid int) bool { return gone(pid, installGrace) })
	if errors.Is(lockErr, errHeld) {
		leaveToTheFirst(appFolder())
	}
	theLog.started()
	if lockErr != nil {
		// A disk that takes no lock keeps nobody from the app.
		theLog.line(zerolog.WarnLevel, "app").Err(lockErr).Msg("the app's folder could not be locked, so a second copy could open on it")
	}
	from := runningApp()
	if from != "" && !stayed() && openInstead(lock, from, launchApp) {
		os.Exit(0)
	}
	// No recover: each call is answered behind one.
	go func() {
		for range calls {
			behind("app", "coming forward", comeForward)
		}
	}()
	// A build on trial counts its start, and one that did not say it
	// started twice puts the build before back and ends here, before it
	// reads the app's files. The build before, opened from where it is
	// kept, opens the build on trial and ends here too, see trial.go.
	if leftToTrial(lock, from, launchApp) {
		os.Exit(0)
	}
	st, err := appStore()
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "app").Err(err).Msg("the app's folder could not be opened")
		fmt.Fprintln(os.Stderr, err)
		cannotOpen("The Ether Times cannot open its files", err)
		os.Exit(1)
	}

	var app *application.App
	svc := &EtherTimes{store: st, lock: lock, keeping: newKeeping()}
	svc.researchTurn.room = svc.modelSlots
	// The models are kept loaded while the app is open, and kept again
	// when the settings change them, see keep.go. They are first loaded
	// once a server the last run left behind is stopped, below.
	st.changed = svc.keeping.ask
	svc.newReport()
	// The kinds of source, and the collection that reads them with the
	// keys of the app, made once, see collecting.go.
	svc.kinds = collect.Readers(sources.Client())
	svc.index.Client = sources.Client()
	svc.kinds.SignedIn(sources.Client(), svc.xOwner, svc.xAuthors)
	// The months of the paid APIs are held once for the app, so a
	// collection and Find sources running at once never both spend the
	// last of one, see collect.Budgets.
	budgets := &collect.Budgets{Store: st.data}
	svc.budgets = budgets
	// A regulator's page is asked for only on the internet, and no PDF is
	// read while the sources are.
	regulators := page.Reader{Client: sources.PublicClient(10 * time.Second)}
	svc.collecting.collector = &collect.Collector{Store: st.data, Keys: st.keys, Kinds: svc.kinds, Budgets: budgets, Page: regulators, Wait: collect.Sleep}
	// New sources are found when Find sources is pressed, and a few
	// after each collection by themselves, asking Exa
	// where the stories of the briefs started, and only sites on the
	// internet, since the links come from other people's posts, see
	// finding.go. The collection moves the sources on by their yield
	// through the same finder, and adds the free homes of the biggest
	// makers on Ethereum, see discover.Finder.Field.
	finder := &discover.Finder{Store: st.data, Kinds: svc.kinds, Client: sources.PublicClient(20 * time.Second), Keys: st.keys, Budgets: budgets, BuiltIn: discover.BuiltIn}
	// The run asks the language model the Editor asks, when there is
	// one as it starts, see docs/decisions/2026-12-13-the-model-in-find-sources.md.
	finder.Model = func() stories.Model { return svc.editor().Model }
	svc.finding.finder = finder
	svc.finding.batch = finder.AfterCollect
	// The batch asks the model in the line of the app's own research, one
	// question a turn, so the stories taken in wait at most a question.
	finder.Behind = func(ctx context.Context) (func(), error) {
		return svc.researchTurn.takeBehind(ctx, func(int) {})
	}
	svc.finding.line = finder.Behind
	svc.collecting.find = svc.finding.after
	// The tests of this build, for the Laboratory, see laboratory.go.
	svc.laboratory.tests, svc.laboratory.make = lab.Tests, svc.newLab
	svc.laboratory.by = func() (string, string) { return runningVersion(), svc.writerNow() }
	// What the app learns from its own work, see remembering.go.
	svc.memory = &memory.Memory{Store: st.data}
	svc.searches = finder.Searches
	svc.seeker = finder
	svc.ghostAt = func(ctx context.Context, host string) (string, error) {
		return ghost.Address(ctx, sources.Client(), host)
	}
	// The links of Tim's note are read for a redraft by the kind that
	// knows them, and any other page only on the internet, see
	// collect.Looker.
	svc.pages = collect.Looker{Kinds: svc.kinds, Keys: st.keys, Page: page.Reader{Client: sources.PublicClient(10 * time.Second), PDF: readPDF}}.Look
	// What was cut before is read again the same way.
	svc.collecting.collector.Look = svc.pages
	svc.collecting.ager = finder
	svc.collecting.fielder = finder
	// The stories after each collection, and Tim's acts on them, see
	// today.go.
	svc.review = &review.Review{Store: st.data, OnX: svc.xOn, Said: svc.graded}
	svc.collecting.editor = svc.editor
	svc.holdBehind = svc.store.machine.HoldBehind
	svc.collecting.ahead = svc.holdBehind
	svc.collecting.queue = svc.afterCollect
	svc.collecting.picks = svc.bookmarked
	svc.collecting.changed = svc.storiesChanged
	svc.collecting.handed = svc.sentFromSubstack
	// A language model that arrives judges what waited for one.
	svc.keeping.loaded = svc.collecting.modelHere
	// What the Go side tells the window goes through Wails' events, once
	// the app is made, see events.go.
	svc.tellWindow(emitterFunc(func(name string, data ...any) bool {
		return app != nil && app.Event.Emit(name, data...)
	}))
	// The log as Settings shows it, while Settings is open, as lines are
	// written, about once a second at most. See watch in applog.go.
	go behind("app", "showing the log in Settings", func() {
		theLog.watch(func(st LogStatus) { appLogEvent.to(svc.tell, st) },
			func() <-chan time.Time { return time.After(time.Second) })
	})
	// Nothing the app started outlives it: a model loaded or still loading
	// is stopped and no other is loaded. On macOS app.Run never returns:
	// Cmd+Q ends the process from inside Cocoa once the shutdown hooks
	// have run, so this has to be one of them.
	quit := sync.OnceFunc(func() {
		// A fault on the way out still lets the app quit.
		behind("app", "stopping what the app started", func() { svc.closeDown() })
	})
	// What Cmd+Q does, see quit.go. The hook above stays for whatever
	// ends the app without asking, a signal from the terminal among them.
	leave := &leaving{
		asked: func() bool { return svc.updates.relaunchingNow() },
		say:   func(what string) { quitEvent.to(svc.tell, what) },
		stop:  quit,
		quit:  func() { app.Quit() },
	}

	app = application.New(application.Options{
		Name:        "The Ether Times",
		Description: "Writes a daily brief on Ethereum from what was said the day before",
		Services:    []application.Service{application.NewService(svc)},
		Assets:      windowAssets(dist, svc.report),
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		OnShutdown: quit,
		ShouldQuit: leave.shouldQuit,
		// What Wails says goes into the app's log. Its debug lines are one
		// for every request the window makes.
		Logger: theLog.slog("wails", zerolog.InfoLevel),
		// A panic Wails catches, in a window's event, an event of the app
		// or a call from the window, goes into the app's log and the app
		// goes on. Without a handler of ours Wails ends the app.
		PanicHandler: wailsPanicked,
	})
	svc.app = app
	svc.leave = leave
	go behind("updates", "tidying old updates", func() {
		now := time.Now()
		tidyUpdates(os.TempDir(), now)
		if exe, err := os.Executable(); err == nil {
			tidyUpdates(stagingFolder(exe), now)
		}
	})
	svc.updates = newUpdating(app.Updater, app.Quit, st, svc.idle, func(u UpdateState) {
		updatesEvent.to(svc.tell, u)
	})
	svc.updates.readied = func() { sounds.wake() }
	app.Menu.Set(appMenu(app, svc.tell, func() {
		go behind("updates", aLook, svc.updates.checkNow)
		showUpdatesEvent.to(svc.tell)
	}))
	// The commit of the build on the Updates page is a link, so a right
	// click on it offers what a right click on a link offers in Safari.
	if commit := updates.CommitURL(buildCommit); commit != "" {
		link := app.ContextMenu.New()
		link.Add("Open Link").OnClick(func(*application.Context) { _ = svc.OpenCommit() })
		link.Add("Copy Link").OnClick(func(*application.Context) { app.Clipboard.SetText(commit) })
		app.ContextMenu.Add("commit", link)
	}

	// Before the first window, since WebKit reads its settings once.
	checkSpelling()
	// Narrow first: the window opens at the size of the mockups' desktop
	// frame and narrows to a phone's width, see the spec's Interface.
	svc.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             mainWindow,
		Title:            "The Ether Times",
		Width:            1280,
		Height:           820,
		MinWidth:         390,
		MinHeight:        560,
		BackgroundColour: behindThePage(),
		URL:              "/",
		Mac:              macWindow(),
	})
	svc.chrome = watchChrome(svc.tell, svc.window, "app")
	freeRefresh(svc.window)
	keepDrawing(svc.window)
	darkBehind(svc.window, "app")
	watchSight(svc.window)
	theLog.sayUse(macUsed(svc.window))
	// The window waits out of sight until Today is drawn, and the models too,
	// see opening.go.
	_, updated := readTrial(appFolder())
	svc.opening = newOpening(theTimes.On(context.Background()), time.Now, programStarted(), mainRan, updated)
	svc.opening.sounds = sounds.answer
	svc.opening.watch(svc.window)
	late := time.After(drawnWithin)
	go behind("window", "waiting for Today", func() { svc.opening.waitAtMost(late) })
	// A hook, since only one can keep the window open.
	svc.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !leave.closing() {
			e.Cancel()
		}
	})
	svc.window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		svc.report.closeWindow("app")
	})
	svc.report.make = func(closed func()) (front, shut func()) {
		return openReportWindow(app, svc.window, svc.report, closed, func(w *application.WebviewWindow) {
			svc.reportChrome.Store(watchChrome(svc.tell, w, "report"))
		})
	}

	// A llama-server the last run left behind, because it crashed or was
	// killed, is stopped before this run loads a model of its own.
	if st.machine.StopLeftoverServer() {
		theLog.line(zerolog.InfoLevel, "model").Msg("stopped a llama-server the last run of the app left behind")
	}
	go behind("app", "clearing away what a training left", func() { clearTraining(st.files, st.dir, cachesDir()) })
	// No recover: each ask is kept behind one, see keep.
	go svc.keeping.run(st)
	svc.modelsAtStart()
	svc.usualAtStart()
	// The system's first answer about the microphone is slow, so it is
	// asked now rather than at the first Dictate, see listening.ready.
	go behind("listen", "asking whether the app may use the microphone", svc.listening.ready)
	svc.updates.start()
	// The app starts knowing how the last collection ended, and collects
	// only when Collect is pressed, see collecting.atStart. The first
	// time it reads the sources the spec names, see collect.Starting.
	if err := collect.AddStarting(st.data, svc.kinds, st.data.Now()); err != nil {
		theLog.line(zerolog.ErrorLevel, "collect").Err(err).Msg("the starting sources could not be added")
	}
	svc.collecting.atStart(st.data)
	svc.finding.atStart(st.data)
	svc.laboratory.atStart(lab.Last(st.data))
	svc.researchAtStart()
	err = app.Run()
	quit()
	if err != nil {
		theLog.line(zerolog.ErrorLevel, "app").Err(err).Msg("the app stopped")
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// recovered fails a request of the window that panics, and only that
// request. Wails serves each on a goroutine of its own with no recover,
// so a panic in one ended the whole app, Frame Fairy's.
func recovered(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if caught := recover(); caught != nil {
				theLog.line(zerolog.ErrorLevel, "files").Str("path", r.URL.Path).Str("stack", string(debug.Stack())).
					Msgf("the window's request stopped unexpectedly: %v", caught)
				http.Error(w, fmt.Sprintf("the request stopped unexpectedly: %v", caught), http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// EtherTimes is everything the interface can ask for.
type EtherTimes struct {
	app *application.App
	// What the window is told through, see tellWindow.
	tell emitter
	// The app's only window, kept so the bar can ask macOS where it put
	// the title bar and its buttons, and the watch that follows them.
	window *application.WebviewWindow
	chrome *chromeWatch
	// How this start of the app goes until Today is on the screen, see
	// opening.go. nil in a test.
	opening *opening
	// The same for the report window, the one made last, see bugs.go.
	reportChrome atomic.Pointer[chromeWatch]
	store        *store
	// The lock on the app's folder, held until the app has ended, see
	// running.go. nil in a test.
	lock *folderLock
	// Finding and installing a newer build of the app, see updates.go.
	updates *updating
	// What Cmd+Q does, see quit.go.
	leave *leaving
	// The recording for a report, see listen.go.
	listening listening
	// The report window and the draft of a report, see bugs.go.
	report *reporting
	// The models kept loaded while the app is open, see keep.go, and the
	// ones on their way, see models.go.
	keeping   *keeping
	downloads downloads
	// setup is what is still to be set up, see setup.go.
	setup settingUp
	// reportFolder is where a report is put, the Desktop when it is
	// empty, and showReport how it is shown, in Finder when it is empty,
	// see ReportProblem. A test hands in its own.
	reportFolder func() string
	showReport   func(path string) error
	// installSpeech and installLanguage install a model through the
	// machine's network when they are empty, see InstallSpeechModel. The
	// bridge a walk drives hands in its own, so a walk never downloads a
	// model.
	installSpeech   func(m *engine.Machine, ctx context.Context, log *runlog.Log, model engine.SpeechModel, dir string) error
	installLanguage func(m *engine.Machine, ctx context.Context, log *runlog.Log, model engine.LanguageModel, dir string) error
	// clipboard stands in for the system's in tests, see copyText, and
	// richClipboard for its HTML, see copyRich.
	clipboard     func(string) bool
	richClipboard func(html, text string) bool
	// substackFeed stands in for the publication's feed in tests, see
	// MarkSent.
	substackFeed publish.Finder
	// collecting runs the collections, see collecting.go.
	collecting collecting
	// redrafts are the stories Tim's Write is writing now, see briefing.go.
	redrafts redrafts
	// researchTurn lets as many researches run at once as the language
	// model answers asks at once, see Research and modelSlots.
	researchTurn turn
	// earlierPoints keeps what the embedding model said of the stories
	// of earlier briefs, which research compares each story to, so the
	// next research asks it only about its own story, see stories.Memo.
	earlierPoints stories.Memo
	// knownPoints keeps what it said of the questions answered before, see
	// research.Answered.
	knownPoints stories.Memo
	// toolPoints keeps what it said of what each tool of research can answer and
	// of the questions before, see research.Toolbox.
	toolPoints stories.Memo
	// lookups is what research looks numbers and the chain up with, one for the
	// whole life of the app, see data.Lookups.
	lookups data.Lookups
	// verbs is how near the verbs research met lie, each placed once.
	verbs graph.Verbs
	// shelf keeps the parts of research's archive of every brief but the
	// one researched, so a run reads only its own, see research.Shelf.
	shelf research.Shelf
	// index is DefiLlama's lists, for what a thing is and when a hack
	// happened, see srcevents.Index.
	index srcevents.Index
	// taught is what the briefs taught research as it was last logged, see
	// learnedOf.
	taught struct {
		sync.Mutex
		said string
	}
	// headlines are what the stories of a brief are called, for the runs on
	// the Performance page, see performance.go.
	headlines istore.PerBrief[map[string]string]
	// quality is what each brief counts for the tab Briefs there.
	quality quality.Counts
	// reads is the pages the research running now kept, see liveReads.
	reads liveReads
	// researchAsked is every story an act took in that research was
	// started for, so each is researched once, see takenIn.
	researchAsked once
	// stands is every story that stood in a brief when it was last looked
	// at, so an act that takes one in is told from any other, see arrived.
	stands once
	// appPicks is every story the app took into the brief by itself
	// after a Collect while this run of the app went on, so its research
	// stays the app's own when Z brings it back after a Reject, see
	// redrafts.rejected. Tim taking it in himself makes it his, see
	// TakeIn.
	appPicks once
	// researchRuns are the research runs takenIn started, which a test
	// waits for.
	researchRuns sync.WaitGroup
	// resuming is the research a Relaunch ended, held until the window
	// first asks for Today, see researchAtStart.
	resuming heldForWindow
	// damage tells the window of a brief that is damaged, see damaged.go.
	damage damage
	// finding runs Find sources, see finding.go, and searches lists what
	// its runs ask Exa, discover.Finder.Searches, for the Searches page.
	finding  finding
	searches func() (discover.Listed, error)
	// laboratory runs the tests this build has, see laboratory.go.
	laboratory laboratory
	// shining tells a story by its light on Memory, see shining.go.
	shining shining
	// memory is what the app learns from its own work, nil in a test without
	// one, see remembering.go.
	memory *memory.Memory
	// guiding is held while a press on Memory is kept and its story goes by it.
	guiding sync.Mutex
	// seeker searches the web for a question research left open and
	// counts what that brought, the discover.Finder, nil to search for
	// none, see seek.
	seeker interface {
		Place(context.Context, stories.Model, discover.Seeking) (discover.Placed, error)
		Seek(context.Context, stories.Model, discover.Seeking) (discover.Sought, error)
		Answered(key string) error
		Told(key string) error
	}
	// viewing is the earlier brief chosen by the arrows or the calendar, see
	// ShowBrief.
	viewing viewing
	// kinds is the table of the kinds of source, see collect.Readers.
	kinds collect.Kinds
	// pages reads what the links of Tim's note lead to for a redraft,
	// nil to read none, see stories.Editor.Pages.
	pages stories.Pages
	// review takes Tim's acts on the stories, see today.go.
	review *review.Review
	// askModel stands in for the local model when a test sets it, so the
	// stories are judged without one, see editor.
	askModel stories.Model
	// holdBehind holds research's asks of the language model back while
	// a run the user waits on goes, a Write they pressed or the work
	// after a collection, see engine.Machine.HoldBehind. Nil holds
	// nothing back.
	holdBehind func() (done func())
	// wordChecks are the checks of the user's own wording, see words.go.
	wordChecks wordChecks
	// embed stands in for the embedding model when a test sets it, nil
	// for none.
	embed stories.Embed
	// holdEmbed stands in for the embedding model held for many texts, nil
	// to ask each through embed.
	holdEmbed stories.Hold
	// checking runs the checks of the brief, see briefing.go, and getLink
	// stands in for the web when a test sets it.
	checking checking
	getLink  func(ctx context.Context, link string) error
	// previewed is the email in Preview as the window last had it, see
	// previewAgain.
	previewed previewed
	// todayMade counts the Todays made for the window, see Today.
	todayMade made
	// service is the newsletter service, Ghost unless a test hands in its
	// own, and publishing the publisher made from it once.
	publishOnce sync.Once
	service     publish.Service
	publishing  *publish.Publisher
	// ghostAt finds the address a Ghost site answers at behind the one
	// typed in Settings, see ghostSite. Nil in a test that asks nothing.
	ghostAt func(ctx context.Context, host string) (string, error)
	// tested is the last test email sent, see mailtest.go.
	tested lastTest
	// again is the wait before Ghost is asked once more how a send
	// stands, the clock's unless a test hands in its own, see follow.
	again func(time.Duration) <-chan time.Time
	// budgets are the months of the paid APIs, held once for the app,
	// and nil in a test that hands in none.
	budgets *collect.Budgets
	// xSign is the sign-in to X under way, see xsignin.go.
	xSign xSigning
	// neynar stands in for Neynar's address in tests, see theFarcaster.
	neynar   *http.Client
	neynarAt string
}

// idle says whether the app may quit into a new build now, and what to
// call once it has. Nothing the app runs yet stops it: a model download
// carries on from where it stopped.
func (s *EtherTimes) idle() (func(), bool) { return func() {}, true }

// Updates says which build is running, which channel it follows and how far
// a newer build has come. See docs/UPDATES.md.
// Asking also reads the entries of the channels, at most once a minute, so the
// settings can offer the channels before the app has looked by itself.
func (s *EtherTimes) Updates() UpdateState {
	s.updates.saidStarted()
	go behind("updates", "reading the channels", s.updates.refreshList)
	return s.updates.State()
}

// FollowChannel picks the channel to update from, main or a pull request,
// and looks at once.
func (s *EtherTimes) FollowChannel(channel string) error { return s.updates.Follow(channel) }

// SetUpdateMode picks how a newer build comes: "" downloaded from GitHub,
// or "build", made on this Mac from the channel's newest commit.
func (s *EtherTimes) SetUpdateMode(mode string) error { return s.updates.SetMode(mode) }

// CheckForUpdates reads the entries again and looks for a newer build
// now, and downloads it.
func (s *EtherTimes) CheckForUpdates() { go behind("updates", aLook, s.updates.checkNow) }

// OpenCommit opens the commit the running build was made from, on
// GitHub, in the browser. Only that commit, never one the interface names.
func (s *EtherTimes) OpenCommit() error {
	u := updates.CommitURL(buildCommit)
	if u == "" {
		return errors.New("this build was made on this Mac and has no commit")
	}
	return s.openWeb(u)
}

// StayOpen is the question Cmd+Q asked taken away, with Escape or a click,
// so the next Cmd+Q asks again rather than quitting.
func (s *EtherTimes) StayOpen() {
	if s.leave != nil {
		s.leave.stay()
	}
}

// PublishWaits is the window saying that a Publish waits out its countdown,
// or no more, so closing the window meanwhile asks first.
func (s *EtherTimes) PublishWaits(on bool) {
	if s.leave != nil {
		s.leave.publishWaits(on)
	}
}

// RestartToUpdate quits into the build that is ready.
func (s *EtherTimes) RestartToUpdate() error { return s.updates.Restart() }

// Platform is darwin, windows or linux.
func (s *EtherTimes) Platform() string { return runtime.GOOS }

// Licences is the notice of every piece of other people's work the app is
// made of or brings with it, for Acknowledgements in the Help menu.
func (s *EtherTimes) Licences() ([]notices.Notice, error) {
	built, err := builtNotices()
	if err != nil {
		return nil, err
	}
	return notices.All(built)
}

// LicenceText is one of the texts a notice names. Only the texts built
// into the app can be read this way, whatever name is asked for.
func (s *EtherTimes) LicenceText(name string) (string, error) {
	built, err := builtNotices()
	if err != nil {
		return "", err
	}
	return notices.Text(built, name)
}

// builtNotices are the notices make wrote of the Go modules and the
// interface's packages this build has, see notices/gen. A program built
// without make has none, and says so in the log.
func builtNotices() (notices.Built, error) {
	raw, err := dist.ReadFile("dist/licences.json")
	if err != nil {
		theLog.line(zerolog.WarnLevel, "app").Err(err).Msg("built without the licences of its modules and packages, run make")
		return notices.Built{}, nil
	}
	return notices.ReadBuilt(raw)
}

// Chrome says where macOS put its own furniture in a window, "app" or
// "report", or all zeros where the system draws its own title bar. The
// interface asks once and is told again on the window's event, see
// chromeEvent, whenever the answer changes.
func (s *EtherTimes) Chrome(window string) Chrome {
	c := s.chrome
	if window == "report" {
		c = s.reportChrome.Load()
	}
	if c == nil {
		return Chrome{}
	}
	return c.measure()
}

// behindThePage is the colour of both of the app's windows, the page's own
// background, --ink-0 in app.css. It shows wherever the page is not drawn:
// while a window grows, along the side that grows, until WebKit draws the
// page at its new size, and in the sliver between the window's rounded
// corner and the web view's. The growing side is the one a person sees, a
// band as wide as the hand moved, so it wears the colour of the workspace
// around it. The sliver at the top corners then lies in the bar, --ink-1,
// the way the one at the bottom corners lay in the workspace before.
func behindThePage() application.RGBA {
	return application.NewRGB(0x16, 0x17, 0x1a)
}

// macWindow is how both of the app's windows, the app and Report a
// Problem, sit on a Mac.
func macWindow() application.MacWindow {
	return application.MacWindow{
		// Hidden, not HiddenInset. The difference is one flag inside
		// them, UseToolbar, and it is the whole reason the app did not
		// look like a Mac's.
		//
		// A toolbar makes the title bar taller and macOS then insets
		// the three buttons further to centre them in it. Measured
		// against Terminal, VS Code and Chrome in the same screenshot,
		// all at the same scale: their close button sits 16, 17 and 20
		// points below their top edge and 16, 18 and 20 points in from
		// their left. Ours sat at 26 and 26. Six to ten points out in
		// both directions, every time, which is exactly
		// the amount that reads as wrong without being nameable.
		//
		// Without the toolbar macOS lays out an ordinary title bar and
		// puts the buttons where it puts everybody's, which is
		// Terminal's 16 and 16. The bar's height follows by itself,
		// because the app measures it rather than choosing it.
		TitleBar: application.MacTitleBarHidden,
		// No InvisibleTitleBarHeight. A window is dragged by its bar,
		// which says so to Wails' page side, --wails-draggable in
		// Bar.svelte, so only a press the page itself gets can start a
		// drag. Wails' invisible title bar watches every press in the
		// app instead, the ones macOS takes to resize the window by its
		// top edge too, and starts a drag of its own beside the resize.
		// The window then jumps between the two while its top edge is
		// dragged. Wails leaves out only a press near the left or right
		// edge, for the top corners. What the strip gave beyond the bar:
		// a window behind another dragged by its bar in one motion. Now
		// the first press brings it forward, since WebKit gives a page
		// the first click on a window that is not in front only over a
		// selection.
	}
}

// openReportWindow makes the report window, beside the app's window, with
// the app's own page showing Report a Problem alone, see main.ts. It gives
// what brings it forward and what closes it, and calls closed once it is
// gone. Files dropped on it are attached to the report, see bugs.go.
func openReportWindow(app *application.App, main *application.WebviewWindow, report *reporting, closed func(), watch func(*application.WebviewWindow)) (front, shut func()) {
	x, y := 0, 0
	start := application.WindowCentered
	if main != nil {
		b := main.Bounds()
		at := image.Rect(b.X, b.Y, b.X+b.Width, b.Y+b.Height)
		work := at
		if screen, err := main.GetScreen(); err == nil && screen != nil {
			wa := screen.WorkArea
			work = image.Rect(wa.X, wa.Y, wa.X+wa.Width, wa.Y+wa.Height)
		}
		p := beside(at, work, reportWidth, reportHeight)
		x, y, start = p.X, p.Y, application.WindowXY
	}
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "report",
		Title:            "Report a Problem",
		Width:            reportWidth,
		Height:           reportHeight,
		MinWidth:         reportMinWidth,
		MinHeight:        reportMinHeight,
		InitialPosition:  start,
		X:                x,
		Y:                y,
		BackgroundColour: behindThePage(),
		URL:              "/?window=report",
		Mac:              macWindow(),
		// Pictures dropped anywhere on it are attached, see bugs.go.
		EnableFileDrop: true,
	})
	w.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		files := e.Context().DroppedFiles()
		// No recover: dropped has its own, and tells the window.
		go report.dropped(files)
	})
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { closed() })
	darkBehind(w, "report")
	// Its own title bar, measured on its own, before the page can ask.
	watch(w)
	w.Show()
	w.Focus()
	return func() { w.Show(); w.Focus() }, func() { w.Close() }
}

// Copy puts text on the clipboard: what the system said when an update
// check failed, for a report, see Updates.svelte.
func (s *EtherTimes) Copy(text string) error {
	if !s.copyText(text) {
		return errors.New("the clipboard did not take it")
	}
	return nil
}

// copyText puts text on the clipboard. Tests put their own in its place.
func (s *EtherTimes) copyText(text string) bool {
	if s.clipboard != nil {
		return s.clipboard(text)
	}
	return s.app != nil && s.app.Clipboard.SetText(text)
}
