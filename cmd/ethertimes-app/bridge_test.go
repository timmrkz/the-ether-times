package main

// The bridge: the interface in a browser, against the real Go side.
//
// The preview in frontend/preview answers the interface's calls with a
// stand-in written in TypeScript, wails-stub.ts. It is quick and it can be
// made to do anything, but it is a second engine, and it drifts from the
// first. The bridge answers the same calls with the service the app runs:
// the real store, collection, grouping, judging and Today,
// with stand-ins only for what reaches outside the app, the sources, the
// language model, the microphone and the browser. The walks in
// frontend/preview/walks drive it in Playwright's Chromium, as Frame
// Fairy's do. See The walks in docs/TESTING.md.
//
// The browser side is frontend/preview/wails-bridge.ts, which takes the
// place of the Wails runtime: a call is a POST to /call, and what the Go
// side tells the interface comes as server-sent events on /events.
// It stands in for what reaches outside the app: the microphone, which
// hears one sentence, the browser, the Desktop and Finder for Report a
// Problem, and the updates, which the walk of Updates reads from a server
// of signed builds of its own. The walks reach it by a few more
// addresses. POST /menu/undo and
// /menu/redo are the Edit menu. POST /model/hold holds the model's
// drafting until POST /model/release, POST /model/hold-again the same
// with a headline that says the drafts are new ones, and POST
// /model/hold-all every call of the model. POST /sources/hold holds the reading of the
// sources until POST /sources/release. POST /brief/new opens a brief after the
// newest, with the stories of the one before, so the newest is an
// earlier brief that never went out, and the stories queued there are in
// both. POST /brief/waited has what stands in Queued wait there three days
// and then does what a Collect does to Queued. POST /usual/{minutes} has the 20 researches before the walk take that long each.
// GET /report/made says what each
// report Report a Problem made holds. GET /outside lists what was asked
// of the outside. POST /github/down makes GitHub's API answer 503 to the
// open pull requests in the walk of Updates, until POST /github/up. POST
// /github/publish opens pull request 21 there with a build of its own,
// and POST /github/hold keeps every channel's entry from answering until
// POST /github/release. POST /github/build has GitHub build a newer commit
// of the channel followed there, until POST /github/built. POST /step/wrong
// leaves there what the step that puts a build in place leaves when the app
// was opened again meanwhile.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine"
	"ethertimes/internal/collect"
	"ethertimes/internal/discover"
	"ethertimes/internal/keys"
	"ethertimes/internal/memory"
	"ethertimes/internal/publish/x"
	"ethertimes/internal/research"
	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
	"ethertimes/internal/timings"
	"ethertimes/updates/github"
)

// freshWork has the app know of no run but what usual says, since every walk
// runs in one process and the quick runs of one would say what is usual in
// the next.
func freshWork(usual timings.Usual) {
	theWork.mu.Lock()
	theWork.usual = timings.Usual{}
	theWork.runs.Before = nil
	theWork.mu.Unlock()
	theWork.learns(usual)
}

// bus is what the Go side tells the interface, Wails's app.Event.Emit,
// for every browser listening.
type bus struct {
	mu   sync.Mutex
	subs map[chan []byte]struct{}
}

func newBus() *bus { return &bus{subs: map[chan []byte]struct{}{}} }

// Emit sends what the app tells its window, carrying its data the way
// Wails does: one piece as it is, several as a list.
func (b *bus) Emit(name string, data ...any) bool {
	var v any
	switch len(data) {
	case 0:
	case 1:
		v = data[0]
	default:
		v = data
	}
	b.send(name, v)
	return true
}

func (b *bus) send(name string, data any) {
	msg, err := json.Marshal(map[string]any{"name": name, "data": data})
	if err != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		ch <- msg
	}
}

// ServeHTTP is /events: every event, in the order it was told, for as
// long as the page listens.
func (b *bus) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	// Large enough that the app never waits on a page that reads slowly.
	ch := make(chan []byte, 4096)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.subs, ch)
		b.mu.Unlock()
	}()
	flush := http.NewResponseController(w)
	_, _ = io.WriteString(w, ": open\n\n")
	_ = flush.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			if _, err := fmt.Fprintf(w, "data: %s\n\n", msg); err != nil {
				return
			}
			_ = flush.Flush()
		}
	}
}

// outside are the calls that reach beyond the app: the microphone, the
// browser, the network and the updates. The bridge answers them itself,
// so no walk records, opens a page or downloads anything, whatever it
// presses. A dictation hears one sentence and writes it down when it is
// stopped. What a walk asked of them is kept, for it to read at
// /outside.
type outside struct {
	mu    sync.Mutex
	asked []string
	rec   int
	// updates says the Go side answers what Updates asks itself, from a
	// server of builds of the walk's own, see TestWalks.
	updates bool
	// models are how the models stand, all here, see walkModels.
	models ModelsState
}

// walkModels are the models as a Mac has them that is set up, whatever the one
// the walk runs on has.
func walkModels() ModelsState {
	ready := Standing{State: standingOK, Says: saysReady}
	small := func(m engine.LanguageModel) []SmallModelView {
		return []SmallModelView{{LanguageModel: m, Installed: true, OnDisk: m.Download, InUse: true, Standing: ready}}
	}
	speech, language := engine.SpeechModels()[0], engine.LanguageModels()[0]
	return ModelsState{HasServer: true, Downloads: []Download{},
		Speech:    []SpeechModelView{{SpeechModel: speech, Installed: true, InUse: true, Standing: ready}},
		Language:  []LanguageModelView{{LanguageModel: language, Installed: true, OnDisk: language.Download, InUse: true, Fit: "fits", Standing: ready}},
		Embedding: small(engine.EmbeddingModel()), Reading: small(engine.ReadingModel())}
}

