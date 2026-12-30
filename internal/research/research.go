// Package research is the research loop on one story, started by hand
// with Research or by taking the story into the brief:
// it reads pages, as many side by side as the language model answers asks,
// keeps what they state in one file of the story, asks what is still open
// and picks what to read next, turn after turn, as the decision record of
// 15 December 2026 lays out, see
// docs/decisions/2026-12-15-research-on-a-story.md.
//
// The app holds the cycle and the model only reads a page, sorts its
// facts into the file and asks. Every fact names the page that states
// it, in the page's own words: the model points at a line, a whole
// sentence, and Go takes the words from the page, see linesOf. Progress is
// counted by the facts and the answers a turn adds, never judged by the
// model.
package research

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/grammar"
	"ethertimes/internal/graph"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Page is what a link leads to: its title, its text and its links.
type Page struct {
	Link, Title, Text string
	// Whole is the page's text further than Text, what the model reads of it,
	// for lookAgain, empty for a page with no more.
	Whole string
	Links []string
	// refused says the site did not let the app read it, so it is the app's
	// own copy, see state.itemPage.
	refused bool
	// Said is what the page says around each of Links, as far as it says it,
	// see store.Linked.
	Said []string
	// At is when the page was published, as the archive has it or the page
	// says itself, zero where neither does and for a dashboard's number.
	At time.Time
	// Code says the page is a change to code, see store.Item.
	Code bool
	// Profiles is the accounts on X and Farcaster the page links to, or
	// its source gives it, see store.Profiles, kept on the trail of a
	// page that gave a fact.
	Profiles []string
	// Paywall says the page says itself that it is not free to read, see
	// store.Linked.
	Paywall bool
	// Given are the small facts Text tells that the app was given whole, see
	// store.Given.
	Given []store.Given
}

// saidOf is what p says around its link whose cleaned form is link, the
// first of them.
func (p Page) saidOf(link string) string {
	for i, l := range p.Links[:min(len(p.Links), len(p.Said))] {
		if clean(l) == link {
			return p.Said[i]
		}
	}
	return ""
}

// Read reads the page a link leads to, the app's page reader.
type Read func(ctx context.Context, link string) (Page, error)

// How far a run goes. A turn reads perTurn pages, one of them only to
// explore. A run stops after maxTurns turns, at pagesPerQuestion pages
// for each question open when it started, when no lead is maxSteps
// links or fewer from the story's own items, or when no link left is worth
// another turn, see turnLeast.
const (
	perTurn          = 4
	maxTurns         = 3
	pagesPerQuestion = 2
	maxSteps         = 3
	// deadPages is how many pages read for a question that gave nothing
	// make it dead, deadSite how many dead pages of one site put its
	// links at the back.
	deadPages = 2
	deadSite  = 2
	// postLeads is how many links of a post with no words are read next.
	postLeads = 2
	// ownOpen is the most questions of the story's own open at once.
	ownOpen = 3
	// maxFacts and maxWords hold the file to a size the model can read
	// whole beside a page: about 1,600 tokens.
	maxFacts = 30
	maxWords = 1200
)

