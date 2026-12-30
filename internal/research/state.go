package research

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// state is a run's working state over the research it changes: the
// pages of the story's own items and the dead pages of each site.
type state struct {
	// pages is how many pages this run has read, most how many it may
	// read as it stands, see Run.Progress.
	pages, most int
	res         *store.Research
	// id is the story's.
	id string
	// under are the pages of this turn opened so far, which are read
	// though their line of the trail comes once their notes are made.
	under []store.Read
	// asksWhy says this turn asks its pages why the story happened, decided
	// as it begins, so its pages are the same however many are noted at once. They are
	// asked whether or not a question of the story asks it, see askReason.
	asksWhy bool
	items   map[string]Page
	deadAt  map[string]int
	// shutAt is how often each site let nobody in, and openAt the sites a
	// page of was read, see back.
	shutAt map[string]int
	openAt map[string]bool
	// checked is what the last turn's check read, see tell.
	checked string
	// headline is the story's, which every search of the archive
	// holds. own are the links of the story's own items, which the
	// archive never gives, and searched the questions it was asked for
	// in this run.
	headline string
	// newsLine is the news of the story, see stories.News.
	newsLine string
	// share is Ethereum's share of what the judge said the news is of, see
	// store.Story.Share.
	share    *store.Share
	own      map[string]bool
	searched map[int]bool
	// remembered says of a question that memory was asked it, see Run.remember, and
	// recalled what it said while the pages loaded, until lookAgain comes to it.
	remembered map[int]bool
	recalled   map[int]remembering
	// answered gives the questions of other stories that have an answer, see Run.placeKnown.
	answered func() ([]placed, error)
	// stating is the facts the plan and the check of this run named as what
	// answers each question, see answer.
	stating map[int][]int
	// findings are the links of the story's findings, whose numbers
	// their page is read under, see itemPage.
	findings map[string]bool
	// lastFact is the last fact ID given, in this run or, as it starts, in
	// one before, see store.Research.LastFact.
	lastFact int
	// core is a data story's finding, see stories.Finding, empty for any
	// other story.
	core string
	// from are the story's items and note its note, for whom the story is of
	// where it names nobody, see aboutStory.
	from []store.Item
	note string
	// story is what the story's own items tell, see storyOf,
	// empty for a data story, whose core is its finding.
	story string
	// by is the account that posted the story's first item, see poster.
	by string
	// given are the links of pages research was given whole, a data
	// story's breakdown, see numbers, never read from the web.
	given map[string]bool
	// subject is what the story is about, and near the links of its
	// items, of what they link to and of its note, whose pages are about
	// it whatever they name, see aboutStory.
	subject subject
	near    map[string]bool
	// day is the day a data story's number broke, zero when none did,
	// first are the links of the news of it, read before every other, and
	// dayOf is what that news is of, the story or its project.
	day   time.Time
	first map[string]bool
	dayOf subject
	// again says the last run was on the same finding, so what it knew of
	// the days of its number still holds.
	again bool
	// written is how other news writes a word, from the app's archive.
	written usage
	// titles are the titles of the pages read in this run, by link, which
	// a fact may name the subject of a note's question in, see about.
	titles map[string]string
	// days is when the pages of the archive a question was held against were
	// published, by link.
	days map[string]time.Time
	// unnamed is who the story is about that each of them never names, see
	// store.Fact.Unnamed.
	unnamed map[string][]string
	// counted are the numbers of each of them the app read off a dashboard
	// itself, see store.Fact.Given.
	counted map[string][]store.Given
	// before are the facts of each earlier brief's story, by its link, see
	// Earlier.Facts.
	before map[string][]store.Known
	// lists are the names of the dashboard's lists its findings stand on, see
	// subject.beyond.
	lists string
	// said is the headline and the items as they are, whole, which says whom
	// the story is about most, see subject.missing.
	said string
	// noteTried is the note last read in this run, split or tried and
	// failed, once noteRead, so a note the model could not split is not
	// asked about each turn.
	noteTried string
	noteRead  bool
	// seen are the pages given the model since they were last kept, see
	// Run.KeepPages.
	seen []store.ResearchPage
	// had is the pages the run gave the model, with their whole text, led the
	// lead each was read for, and looked how many of them lookAgain went
	// through for a question, one more than that, 0 for none. place is the
	// page Place gave, once it was asked, placed.
	had    []Page
	led    map[string]store.Lead
	looked map[int]int
	// picked is what was said of which sentences answer which question, see answered.
	picked map[string]int
	place  string
	placed bool
	// sought says a link was searched for, on the web or in the archive, for
	// a question the run could not answer, see found. onWeb is those of the
	// web, for soughtFor, 0 while the web gave none, and spare those of them
	// past the first WebPages. They are no part of the frontier: each is read
	// only in the place of one that cannot be, see spares.
	sought    map[string]bool
	spare     []store.Lead
	onWeb     []string
	soughtFor int
	// due is the day the story's own page has as still to come though it is
	// long gone, see askWhen, nil for nearly every story.
	due *store.Happened
	// told says a fact's words state a number the story's drafts or
	// Tim's own wording tell, see stories.Told, so the file keeps it.
	told func(fact string) bool
	// learned is what the briefs before teach, see Learned, and newsWords
	// the terms of the story's news, see shared.
	learned   *Learned
	newsWords map[string]bool
	// points is what the embedding model gave for each text compare asked it
	// about, and close how close each lead is by them, by its link.
	// compared is how many leads it was asked about, and compareFailed how
	// often it failed.
	points                  map[string][]float32
	close                   map[string]nearness
	compared, compareFailed int
	// gapsAsked is how many questions made of a gap this run asked, and gapsFailed how
	// often none could be made, since the embedding
	// model gave no points.
	gapsAsked, gapsFailed int
	// toldBy is the words the story's own items say, see state.saidAlready.
	toldBy map[string]bool
	// takes is Run.takesIn, and sorted how many pages were read as sortPages last looked
	// through them.
	takes  bool
	sorted int
	// whySure is how sure the reading model is of each sentence that it says why the news
	// happened, see sureOfWhy.
	whySure map[string]float64
	// tools is what the run asked the tools, see Run.askTools, and chose which
	// sentences were said to answer its questions, see Run.answered.
	tools toolsAsked
	chose []store.Choice
}

// Why a lead is on the frontier, beside FromArchive and FromTheDay. The one
// the model picked on a page says nothing, see reason.
const (
	whyItem    = "an item of the story"
	whyLinked  = "linked by an item of the story"
	whyEarlier = "what an earlier brief told its readers"
	whyNumbers = "what the dashboard's own numbers say behind the finding"
	whyNote    = "linked in the note"
)

// learn gives the run what the briefs before teach, and takes the links to
// sites left alone off the frontier it was given.
func (st *state) learn(l *Learned) {
	st.learned = l
	st.res.Frontier = slices.DeleteFunc(st.res.Frontier, st.leftAlone)
}

// leftAlone says l is a link to a site left alone, see siteAsk. One the
// story's own items are, or the user's note names, is asked for whatever
// the site did before, and of one the app has the page it reads its own
// copy when the site refuses again.
func (st *state) leftAlone(l store.Lead) bool {
	_, held := st.items[l.Link]
	return l.Step > 0 && !held && st.learned.leaves(l.Link)
}

// news is the story in a line, which a lead is held against and every ask that
// tells the news holds: stories.News, or for a story that says none its headline
// or its note.
func (st *state) news() string {
	return cmp.Or(st.newsLine, oneLine(st.headline, 300), oneLine(st.story, 300))
}

// maxFrontier is the most links kept to read: past it the ones pick
// would read last go, so a lead for an open question stays.
// A run reads some 40 pages at most and the plan is shown 40, so 100 leave
// room for Research again while the story's file in the brief stays
// about 25 KB of leads.
const maxFrontier = 100