const heardSentence = "Every operator has to act on it."

func (o *outside) answer(name string, args []json.RawMessage) (any, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	answers := map[string]func() any{
		"Listen": func() any {
			o.rec++
			return o.rec
		},
		"StopListening":    func() any { return Dictation{Recording: o.rec, Said: []string{heardSentence}} },
		"CancelListening":  func() any { return nil },
		"SettleListening":  func() any { return nil },
		"BreakListening":   func() any { return nil },
		"OpenItem":         func() any { return nil },
		"OpenReadPage":     func() any { return nil },
		"OpenLink":         func() any { return nil },
		"OpenProfile":      func() any { return nil },
		"OpenMemory":       func() any { return nil },
		"OpenSource":       func() any { return nil },
		"OpenReport":       func() any { return nil },
		"OpenCommit":       func() any { return nil },
		"OpenBuildChanges": func() any { return nil },
		"CheckForUpdates":  func() any { return nil },
		"Updates":          func() any { return UpdateState{} },
		"Models":           func() any { return o.models },
	}
	fn, ok := answers[name]
	if !ok || o.updates && (name == "Updates" || name == "CheckForUpdates") {
		return nil, false
	}
	o.asked = append(o.asked, name+string(mustJSON(args)))
	return fn(), true
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// callSafely calls a method and turns a panic into the reason the call
// failed, so a method that needs what the bridge does not have fails
// that call and not the bridge.
func callSafely(method reflect.Value, in []reflect.Value) (out []reflect.Value, failed string) {
	defer func() {
		if v := recover(); v != nil {
			failed = fmt.Sprint(v)
		}
	}()
	return method.Call(in), ""
}

// callHandler answers a call the way Wails does: the method of the
// service by its name, the arguments by position, and the error, when
// there is one, as a call that failed with its message.
func callHandler(s *EtherTimes, o *outside) http.HandlerFunc {
	errType := reflect.TypeFor[error]()
	return func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string            `json:"name"`
			Args []json.RawMessage `json:"args"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		name := req.Name[strings.LastIndex(req.Name, ".")+1:]
		if v, ok := o.answer(name, req.Args); ok {
			_ = json.NewEncoder(w).Encode(v)
			return
		}
		method := reflect.ValueOf(s).MethodByName(name)
		if !method.IsValid() {
			http.Error(w, "there is no call "+name, http.StatusNotFound)
			return
		}
		mt := method.Type()
		var in []reflect.Value
		for i := range mt.NumIn() {
			at := mt.In(i)
			if at == reflect.TypeFor[context.Context]() {
				in = append(in, reflect.ValueOf(r.Context()))
				continue
			}
			v := reflect.New(at)
			if n := len(in); n < len(req.Args) {
				if err := json.Unmarshal(req.Args[n], v.Interface()); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
			}
			in = append(in, v.Elem())
		}
		out, failed := callSafely(method, in)
		if failed != "" {
			http.Error(w, failed, http.StatusInternalServerError)
			return
		}
		var answer any
		for _, v := range out {
			if v.Type().Implements(errType) {
				if !v.IsNil() {
					http.Error(w, v.Interface().(error).Error(), http.StatusInternalServerError)
					return
				}
				continue
			}
			answer = v.Interface()
		}
		_ = json.NewEncoder(w).Encode(answer)
	}
}

// walkItems are what the bridge's one source gives, each about another
// thing, so each is a story. Their words tell the stand-in model below
// what to make of them.
type walkItems struct{}

var walkTitles = []string{
	"Devnet for the next fork live",
	"Execution clients ship their fork-ready releases",
	"Rollup cuts fees after blob change",
	"Close call: DAO votes on its treasury",
	"Close call: wallet adds passkeys",
	"Validator count passes a new high",
}

func (walkItems) Read(_ context.Context, req sources.Request) (sources.Result, error) {
	var out []istore.Item
	for i, title := range walkTitles {
		out = append(out, istore.Item{ID: fmt.Sprintf("walk:%d", i), Title: title, Text: walkText(title), URL: fmt.Sprintf("https://example.org/%d", i), At: req.Since, Kind: "article",
			// The account its page links to, which Tags suggests.
			Linked: []istore.Linked{{URL: fmt.Sprintf("https://example.org/%d/about", i), Text: title, Profiles: []string{fmt.Sprintf("https://x.com/walk_site_%d", i)}}}})
	}
	// A second report of the devnet, which links to the first, so the
	// two are grouped by that tie, that story has two sources and the
	// walk can drag one to the front of its pills.
	out = append(out, istore.Item{ID: "walk:again", Title: walkAgain, Text: walkText(walkAgain), URL: "https://example.org/again", At: req.Since, Kind: "article",
		Links: []string{"https://example.org/0"}})
	// More reports of it, so the story has more sources than fit in one
	// row of its pane, and the walk scrolls to the last of them. Each
	// links to the report before it: a link that many items share ties
	// nothing, see stories.hubLeast.
	before := "https://example.org/again"
	for i, team := range walkTeams {
		url := fmt.Sprintf("https://example.org/team/%d", i)
		title := "Devnet for the next fork live, as " + team + " tells it"
		out = append(out, istore.Item{ID: fmt.Sprintf("walk:team:%d", i), Title: title, Text: walkText(title),
			URL: url, At: req.Since, Kind: "article", Links: []string{before}})
		before = url
	}
	return sources.Result{Items: out}, nil
}

// walkText is what an item of the walk says under its title, since research
// asks the model nothing about a page with no words: the title again, as
// words two items share would group them.
func walkText(title string) string { return title + "." }

// walkTeams tell of the devnet too, each in a report of its own.
var walkTeams = []string{"Geth", "Nethermind", "Besu", "Erigon", "Reth", "Lighthouse"}

// walkAgain is the title of the second report of the devnet.
const walkAgain = "Devnet for the next fork live, as its client teams tell it"

// walkRunsPage is a page a note of the walk links to, the one page the walk
// can read, and walkRuns the sentence it has on the devnet.
const (
	walkRunsPage = "https://example.org/runs"
	walkRuns     = "The support team of the foundation runs the devnet together with the six client teams, who each keep nodes of their own online until the day of the fork and publish what went wrong on them every week."
)

// walkPolish is what a polish of the walk's model adds to a blurb.
const walkPolish = " It reads as one."

// walkModel answers as the local model would: a rollup is layer 2 and
// the rest protocol, the first three judged 5, the close calls 4 and the
// validator count 2, so Rejected lists them in that order after a
// collection, for the walk to take into the brief by hand.
func walkModel(_ context.Context, a stories.Ask) (string, error) {
	switch {
	case strings.Contains(a.Schema, `"drafts"`):
		return walkDrafts(a), nil
	// A polish keeps the blurb it is given but for its end, for the walk
	// to see which card is the polish and what it changed.
	case strings.Contains(a.Schema, `"blurb"`):
		_, blurb, _ := strings.Cut(a.User, "Tim's blurb:\n")
		blurb, _, _ = strings.Cut(blurb, "\n")
		return fmt.Sprintf(`{"blurb":%q}`, blurb+walkPolish), nil
	// Who runs the devnet is answered by the page that says it, and no other
	// question by anything.
	case a.Name == "what answers a question":
		odds := []string{"1"}
		for l := range strings.Lines(a.User) {
			if len(l) < 3 || l[1:3] != ". " {
				continue
			}
			is := "0"
			if strings.Contains(l, walkRuns) && strings.Contains(a.User, "The question: Who runs") {
				is, odds[0] = "1", "0"
			}
			odds = append(odds, is)
		}
		return "[[" + strings.Join(odds, ",") + "]]", nil
	// The sources say otherwise of every sentence with Sunday in it, and
	// the same as the rest, and it can say what they say of one.
	case a.Choices != nil, strings.Contains(a.Schema, `"mends"`):
		return checksWords("on a Sunday", nil)(context.Background(), a)
	// Research finds nothing beyond the story's items, and stops, but for
	// who runs the devnet, on the page the walk's note links to.
	case strings.Contains(a.Schema, `"line"`) && strings.Contains(a.User, walkRuns):
		q := regexp.MustCompile(`(?m)^(\d+)\. Who runs the devnet`).FindStringSubmatch(a.User)
		l := regexp.MustCompile(`(?m)^(\d+)\. .*` + regexp.QuoteMeta(walkRuns)).FindStringSubmatch(a.User)
		if q != nil && l != nil {
			return fmt.Sprintf(`{"facts":[{"line":%s,"answers":[%s]}],"links":[],"note":"who runs it"}`, l[1], q[1]), nil
		}
		return `{"facts":[],"links":[],"note":"nothing new"}`, nil
	case strings.Contains(a.Schema, `"asked"`):
		return `{"q1":{"from":1,"asked":"Who runs the devnet?","answer":"The foundation, with six client teams"}}`, nil
	case strings.Contains(a.Schema, `"line"`):
		return `{"facts":[],"links":[],"note":"nothing new"}`, nil
	case strings.Contains(a.Schema, `"maker"`):
		return `{"maker":""}`, nil
	case strings.Contains(a.Schema, `"open"`):
		return `{"open":[],"own":[]}`, nil
	// The note asks research nothing, so research reads its links alone,
	// but for one that asks who pays, which no page answers, and who runs
	// it, which one does.
	case strings.Contains(a.Schema, `"subject"`) && strings.Contains(a.User, "who pays"):
		return `{"questions":[{"words":"who pays for the devnet","question":"Who pays for the devnet?","subject":["devnet"],"asks":"other"},{"words":"who runs it","question":"Who runs the devnet?","subject":["devnet"],"asks":"other"}],"part":"none"}`, nil
	case strings.Contains(a.Schema, `"subject"`):
		return `{"questions":[]}`, nil
	}
	section, score := "protocol", 5
	switch {
	case strings.Contains(a.User, "Rollup"):
		section = "layer2"
	case strings.Contains(a.User, "Close call"):
		score = 4
	case strings.Contains(a.User, "Validator"):
		score = 2
	}
	return fmt.Sprintf(`{"chain":"","section":%q,"score":%d}`, section, score), nil
}

// walkDrafts are the drafts of the story asked about: the first keeps
// its item's title as the headline, so the list reads the same before and
// after drafting, and a redraft with a note starts it with what was asked.
func walkDrafts(a stories.Ask) string {
	title := "A story"
	for _, t := range walkTitles {
		if strings.Contains(a.User, t) {
			title = t
		}
	}
	first := title
	if _, asked, ok := strings.Cut(a.User, "Tim asks for new drafts: "); ok && !strings.HasPrefix(asked, "\n") {
		asked, _, _ = strings.Cut(asked, "\n")
		first = strings.ToUpper(asked[:1]) + strings.TrimSpace(asked[1:]) + ": " + firstWords(title, 2)
	}
	// Both blurbs have 40 words, the words Settings asks for, so the
	// drafting keeps them.
	blurb := "The teams behind it say what changes for those who run nodes, and the date it takes effect. " +
		"Nodes that do not update by then stop following the chain, so the teams ask every operator to read the notes first."
	other := "What it is, in two short sentences, and how it works, which the post linked below it explains at length. " +
		"Readers who run a validator find the steps to take there, and the date by which to take them."
	return fmt.Sprintf(`{"drafts":[{"headline":%q,"blurb":%q},{"headline":%q,"blurb":%q}]}`,
		first, blurb, "Also: "+firstWords(title, 3), other)
}

// firstWords are the first n words of a title, or all of a shorter one,
// like the note's first line a story of Tim's own is called by.
func firstWords(title string, n int) string {
	w := strings.Fields(title)
	return strings.Join(w[:min(n, len(w))], " ")
}

// bridgeService is the app as the walks have it: a store in memory, one
// feed with the walk's items, and the stand-in model.
func bridgeService(t *testing.T) *EtherTimes {
	t.Helper()
	s, _, _, _ := collectingWith(t, walkItems{})
	s.review = &review.Review{Store: s.store.data, OnX: s.xOn, Said: s.graded}
	s.askModel = walkModel
	// The kinds name each source and give its page, as in the app. The
	// walk adds no source, so nothing asks the internet.
	s.kinds = collect.Readers(http.DefaultClient)
	// The bookmarks are read as the account a walk connects, as in the
	// app, once a walk adds them. The sign-in a walk keeps may not read
	// them, so nothing asks X.
	s.kinds.SignedIn(&http.Client{Transport: nowhere{}}, s.xOwner, s.xAuthors)
	s.collecting.collector.Kinds[istore.KindBookmarks] = s.kinds[istore.KindBookmarks]
	// Ghost and the web stood in for: a walk publishes into memory, and
	// every link of the brief answers.
	s.service = &fakeGhost{}
	emailing(t, s)
	// The one Ghost site of a walk has a domain of its own, and any other
	// address answers nothing.
	s.ghostAt = func(_ context.Context, host string) (string, error) {
		if host == "theethertimes.ghost.io" || host == "theethertimes.example" {
			return "theethertimes.ghost.io", nil
		}
		return "", fmt.Errorf("no Ghost Admin answers at %s", host)
	}
	s.getLink = func(context.Context, string) error { return nil }
	// Substack stood in for: the clipboard takes what it is given, a new
	// post opens nowhere, and the feed shows no post, so Mark sent asks.
	s.clipboard = func(string) bool { return true }
	s.richClipboard = func(string, string) bool { return true }
	s.substackFeed = &substackFeed{}
	// The months of the paid APIs, which a thread on X is paid from once
	// a walk connects X, POST /x/connect.
	s.budgets = &collect.Budgets{Store: s.store.data}
	// A walk reads one page a note links to, and of any other the pane says
	// it did not.
	s.pages = func(_ context.Context, link string) (istore.Linked, error) {
		if link == walkRunsPage {
			return istore.Linked{Title: "Who runs what", Text: walkRuns}, nil
		}
		return istore.Linked{}, errors.New("the walk reads no page")
	}
	s.collecting.editor = s.editor
	s.collecting.changed = s.storiesChanged
	// Find sources as in the app, with a client that reaches nothing: a
	// walk asks the internet nothing, so a site it would ask fails.
	finder := &discover.Finder{Store: s.store.data, Kinds: s.kinds, Client: &http.Client{Transport: nowhere{}}}
	// It asks the stand-in model, as the app asks the Editor's, since
	// with no model a run asks nothing.
	finder.Model = func() stories.Model { return s.editor().Model }
	s.finding.finder = finder
	// And its batch after each Collect, as the app runs it.
	s.finding.batch = finder.AfterCollect
	finder.Behind = func(ctx context.Context) (func(), error) {
		return s.researchTurn.takeBehind(ctx, func(int) {})
	}
	s.finding.line = finder.Behind
	s.collecting.find = s.finding.after
	s.searches = finder.Searches
	s.collecting.ager = finder
	// Two drafts a story, as many as the stand-in model writes, so a
	// round asks once and a redraft beside Tim's card writes one.
	if err := s.store.data.Update(func(d *istore.Data) error {
		return d.SetSetting(stories.VariantsSetting, json.RawMessage("2"), time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC))
	}); err != nil {
		t.Fatal(err)
	}
	s.newReport()
	// Report a Problem saves into a folder of the test's own, in place
	// of the Desktop, and Finder is asked to show nothing.
	//
	// On the real disk: ReportProblem writes the report with os.WriteFile,
	// the way the app puts it on the Desktop for Tim to send.
	made := t.TempDir()
	s.reportFolder = func() string { return made }
	s.showReport = func(string) error { return nil }
	return s
}

// searchedFor is the questions "Who runs it?" and "Who pays for it?" of each
// of stories searched for now, the first story's first of them answered and
// told by a draft, and what such
// searches did in the week before: four, two of them answered and one of
// those told by a draft.
func searchedFor(d *istore.Data, stories []string, now time.Time) {
	for i, id := range stories {
		for _, q := range []string{"Who runs it?", "Who pays for it?"} {
			h := fnv.New32a()
			h.Write([]byte(q))
			first := i == 0 && q == "Who runs it?"
			// The key discover gives the search of a question, see gapKey there.
			d.OpenAsked(istore.Search{Key: fmt.Sprintf("gap %s %08x", id, h.Sum32()), Pages: 2, Answered: first, Told: first}, 7_000, now)
		}
	}
	for i := range 4 {
		d.OpenAsked(istore.Search{Key: fmt.Sprintf("gap before%d q", i), Opening: fmt.Sprintf("Question %d of the week before", i+1), Pages: 10, Answered: i < 2, Told: i < 1}, 7_000, now.AddDate(0, 0, -7))
	}
}

// gate holds the stand-in model's drafting while a walk asks it to,
// POST /model/hold, until POST /model/release. POST /model/hold-all
// holds every call of the model, judging too.
type gate struct {
	mu   sync.Mutex
	held chan struct{}
	all  bool
	// again has the drafts held say in the first headline that they are new
	// ones, since the stand-in writes the same ones each time.
	again bool
}

func (g *gate) hold(all, again bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.held == nil {
		g.held = make(chan struct{})
	}
	g.all, g.again = all, again
}

func (g *gate) release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.held != nil {
		close(g.held)
		g.held = nil
	}
	g.all, g.again = false, false
}

func (g *gate) model(m stories.Model) stories.Model {
	return func(ctx context.Context, a stories.Ask) (string, error) {
		g.mu.Lock()
		all, again := g.all, g.again
		g.mu.Unlock()
		drafting := strings.Contains(a.Schema, `"drafts"`)
		if all || drafting {
			if err := g.wait(ctx); err != nil {
				return "", err
			}
		}
		answer, err := m(ctx, a)
		if again && drafting {
			answer = strings.Replace(answer, `{"headline":"`, `{"headline":"Again: `, 1)
		}
		return answer, err
	}
}

// wait returns once the gate is let go, at once when it is not held.
func (g *gate) wait(ctx context.Context) error {
	g.mu.Lock()
	held := g.held
	g.mu.Unlock()
	if held == nil {
		return nil
	}
	select {
	case <-held:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// gatedReader reads a source once its gate lets it, POST /sources/hold
// until POST /sources/release, so a walk sees what the app shows while
// Collect reads, before the stories are grouped.
type gatedReader struct {
	g *gate
	sources.Reader
}

func (r gatedReader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	if err := r.g.wait(ctx); err != nil {
		return sources.Result{}, err
	}
	return r.Reader.Read(ctx, req)
}

// nowhere is the internet as a walk has it: every request fails.
type nowhere struct{}

func (nowhere) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("a walk asks the internet nothing")
}

// pageClock starts the page's clock at the time the store goes by, see
// testNow, and lets it run from there. The page and the Go side are on
// one clock in the app, and a page on the machine's own would say a brief
// sent now went out days ago, and otherwise at midnight.
const pageClock = `<script>
{
  const real = Date;
  const ahead = real.now() - %d;
  window.Date = class extends real {
    constructor(...at) {
      super(...(at.length ? at : [real.now() - ahead]));
    }
    static now() {
      return real.now() - ahead;
    }
  };
}
</script>
`

// The walks, see frontend/preview/walks: each walk is a script Node runs
// against the bridge, with a fresh app for each. Only with make walks,
// which builds the interface for the bridge first.
func TestWalks(t *testing.T) {
	if os.Getenv("ETHERTIMES_WALKS") == "" {
		t.Skip("the walks run with make walks")
	}
	frontend, err := filepath.Abs(filepath.Join("..", "..", "frontend"))
	if err != nil {
		t.Fatal(err)
	}
	dist := filepath.Join(frontend, "preview", "dist-bridge")
	// On the real disk: the interface the walks open is the one vite built.
	page, err := os.ReadFile(filepath.Join(dist, "index.html"))
	if err != nil {
		t.Fatalf("the interface for the bridge is not built, run make walks: %v", err)
	}
	page = bytes.Replace(page, []byte("<head>"), fmt.Appendf([]byte("<head>"), pageClock, testNow.UnixMilli()), 1)
	walks, err := filepath.Glob(filepath.Join(frontend, "preview", "walks", "*.mjs"))
	if err != nil || len(walks) == 0 {
		t.Fatalf("no walks in %s: %v", frontend, err)
	}
	for _, walk := range walks {
		name := strings.TrimSuffix(filepath.Base(walk), ".mjs")
		t.Run(name, func(t *testing.T) {
			freshWork(timings.Usual{})
			// Performance is read back from the timings, which the other
			// walks keep none of. On the real disk, as testLog says.
			if name == "performance" {
				testLog(t)
				theLog.sayUse(func() macUse {
					return macUse{app: processUse{cpu: 0, memory: 900 << 20}, window: processUse{cpu: 0, memory: 250 << 20}, awake: -1}
				})
			}
			s := bridgeService(t)
			b := newBus()
			o := &outside{models: walkModels()}
			s.setup.models = func() ModelsState { return o.models }
			// What a Collect needs is there from the start, but in the walk of
			// Settings, which saves the last of it.
			if name != "settings" {
				if err := s.SaveKey(string(keys.Exa), "walk-key"); err != nil {
					t.Fatal(err)
				}
			}
			s.tellWindow(b)
			var cs *channelServer
			published := [][3]string{{"main", "0.4.0-main.1111111", "main"}, {"pr-20", "0.4.0-pr20.2222222", "twenty"}}
			// The walk of Updates follows channels read from a server
			// of signed builds of its own, as the tests of updating do,
			// running main's build. Every other walk is told nothing
			// is followed.
			steps := afero.NewMemMapFs()
			if name == "updates" {
				cs = newChannelServer(t)
				cs.publish(t, published...)
				u := updatingFor(t, cs, false, "main", "", "0.4.0-main.1111111", func(u UpdateState) { updatesEvent.to(s.tell, u) })
				cleanStaged(t, u)
				// A Mac that can build, whose build never ends by itself.
				u.builder = &fakeBuilder{newest: pushed, hold: make(chan struct{})}
				u.state.CanBuild = true
				u.now = func() time.Time { return testNow }
				u.stepSaid = func() (stepEnd, bool) { return takeEnded(steps, "/app") }
				s.updates, o.updates = u, true
			}
			g := &gate{}
			s.askModel = g.model(walkModel)
			// Two tests of two cases each, which no other walk has, so no
			// other shows the page.
			if name == "laboratory" {
				aLaboratory(t, s, g.model(answersAnything))
				aComparison(s)
			}
			// What the app chose of a story of an earlier day and one of this
			// one, for Memory to have cards of.
			if name == "memory" {
				aMemory(t, s)
			}
			// Performance says what came of the user's presses, none here.
			if name == "performance" {
				s.memory = &memory.Memory{Store: s.store.data}
			}
			reads := &gate{}
			feed := s.collecting.collector.Kinds[istore.KindFeed]
			feed.Reader = gatedReader{reads, feed.Reader}
			s.collecting.collector.Kinds[istore.KindFeed] = feed
			mux := http.NewServeMux()
			mux.Handle("POST /call", callHandler(s, o))
			mux.Handle("GET /events", b)
			// The model's drafting held and let go, so a walk sees what
			// the app shows at the press of Write, before its drafts land.
			mux.HandleFunc("POST /model/{what}", func(w http.ResponseWriter, r *http.Request) {
				switch r.PathValue("what") {
				case "hold":
					g.hold(false, false)
				case "hold-again":
					g.hold(false, true)
				case "hold-all":
					g.hold(true, false)
				default:
					g.release()
				}
			})
			// The reading of the sources held and let go, so a walk sees
			// what Collect shows before any source is read, and every
			// source with nothing new for 20 days, or read by no Collect for 4.
			mux.HandleFunc("POST /sources/{what}", func(w http.ResponseWriter, r *http.Request) {
				switch r.PathValue("what") {
				case "hold":
					reads.hold(false, false)
				case "quiet":
					err := s.store.data.Update(func(d *istore.Data) error {
						for _, src := range d.Sources {
							src.Found = src.Checked.AddDate(0, 0, -20)
						}
						return nil
					})
					if err != nil {
						http.Error(w, err.Error(), http.StatusInternalServerError)
					}
				case "lost":
					err := s.store.data.Update(func(d *istore.Data) error {
						for _, src := range d.Sources {
							src.Errors, src.ReadTo = 13, s.store.data.Now().AddDate(0, 0, -4)
						}
						return nil
					})
					if err != nil {
						http.Error(w, err.Error(), http.StatusInternalServerError)
					}
				default:
					reads.release()
				}
			})
			// GitHub's API down and up again, one more pull request
			// published, and the entries held and let go, so a walk sees
			// what the channel list says before they are read. For the
			// walk of Updates.
			const openedAgain = "the app was opened again, so it was left as it is"
			mux.HandleFunc("POST /step/wrong", func(w http.ResponseWriter, _ *http.Request) {
				if err := writeEnded(steps, "/app", stepEnd{NotIn: openedAgain, Why: openedAgain}); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
				}
			})
			mux.HandleFunc("POST /github/{what}", func(w http.ResponseWriter, r *http.Request) {
				if cs == nil {
					http.Error(w, "only the walk of Updates reads GitHub", http.StatusNotFound)
					return
				}
				// A newer commit of the channel followed that a Mac at
				// GitHub has had for two minutes, and none again. With
				// no build that says how long one takes, that is six
				// minutes, 25 seconds of them before the Mac.
				gh := s.updates.github.(*fakeGitHub)
				switch r.PathValue("what") {
				case "build":
					gh.saysBuild(pushed, github.Build{What: github.Building, Begun: testNow.Add(-150 * time.Second), OnMac: testNow.Add(-2 * time.Minute)}, nil)
					return
				case "built":
					gh.saysBuild("", github.Build{}, nil)
					return
				}
				if r.PathValue("what") == "publish" {
					cs.publish(t, append(published, [3]string{"pr-21", "0.4.0-pr21.3333333", "twenty-one"})...)
					return
				}
				cs.mu.Lock()
				defer cs.mu.Unlock()
				switch r.PathValue("what") {
				case "down":
					cs.openErr = errors.New("GitHub answered 503 Service Unavailable to the open pull requests")
				case "up":
					cs.openErr = nil
				case "hold":
					cs.holdEntries = make(chan struct{})
				case "release":
					close(cs.holdEntries)
					cs.holdEntries = nil
				}
			})
			// What the menu bar sends, which a browser has no menu bar for.
			mux.HandleFunc("POST /menu/{what}", func(w http.ResponseWriter, r *http.Request) {
				b.Emit("undo", r.PathValue("what"))
			})
			// The first Cmd+Q, ask, which a browser keeps for itself, and
			// the app on its way out, going.
			mux.HandleFunc("POST /quit/{what}", func(_ http.ResponseWriter, r *http.Request) {
				quitEvent.to(b, r.PathValue("what"))
			})
			// A brief opened after the newest, the day after it goes
			// out, so the one that was newest is an earlier brief that
			// never went out, as a build before the briefs of every day
			// could leave. It opens the way a collection of that day
			// opens it, with what waited in Queued.
			mux.HandleFunc("POST /brief/new", func(w http.ResponseWriter, r *http.Request) {
				last, err := s.store.data.Brief(s.newest())
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				// It takes the stories of the brief before it, so the walk
				// has rows to press keys on whatever the collection found,
				// and whatever its work after was meanwhile: from now on
				// the store refuses that work on an earlier brief.
				ids, err := s.store.data.Briefs()
				if err == nil && len(ids) > 1 {
					var before istore.Brief
					var waiting []string
					if before, err = s.store.data.Brief(ids[len(ids)-2]); err == nil {
						err = s.store.data.UpdateBrief(last.ID, func(b *istore.Brief) error {
							b.Stories = before.Stories
							// Research left a question open on what waits
							// in Queued, which both briefs then hold, and
							// searched for it, so Searches has a search of
							// a story of two. Another has its answer from
							// a page no search found.
							for i := range b.Stories {
								if st := &b.Stories[i]; review.Group(*st) == review.GroupQueued {
									st.Research = &istore.Research{Questions: []istore.Question{
										{ID: 1, Text: "Who runs it?", Own: true, State: istore.QuestionUnfound},
										{ID: 2, Text: "Who pays for it?", Own: true, State: istore.QuestionAnswered},
									}}
									waiting = append(waiting, st.ID)
								}
							}
							return nil
						})
					}
					if err == nil {
						err = s.store.data.Update(func(d *istore.Data) error { searchedFor(d, waiting, s.store.data.Now()); return nil })
					}
				}
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				at := last.Day().AddDate(0, 0, 1)
				if _, err := s.store.data.OpenBrief(at); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				s.storiesChanged()
			})
			// What a Collect does to Queued once every story there waited
			// three days: the day each went in is all that is made up.
			mux.HandleFunc("POST /brief/waited", func(w http.ResponseWriter, _ *http.Request) {
				id := s.newest()
				err := s.store.data.UpdateBrief(id, func(b *istore.Brief) error {
					for i := range b.Stories {
						if st := &b.Stories[i]; review.Group(*st) == review.GroupQueued {
							st.QueuedOn = b.Day().AddDate(0, 0, -istore.FreshDays).Format(time.DateOnly)
						}
					}
					return nil
				})
				if err == nil {
					_, err = s.review.AutoQueue(id, istore.FreshDays)
				}
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				s.storiesChanged()
			})
			// A story researched on the two days before, which read a story
			// of an earlier brief on the first: what the walk's own
			// research, all of today, never lists.
			mux.HandleFunc("POST /research/{id}", func(w http.ResponseWriter, r *http.Request) {
				ids, err := s.store.data.Briefs()
				var told string
				var from []istore.Continued
				for _, id := range ids {
					if b, e := s.store.data.Brief(id); e == nil && id != s.newest() && len(b.Order) > 0 {
						told = "brief:" + id + "/" + b.Order[0]
						for _, e := range research.StoriesRan(b)[:1] {
							from = append(from, istore.Continued{Brief: e.Brief, Story: e.Story, Headline: e.Headline, Sent: e.Sent})
						}
						break
					}
				}
				if err != nil || told == "" {
					http.Error(w, fmt.Sprintf("there is no earlier brief with a story: %v", err), http.StatusInternalServerError)
					return
				}
				err = s.store.data.UpdateBrief(s.newest(), func(b *istore.Brief) error {
					end := testNow.AddDate(0, 0, -1)
					start := end.AddDate(0, 0, -1)
					for i := range b.Stories {
						if st := &b.Stories[i]; st.ID == r.PathValue("id") {
							st.Research = &istore.Research{Runs: 1, At: end, Ran: []istore.Ran{{Start: start, Drafted: end}}, Trail: []istore.Read{{Link: told, Run: 1, At: start, Facts: 2}, {Link: "https://example.org/late", Run: 1, At: end}}, Continues: from}
						}
					}
					return nil
				})
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				s.storiesChanged()
			})
			mux.HandleFunc("POST /usual/{minutes}", func(w http.ResponseWriter, r *http.Request) {
				took, err := time.ParseDuration(r.PathValue("minutes") + "m")
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				var before timings.Usual
				for range 20 {
					before.Took(jobResearch.name, took)
				}
				freshWork(before)
				w.WriteHeader(http.StatusNoContent)
			})
			// A story made one of another kind, as if its first item came
			// from a dashboard, "data", or from Tim's bookmarks,
			// "bookmark", which the walk's one source does not give.
			mux.HandleFunc("POST /story/{id}/{kind}", func(w http.ResponseWriter, r *http.Request) {
				err := s.store.data.UpdateBrief(s.newest(), func(b *istore.Brief) error {
					at := slices.IndexFunc(b.Stories, func(st istore.Story) bool { return st.ID == r.PathValue("id") })
					if at < 0 || len(b.Stories[at].Items) == 0 {
						return errors.New("there is no story with an item to change")
					}
					for i := range b.Items {
						if it := &b.Items[i]; it.ID == b.Stories[at].Items[0] {
							if r.PathValue("kind") == stories.KindData {
								it.Kind = "finding"
							} else {
								it.ByBookmark = true
							}
						}
					}
					return nil
				})
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				s.storiesChanged()
			})
			// X connected in Settings, stood in for by a server that takes
			// posts and refuses the one after the number of posts the walk
			// sends, once, as X refuses one now and then. POST /x/hold keeps
			// each post waiting until POST /x/release.
			taken := &gate{}
			mux.HandleFunc("POST /x/hold", func(http.ResponseWriter, *http.Request) { taken.hold(false, false) })
			mux.HandleFunc("POST /x/release", func(http.ResponseWriter, *http.Request) { taken.release() })
			mux.HandleFunc("POST /x/connect", func(w http.ResponseWriter, r *http.Request) {
				var stop int
				if err := json.NewDecoder(r.Body).Decode(&stop); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				posts := &xPosts{stopAt: stop, taken: taken}
				srv := posts.server(t)
				t.Cleanup(taken.release)
				s.xSign.x = &x.X{Client: srv.Client(), Base: srv.URL, Now: testClock}
				saved := x.Saved{ClientID: "client-id", Access: "good", Refresh: "refresh-0", Account: "ethertimes", Expires: testNow.Add(time.Hour)}
				if err := s.store.keys.Keep(keys.XPosting, saved.Text()); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
				}
			})
			// The brief copied and sent on Substack too, whose feed the look
			// before a collection then finds it on.
			mux.HandleFunc("POST /brief/substack", func(w http.ResponseWriter, r *http.Request) {
				post, _, err := s.publisher().CopyEmail(s.newest())
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				s.substackFeed = &substackFeed{title: post.Subject, link: "https://theethertimes.substack.com/p/one", at: testNow}
				s.sentFromSubstack(r.Context())
			})
			// The email of the brief that went out stopped by Ghost, and
			// sent after all with ?sent.
			mux.HandleFunc("POST /brief/stopped", func(w http.ResponseWriter, r *http.Request) {
				if err := s.store.data.UpdateBrief(s.newest(), func(b *istore.Brief) error {
					b.Stopped, b.Step = true, istore.StepSending
					if r.URL.Query().Has("sent") {
						b.Stopped, b.Step = false, istore.StepSent
					}
					return nil
				}); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				s.storiesChanged()
			})
			// Somebody kept as a tag whom the last brief that went out
			// tagged.
			mux.HandleFunc("POST /brief/tagged/{handle}", func(w http.ResponseWriter, r *http.Request) {
				handle := r.PathValue("handle")
				_, err := s.AddTag("https://x.com/"+handle, "", false)
				ids, listed := s.store.data.Briefs()
				err = errors.Join(err, listed)
				for _, id := range slices.Backward(ids) {
					b, e := s.store.data.Brief(id)
					if e != nil || b.Step != istore.StepSent || b.Sent == nil {
						continue
					}
					err = errors.Join(err, s.store.data.UpdateBrief(id, func(b *istore.Brief) error {
						b.Sent.Tags = append(b.Sent.Tags, istore.Key(handle))
						return nil
					}))
					break
				}
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
				}
			})
			// The checks landing on the newest brief, which tell the
			// window its preview whatever brief Today shows.
			mux.HandleFunc("POST /brief/checked", func(w http.ResponseWriter, r *http.Request) {
				s.previewChanged(s.newest())
			})
			// The reports Report a Problem made, each with what happened
			// and how many pictures it holds, for the walk to read.
			mux.HandleFunc("GET /report/made", func(w http.ResponseWriter, r *http.Request) {
				type made struct {
					Text     string `json:"text"`
					Pictures int    `json:"pictures"`
				}
				all := []made{}
				zips, _ := filepath.Glob(filepath.Join(s.reportFolder(), "*.zip"))
				for _, path := range zips {
					z, err := zip.OpenReader(path)
					if err != nil {
						http.Error(w, err.Error(), http.StatusInternalServerError)
						return
					}
					var m made
					for _, f := range z.File {
						name := strings.TrimPrefix(f.Name, "The Ether Times report/")
						if strings.HasPrefix(name, "pictures/") {
							m.Pictures++
						}
						if name != "what-happened.txt" {
							continue
						}
						rc, err := f.Open()
						if err == nil {
							b, _ := io.ReadAll(rc)
							_ = rc.Close()
							m.Text = string(b)
						}
					}
					_ = z.Close()
					all = append(all, m)
				}
				_ = json.NewEncoder(w).Encode(all)
			})
			// Ten Polishes of the days before, the second five on a newer
			// build and twice as fast, as the app would have timed them.
			mux.HandleFunc("POST /timed", func(w http.ResponseWriter, _ *http.Request) {
				lg := theLog.timesRoot.Load()
				for i := range 10 {
					build, ms := "0.4.0-main.1111111", int64(12_000)
					if i >= 5 {
						build, ms = "0.4.0-pr20.2222222", 6000
					}
					lg.Log().Str("run", "older").Str("span", fmt.Sprint(i)).Str("build", build).Str("name", "polish").
						Time("began", testNow.Add(time.Duration(i-24)*time.Hour)).Int64("ms", ms).Str("end", "done").Send()
				}
				(*theLog.ran.Load())()
			})
			mux.HandleFunc("GET /outside", func(w http.ResponseWriter, r *http.Request) {
				o.mu.Lock()
				defer o.mu.Unlock()
				_ = json.NewEncoder(w).Encode(o.asked)
			})
			files := http.FileServer(http.Dir(dist))
			mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
				if _, err := os.Stat(filepath.Join(dist, filepath.Clean(r.URL.Path))); r.URL.Path == "/" || errors.Is(err, os.ErrNotExist) {
					w.Header().Set("Content-Type", "text/html; charset=utf-8")
					_, _ = w.Write(page)
					return
				}
				files.ServeHTTP(w, r)
			})
			srv := httptest.NewServer(mux)
			defer srv.Close()
			// A walk that fails while the model or the sources are held
			// lets them go, so the server's close does not wait on them.
			defer g.release()
			defer reads.release()
			cmd := exec.Command("node", walk, srv.URL)
			cmd.Dir = frontend
			cmd.Env = append(os.Environ(), "WALKBROWSER="+os.Getenv("WALKBROWSER"))
			out, err := cmd.CombinedOutput()
			t.Logf("%s", out)
			if err != nil {
				t.Fatalf("the walk failed: %v\n%s", err, out)
			}
		})
	}
}