// Run is one research run's setup.
type Run struct {
	Model stories.Model
	// Slots is how many asks Model answers at once, engine.Machine.Slots
	// in the app, 0 for one, so as many pages of a turn are noted side by
	// side. With another run in the other slot its asks take their turn
	// beside these.
	Slots int
	Read  Read
	// Questions are the research questions of Settings, one each, in the
	// order they are served.
	Questions []string
	// Shares is how much of each part of the industry runs on Ethereum, as
	// the brief has it, for a note that asks what the news means for
	// Ethereum.
	Shares []store.Share
	// Note is the story's note as it stands now, asked before every
	// turn, so a note Tim writes while research runs steers its next
	// turn. nil reads the note the story had when the run started.
	Note func() string
	// Earlier is the stories earlier briefs ran about the same
	// thing, see Related, read first, so research knows what readers
	// were told already.
	Earlier []Earlier
	// Archive is every item the app keeps and the stories of Earlier's
	// briefs, searched once a run for each open question, see
	// state.search. nil searches nothing.
	Archive *Archive
	// Learned is what the briefs before teach of which pages pay off, see
	// Shelf.For and state.worth. nil knows nothing yet.
	Learned *Learned
	// Raising is what the questions asked before taught of which of those a story
	// raises to ask, see RaisingOf. Its zero value knows nothing yet.
	Raising Raising
	// Embed gives the points a lead is held against the story's news and its
	// open questions by, before its page is opened, see state.compare.
	// Without it leads are weighed by the words they share.
	Embed stories.Embed
	// Known gives the points of the questions answered before, kept from run to run, see
	// placeKnown. nil asks nobody what was answered before.
	Known stories.Embed
	// Mark marks the words of sentences that answer a question, by the reading model, nil
	// without one. What it marks may be looked at first and closes no question, see
	// docs/decisions/2026-12-30-a-small-model-that-reads.md.
	Mark stories.Read
	// Tools is what the app can look up for a question left open, whatever
	// story it is of, see askTools. nil looks nothing up.
	Tools *Toolbox
	// Apart marks the facts of found whose page is about something else, before
	// what they come to is written, see the function Apart. nil marks none.
	Apart func(ctx context.Context, found store.Research) (store.Research, error)
	// Seek looks on the web for pages that answer one of open, the
	// questions the story raised that the run could not answer, asked once
	// a run, before its last turn, or when it would stop sooner, see
	// Run.seek. found is the research as it stands, and fresh says a link
	// is not read yet. It picks the question and holds the limits, see
	// discover.Finder.Seek, and gives no leads when nothing is searched
	// for. nil never searches.
	Seek func(ctx context.Context, found store.Research, open []store.Question, fresh func(link string) bool) []store.Lead
	// Place gives the page that would answer one of open where the app
	// knows it without a search, asked once a run, before Seek and with the
	// same things, see discover.Finder.Place. nil knows none.
	Place func(ctx context.Context, found store.Research, open []store.Question, fresh func(link string) bool) []store.Lead
	// Progress hears, after every page, how many pages the run has read
	// and how many it may read at most as it stands, so the button can
	// show how far it has come. The most grows when a note adds a
	// question, and the run may stop before it.
	Progress func(read, most int)
	// Doing hears each step of the run as it starts, with the link of
	// the page for StepReading, and Kept each page's line of the trail
	// once it is kept, so the pane can show the run as it goes, the
	// model's work between pages too, as Tim asked on 17 December 2026.
	// Either may be nil.
	Doing func(step, link string)
	Kept  func(store.Read)
	// KeepPages is given the pages of each turn as it ends, each as the
	// model was given it, its text as it was read and only the links it
	// was shown, so the app keeps the pages a run read and a way of
	// asking can be tried again on them, see store.ResearchPage. nil
	// keeps none.
	KeepPages func([]store.ResearchPage)
	// Chose hears as the run ends which of the questions the story raised were asked,
	// which sentence was said to answer each, and which tools were asked and whose
	// sentence was the answer, for the app to keep, see store.Choice. nil keeps none.
	Chose func([]store.Choice)
	// Graded is how near the user said sentences come to the question about, by
	// their IDs, see store.Press. nil for nothing said.
	Graded func(about string) map[string]int
	// Right is the sentences the user said are right for a question of any other story
	// than about names, by their IDs, see voices. nil for nothing said.
	Right func(about string) map[string]bool
	// Doubts says that what the user taught speaks against the pick of a choice, so
	// nobody goes by it, see memory.Trust. nil for nothing taught, and then nobody
	// goes by one another story brought.
	Doubts func(store.Choice) bool
	// Verbs is how near two acts lie, kept by the app over every run, so a question
	// after who operates it is answered by who runs it. nil knows the dictionary alone.
	Verbs *graph.Verbs
	// Pages is what KeepPages was given in the story's earlier runs, see
	// state.recall.
	Pages func() []store.ResearchPage
	// Near picks of the pages kept those the drafts read whole beside the
	// story's own, see the function Near. nil picks none.
	Near func(ctx context.Context, pages []store.ResearchPage) ([]string, error)
	// Day is the day of the story's brief, which its news is old by, as the
	// app moves it by, zero for now.
	Day time.Time
	// Now is the clock, Told hears each turn's counts as it ends.
	Now  func() time.Time
	Told func(Turn)
	// Numbers is what the dashboard's own API says behind a finding,
	// data.Lookups in the app: how its number moved, day by day, which
	// apps moved a chain's number, which other chains moved with it and
	// which apps took its fees and trades, what a protocol is, or the
	// hours of a spike of the base fee beside ETH's price, the DEXs'
	// trading and what burned the most. A data story reads them as its first pages, see
	// state.numbers. nil, or no page, reads none.
	Numbers func(ctx context.Context, finding store.Item) data.Behind
	// Listed is what DefiLlama's list of projects says name is, for a
	// thing nothing the app has says it of, see Run.whatItIs. It is told
	// only of a story that leads to it, see state.leadsTo. nil, or false,
	// knows none.
	Listed func(ctx context.Context, name string) (Listed, bool)
	// Hacks is every hack DefiLlama lists, for the day of one a post tells
	// again as new, see stories.OldHacks. nil, or none, knows no day.
	Hacks func(ctx context.Context) []stories.ListedHack
}

// Turn is what one turn did, for the log: counts, never text. Archive
// is how many leads the archive put on the frontier in the turn, Dropped
// how many facts the model dropped from the file as it sorted the new
// ones in, and Cut how many the app cut when it dropped too few. Other
// is how many pages were left out as other news, see state.aboutStory,
// Strayed how many facts were, of the pages read, see state.tells,
// Beside how many facts of other news are kept beside the story, see state.beside, and
// Unfit how many of Failed were read but the model's notes on them
// did not fit, and Blank how many of Failed opened with nothing to read,
// see nothingOn. Reasons is how many sentences its pages gave as why the
// news happened, Led as what led up to it, and Elsewhere how many the
// model gave for one of the two were about other news, see state.reasons.
// Lost is how many of the lines the model named are no sentence a fact can
// be, a row of a table above all, see lineAt. Unsorted says the model's
// sorting of the new facts did not fit, so the app sorted them alone, and
// Unplanned that its plan, or the last turn's check, did not, so the next
// turn reads on in the order the links have. Chance is how likely the best
// link the turn took was to pay off, before its page was read, and Always
// that it held one read whatever its chance, see state.best.
type Turn struct {
	Turn, Pages, Dead, Failed, Unfit, Blank, Other, Strayed, Beside, Facts, Closed, Archive, Dropped, Cut, Reasons, Led, Elsewhere, Lost int
	Explore, Unsorted, Unplanned, Always                                                                                                 bool
	Chance                                                                                                                               float64
	// Taken is how many of the pages went into memory whole, see Run.takeIn.
	Taken int
}