// newState readies res for a run on the story s: the research questions
// of Settings open, Tim's note left to readNote, the questions not found last time
// or closed by pages that gave nothing open again, which nobody could ask
// again before, and the story's items and their links on the frontier.
func newState(res *store.Research, s store.Story, items []store.Item, questions []string, written usage) *state {
	st := &state{res: res, id: s.ID, items: map[string]Page{}, deadAt: map[string]int{}, shutAt: map[string]int{}, openAt: map[string]bool{}, headline: s.Headline, share: s.Share, own: map[string]bool{}, searched: map[int]bool{}, remembered: map[int]bool{}, recalled: map[int]remembering{}, findings: map[string]bool{}, given: map[string]bool{}, titles: map[string]string{}, days: map[string]time.Time{}, unnamed: map[string][]string{}, counted: map[string][]store.Given{}, before: map[string][]store.Known{}, led: map[string]store.Lead{}, looked: map[int]int{}, near: map[string]bool{}, first: map[string]bool{}, sought: map[string]bool{}, written: written, newsWords: map[string]bool{}, points: map[string][]float32{}, close: map[string]nearness{}}
	st.from, st.note = items, s.Note
	st.answered = func() ([]placed, error) { return nil, nil }
	byID := make(map[string]store.Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	st.newsLine = stories.News(s, byID)
	st.lastFact = res.LastFact()
	for _, w := range stories.Terms(st.news()) {
		st.newsWords[w] = true
	}
	drafts := append(slices.Clone(s.Drafts), s.Worded()...)
	var told strings.Builder
	for _, d := range drafts {
		told.WriteString(d.Headline + "\n" + d.Blurb + "\n")
	}
	st.told = stories.Told(told.String())
	for _, r := range res.Trail {
		if r.Dead {
			st.deadAt[host(r.Link)]++
		}
		if r.Title != "" {
			st.titles[r.Link] = r.Title
		}
		if !r.Day.IsZero() {
			st.days[r.Link] = r.Day
		}
	}
	// Research kept before share buttons were left out may hold some.
	res.Frontier = slices.DeleteFunc(res.Frontier, func(l store.Lead) bool { return shareLink(l.Link) })
	for i := range res.Questions {
		q := &res.Questions[i]
		if q.State == store.QuestionUnfound || q.State == store.QuestionDead {
			q.State, q.Dead = store.QuestionOpen, 0
		}
		// Somebody may know by now.
		q.Unsaid = false
	}
	// The questions of Settings as they stand now: one taken out is set
	// aside, one put back is asked again.
	for i := range res.Questions {
		q := &res.Questions[i]
		if !q.OfSettings() {
			continue
		}
		switch asked := slices.Contains(questions, q.Text); {
		case !asked && q.State != store.QuestionAnswered:
			q.State = store.QuestionAside
		case asked && q.State == store.QuestionAside:
			q.State = store.QuestionOpen
		}
	}
	for _, text := range questions {
		if text != "" && !slices.ContainsFunc(res.Questions, func(q store.Question) bool { return q.OfSettings() && q.Text == text }) {
			res.Questions = append(res.Questions, store.Question{ID: st.nextQuestion(), Text: text, State: store.QuestionOpen})
		}
	}
	// The core is the news as its source says it, never the model's words:
	// left to write it from what it read, research made Weighted Pool AMM's
	// rise of 235 % the whole chain's fall of 48 %, issue 264, and what
	// Securitize said of the market what Securitize moved.
	if stories.DataStory(s, byID) {
		st.core = st.newsLine
		st.again = res.Core == st.core
		res.Core = st.core
	} else {
		st.story = storyOf(s, items)
		res.Core = st.news()
	}
	if len(items) > 0 {
		st.by = poster(items[0])
	}
	var text strings.Builder
	for _, it := range items {
		text.WriteString(it.Title + "\n" + it.Text + "\n")
		link := clean(it.URL)
		if link == "" {
			continue
		}
		p := itemKept(it)
		// Two findings of one page, a price two exchanges show, are both
		// read.
		if had, ok := st.items[link]; ok && it.Kind == "finding" {
			p.Title, p.Text, p.Given = had.Title, had.Text+"\n\n"+p.Text, slices.Concat(had.Given, p.Given)
		}
		st.items[link] = p
		st.own[link], st.near[link] = true, true
		st.findings[link] = it.Kind == "finding"
		st.lead(store.Lead{Link: link, Why: whyItem, Step: 0})
	}
	for _, it := range items {
		for _, l := range it.Links {
			st.near[clean(l)] = true
			st.lead(store.Lead{Link: l, Why: whyLinked, From: clean(it.URL), Step: 1})
		}
	}
	for _, it := range items {
		// One whose title is the name of its list counts whom the list names.
		if it.Kind == "finding" && !strings.HasPrefix(it.Title, it.Author) {
			st.lists += it.Author + "\n"
		}
	}
	st.said = s.Headline + "\n" + text.String()
	st.subject = subjectIn(s.Headline, items, text.String(), st.core != "", written)
	return st
}

// maxItemTold is how many letters of one item the sorting reads to know
// what the story is, and maxStoryTold of all of them: the news stands in
// an item's first lines, and the whole is about 400 tokens beside the
// 1,500 to 2,000 of the facts.
const (
	maxItemTold  = 700
	maxStoryTold = 1500
)

// storyOf is what the story s says happened, for the one who sorts its
// facts: its headline, then the start of each of its items, the first
// first. A story of Tim's own with no items is told by his note.
func storyOf(s store.Story, items []store.Item) string {
	var w strings.Builder
	w.WriteString(oneLine(s.Headline, 300))
	left := maxStoryTold
	for _, it := range items {
		text := oneLine(it.Title+" "+it.Text, min(maxItemTold, left))
		if text == "" {
			continue
		}
		w.WriteString("\n- " + text)
		if left -= utf8.RuneCountInString(text); left <= 0 {
			break
		}
	}
	if note := oneLine(s.Note, maxItemTold); len(items) == 0 && note != "" {
		w.WriteString("\n- " + note)
	}
	return w.String()
}

// toSplit is the story as the split of its note reads it, so a question names
// whose it is. The headline of a post is its first words, cut: of
// Nethermind's "We built a new way" it kept no name, so a note on it was
// asked as "How much better is it?", and nobody could answer that, report
// of 25 December 2026, 22:20.
func (st *state) toSplit() string {
	told := cmp.Or(st.story, oneLine(st.headline, 300)+"\n- "+st.core)
	if st.by != "" && !names(told, st.by) {
		told += "\nPosted by " + oneLine(st.by, 60)
	}
	return "Headline: " + told
}

// earlier puts the earlier briefs' stories first on the frontier, read
// from what they said, not from the web.
func (st *state) earlier(earlier []Earlier) {
	for _, e := range earlier {
		p := e.page()
		st.items[p.Link], st.before[p.Link] = p, e.Facts
		st.lead(store.Lead{Link: p.Link, Why: whyEarlier, Step: 0})
	}
}

// numbers puts what the dashboards' APIs say behind a data story's
// finding first on the frontier, up to four pages given whole: Fraxtal's
// research looked on the web for why its transactions rose and read
// pages of Solana and Abstract, when DefiLlama said Frax Swap's fees
// rose 141 % that week, issue 344. Asked once a run, each page read once:
// Research again asks again, 0.1 to 1 s, and reads a page only if it was
// not read, since its link is only known from the answer. How the number
// moved day by day and who moved it are kept for the drafts, see
// store.Research.Course and Who, also
// where the dashboard does not answer a later run on the same finding, and
// where one day made the change the news of that day is read too, see
// dayNews. It gives the shape of the course and how reading
// the chain ended, for the log, and how many pages of news it found.
func (st *state) numbers(ctx context.Context, numbers func(context.Context, store.Item) data.Behind, archive *Archive, s store.Story, items []store.Item) (shape, senders string, news int) {
	if numbers == nil || st.core == "" {
		return "", "", 0
	}
	byID := make(map[string]store.Item, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	b := numbers(ctx, stories.Finding(s, byID))
	if b.Course.Text != "" || !st.again {
		st.res.Course, st.res.CourseDay = b.Course.Text, b.Course.Day
	}
	if b.Who+b.Nobody != "" || !st.again {
		st.res.Who, st.res.Nobody = b.Who, b.Nobody
	}
	st.day = st.res.CourseDay
	for _, l := range b.Pages {
		st.behind(l)
	}
	st.tools.had = b.Gave
	return b.Course.Shape, b.Senders, st.dayNews(archive, st.day, b.Project)
}

// dayNewsMost is the most pages of news of the day a number broke.
const dayNewsMost = 3

// FromTheDay is why a lead of the news of the day a number broke is on
// the frontier.
const FromTheDay = "news of the day the number broke"

// dayNews puts the news of the day a number broke that names what the
// story is about, or the project it is of, on the frontier before every
// other lead, from the app's archive, and says how many pages it put
// there. Each is read whatever it names, since Titan Builder stood in the
// tenth line of the post that said why its fees rose, but its facts are the
// story's own only where they name the story or its project: a list of the
// day's news that names Starknet once told what Aave paid, see tells. That
// it is news of the same day makes it worth reading, never a reason: only
// a sentence that says why is one.
func (st *state) dayNews(archive *Archive, day time.Time, project string) int {
	about := subject{names: slices.Clone(st.subject.names), plain: slices.Clone(st.subject.plain)}
	of := subjectOfTerms(slices.DeleteFunc(strings.Fields(project), func(w string) bool { return !specific(w) }), st.written)
	about.names, about.plain = append(about.names, of.names...), append(about.plain, of.plain...)
	if about.none() {
		return 0
	}
	st.dayOf = about
	n := 0
	for _, p := range archive.NewsOf(func(p Page) (title, text bool) {
		if st.own[p.Link] || st.read(p.Link) {
			return false, false
		}
		return about.named(p.Title), about.named(p.Text)
	}, day, dayNewsMost) {
		st.items[p.Link] = p
		st.first[p.Link] = true
		st.lead(store.Lead{Link: p.Link, Why: FromTheDay, Step: 1})
		n++
	}
	return n
}

// behind puts l, a page of what a dashboard's API says behind the
// story's finding, on the frontier, given whole.
func (st *state) behind(l store.Linked) {
	link := clean(l.URL)
	if link == "" || strings.TrimSpace(l.Text) == "" || st.read(link) {
		return
	}
	if p, own := st.items[link]; own {
		// A protocol's finding links the protocol's page on DefiLlama, the
		// breakdown's own: it is read with the finding's numbers, then
		// what the protocol is, then the page.
		p.Text = strings.TrimSpace(p.Text + "\n\n" + l.Title + ": " + l.Text)
		p.Profiles = store.Profiles(append(p.Profiles, l.Profiles...))
		p.Given = slices.Concat(p.Given, l.Given)
		st.items[link] = p
		return
	}
	st.items[link] = Page{Link: link, Title: l.Title, Text: l.Text, Profiles: l.Profiles, Given: l.Given}
	st.given[link] = true
	st.lead(store.Lead{Link: link, Why: whyNumbers, Step: 0})
}

// unsettled says q is of the story, somebody still asks it, and nobody answered it
// nor said that nobody can. One of a note no model could split is the note itself,
// which never leaves the Mac, and one Ethereum's share answers has its answer.
func (st *state) unsettled(q store.Question) bool {
	return q.OfStory() && q.State != store.QuestionAnswered && q.State != store.QuestionAside && !q.Unsaid && strings.TrimSpace(q.Text) != "" &&
		(!q.Note || st.res.Note != "" && q.Share == nil)
}

// openOnes is every question still open of the story, those a lead is left for too.
func (st *state) openOnes() []store.Question {
	var out []store.Question
	for _, q := range st.res.Questions {
		if st.unsettled(q) {
			out = append(out, q)
		}
	}
	return out
}

// wanted is the questions the story raised whose answer is still wanted,
// those no lead is left for, or all of them when every one has a lead: a
// question the story's own links still serve may be answered by the next
// turn for nothing. The questions of Settings ask for context any page may
// give. What the user's note asks comes first of all, whatever leads are
// left: it is the condition they put on the story, and of the 23 questions
// their notes had asked by 24 December 2026, 11 were still open. The one
// for the story's reason is next while no page gave one, but for a number
// no one day of which stands out: there is no day to look at, and a page
// that would say why is hardly there. Before it stands the day of news its
// own page has as long gone, see askWhen: it says whether this is news at all.
func (st *state) wanted() []store.Question {
	var asked, on, first, all, bare []store.Question
	for _, q := range st.res.Questions {
		if !st.unsettled(q) {
			continue
		}
		if q.Note {
			asked = append(asked, q)
			continue
		}
		if q.Reason {
			if st.core == "" || !st.day.IsZero() {
				first = append(first, q)
			}
			continue
		}
		if q.Text == stories.WhenQuestion {
			on = append(on, q)
			continue
		}
		all = append(all, q)
		if !st.hasLead(q.ID, false) {
			bare = append(bare, q)
		}
	}
	if len(bare) > 0 {
		all = bare
	}
	return slices.Concat(asked, on, first, all)
}

// waits says memory or a tool has something for q that nobody held against it yet.
func (st *state) waits(q store.Question) bool {
	_, is := st.recalled[q.ID]
	return is || len(st.untold(q.Text)) > 0
}

// toLookFor is the questions wanted, and those still open besides that something waits for.
func (st *state) toLookFor() []store.Question {
	out := st.wanted()
	if st.takes {
		// Those the app makes for a story of its kind, a hack's chain, ask like any other.
		for _, q := range st.res.Questions {
			if q.OfSettings() && q.State == store.QuestionOpen {
				out = append(out, q)
			}
		}
	}
	for _, q := range st.openOnes() {
		if st.waits(q) && !slices.ContainsFunc(out, func(o store.Question) bool { return o.ID == q.ID }) {
			out = append(out, q)
		}
	}
	return out
}

// askReason gives the story its question for why it happened, once, in
// the words of what is known now: a number one day moved is asked about
// that day. It names whom and what it is about, see newsWhy. A story whose news names
// nothing to ask about gets none, as the user asked on 30 December 2026 of "Why did this
// happen, and why now?": "Like anyone could ask it, but you can't really expect a good
// answer for this." Of 18 stories of the day before that were asked it 2 had an answer. A
// page that says why the news happened is heard all the same, see asksWhy.
func (st *state) askReason() {
	text := st.newsWhy()
	if st.core != "" {
		text = ""
		if of := st.numberMoved(); of != "" {
			text = "What moved " + of
			if !st.day.IsZero() {
				text += " so much on " + st.day.Format("2 January 2006")
			}
			text += "?"
		}
	}
	q := st.reason()
	switch {
	case q != nil && q.Note:
		// Asked by the user's note, it keeps the note's words, which name
		// what they are about, unless one day says better where to look.
		if text != "" && !st.day.IsZero() {
			q.Text = text
		}
	case text == "":
		st.res.Questions = slices.DeleteFunc(st.res.Questions, func(q store.Question) bool { return q.Reason })
	case q != nil:
		q.Text = text
	default:
		st.res.Questions = append(st.res.Questions, store.Question{ID: st.nextQuestion(), Text: text, Reason: true, State: store.QuestionOpen})
	}
}

// happened is what the question for the story's reason is about: its
// news, and of a data story its finding with how it moved.
func (st *state) happened() string {
	if st.core == "" {
		return st.news()
	}
	return oneLine(strings.TrimSpace(st.core+". "+st.res.Course), 700)
}

// reasonStands says the pages gave enough on why the story happened, see settled.
func (st *state) reasonStands() bool {
	if q := st.reason(); q != nil {
		return st.settled(q.Answer)
	}
	var ids []int
	for _, f := range st.res.Facts {
		if f.Joins == store.JoinsReason {
			ids = append(ids, f.ID)
		}
	}
	return st.settled(ids)
}

// whyWords is how a page and a tool are asked why the story happened: in the words of the
// question for it, and where the news names nothing to ask about, in plain ones beside the
// news itself.
func (st *state) whyWords() string {
	if q := st.reason(); q != nil {
		return q.Text
	}
	return reasonWords
}

// reason is the story's question for why it happened, nil before it is
// asked and where nothing can be asked, see askReason.
func (st *state) reason() *store.Question {
	for i := range st.res.Questions {
		if st.res.Questions[i].Reason {
			return &st.res.Questions[i]
		}
	}
	return nil
}

// WebPages is how many pages of a search of the web are read: the two a
// question is read for.
const WebPages = 2

// found puts the pages searched for on the frontier, before every other
// lead, since the links left there are what the turns before did not
// think worth reading, and opens the question they are for again: what
// closed it was that the pages read for it gave nothing, and these were
// not among them. It may then take deadPages more. A question answered or
// set aside stays as it is, and no page is read twice. It says how many
// pages there are to read. Those the web gave past WebPages are none of
// them, see state.spare.
func (st *state) found(leads []store.Lead) int {
	n := 0
	for _, l := range leads {
		l.For = slices.DeleteFunc(slices.Clone(l.For), func(id int) bool {
			q := st.question(id)
			return q == nil || q.State == store.QuestionAnswered || q.State == store.QuestionAside
		})
		if len(l.For) == 0 {
			continue
		}
		link := clean(l.Link)
		if l.Why == FromWeb && n == WebPages {
			if l.Link = link; link != "" && !st.read(link) && !st.onFrontier(link) {
				st.spare, st.onWeb = append(st.spare, l), append(st.onWeb, link)
			}
			continue
		}
		st.sought[link] = true
		st.lead(l)
		if !st.onFrontier(link) {
			continue
		}
		n++
		for _, id := range l.For {
			if l.Why != FromArchive && l.Why != FromPlace {
				st.onWeb, st.soughtFor = append(st.onWeb, link), id
			}
			if q := st.question(id); q.State != store.QuestionOpen {
				q.State, q.Dead = store.QuestionOpen, 0
			}
		}
	}
	return n
}

// soughtAnswer is the facts of the pages searched for that answer their
// question, none while it is not answered.
func (st *state) soughtAnswer() []store.Fact {
	q := st.question(st.soughtFor)
	if q == nil {
		return nil
	}
	return AnswerFrom(*st.res, *q, st.onWeb)
}

// AnswerFrom is the facts of res that answer its question q and stand on
// a page of links, none while q has no answer.
func AnswerFrom(res store.Research, q store.Question, links []string) []store.Fact {
	if !q.HasAnswer() {
		return nil
	}
	from := map[string]bool{}
	for _, l := range links {
		if l = clean(l); l != "" {
			from[l] = true
		}
	}
	var out []store.Fact
	for _, f := range res.Facts {
		if slices.Contains(q.Answer, f.ID) && (from[f.Page] || slices.ContainsFunc(f.Also, func(l string) bool { return from[l] })) {
			out = append(out, f)
		}
	}
	return out
}

// archivePerQuestion is the most pages the archive gives one search, the
// two pages a question is read for: no score tells that the archive
// holds no answer, only reading the page does.
const archivePerQuestion = 2

// FromArchive is why a lead the archive gave is on the frontier, FromPlace
// why one Run.Place gave is, and FromWeb one Run.Seek gave.
const (
	FromArchive = "found in the app's archive"
	FromPlace   = "the page that would answer a question left open"
	FromWeb     = "found by the search for a question left open"
)

// search asks the archive once a run for the open questions, and puts the
// best pages on the frontier for them, a step from the story, read from what
// the app kept. They take their turn among the other leads by what they are
// worth, see rank: until 25 December 2026 no question was searched before
// the last link for it was read, and a page of the archive paid off about
// twice as often as a link followed. One of this story alone still waits
// for that, since most pages found by its words only share a name with it:
// while links are left askArchive looks for it, where the model picks. It runs at the end of a turn, before settle,
// so a question asked in the turn is not closed as not found before the
// archive was asked, and the story's news is looked for before the first,
// see lookUp. A question of the user's note or of the model's
// own is searched in its words, the model's guess at its answer and the
// headline, the words that found most on the user's questions. The
// questions of Settings name nothing of their own, so they share one
// search in the headline's words, which finds the same news told in
// other briefs. Only a page about the story is given, see aboutStory:
// words shared are no news shared, and "up in 30 days" is said of every
// chain. It says how many leads it put on the frontier.
func (st *state) search(a *Archive) int {
	if a.Len() == 0 {
		return 0
	}
	n := 0
	var fixed []int
	for _, q := range st.res.Questions {
		if q.State != store.QuestionOpen || st.searched[q.ID] || q.OfStory() && st.hasLead(q.ID, false) {
			continue
		}
		st.searched[q.ID] = true
		if !q.Own && !q.Note {
			fixed = append(fixed, q.ID)
			continue
		}
		n += st.lookUp(a, st.query(q), []int{q.ID})
	}
	if len(fixed) > 0 {
		n += st.lookUp(a, st.headline, fixed)
	}
	return n
}

// lookUp puts the best pages the archive has for query on the frontier, for
// questions, and says how many. Before the first turn it is asked for the
// story's headline, for no question, so what the app has already of the
// news is weighed beside the links of its items.
func (st *state) lookUp(a *Archive, query string, questions []int) int {
	n := 0
	for _, l := range st.kept(a, query, archivePerQuestion, questions) {
		was := st.onFrontier(l.Link)
		st.lead(l)
		if !was && st.onFrontier(l.Link) {
			n++
		}
	}
	return n
}

// query is what the archive is searched by for question q.
func (st *state) query(q store.Question) string {
	return q.Text + "\n" + q.Guess + "\n" + st.headline
}

// kept is the leads to the archive's best n pages for questions, and holds
// what the app kept of each, which is what is read.
func (st *state) kept(a *Archive, query string, n int, questions []int) []store.Lead {
	var out []store.Lead
	for _, p := range st.fromArchive(a, query, n, questions) {
		if _, ok := st.items[p.Link]; !ok {
			st.items[p.Link] = p
		}
		out = append(out, store.Lead{Link: p.Link, Why: FromArchive, Step: 1, For: questions})
	}
	return out
}

// fromArchive is the archive's best n pages for questions that are about the
// story and no page of its own or one it read.
func (st *state) fromArchive(a *Archive, query string, n int, questions []int) []Page {
	return a.Search(query, n, func(p Page) bool {
		return st.own[p.Link] || st.read(p.Link) || !st.aboutStory(store.Lead{Link: p.Link, For: questions}, p)
	})
}

// hasLead says a lead not read yet is for question q, a list of
// headlines counted only when lists says so.
func (st *state) hasLead(q int, lists bool) bool {
	return slices.ContainsFunc(st.res.Frontier, func(l store.Lead) bool {
		return slices.Contains(l.For, q) && (lists || !waits(l))
	})
}

// waits says l is read only once nothing else is left: a list of
// headlines a page links to, see listPage. The pages it lists, or any
// other, say more. A list the story's own item is, or the user's note
// links, is where to look, and waits for nothing.
func waits(l store.Lead) bool { return l.Step > 0 && listPage(l.Link) }

// onFrontier says link is a lead not read yet.
func (st *state) onFrontier(link string) bool {
	return slices.ContainsFunc(st.res.Frontier, func(l store.Lead) bool { return l.Link == link })
}

// noteQuestion is one question Tim's note asks research, with what it
// is about and the words of the note it asks, see store.Question.
type noteQuestion struct {
	Question string `json:"question"`
	Words    string `json:"words"`
	// Of is the name in the story whose it is, empty for none.
	Of      string   `json:"of"`
	Subject []string `json:"subject"`
	// Asks is what kind of question it is, asksReason, asksEthereum or
	// other, and share Ethereum's share for one of asksEthereum.
	Asks  string `json:"asks"`
	share *store.Share
}

// setNote makes the questions of Tim's note, qs, the first questions,
// and gives how many it opened: a note he wrote or changed opens
// questions, and the questions of the note as it was before are set
// aside, unless they were answered, whose facts still count. A question
// asked before in the same words is opened again rather than asked
// twice, with the subject it has now, and an answered one whose facts
// no longer settle it on that subject is opened again too: the Goliath
// note, closed by a fact on bopAMM, is asked again. A note that asks why
// the news happened asks the question every story has for that, see
// askReason, so it is answered only by what a page gives as a reason: any
// fact that named Fraxtal had closed the user's "why was the surge even
// happening".
func (st *state) setNote(text string, qs []noteQuestion) int {
	st.res.Note = stories.NoteKey(text)
	texts := make([]string, 0, len(qs))
	for _, q := range qs {
		texts = append(texts, q.Question)
	}
	for i := range st.res.Questions {
		if q := &st.res.Questions[i]; q.Note && !q.Reason && !slices.Contains(texts, q.Text) && q.State != store.QuestionAnswered {
			q.State = store.QuestionAside
		}
	}
	opened := 0
	why := slices.IndexFunc(qs, func(q noteQuestion) bool { return q.Asks == asksReason })
	if q := st.reason(); q != nil && q.Note && why < 0 {
		q.Note, q.Words = false, ""
		st.askReason()
	}
	if why >= 0 {
		if st.reason() == nil {
			st.res.Questions = append(st.res.Questions, store.Question{ID: st.nextQuestion(), Reason: true, State: store.QuestionOpen})
		}
		q := st.reason()
		if !q.Note && q.State != store.QuestionAnswered {
			opened++
		}
		q.Note, q.Text, q.Words = true, qs[why].Question, qs[why].Words
		st.askReason()
	}
	at := 0
	for i, nq := range qs {
		// A second why is a question of its own.
		if i == why {
			continue
		}
		if i := slices.IndexFunc(st.res.Questions, func(q store.Question) bool { return q.Note && !q.Reason && q.Text == nq.Question }); i >= 0 {
			q := &st.res.Questions[i]
			q.Subject, q.Share, q.Words = nq.Subject, nq.share, nq.Words
			st.setBeside(q)
			if q.State == store.QuestionAside || (q.State == store.QuestionAnswered && !st.settled(st.aboutOnly(q.Answer, *q))) {
				q.State = store.QuestionOpen
				opened++
			}
			continue
		}
		st.res.Questions = slices.Insert(st.res.Questions, at, store.Question{ID: st.nextQuestion(), Text: nq.Question, Note: true, Words: nq.Words, Subject: nq.Subject, Share: nq.share, State: store.QuestionOpen})
		at++
		opened++
	}
	// The links Tim puts in his note are where he says to look, read
	// first for his questions, and read even when the note asks
	// nothing: for a story of his own they are its items.
	var open []int
	for _, q := range st.res.Questions {
		if q.Note && q.State == store.QuestionOpen {
			open = append(open, q.ID)
		}
	}
	for _, l := range stories.NoteLinks(text) {
		st.near[clean(l)] = true
		st.lead(store.Lead{Link: l, Why: whyNote, Step: 0, For: open})
	}
	return opened
}

// about says the fact may answer q: it names one of the terms of q's
// subject, in its quote, its page's link or its page's title, see names,
// or, for the question of a hack's chain, a chain, see
// stories.HackQuestion, and for the one of Ethereum's share, Ethereum,
// see stories.ShareQuestion, and for the one of the day it happened, a day,
// and for the one of the story's reason, only a fact its page gives as one.
// One that asks how much is answered by no fact without a number, see
// countless, and one that asks which of them by none without a name, see
// nameless, and the sentence q was made of answers none, see madeOf. A question with
// no subject takes every other fact.
func (st *state) about(f store.Fact, q store.Question) bool {
	if q.Reason {
		return f.Joins == store.JoinsReason
	}
	if madeOf(q, f.Words()) {
		return false
	}
	if q.Text == stories.HackQuestion {
		return len(stories.ChainsNamed(f.Quote+"\n"+st.titles[f.Page])) > 0
	}
	// A day after the one its own page had still to come is of something else.
	if q.Text == stories.WhenQuestion {
		return slices.ContainsFunc(stories.Days(f.Quote), func(on time.Time) bool { return st.due == nil || !on.After(st.due.On) })
	}
	if stories.AsksShare(q.Text) {
		return names(f.Quote+"\n"+st.titles[f.Page], "Ethereum")
	}
	if countless(q.Text, f) || nameless(q.Text, f, st.written) {
		return false
	}
	if len(q.Subject) == 0 {
		return true
	}
	text := f.Quote + " " + f.Page + " " + st.titles[f.Page]
	if !st.both(text, q) {
		return false
	}
	for _, term := range termsOf(q) {
		if names(text, term) {
			return true
		}
	}
	return false
}

// both says that text may answer q of the note where q asks what the news
// means for Ethereum: it names Ethereum. What the Bank of Japan's tests have
// to do with it is answered by nothing that leaves out either, report of 25
// December 2026.
func (st *state) both(text string, q store.Question) bool {
	return !q.Note || !slices.Contains(q.Subject, ethereum) || names(text, ethereum)
}

// howMuch is a question for a number, after whose it is, see held. How long
// and how old are none, since a date answers them too, and a question that
// asks for something else beside it is answered by that alone.
var howMuch = regexp.MustCompile(`(?i)^(?:[^:]{1,60}: )?(?:\w+ ){0,2}how (?:much|many|big|large|small|fast|slow|high|low|cheap|expensive)\b`)

// alsoAsks is what makes a question of how much one of something else too, or
// of no number: how much was paid and by whom, how much it matters.
var alsoAsks = regexp.MustCompile(`(?i)\b(?:who|whom|what|why|which|where|when|matters?|means?)\b`)

// asksCount says question asks for a number and for nothing else.
func asksCount(question string) bool {
	return howMuch.MatchString(question) && !alsoAsks.MatchString(question)
}

// countless says that question asks for a number and the fact f states none,
// so f does not answer it, whatever the model ties to it: "Full history now
// fits on an ordinary server" closed how big that server has to be, report
// of 25 December 2026, 22:20.
func countless(question string, f store.Fact) bool {
	return asksCount(question) && !stories.Counts(f.Quote+"\n"+f.Words())
}

// aboutOnly is the facts of ids that may answer q, see about.
func (st *state) aboutOnly(ids []int, q store.Question) []int {
	var out []int
	for _, f := range st.res.Facts {
		if slices.Contains(ids, f.ID) && st.about(f, q) {
			out = append(out, f.ID)
		}
	}
	return out
}

// aboutStory says the page of lead is about the story: its title, its
// link or its text names the story's subject, or what a question of the
// note still open asks about. One read for a question of the note that
// names no subject, or none but Ethereum, counts too, since nothing says
// what it is about. The
// pages the story, its items or its note lead to are about it whatever
// they name, see cited, and so is the page Place gave for a question of it.
// Every page is about a story with no subject, but for one that tells of
// another whale than the story does, see stories.OfAnother.
func (st *state) aboutStory(lead store.Lead, page Page) bool {
	return st.ledTo(lead) || !stories.OfAnother(st.from, page.Title, page.Text) && (st.subject.none() || st.named(lead, page))
}

// disown takes every fact of a page out of the file that only a loose word of
// the headline let in, see usage.loose, with what rests on it, and says on the
// trail what it says of such a page now. An update names a story better and
// reads no page again, so what ERC-8547 is for would have stayed in the file
// of another draft ERC, and in its drafts, for as long as the story did. The
// file keeps no title of a page, so one is out only where what it does keep
// has the loose word and no name of the story.
func (st *state) disown() {
	if len(st.subject.loose) == 0 {
		return
	}
	said := map[string]string{}
	for _, f := range st.res.Facts {
		said[f.Page] += f.Before + "\n" + f.Beside + "\n" + f.Quote + "\n"
	}
	loosely := subject{names: st.subject.loose}
	gone := map[int]bool{}
	for page, words := range said {
		lead := store.Lead{Link: page}
		at := slices.IndexFunc(st.res.Trail, func(r store.Read) bool { return r.Link == page })
		if at >= 0 && st.res.Trail[at].Lead != nil {
			lead = *st.res.Trail[at].Lead
			lead.Link = page
		}
		if st.ledTo(lead) || strings.Contains(st.note, page) || !loosely.named(page+"\n"+words) || st.subject.in("", page, words) || st.dayOf.in("", page, words) {
			continue
		}
		for _, f := range st.res.Facts {
			gone[f.ID] = gone[f.ID] || f.Page == page
		}
		st.res.Bridges = slices.DeleteFunc(st.res.Bridges, func(b store.Bridge) bool { return b.Page == page })
		if at >= 0 {
			st.res.Trail[at].Facts, st.res.Trail[at].Other, st.res.Trail[at].Note = 0, true, namesNothing
		}
	}
	left := len(st.res.Facts)
	st.res.Facts = slices.DeleteFunc(st.res.Facts, func(f store.Fact) bool { return gone[f.ID] })
	if len(st.res.Facts) == left {
		return
	}
	for i := range st.res.Questions {
		q := &st.res.Questions[i]
		had := len(q.Answer)
		q.Answer = slices.DeleteFunc(q.Answer, func(id int) bool { return gone[id] })
		if had > 0 && len(q.Answer) == 0 && q.State == store.QuestionAnswered {
			q.State, q.Short = store.QuestionOpen, store.Short{}
		}
	}
}

// namesNothing is what the trail says of a page that is not about the story.
const namesNothing = "names nothing the story is about"

// ledTo says the story, its items or its note lead to the page of lead, see
// aboutStory.
func (st *state) ledTo(lead store.Lead) bool {
	return lead.Why == FromPlace || st.given[lead.Link] || st.near[lead.Link] || st.first[lead.Link] || st.cited(lead)
}

// named says page names what the story is about, or what a question of the
// note still open asks about, see aboutStory, or the question it was
// searched for. News of the day a number
// broke may name the project the story's thing is of in its place: news of
// Frax tells of Fraxtal's token and names no Fraxtal.
func (st *state) named(lead store.Lead, page Page) bool {
	return st.subjectOn(lead.Link).in(page.Title, lead.Link, page.Text) || slices.ContainsFunc(st.res.Questions, func(q store.Question) bool {
		if q.Own && lead.Why == FromWeb && slices.Contains(lead.For, q.ID) {
			// The one page on EthBench the search found was put aside, since
			// its story's headline names no EthBench, report of 25 December
			// 2026, 22:20. Its question does.
			return namesOf("so. "+q.Text, q.Text, true, st.written).in(page.Title, lead.Link, page.Text)
		}
		if !q.Note || q.Reason || q.State != store.QuestionOpen {
			return false
		}
		if !slices.ContainsFunc(q.Subject, func(term string) bool { return !allGeneral(term) }) {
			return slices.Contains(lead.For, q.ID)
		}
		return subjectOfTerms(termsOf(q), st.written).in(page.Title, lead.Link, page.Text)
	})
}

// factOf is the sentence quote of the page at link as a fact, with whom that
// page never names, see store.Fact.Unnamed, and off an earlier brief's story with the
// fact it was there.
func (st *state) factOf(link, quote string) store.Fact {
	f := store.Fact{Quote: quote, Page: link, Kind: KindOf(link), Unnamed: st.unnamed[link], Given: store.GivenIn(quote, st.counted[link])}
	if i := slices.IndexFunc(st.before[link], func(k store.Known) bool { return strings.Contains(quote, k.Quote) || strings.Contains(k.Quote, quote) }); i >= 0 {
		first := st.before[link][i]
		f.First = &first
	}
	return f
}

// neverNamed is who the story is about that page, the one at link, never names,
// in all of its text. A page named one of them and is read as about the story:
// news of what the FBI said of another group than the story's was. What the app
// itself put before its words, the numbers of a dashboard, stands in Text alone.
func (st *state) neverNamed(link string, page Page) []string {
	return st.subjectOn(link).beyond(st.lists).missing(page.Title+"\n"+link+"\n"+page.Whole+"\n"+page.Text, st.said)
}

// recall has every fact kept before store.Fact.Unnamed was, or whose page gave
// none, say whom its page never names, by pages, what was kept of the pages the
// story's runs read: no run reads a page again. They hold what the model was
// shown of a page, so every sentence of it in the file is read with them. One
// that says whom its page never names loses those the page does name: what the app
// took for a name before may be none.
func (st *state) recall(pages []store.ResearchPage) {
	kept := map[string]Page{}
	for _, p := range pages {
		kept[p.Link] = Page{Title: p.Title, Text: p.Text}
	}
	for _, f := range st.res.Facts {
		if p, ok := kept[f.Page]; ok {
			p.Text += "\n" + f.Before + "\n" + f.Quote
			kept[f.Page] = p
		}
	}
	for i := range st.res.Facts {
		f := &st.res.Facts[i]
		switch p, ok := kept[f.Page]; {
		case !ok:
		case f.Unnamed == nil:
			f.Unnamed = st.neverNamed(f.Page, p)
		case len(f.Unnamed) > 0:
			all := st.subjectOn(f.Page)
			about := all.beyond(st.lists)
			f.Unnamed = slices.DeleteFunc(slices.Clone(f.Unnamed), func(name string) bool {
				return all.has(name) && (!about.has(name) || about.writes(p.Text, st.said, name))
			})
		}
	}
	answerReason(st.res)
}

// neither is whom two pages that say one fact both leave out, nil where that is
// not known of one.
func neither(a, b []string) []string {
	if a == nil || b == nil {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(a), func(name string) bool { return !slices.Contains(b, name) })
}

// tells says a quote of the page of lead is about the story, as
// aboutStory says it of a page: by its own words, its page's title or
// its link. A page about other news that names the story's subject
// somewhere is read, and what else it says closed the questions of
// Settings and was told by the drafts as the story's: Franklin
// Templeton's BENJI in a story on Securitize. Such a fact is kept beside the
// story, see beside. A short page, a post, is one piece, so all of it is about
// what it names. Whom the page tells of is known by the whole of it, so
// that is asked before it is read.
func (st *state) tells(lead store.Lead, page Page, quote string) bool {
	if len(page.Text) > short {
		page.Text = quote
	}
	if st.first[lead.Link] && !st.near[lead.Link] {
		return st.named(lead, page)
	}
	return st.ledTo(lead) || st.subject.none() || st.named(lead, page)
}

// subjectOn is what a text on the page at link has to name to be about the
// story, see dayNews.
func (st *state) subjectOn(link string) subject {
	if st.first[link] {
		return st.dayOf
	}
	return st.subject
}

// beside is what page, the one at link, says of the story, for its facts of other news: the first of its
// sentences that names what the story is about, in the page's own words,
// "Securitize's tokenized HINC fund is now collateral on Aave Horizon".
// Research keeps single sentences, and the ones about HINC alone say
// nothing of Securitize, so a draft set them beside the story with
// nothing between. Empty for a page without one.
func (st *state) beside(link string, page Page) string {
	for _, s := range stories.Sentences(store.Prose(page.Text)) {
		if n := len(strings.Fields(s)); n >= wordsLeast && utf8.RuneCountInString(s) <= sentenceMost && st.subjectOn(link).in("", "", s) {
			return s
		}
	}
	return ""
}

// wordsLeast is the words such a sentence and a reason have at least: fewer
// are a heading or a row of a table, which say of nothing how it belongs.
const wordsLeast = 6

// takesOther says a fact of other news may answer q: a question of the
// note or one the story raised asks for it, and so do the one of
// Ethereum's share of an industry and the one for the story's reason,
// which only a sentence a page gives as that answers, see about. One of Settings is asked of every
// story and names nothing, so it would take any fact.
func takesOther(q store.Question) bool {
	return q.Note || q.Own || q.Reason || stories.AsksShare(q.Text)
}

// termsOf is the terms of q's subject that say what it is about, all of
// them when none does: of Swarm and Ethereum, Swarm. Nearly every page
// names Ethereum, so 10 pages of other news were read for a question on
// Swarm on 22 December 2026, and kept 15 facts.
//
// Of a question of how much, a thing in small letters says nothing either
// beside a name: of Nethermind and server, Nethermind, since another
// client's pull request about its engine server closed how big Nethermind's
// has to be. What a thing is, any page may say.
func termsOf(q store.Question) []string {
	terms := slices.DeleteFunc(slices.Clone(q.Subject), allGeneral)
	if len(terms) == 0 {
		return q.Subject
	}
	if asksCount(q.Text) {
		if names := slices.DeleteFunc(slices.Clone(terms), func(t string) bool { return !called(t) }); len(names) > 0 {
			return names
		}
	}
	return terms
}

// measured are the terms in capitals that are measured and name nobody.
var measured = map[string]bool{"api": true, "apr": true, "apy": true, "cpu": true, "gpu": true, "hdd": true, "ram": true, "ssd": true, "tps": true, "tvl": true}

// called says term is a name, by a capital in it, and no general one.
func called(term string) bool {
	return strings.ToLower(term) != term && !allGeneral(term) && !measured[strings.ToLower(term)]
}

// cited says an item's own page links to the lead and it is at the
// source, a repository, a specification, a forum or a dashboard: a
// source rarely names the story told of it. Its links to other news are
// what the site wants read next. An authority's page is held to naming the
// story: an article on a coin links to a rate decision or a tax form too. The links of a finding's dashboard are
// the other rows of its lists, and cite nothing.
func (st *state) cited(lead store.Lead) bool {
	kind := KindOf(lead.Link)
	near := closeness(kind)
	return st.own[lead.From] && !st.findings[lead.From] && (near == 4 || near == 5) && kind != KindOfficial
}

// names says text names term: the term's words stand in text as whole
// words, one after the other, with or without the spaces and hyphens
// between them, the last maybe plural. So "prop AMM" is named by "prop
// AMMs", "prop-AMM" and "propAMM", never by "bopAMM", and Base never by
// "based" or coinbase.com, Sky never by "skyrocketed".
func names(text, term string) bool { return named(text, term) > 0 }

// named is how often text names term, see names.
func named(text, term string) int {
	want := strings.Join(words(term), "")
	if want == "" {
		return 0
	}
	got, n := words(text), 0
	for i := range got {
		joined := ""
		for _, w := range got[i:] {
			joined += w
			if joined == want || joined == want+"s" || joined == want+"es" {
				n++
				break
			}
			if len(joined) >= len(want)+2 {
				break
			}
		}
	}
	return n
}

// words are the words of s in small letters, its letters and digits
// between anything else.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// open is how many questions are open.
func (st *state) open() int {
	n := 0
	for _, q := range st.res.Questions {
		if q.State == store.QuestionOpen {
			n++
		}
	}
	return n
}

// question is the question of ID id, nil when there is none.
func (st *state) question(id int) *store.Question {
	for i := range st.res.Questions {
		if st.res.Questions[i].ID == id {
			return &st.res.Questions[i]
		}
	}
	return nil
}

// known is the IDs among ids of questions there are.
func (st *state) known(ids []int) []int {
	var out []int
	for _, id := range ids {
		if st.question(id) != nil && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (st *state) nextQuestion() int {
	n := 0
	for _, all := range [][]store.Question{st.res.Questions, st.res.Passed} {
		for _, q := range all {
			n = max(n, q.ID)
		}
	}
	return n + 1
}

// nextID is a fact's ID given to no fact of the file or of this run's
// notes yet.
func (st *state) nextID() int {
	n := st.lastFact + 1
	for _, f := range st.res.Facts {
		n = max(n, f.ID+1)
	}
	st.lastFact = n
	return n
}

// lead puts l on the frontier, unless it was read, or lies too far from
// the story's items. A link already there gains the questions l is for.
func (st *state) lead(l store.Lead) {
	l.Link = clean(l.Link)
	if l.Link == "" || l.Step > maxSteps || st.read(l.Link) || shareLink(l.Link) || st.leftAlone(l) {
		return
	}
	if l.Said = oneLine(l.Said, 300); !saysLittle(l.Link) {
		l.Said = ""
	}
	if i := slices.IndexFunc(st.res.Frontier, func(f store.Lead) bool { return f.Link == l.Link }); i >= 0 {
		f := &st.res.Frontier[i]
		for _, q := range l.For {
			if !slices.Contains(f.For, q) {
				f.For = append(f.For, q)
			}
		}
		f.Step = min(f.Step, l.Step)
		return
	}
	st.res.Frontier = append(st.res.Frontier, l)
	if len(st.res.Frontier) > maxFrontier {
		st.res.Frontier = st.ranked(st.openIDs())[:maxFrontier]
	}
}

// read says the link is on the trail, or its page under way to it.
func (st *state) read(link string) bool {
	is := func(r store.Read) bool { return r.Link == link }
	return slices.ContainsFunc(st.res.Trail, is) || slices.ContainsFunc(st.under, is)
}

// printed says a page of this fingerprint was read.
func (st *state) printed(print string) bool {
	is := func(r store.Read) bool { return r.Print == print }
	return slices.ContainsFunc(st.res.Trail, is) || slices.ContainsFunc(st.under, is)
}

// drop takes link off the frontier.
func (st *state) drop(link string) {
	st.res.Frontier = slices.DeleteFunc(st.res.Frontier, func(l store.Lead) bool { return l.Link == link })
}

// page is what link leads to: the item's own, or the page read.
func (st *state) page(ctx context.Context, read Read, link string) (Page, error) {
	if p, ok := st.items[link]; ok {
		if st.given[link] {
			return p, nil
		}
		return st.itemPage(ctx, read, p, st.findings[link]), nil
	}
	p, err := read(ctx, link)
	if err != nil {
		return Page{}, err
	}
	p.Link = link
	return p, nil
}

// itemPage is the page of an item: the page on the web, read for its
// links, since the item as the app kept it rarely has them, a feed's
// article without the report it cites, a site's page without its links.
// The longer of the two texts is read, so a summary in a feed gives
// way to the article. A finding's numbers come first and its page after
// them: the dashboard as it stands that day is longer and holds no
// change of a week, so research read BOB's page, 7.47 % down in a day,
// and never the finding's 83 % in a week, report of 17 December 2026.
// The item as it was kept stands in for a page that cannot be read or has
// nothing to read.
func (st *state) itemPage(ctx context.Context, read Read, item Page, finding bool) Page {
	web, err := read(ctx, item.Link)
	if err != nil {
		item.refused = errors.Is(err, sources.ErrRefused)
		return item
	}
	web.Link, web.Given = item.Link, item.Given
	if why := nothingOn(web); why != "" {
		// A paywall or a login, whose links are the site's own.
		item.refused = why == botCheck
		return item
	}
	if web.Title == "" {
		web.Title = item.Title
	}
	switch {
	case finding && web.Text != "":
		web.Text = item.Text + "\n\n" + web.Text
	case len(stories.Words(web.Text)) < len(stories.Words(item.Text)):
		web.Text = item.Text
	}
	for _, l := range item.Links {
		if !slices.Contains(web.Links, l) {
			web.Links = append(web.Links, l)
		}
	}
	// The accounts the item's source gave it, DefiLlama's of a protocol,
	// first.
	web.Profiles = store.Profiles(append(slices.Clone(item.Profiles), web.Profiles...))
	return web
}

// pick is a lead chosen to read, and the question it is read for.
type pick struct {
	lead     store.Lead
	question int
	// weighed is what it was picked by, see store.Read.Weighed.
	weighed *store.Weighed
}

// pick chooses the next n pages: the best leads for open questions,
// and one from a branch nobody asked for, so no branch waits forever
// behind a better looking one. A turn after one that found nothing only
// explores. The news of the day its number broke is for every question. The
// story's own items are for none, so the first turn, which has no lead for
// one yet, reads them first, and each later turn one at most. The more a
// page is worth, the sooner it is read, see rank, the links of a site dead twice wait at the back, and a list of
// headlines is read only when there is nothing else, see waits.
func (st *state) pick(n int, explore bool) []pick {
	open := st.openIDs()
	forOpen := func(l store.Lead) bool { return serves(l, open) }
	ranked := st.ranked(open)
	var out []pick
	taken := map[string]bool{}
	take := func(l store.Lead) {
		taken[l.Link] = true
		out = append(out, pick{lead: l, question: st.forQuestion(l, open, out), weighed: st.weighed(l)})
	}
	best := n - 1
	switch {
	case slices.ContainsFunc(ranked, func(l store.Lead) bool { return st.sought[l.Link] && forOpen(l) }):
		// The turn that reads the pages searched for explores nothing, so
		// they cost the questions still open one page less.
		best = n
	case explore:
		best = 0
	}
	for _, l := range ranked {
		if len(out) < best && (forOpen(l) || st.first[l.Link]) && !waits(l) {
			take(l)
		}
	}
	for _, l := range ranked {
		if len(out) < n && !taken[l.Link] && !forOpen(l) && !waits(l) {
			take(l)
		}
	}
	for _, l := range ranked {
		if len(out) < n && !taken[l.Link] {
			take(l)
		}
	}
	return out
}

// spares are the n leads after picks, which take the place of those of a
// turn whose page gives nothing to ask about, in the same turn. They are
// chosen as it begins, so the pages it reads are the same however many are
// noted at once. The web's own come first, see state.spare.
func (st *state) spares(picks []pick, n int) []pick {
	var out []pick
	open := st.openIDs()
	for _, l := range st.spare {
		if len(out) < n && !st.read(l.Link) && serves(l, open) {
			out = append(out, pick{lead: l, question: st.forQuestion(l, open, picks), weighed: st.weighed(l)})
		}
	}
	for _, p := range st.pick(len(picks)+n, false) {
		same := func(had pick) bool { return had.lead.Link == p.lead.Link }
		if len(out) < n && !slices.ContainsFunc(picks, same) && !slices.ContainsFunc(out, same) {
			out = append(out, p)
		}
	}
	return out
}

// openIDs is the ids of the open questions.
func (st *state) openIDs() map[int]bool {
	open := map[int]bool{}
	for _, q := range st.res.Questions {
		if q.State == store.QuestionOpen {
			open[q.ID] = true
		}
	}
	return open
}

// serves says l is for one of the open questions.
func serves(l store.Lead, open map[int]bool) bool {
	return slices.ContainsFunc(l.For, func(q int) bool { return open[q] })
}

// back says a site's links wait behind the others: its pages gave nothing,
// or it let nobody in. A site a page of was read in this run lets people
// in, whatever corner of it does not: a forum that keeps its members' pages
// to itself gave nine facts from its threads.
func (st *state) back(site string) bool {
	n := st.deadAt[site]
	if !st.openAt[site] {
		n += st.shutAt[site]
	}
	return n >= deadSite
}

// ranked is the frontier, the lead to read first first.
func (st *state) ranked(open map[int]bool) []store.Lead {
	type weighed struct {
		lead store.Lead
		rank float64
	}
	all := make([]weighed, len(st.res.Frontier))
	for i, l := range st.res.Frontier {
		all[i] = weighed{l, st.rank(l, open)}
	}
	slices.SortStableFunc(all, func(a, b weighed) int { return cmp.Compare(b.rank, a.rank) })
	out := make([]store.Lead, len(all))
	for i, w := range all {
		out[i] = w.lead
	}
	return out
}

// rank is how soon l is read: the more it is worth, the sooner, see worth,
// what research was handed for the story before what it found, a lead for an
// open question before one for none, a page searched for before both, and
// beside one what the user's note asks before the rest, a site whose links
// wait late, see back, and a list of headlines last.
func (st *state) rank(l store.Lead, open map[int]bool) float64 {
	s := st.worth(l)
	if l.Step == 0 && !st.own[l.Link] {
		// An earlier brief, the dashboard's own numbers, a link of the note.
		s += 10
	}
	if st.back(host(l.Link)) {
		s -= 20
	}
	if waits(l) {
		s -= 40
	}
	if st.first[l.Link] {
		s += 60
	}
	if serves(l, open) || l.Step == 0 {
		s += 6
		switch {
		case st.sought[l.Link]:
			s += 40
		case len(st.sought) > 0 && st.servesNote(l):
			s += 20
		}
	}
	return s
}

// servesNote says l is for an open question of the user's note.
func (st *state) servesNote(l store.Lead) bool {
	return slices.ContainsFunc(l.For, func(id int) bool {
		q := st.question(id)
		return q != nil && q.Note && q.State == store.QuestionOpen
	})
}

// forQuestion is the open question a page is read for: the first it was
// found for, or else the one with the fewest pages read so far, counting
// those picked already.
func (st *state) forQuestion(l store.Lead, open map[int]bool, picked []pick) int {
	for _, q := range l.For {
		if open[q] {
			return q
		}
	}
	best, fewest := 0, 0
	for _, q := range st.res.Questions {
		if !open[q.ID] {
			continue
		}
		n := q.Pages
		for _, p := range picked {
			if p.question == q.ID {
				n++
			}
		}
		if best == 0 || n < fewest {
			best, fewest = q.ID, n
		}
	}
	return best
}

// setBeside keeps which facts tied to q, a question of the note, are about
// something else than it asks, for the drafts to tell none of them as its
// answer.
func (st *state) setBeside(q *store.Question) {
	about := st.aboutOnly(q.Answer, *q)
	q.Beside = nil
	for _, id := range q.Answer {
		if !slices.Contains(about, id) {
			q.Beside = append(q.Beside, id)
		}
	}
}

// end ends the questions still open as the run ends by itself, and says how
// many it closed. One with its answer named on one page is answered, since
// nothing more is read. A question of the note without one has no answer,
// whatever links are left, and the run says so. A run that was stopped
// leaves both open, since nobody looked to the end, and the next run opens
// them again.
func (st *state) end() int {
	closed := 0
	for i := range st.res.Questions {
		q := &st.res.Questions[i]
		switch {
		case q.State != store.QuestionOpen:
		case st.stated(*q):
			st.closeStated(q)
			closed++
		case q.Note:
			q.State = store.QuestionUnfound
		}
	}
	return closed
}

// answer closes each question the facts of answers settle, see settled,
// and says how many it closed. Only what looks at a question beside every
// fact of the file may say so, the plan of the next pages and the check of
// the last turn. What they name adds up over the turns of a run, and a
// fact only attached to the question before counts for nothing.
func (st *state) answer(answers map[int][]int) int {
	kept, closed := st.attach(answers), 0
	for i := range st.res.Questions {
		p := &st.res.Questions[i]
		st.stateFor(p.ID, kept[p.ID]...)
		// A fact about something else never settles a question of the
		// note: Base's fees, Goliath and Sky closed three of Tim's 17
		// notes, report of 20 December 2026. It stays tied to it, so the
		// file keeps it, and the question stays open.
		//
		// One page that says why a story happened is enough, and it may
		// say so after nothing led to it any more.
		if p.Reason && p.State != store.QuestionAnswered && len(kept[p.ID]) > 0 {
			p.State = store.QuestionAnswered
			closed++
		} else if p.State == store.QuestionOpen && st.settled(st.aboutOnly(st.stating[p.ID], *p)) {
			st.closeStated(p)
			closed++
		}
	}
	return closed
}

// stateFor notes the facts named as what answers question q, each once.
func (st *state) stateFor(q int, facts ...int) {
	if st.stating == nil {
		st.stating = map[int][]int{}
	}
	for _, id := range facts {
		if !slices.Contains(st.stating[q], id) {
			st.stating[q] = append(st.stating[q], id)
		}
	}
}

// stated says a fact about q was named as its answer, though on one page
// alone, too few to close it while pages are left to read.
func (st *state) stated(q store.Question) bool {
	return len(st.aboutOnly(st.stating[q.ID], q)) > 0
}

// closeStated marks q answered, by the facts named for it alone: one that
// was only attached to it is no answer, and the drafts, a hack's chain and
// the count of what a search answered all read Answer as one.
func (st *state) closeStated(q *store.Question) {
	q.State, q.Answer = store.QuestionAnswered, slices.Clone(st.stating[q.ID])
	if q.Note {
		st.setBeside(q)
	}
}

// fromNotes attaches the facts the notes of a page give to their questions
// and closes the story's reason alone, which its page is asked for by
// itself, see why. The note on a page names a question for every fact, close
// or not, and one fact of a forum was enough to close it: what an outage
// cost in 2023 closed how many validators Launchnodes ran, and research
// stopped after two turns, report of 25 December 2026, 22:20, issue 613.
func (st *state) fromNotes(answers map[int][]int) int {
	st.attach(answers)
	why := st.reason()
	if why == nil {
		return 0
	}
	return st.answer(map[int][]int{why.ID: answers[why.ID]})
}

// attach gives each question the facts in the file found for it, closes
// none and says which each was given. A fact of other news answers only what
// asks for it, see takesOther, and the one a question was made of never answers
// it, see madeOf.
func (st *state) attach(answers map[int][]int) map[int][]int {
	given := map[int][]int{}
	for i := range st.res.Questions {
		p := &st.res.Questions[i]
		var kept []int
		for _, id := range answers[p.ID] {
			if slices.ContainsFunc(st.res.Facts, func(f store.Fact) bool {
				return f.ID == id && (f.Beside == "" || takesOther(*p)) && !madeOf(*p, f.Words())
			}) {
				kept = append(kept, id)
			}
		}
		if p.Reason {
			// The plan may take any fact for the reason.
			kept = st.aboutOnly(kept, *p)
		}
		if len(kept) == 0 {
			continue
		}
		given[p.ID] = kept
		for _, id := range kept {
			if !slices.Contains(p.Answer, id) {
				p.Answer = append(p.Answer, id)
			}
		}
		if p.Note {
			st.setBeside(p)
		}
	}
	return given
}

// noAnswer is what the model writes for an answer where it has none.
var noAnswer = regexp.MustCompile(`(?i)^\W*(?:none|n/?a|unknown|unclear|unanswered|not (?:\w+ )?(?:stated|specified|given|known|mentioned|found|answered|provided|available)\b.*|no (?:answer|facts?|information|details?)\b.*)?\W*$`)

// answers is the facts that answer each question, by its id: those the
// model named beside an answer it wrote, whose every number they state. One
// with no answer written has none, whatever facts are named for it.
func (st *state) answers(a asked) map[int][]int {
	out := map[int][]int{}
	for _, l := range a.Open {
		q := st.question(l.Question)
		if q == nil || noAnswer.MatchString(l.Says) {
			continue
		}
		var from strings.Builder
		from.WriteString(q.Text)
		for _, f := range st.res.Facts {
			if slices.Contains(l.Facts, f.ID) {
				from.WriteString("\n" + f.Quote + "\n" + f.Words())
			}
		}
		if stories.Stated(l.Says, from.String()) {
			out[q.ID] = append(out[q.ID], l.Facts...)
		}
	}
	return out
}

// settled says the facts answer a question well enough to stop looking:
// facts from two pages, or one from a page at the source, a repository,
// a specification, an authority's page, a forum or a dashboard. One
// retelling is not enough.
func (st *state) settled(answer []int) bool {
	pages := map[string]bool{}
	for _, f := range st.res.Facts {
		if !slices.Contains(answer, f.ID) {
			continue
		}
		if closeness(f.Kind) == 4 || closeness(f.Kind) == 5 {
			return true
		}
		pages[f.Page] = true
	}
	return len(pages) >= 2
}

// settle ends what can no longer move: a question whose pages gave
// nothing deadPages times is dead, and after the first turn an open
// question no lead on the frontier is for is not found, after the last
// turn too, though it picks no links, see Run.check: no page read answered
// it, the drafts are told so, and a run pressed again opens it anew. One the
// plan named an answer to on one page alone, too few while pages are left to
// read, is answered by it now: the drafts were told "Not found" beside the
// very fact, the 8,535 ETH taken from Truebit, report of 25 December 2026,
// 22:20. It says how many it closed so.
func (st *state) settle(turn int) int {
	closed := 0
	for i := range st.res.Questions {
		q := &st.res.Questions[i]
		if q.State != store.QuestionOpen {
			continue
		}
		dead := q.Dead >= deadPages
		// After the first turn the archive may still have a page for it.
		if !dead && (turn == 1 || st.hasLead(q.ID, true)) {
			continue
		}
		switch {
		case st.stated(*q):
			st.closeStated(q)
			closed++
		case dead:
			q.State = store.QuestionDead
		default:
			q.State = store.QuestionUnfound
		}
	}
	return closed
}

// itemKept is the page of it as the app kept it: a finding with what its
// series says, worked out in Go, so research notes the numbers of a data
// story, each with its parts, and the model works out none of its own. The
// brief keeps the item as it was.
func itemKept(it store.Item) Page {
	p := Page{Link: clean(it.URL), Title: it.Title, Text: it.Text, Links: it.Links, Given: it.Given}
	if it.Kind != "finding" {
		return p
	}
	if told, numbers := data.Told(it); told != "" {
		p.Text, p.Given = strings.TrimSpace(it.Text+"\n\n"+told), slices.Concat(it.Given, numbers)
	}
	return p
}

// count keeps the numbers of the page of link that the app read off a dashboard
// itself, beside those it has: several sentences looked up may be of one page.
func (st *state) count(link string, numbers []store.Given) {
	for _, n := range numbers {
		if !slices.Contains(st.counted[link], n) {
			st.counted[link] = append(st.counted[link], n)
		}
	}
}