// Counts is what a run did, and why it stopped.
type Counts struct {
	Turns, Pages, Dead, Failed, Blank, Other, Strayed, Beside, Facts, Closed, Reasons, Led, Elsewhere int
	Stopped                                                                                           string
	// Taken is how many pages went into memory whole, with no language model asked.
	Taken int
	// Likely is how many open questions got a likely answer, see store.Question.Likely.
	Likely int
	// Unread says the reading model was there and could not be asked of a question's
	// sentences, so they stood in the order their words gave.
	Unread bool
	// Adds is how many sentences of the pages were picked for what they say beyond the
	// news, see sortPages.
	Adds int
	// Left is how likely the best link of the turn not taken was to pay off,
	// where the run stopped for that, StopWeak.
	Left float64
	// NoteSplits is how often the note was split, NoteFailed how often
	// the split failed and the whole note was asked, NoteQuestions how
	// many questions the last split kept, and NoteTermsGiven and
	// NoteTerms how many terms of subject the model gave, the name whose the
	// question is among them, and how many the questions have, see held.
	NoteSplits, NoteFailed, NoteQuestions, NoteTermsGiven, NoteTerms int
	// Sought is how many pages Seek gave, and Answer the facts of them
	// that answer their question, none while it is not answered.
	Sought int
	Answer []store.Fact
	// Kept is how many pages of the archive the model picked for questions the
	// web would have been asked for next, see askArchive.
	Kept int
	// Again is how many questions were answered by what the run had read
	// already or the app had kept, see lookAgain, Held how many questions were
	// held against sentences in all, Unsaid how many a page says nobody knows
	// yet, Doubted how many had an answer Doubts spoke against, AgainFailed that
	// one of these went wrong, and Placed how many pages Place gave.
	Again, Held, Unsaid, Doubted, Placed int
	// Remembered is how many questions were asked of memory, and Offered for how many
	// the model picked a sentence another story brought, see remember. Before is how many
	// had an answer from before and took it with no model asked, see linked.go, and
	// KnownFailed that the questions answered before could not be looked at.
	Remembered, Offered, Before int
	KnownFailed                 bool
	AgainFailed                 bool
	// Course is the shape of the course of a data story's number, see
	// data.Course, and DayNews how many pages of news of the day it broke
	// were found, see state.dayNews.
	Course  string
	DayNews int
	// Senders is how reading a chain's own blocks ended for a data story,
	// see data.Behind.
	Senders string
	// Compared is how many leads the embedding model compared with the
	// story's news and its questions, and CompareFailed how often it failed.
	Compared, CompareFailed int
	// Gaps is how many questions were asked that were made of what the story leaves
	// open, see Run.gaps, and GapsFailed how often none could be made.
	Gaps, GapsFailed int
	// Lent is how many reasons were left out since they gave the story's own
	// what only a page that never names it says, see stories.Lent.
	Lent int
	// ReasonFailed says the look for why the story happened went wrong, see
	// findReason, and ReasonAnother how many sentences found for it gave a
	// thing of the news to another, see sure.
	ReasonFailed  bool
	ReasonAnother int
	// ReasonLost says what became of the reasons the pages gave where none
	// was held, one of the Lost kinds. It is empty where one is held, where
	// none is left in the file to look at, where the look failed, see
	// ReasonFailed, and where the run asked nothing new. In the report
	// of 25 December 2026 six of eleven stories had lost theirs, and nothing
	// said where.
	ReasonLost string
	// MakerFailed says the model's answer to whose work the news is did not
	// fit, see maker.
	MakerFailed bool
	// Apart is how many facts lie on a page about something else. ApartFailed
	// says the embedding model could not say and Unmeasured that there was
	// nothing to measure by, see stories.ErrUnmeasured, so all stayed.
	Apart int
	// Near is how many pages the drafts read whole beside the story's own,
	// NearFailed that the embedding model gave nothing to pick them by.
	Near        int
	NearFailed  bool
	ApartFailed bool
	Unmeasured  bool
	// ShortFailed says the reading model could not be asked for the words of an answer,
	// so a line of the history is the start of its sentence.
	ShortFailed bool
	// Dates is how many days of the facts the model was asked of, on which
	// the news happened, none where none is old, and WhenFailed that its answer did not fit,
	// see when. PastDue says the story's own page has a day long gone as
	// still to come, see stories.PastDue.
	Dates      int
	WhenFailed bool
	PastDue    bool
	// OldHacks is how many hacks of DefiLlama's list the story tells again,
	// see stories.OldHacks.
	OldHacks int
}

// The steps of a run, as Doing hears them: a page read and noted by
// the model, the facts it found sorted into the file, the questions
// checked and the next pages planned, and the web searched for a question
// left open, which who gives Run.Seek says.
const (
	StepReading   = "reading"
	StepSorting   = "sorting"
	StepPlanning  = "planning"
	StepSearching = "searching"
)

// Why a run stops.
const (
	StopComplete = "complete"    // every question answered, unfound or dead
	StopNoLead   = "no_lead"     // no open question has a page left to read
	StopWeak     = "weak_leads"  // no link left is worth a turn, see turnLeast
	StopProgress = "no_progress" // two turns in a row added nothing
	StopTurns    = "turns"       // maxTurns turns
	StopPages    = "pages"       // the run's pages are spent
)

// Research runs research on the story s, whose items are items, from
// what it found before, and gives what it finds now. It changes nothing
// of s: the caller keeps the result on the story. A run that fails gives
// with its error what its whole turns found, Counts.Turns of them, so
// the pages read are not read again.
func (r Run) Research(ctx context.Context, s store.Story, items []store.Item) (store.Research, Counts, error) {
	res := store.Research{}
	if found := s.Found(); found != nil {
		res = clone(*found)
	}
	res.Runs++
	// Its pages are picked again as it ends, see near. Those there stay until
	// then.
	res.NewsPicked = false
	res.Ran = append(res.Ran, store.Ran{Start: r.now()})
	st := newState(&res, s, items, r.settingsAsked(s, items), r.Archive.usage)
	st.takes = r.takesIn()
	st.learn(r.Learned)
	known, stop := r.placeKnown(ctx, s.ID)
	defer stop()
	st.answered = known
	var c Counts
	if _, err := r.readNote(ctx, st, s.Note, &c); err != nil {
		return res, c, err
	}
	st.earlier(r.Earlier)
	at, step := trace.Start(ctx, "read the numbers")
	c.Course, c.Senders, c.DayNews = st.numbers(at, r.Numbers, r.Archive, s, items)
	step.End(nil)
	early := st.lookUp(r.Archive, st.headline, nil)
	// Asked beside every page, so it adds none to what the run may read. A
	// story whose other questions are all answered reads on for it, up to
	// that.
	budget := r.readsFor(st.open())
	st.disown()
	if r.Pages != nil {
		st.recall(r.Pages())
	}
	st.askReason()
	if r.Chose != nil {
		defer func() { r.Chose(st.chosen(s.ID)) }()
	}
	whole := clone(res)
	// cut is what a run that is stopped or fails gives: its whole turns.
	// Nobody checked the reason they may have found, so the question for it
	// is not answered, and the next run ties it to the news.
	cut := func(c Counts, err error) (store.Research, Counts, error) {
		r.ended(&whole, c)
		answerReason(&whole)
		takeApart(&whole)
		return whole, c, err
	}
	explore, zero := false, 0
	sought := false
	news := st.newsOf(s, items)
	// near is the places asked before the web, each better than the one
	// after it: what the run read already with what the tools and memory say, the pages
	// the app kept, and the page that would state the answer where the app knows it.
	// It says how many pages there are to read.
	looked := false
	near := func() int {
		if !looked {
			looked = true
			r.lookUpOpen(ctx, st, againQuestions)
			r.lookAgain(ctx, st, &c, againQuestions)
		}
		return r.askArchive(ctx, st, &c) + r.lookUpWhy(ctx, st) + r.place(ctx, st, &c)
	}
	// seek searches the web once a run for one question left open, and
	// says whether there are pages to read for it, which the run then may
	// read beside those it had. While there is a turn left to read what is
	// near in, its pages are read and the web waits.
	seek := func() bool {
		if sought {
			return false
		}
		if n := near(); n > 0 && c.Turns < maxTurns-1 {
			budget = max(budget, c.Pages+n)
			explore, zero = false, min(zero, 1)
			return true
		}
		sought = true
		// The web is paid for, so the tools and memory are asked the questions there are
		// since, and the pages read since are looked through: who got the $42 million
		// of the brief of 26 December 2026 stood in an article read the turn before.
		r.lookUpOpen(ctx, st, againQuestions)
		r.remember(ctx, st, &c, st.wanted())
		r.lookAgain(ctx, st, &c, againQuestions)
		if r.takesIn() && r.Seek != nil && len(st.forWeb(r.Archive)) > 0 {
			// Nobody pays for a reason one of the pages has. What goes wrong is asked again
			// as the run ends.
			_ = r.reasonOnPages(ctx, st, &c)
		}
		n := r.seek(ctx, st)
		c.Sought = n
		if n > 0 {
			// Room for them, however little the run had left.
			budget = max(budget, c.Pages) + n
			// One more turn that adds nothing still ends the run.
			explore, zero = false, min(zero, 1)
		}
		return n > 0
	}
	for c.Turns < maxTurns {
		if r.Note != nil {
			// A note's questions bring their pages, as every question does.
			opened, err := r.readNote(ctx, st, r.Note(), &c)
			if err != nil {
				return cut(c, err)
			}
			if opened > 0 {
				budget += r.readsFor(opened)
			}
		}
		st.askWhen(news, r.briefDay())
		// The last turn reads what the search found, so a run takes no turn
		// more than it did, and its drafts are written once, from all of it.
		// The turn before it reads what is near, in the place of links.
		waits := 0
		switch c.Turns {
		case maxTurns - 2:
			waits = near()
		case maxTurns - 1:
			seek()
		}
		if st.open() == 0 {
			// Research again with every question answered still reads
			// further once, from the leads left, so pressing it again
			// always adds a turn while there is somewhere to go. Why the news
			// happened may be asked by no question, and what is near is read for it.
			if c.Turns == 0 && len(st.res.Frontier) > 0 {
				explore = true
			} else if waits == 0 && !seek() {
				c.Stopped = StopComplete
				break
			}
		}
		if c.Pages >= budget && !seek() {
			c.Stopped = StopPages
			break
		}
		st.most = min(budget, maxTurns*r.perTurn())
		// The first turn is always taken, so Research pressed again reads
		// further. After it a turn none of whose links is worth one is as
		// good as no link: the archive and the web are still asked.
		// A turn that was to explore reads the links worth one instead, where
		// the ones it would try are not and others are.
		c.Left = 0
		chance, always := 0.0, false
		next := func() []pick {
			r.compare(ctx, st)
			n := min(r.perTurn(), budget-c.Pages)
			picks := st.pick(n, explore)
			chance, always = st.best(picks)
			// Pages taken in cost no turn of the model, so none is left for being unlikely.
			if c.Turns == 0 || len(picks) == 0 || always || chance >= turnLeast || r.takesIn() {
				return picks
			}
			c.Left = chance
			if picks = st.worthy(n); len(picks) > 0 {
				explore = false
				chance, always = st.best(picks)
			}
			return picks
		}
		picks := next()
		if len(picks) == 0 {
			// A question open with no lead left, as one not found last
			// run and asked again, asks the archive before the run stops.
			if n := st.search(r.Archive); n > 0 {
				early += n
				picks = next()
			}
		}
		if len(picks) == 0 && seek() {
			picks = next()
		}
		if len(picks) == 0 {
			c.Stopped = StopNoLead
			if c.Left > 0 {
				c.Stopped = StopWeak
			}
			break
		}
		c.Left = 0
		at, step := trace.Start(ctx, "a turn", trace.Int("turn", c.Turns+1))
		t, err := r.turn(at, st, &c, picks, c.Turns+1, explore)
		step.Know(trace.Int("pages", t.Pages), trace.Int("facts", t.Facts))
		step.End(err)
		// The pages of a turn are kept as it ends, a stopped one's too,
		// so what was read is kept like the turns research keeps.
		r.keepPages(st)
		t.Archive, early = t.Archive+early, 0
		t.Chance, t.Always = chance, always
		if err != nil {
			return cut(c, err)
		}
		c.Turns++
		c.Pages += t.Pages
		c.Taken += t.Taken
		c.Dead += t.Dead
		c.Failed += t.Failed
		c.Blank += t.Blank
		c.Other += t.Other
		c.Strayed += t.Strayed
		c.Beside += t.Beside
		c.Facts += t.Facts
		c.Closed += t.Closed
		c.Reasons += t.Reasons
		c.Led += t.Led
		c.Elsewhere += t.Elsewhere
		whole = clone(res)
		if r.Told != nil {
			r.Told(t)
		}
		// Pages taken in brought memory what they say, whether or not it was asked for, and
		// how many a run reads is held already, see takenMost.
		if t.Facts+t.Closed+t.Taken > 0 {
			explore, zero = false, 0
			continue
		}
		if t.Other > 0 && t.Pages+t.Failed == 0 {
			// Every page was other news, so nothing was tried yet that
			// could have added something.
			continue
		}
		zero++
		if zero == 2 && c.Turns < maxTurns && seek() {
			continue
		}
		if zero == 2 {
			c.Stopped = StopProgress
			break
		}
		explore = true
	}
	if c.Stopped == "" {
		c.Stopped = StopTurns
	}
	// Memory was not asked yet what the last turn raised. What it says goes through
	// every check the rest does, so it is asked before them.
	r.remember(ctx, st, &c, st.openOnes())
	r.lookAgain(ctx, st, &c, againLast)
	r.confirm(ctx, st, &c)
	r.doing(StepSorting, "")
	if err := r.apart(ctx, st, &c); err != nil {
		return cut(c, err)
	}
	if err := r.maker(ctx, st, &c); err != nil {
		return cut(c, err)
	}
	whole = clone(res)
	c.Closed += st.end()
	at, step = trace.Start(ctx, "find the reason")
	err := r.reasonOnPages(at, st, &c)
	step.End(err)
	if err != nil {
		return cut(c, err)
	}
	st.unanswered()
	if err := r.shorten(ctx, st, &c); err != nil {
		return cut(c, err)
	}
	if err := r.when(ctx, st, s, items, &c); err != nil {
		return cut(c, err)
	}
	r.whatItIs(ctx, st)
	if err := r.near(ctx, st, &c); err != nil {
		return cut(c, err)
	}
	r.ended(&res, c)
	ran := &res.Ran[len(res.Ran)-1]
	ran.Steps = append(ran.Steps, slices.Concat(st.steps(c), st.whenStep())...)
	c.Answer = st.soughtAnswer()
	c.Compared, c.CompareFailed = st.compared, st.compareFailed
	c.Gaps, c.GapsFailed = st.gapsAsked, st.gapsFailed
	takeApart(&res)
	return res, c, nil
}

// takeApart puts beside every question its parts, all of them again, since the
// words of some change from run to run. It asks no model and takes less
// than a millisecond a question.
func takeApart(res *store.Research) {
	for i := range res.Questions {
		p := grammar.Apart(res.Questions[i].Text)
		res.Questions[i].Parts = &p
	}
}

// compare is state.compare, counted. A failure costs the run nothing but the
// order it reads in.
func (r Run) compare(ctx context.Context, st *state) {
	n, err := st.compare(ctx, r.Embed)
	st.compared += n
	if err != nil && ctx.Err() == nil {
		st.compareFailed++
	}
}

// ended dates res as its run ends, with the turns c counts, and keeps on
// the run what became of the note.
func (r Run) ended(res *store.Research, c Counts) {
	res.Turns += c.Turns
	res.At = r.now()
	ran := &res.Ran[len(res.Ran)-1]
	ran.Steps = append(ran.Steps, stories.NoteSteps(res, res.At, closeness, c.ReasonFailed)...)
}

// seek asks Seek for pages that answer one of the questions the story
// raised that are still wanted, and puts them on the frontier, see
// state.found. It says how many of them are there to read.
func (r Run) seek(ctx context.Context, st *state) int {
	open := st.forWeb(r.Archive)
	if r.Seek == nil || len(open) == 0 || ctx.Err() != nil {
		return 0
	}
	// Who searches says StepSearching once the web is asked: until then a
	// question is picked, and nothing may be searched for at all.
	r.doing(StepPlanning, "")
	at, seeking := trace.Start(ctx, "search for an open question")
	n := st.found(r.Seek(at, clone(*st.res), open, func(link string) bool { return !st.read(clean(link)) && !st.learned.leaves(clean(link)) }))
	seeking.End(nil)
	return n
}

// place asks Place, once a run, for the page that would answer the
// questions still wanted, and puts it on the frontier. It says whether it is
// there to read for one of them, as askArchive does, 1 or 0: a run whose
// pages were spent as it was found has room made for it by the next ask, and
// the web waits until then.
func (r Run) place(ctx context.Context, st *state, c *Counts) int {
	if open := st.forWeb(r.Archive); r.Place != nil && !st.placed && len(open) > 0 && ctx.Err() == nil {
		st.placed = true
		r.doing(StepPlanning, "")
		at, placing := trace.Start(ctx, "look for the place that would know")
		leads := r.Place(at, clone(*st.res), open, func(link string) bool { return !st.read(clean(link)) && !st.learned.leaves(clean(link)) })
		placing.End(nil)
		leads = leads[:min(len(leads), 1)]
		if c.Placed = st.found(leads); c.Placed > 0 {
			st.place = clean(leads[0].Link)
		}
	}
	open := st.openIDs()
	if slices.ContainsFunc(st.res.Frontier, func(l store.Lead) bool { return l.Link == st.place && serves(l, open) }) {
		return 1
	}
	return 0
}

// questionsOf is the questions of Settings, and of a hack whose items
// tie no chain to it the one that looks for it, see stories.HackQuestion,
// and of news of tokenized assets the one that looks for Ethereum's share
// of them, see stories.ShareQuestion.
func questionsOf(settings []string, s store.Story, items []store.Item) []string {
	byID := make(map[string]store.Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	asked := slices.Clone(settings)
	if stories.Hack(s, byID) && len(stories.HackedOn(s, byID)) == 0 {
		asked = append(asked, stories.HackQuestion)
	}
	if q := stories.ShareQuestion(s); q != "" {
		asked = append(asked, q)
	}
	return asked
}

// keepPages gives KeepPages the pages given the model since it last
// did.
func (r Run) keepPages(st *state) {
	if r.KeepPages != nil && len(st.seen) > 0 {
		r.KeepPages(st.seen)
	}
	st.seen = nil
}

// keep puts a page read on the trail, and tells Kept.
func (r Run) keep(st *state, read store.Read) {
	st.res.Trail = append(st.res.Trail, read)
	if r.Kept != nil {
		r.Kept(read)
	}
}

// doing tells Doing the step the run starts.
func (r Run) doing(step, link string) {
	if r.Doing != nil {
		r.Doing(step, link)
	}
}

func (r Run) now() time.Time {
	if r.Now == nil {
		return time.Now()
	}
	return r.Now()
}

// turn widens by the pages picked, narrows the file and asks what is
// still open.
func (r Run) turn(ctx context.Context, st *state, c *Counts, picks []pick, n int, explore bool) (Turn, error) {
	t := Turn{Turn: n, Explore: explore}
	var pool []store.Fact
	answers := map[int][]int{}
	// The pages are read one after another and noted side by side, and what
	// each gave enters the state in the order they were picked, so the file
	// is the same however many are noted at once.
	st.under = nil
	st.asksWhy = !st.reasonStands()
	// A page that cannot be read, has nothing to read or says what one read
	// before says costs the turn no place: the next link takes it. One of
	// other news keeps its place, since a page read costs the model a turn.
	places := len(picks)
	read, stop := r.ahead(ctx, st, picks)
	defer stop()
	picks = append(slices.Clone(picks), st.spares(picks, places)...)
	// Memory and the tools need no page, so they are asked while the pages load, memory
	// in every turn, the tools in the first.
	asks := r.toRemember(ctx, st, c, st.wanted(), rememberMost)
	heard := func() {}
	if n == 1 {
		h, stop := r.askToolsAhead(ctx, st)
		defer stop()
		heard = h
	}
	err := stories.SideBySide(ctx, r.Slots, func(i int) (func(context.Context) reading, bool) {
		if i < len(asks) {
			return func(ctx context.Context) reading { return reading{memory: r.recalling(ctx, asks[i])} }, true
		}
		i -= len(asks)
		if i >= len(picks) || places == 0 {
			return nil, false
		}
		p := picks[i]
		r.doing(StepReading, p.lead.Link)
		got := r.open(ctx, st, p, read)
		st.under = append(st.under, store.Read{Link: p.lead.Link, Print: got.kept.Print})
		if got.ask != nil || got.taken || got.kept.Other {
			places--
		}
		if got.ask == nil {
			return func(context.Context) reading { return got }, true
		}
		return func(ctx context.Context) reading {
			ctx, noting := trace.Start(ctx, "note a page")
			if got.note, got.err = got.ask(ctx); got.err == nil && got.why != nil {
				got.joined, got.err = got.why(ctx)
			}
			noting.End(got.err)
			return got
		}, true
	}, func(i int, got reading) error {
		if i < len(asks) {
			st.memorySaid(c, got.memory)
			return nil
		}
		p := picks[i-len(asks)]
		st.drop(p.lead.Link)
		keep := func(read store.Read) {
			read.Link, read.Print, read.Refused = p.lead.Link, got.kept.Print, got.kept.Refused
			read.Title, read.Day = oneLine(got.page.Title, titleMost), got.page.At
			read.Turn, read.Run, read.At = st.res.Turns+n, st.res.Runs, r.now()
			found := p.lead
			found.Link = ""
			read.Lead, read.Question, read.Weighed = &found, p.question, p.weighed
			r.keep(st, read)
		}
		switch {
		case errors.Is(got.err, ErrNoFit):
			// One page the model cannot note is one page lost, like one
			// that cannot be read, never the run: on the trail it is not
			// read again, and the run goes on with the next.
			keep(store.Read{Failed: "the language model could not make notes on it"})
			t.Failed++
			t.Unfit++
			return nil
		case got.err != nil:
			return got.err
		case got.ask == nil && !got.taken:
			keep(got.kept)
			if got.kept.Failed != "" {
				t.Failed++
			}
			if got.blank {
				t.Blank++
			}
			if got.shut {
				st.shutAt[host(p.lead.Link)]++
			}
			for _, l := range got.leads {
				st.lead(l)
			}
			if got.kept.Other {
				t.Other++
			}
			return nil
		}
		page, note := got.page, got.note
		st.had, st.led[p.lead.Link] = append(st.had, page), p.lead
		t.Pages++
		st.pages++
		st.openAt[host(p.lead.Link)] = true
		if r.Progress != nil {
			r.Progress(st.pages, max(st.most, st.pages))
		}
		facts, beside, strayed, lost := make([]store.Fact, 0, len(note.Facts)), st.beside(p.lead.Link, page), 0, 0
		for _, f := range note.Facts {
			// A fact is a whole line of the page, a sentence, so it keeps
			// what it is about, issue 397. A line named twice is one fact,
			// and answers no second question.
			quote, ok := lineAt(got.lines, f.Line)
			if !ok {
				lost++
				continue
			}
			if slices.ContainsFunc(facts, func(o store.Fact) bool { return o.Quote == quote }) {
				continue
			}
			fact := st.factOf(p.lead.Link, quote)
			tells := st.tells(p.lead, page, quote)
			if !tells {
				fact.Beside = beside
			}
			// A fact answers one question, the first it names that it is
			// about: tied to every question it would keep its place in the
			// file for all of them.
			i := slices.IndexFunc(f.Answers, func(q int) bool {
				qq := st.question(q)
				return qq != nil && st.about(fact, *qq) && (tells || takesOther(*qq))
			})
			switch {
			case tells:
			case beside != "":
				t.Beside++
			case i < 0:
				t.Strayed++
				strayed++
				continue
			}
			fact.ID = st.nextID()
			facts = append(facts, fact)
			if i >= 0 {
				answers[f.Answers[i]] = append(answers[f.Answers[i]], fact.ID)
			}
		}
		facts, missed := st.reasons(p.lead, got, facts, answers, &t)
		lost += missed
		t.Lost += lost
		pool = append(pool, facts...)
		for _, l := range note.Links {
			if l.N < 1 || l.N > len(got.shown) {
				continue
			}
			// The model no longer writes why for every link it picks: the
			// plan reads the questions the link may answer, see reason.
			st.lead(store.Lead{Link: got.shown[l.N-1], From: p.lead.Link, Said: page.saidOf(got.shown[l.N-1]), Step: p.lead.Step + 1, For: st.known(l.For)})
		}
		// A page whose facts were lost on the way is not one with nothing to
		// say, and says nothing of its question or its site.
		// What a page taken in answers is seen once all of them are asked, see askMemory.
		dead := len(facts) == 0 && lost == 0 && !got.taken
		if got.taken {
			t.Taken++
			r.takeIn(st, p.lead, page)
		}
		read := store.Read{Facts: len(facts), Strayed: strayed, Dead: dead, Taken: got.taken}
		if len(facts) > 0 {
			// Only a page that gave a fact is about the story, and so are
			// the accounts it links to. One taken in has none yet, see askMemory.
			read.Profiles = page.Profiles
		}
		keep(read)
		if q := st.question(p.question); q != nil {
			q.Pages++
			if dead {
				q.Dead++
			}
		}
		if dead {
			t.Dead++
			st.deadAt[host(p.lead.Link)]++
		}
		return nil
	})
	if err != nil {
		return t, err
	}
	if len(pool) > 0 {
		r.doing(StepSorting, "")
		got, err := r.narrow(ctx, st, pool, answers)
		if err != nil {
			return t, err
		}
		t.Facts, t.Dropped, t.Cut, t.Unsorted = got.added, got.dropped, got.cut, got.unfit
	}
	t.Closed = st.fromNotes(answers)
	// What was asked beside the pages is taken up now they are read, so the plan is for
	// what nobody knows yet.
	heard()
	r.lookUpOpen(ctx, st, 0)
	if r.takesIn() {
		if err := r.askMemory(ctx, st, c, &t); err != nil {
			return t, err
		}
		t.Archive = st.search(r.Archive)
		t.Closed += st.settle(n)
		return t, nil
	}
	r.lookAgain(ctx, st, c, 0)
	// No turn reads what the last one would plan, so it only says which
	// questions its facts answer, the last of sorting them. Links a page
	// gave stay for Research again, whose first turn plans anew.
	step, ask := StepPlanning, r.ask
	if n == maxTurns {
		step, ask = StepSorting, r.check
	} else {
		// The plan is shown the leads worth most, see ask.
		r.compare(ctx, st)
	}
	r.doing(step, "")
	// An answer that does not fit costs the run its plan and nothing it
	// found: it ended two researches on 24 December 2026, one with two whole
	// turns of facts, and neither story got its drafts.
	closed, err := ask(ctx, st)
	if t.Unplanned = errors.Is(err, ErrNoFit); err != nil && !t.Unplanned {
		return t, err
	}
	t.Closed += closed
	t.Archive = st.search(r.Archive)
	if !t.Unplanned {
		// Without the plan nobody held the questions beside the facts or gave
		// them links, so none is called not found yet.
		t.Closed += st.settle(n)
	}
	return t, nil
}

// reasons is facts with the sentences found in page, the one of lead, that
// say why the news happened, each a fact that joins it, letter for letter
// the page's, which the page has to hold. One noted as a fact already
// joins it too and is no second one. A reason mostly names what came before
// the news, so what its page says right before it may name the story in
// its place, see state.tells. One that does not is about other news on the
// page, whatever the model says: a hack on Solana headed the file of a
// story on Ethereum. It answers nothing. On news of the day a number broke the reason
// may name nothing, "the rescue team had to outbid it": the look for the
// reason ties it to the news or drops it. One whose own words are of other
// news stays that, see store.Fact.Beside, unless it is held as the reason.
// A page that says no reason is known gives
// none, and nothing says so to the drafts, which told it to the readers.
// lost is how many of the lines it named can be no fact, see lineAt.
func (st *state) reasons(lead store.Lead, read reading, facts []store.Fact, answers map[int][]int, t *Turn) (_ []store.Fact, lost int) {
	why := st.reason()
	page := read.page
	for _, r := range read.joined.Why {
		if r.Kind != store.JoinsReason && r.Kind != store.JoinsLed {
			continue
		}
		quote, ok := lineAt(read.lines, r.Line)
		if !ok {
			lost++
			continue
		}
		setting := before(read.lines, r.Line)
		tells := st.first[lead.Link] || st.tells(lead, page, strings.TrimSpace(setting+" "+quote))
		beside := ""
		if !tells {
			t.Elsewhere++
			if beside = st.beside(lead.Link, page); beside == "" {
				continue
			}
		} else if !st.tells(lead, page, quote) {
			beside = cmp.Or(st.beside(lead.Link, page), setting, page.Title, lead.Link)
		}
		i := slices.IndexFunc(facts, func(f store.Fact) bool { return f.Quote == quote })
		if i < 0 {
			i = len(facts)
			f := st.factOf(lead.Link, quote)
			f.ID, f.Beside = st.nextID(), beside
			facts = append(facts, f)
		}
		if !tells || facts[i].Joins != "" {
			continue
		}
		facts[i].Joins, facts[i].Before = r.Kind, setting
		if r.Kind == store.JoinsLed {
			t.Led++
			continue
		}
		t.Reasons++
		if why != nil {
			answers[why.ID] = append(answers[why.ID], facts[i].ID)
		}
	}
	return facts, lost
}

// siteAtOnce is how many pages of one site a run reads at once.
const siteAtOnce = 2

// ahead starts reading the pages of picks from the web, all at once, and
// gives how a page is read: one of picks as it comes, any other when asked.
// Read one after another as their turn came, each kept a slot of the model
// waiting. stop ends those nobody needs any more and waits for them. It
// reads of st only what stands still while a turn runs.
func (r Run) ahead(ctx context.Context, st *state, picks []pick) (read Read, stop func()) {
	var doors sync.Map
	fetch := func(ctx context.Context, link string) (Page, error) {
		// A site asked for many pages at once shuts everybody out, and then the app leaves
		// it alone for days.
		door, _ := doors.LoadOrStore(host(link), make(chan struct{}, siteAtOnce))
		select {
		case door.(chan struct{}) <- struct{}{}:
			defer func() { <-door.(chan struct{}) }()
		case <-ctx.Done():
			return Page{}, ctx.Err()
		}
		at, step := trace.Start(ctx, "read a page")
		page, err := st.page(at, r.Read, link)
		step.End(err)
		return page, err
	}
	reading, cancel := context.WithCancel(ctx)
	var all sync.WaitGroup
	begun := map[string]func() (Page, error){}
	for _, p := range picks {
		one := sync.OnceValues(func() (Page, error) { return fetch(reading, p.lead.Link) })
		begun[p.lead.Link] = one
		all.Go(func() {
			// A fault comes out where the page is asked for, which the
			// caller recovers from: one raises it again for who asks.
			defer func() { _ = recover() }()
			_, _ = one()
		})
	}
	return func(ctx context.Context, link string) (Page, error) {
			if one := begun[link]; one != nil {
				return one()
			}
			return fetch(ctx, link)
		}, func() {
			cancel()
			all.Wait()
		}
}

// reading is one page of a turn on its way through: what opening it gave,
// and once ask is answered the model's notes on it, or why there are none.
type reading struct {
	page Page
	// kept is what the trail says of a page no model is asked about, with
	// ask nil, and the print of any page read. blank says it had nothing to
	// read, shut that its site let nobody in, see state.back, and leads are
	// the links of a post that says nothing but where to read on.
	kept        store.Read
	blank, shut bool
	// taken says it goes into memory whole and no model is asked, see takeIn.
	taken bool
	leads []store.Lead
	// lines is the page's text as the model points at it, see linesOf,
	// and shown the links of the page the model is shown, see note.
	lines []line
	shown []string
	ask   func(context.Context) (noted, error)
	note  noted
	// why asks the page why the story happened once its note is made, nil
	// where that is not asked, and joined is what it gave.
	why    func(context.Context) (joined, error)
	joined joined
	err    error
	// memory is what memory said to a question, for a piece of the turn that is no page.
	memory remembering
}

// open reads the page p leads to, and gives the ask for its notes, or what
// the trail says of one the model is not asked about: it could not be
// read, has nothing to read, says the same as one read before, or is other
// news.
func (r Run) open(ctx context.Context, st *state, p pick, read Read) reading {
	page, err := read(ctx, p.lead.Link)
	if err != nil {
		if ctx.Err() != nil {
			return reading{err: ctx.Err()}
		}
		// Only an answer that refuses says something of the rest of its
		// site, not a page that is gone, a picture or a slow answer, and
		// never one post's.
		shut := errors.Is(err, sources.ErrStatus) && !errors.Is(err, sources.ErrMissing) && KindOf(p.lead.Link) != KindPost
		return reading{kept: store.Read{Failed: oneLine(err.Error(), 200), Refused: errors.Is(err, sources.ErrRefused)}, shut: shut}
	}
	if why := nothingOn(page); why != "" && !st.given[p.lead.Link] {
		// A paywall or a login is of one page: others of its site may be free
		// to read, so in this run they wait, and in the next ones they are
		// asked for as any other, at no turn of the model. A check for robots
		// is the site's no to the app, as a 403 is, see siteAsk.
		got := reading{kept: store.Read{Failed: why, Refused: why == botCheck}, blank: true, shut: why != noWords}
		if KindOf(p.lead.Link) == KindPost {
			for _, l := range page.Links[:min(len(page.Links), postLeads)] {
				got.leads = append(got.leads, store.Lead{Link: l, From: p.lead.Link, Said: page.saidOf(clean(l)), Step: p.lead.Step + 1, For: slices.Clone(p.lead.For)})
			}
		}
		return got
	}
	print := fingerprint(page.Text)
	if print != "" && st.printed(print) {
		return reading{kept: store.Read{Print: print, Refused: page.refused, Note: "the same text as a page read before", Dead: true}}
	}
	st.titles[p.lead.Link] = page.Title
	st.unnamed[p.lead.Link] = st.neverNamed(p.lead.Link, page)
	st.count(p.lead.Link, page.Given)
	// A page about other news gave facts the drafts then told as the
	// story's, so the model never reads it. It takes none of the run's
	// pages and is not dead: two dead pages close a question, and no
	// page was read for this one.
	if !st.aboutStory(p.lead, page) {
		note := namesNothing
		if stories.OfAnother(st.from, page.Title, page.Text) {
			note = "tells of another whale or wallet than the story"
		}
		return reading{kept: store.Read{Print: print, Refused: page.refused, Note: note, Other: true}}
	}
	got := reading{page: page, lines: linesOf(page.Title, page.Text), kept: store.Read{Print: print, Refused: page.refused}}
	if r.takesIn() {
		got.taken = true
		return got
	}
	var asked string
	got.ask, got.shown, asked = r.note(st, page, got.lines)
	got.why = r.why(st, p.lead, len(got.lines), asked)
	return got
}

// clone copies res so the run never changes the story it was given.
func clone(res store.Research) store.Research {
	out := res
	out.Facts = slices.Clone(res.Facts)
	for i := range out.Facts {
		out.Facts[i].Also = slices.Clone(out.Facts[i].Also)
	}
	out.Bridges = slices.Clone(res.Bridges)
	out.Questions = slices.Clone(res.Questions)
	for i := range out.Questions {
		out.Questions[i].Answer = slices.Clone(out.Questions[i].Answer)
		out.Questions[i].Beside = slices.Clone(out.Questions[i].Beside)
		out.Questions[i].Subject = slices.Clone(out.Questions[i].Subject)
	}
	out.Passed = slices.Clone(res.Passed)
	out.Trail = slices.Clone(res.Trail)
	out.NewsPages = slices.Clone(res.NewsPages)
	out.Ran = slices.Clone(res.Ran)
	for i := range out.Ran {
		out.Ran[i].Steps = slices.Clone(out.Ran[i].Steps)
	}
	out.Frontier = slices.Clone(res.Frontier)
	for i := range out.Frontier {
		out.Frontier[i].For = slices.Clone(out.Frontier[i].For)
	}
	return out
}

// oneLine is s on one line, cut to at most n runes.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// Questions are the research questions of Settings' text, one a line,
// without the empty lines.
func Questions(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = oneLine(line, 300); line != "" && !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	return out
}
