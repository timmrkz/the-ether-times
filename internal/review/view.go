package review

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"html"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The groups of Today's list, in the order it shows them.
const (
	GroupBrief  = "brief"
	GroupQueued = "queued"
	// GroupLeftOut is Rejected: whatever is neither in the brief nor
	// queued.
	GroupLeftOut = "left out"
	// GroupNone is no group: a story of Tim's own he took back, see
	// store.StateRemoved.
	GroupNone = ""
)

// Group is the group of Today's list a story is in: the brief, when Tim
// took it in, queued, when he queued it, and left out, Rejected, for the
// rest: what he rejected and what he has not decided, by the judge's
// score, see queued and leftOut. The app takes the judge's best news into the brief
// after a Collect, see AutoQueue.
func Group(s store.Story) string {
	switch {
	case s.State == store.StateRemoved:
		return GroupNone
	case stories.InBrief(s):
		return GroupBrief
	case s.State == store.StateQueued:
		return GroupQueued
	}
	return GroupLeftOut
}

// InOrder is the stories of the brief in the order it runs them.
func InOrder(b *store.Brief) []string { return thebrief.InOrder(b) }

// Today is the brief as Today shows it.
type Today struct {
	// Brief is the brief's ID, "" while there is none, and Date its day,
	// as the head of Today says it, see store.Brief's Day.
	Brief string `json:"brief"`
	Date  string `json:"date"`
	// The groups of the list, each in the order it shows them.
	InBrief []Row `json:"in_brief"`
	Queued  []Row `json:"queued"`
	LeftOut []Row `json:"left_out"`
	// DroppedAfter is how many days a story waits in Queued before the app
	// takes it back to Rejected, store.FreshDays, as the line over the rows
	// that are Dropped says it.
	DroppedAfter int `json:"dropped_after"`
	// Undo and Redo say there is an act to take back and one to do again.
	Undo bool `json:"undo"`
	Redo bool `json:"redo"`
	// Last is the line of the log Undo takes back, 0 for none, so a row that
	// offers its own act back does so only while that is the one.
	Last int64 `json:"last,omitempty"`
	// Seconds is how long the brief takes to read, and Cap the longest
	// Settings allows, as the head of the preview of the email says it.
	Seconds int `json:"seconds"`
	Cap     int `json:"cap"`
	// Drafts is how many drafts a round writes, Settings' count as the
	// drafting keeps it, see stories.DraftsWanted: a story
	// with none shows as many cards waiting for them.
	Drafts int `json:"drafts"`
	// Least and Most are how many stories Settings asks the brief for,
	// at least and at most: Today breaks the list of the brief after
	// them, so a glance says whether it has enough.
	Least int `json:"least"`
	Most  int `json:"most"`
	// Tagging is the handle each story's tag goes out with, by story,
	// see brief.Tagging, and TagsABrief how many a brief sends: a tag
	// in a draft that would not go out shows in red, and the @ list
	// offers no names once the brief has them all. Empty once the brief
	// went out.
	Tagging    map[string]string `json:"tagging"`
	TagsABrief int               `json:"tags_a_brief"`
	// CashtagsAPost is how many cashtags a story of the brief may hold
	// where it is posted, see store.CashtagsAPost: its draft shows those
	// past it in red. 0 is as many as it likes, with X off or once the
	// brief went out.
	CashtagsAPost int `json:"cashtags_a_post"`
	// Step is how far publishing got, see store.Brief.Step, and Link the
	// brief on the web once it is out.
	Step string `json:"step"`
	Link string `json:"link"`
	// Went is the brief when it went out, or is on its way: Today shows
	// it read only, with its Step and Link, until the next collection
	// opens the next brief.
	Went string `json:"went"`
	// SentAt is when it went out, or goes out when it is scheduled.
	SentAt time.Time `json:"sent_at,omitzero"`
	// Prev and Next are the briefs before and after this one, "" at
	// either end, which the arrows beside the date go
	// to. Earlier says this is not the newest brief: Today shows it read
	// only, like one that went out, and acts on none of it.
	Prev    string `json:"prev"`
	Next    string `json:"next"`
	Earlier bool   `json:"earlier"`
	// View counts the briefs chosen by the arrows or the calendar, so the window
	// drops a Today told before the latest choice. The app sets it.
	View int `json:"view"`
	// Made counts the Todays the app made, in the order it read them, so
	// the window keeps the newest, whether it came told or as an answer,
	// which reach it by separate ways. The app sets it.
	Made int64 `json:"made"`
}

// Row is one story in Today's list.
type Row struct {
	ID       string `json:"id"`
	Headline string `json:"headline"`
	// Section is the section's name, "" before the story is judged.
	Section string `json:"section"`
	// Sources is how many sources its items came from.
	Sources int    `json:"sources"`
	Group   string `json:"group"`
	// Number is its place in the brief, from 1, 0 out of it.
	Number int `json:"number"`
	// Accepted says Tim marked it done, store.Story.Done, in whichever
	// list it is, and Rejected and Queued that he put it there.
	Accepted bool `json:"accepted"`
	Rejected bool `json:"rejected"`
	Queued   bool `json:"queued"`
	// Seconds is how long its wording takes to read, 0 before it is
	// drafted, and Drafted says it has a wording.
	Seconds int `json:"seconds"`
	// Find is what Today's search looks in: its headlines, its blurb,
	// the titles of its items, who wrote them and the sources they came
	// from.
	Find    string `json:"find"`
	Drafted bool   `json:"drafted"`
	// Own is a story Tim added himself, see store.Story.Own.
	Own bool `json:"own"`
	// Kind is where the story came from, stories.KindNews, KindData or
	// KindBookmark, whose colour and icon its row wears.
	Kind string `json:"kind"`
	// Unsent says the story still takes Queue and Reject, and their
	// take back, on the newest brief after it went out, see
	// Review.Unsent. Today reads it and decides nothing of its own.
	Unsent bool `json:"unsent"`
	// Dropped says a Collect of this brief took the story out of Queued and
	// it stayed in Rejected since, see Review.dropped: Today shows it at the
	// foot of Queued too, as Tim asked on 1 January 2027, when five were gone
	// and nothing said so.
	Dropped bool `json:"dropped,omitempty"`
	// ToDraft says the drafting after a collection drafts it, by the
	// rule of stories.ToDraft, for what an act took into the brief.
	ToDraft bool `json:"-"`
	// Outgrown says it moved on after its research, see stories.Outgrown,
	// while its brief is still to go out.
	Outgrown bool `json:"-"`
	// ResearchRuns is how many runs of research the story had, see
	// store.Story.Found, so its mark says it was researched before, as
	// Tim asked on 17 December 2026.
	ResearchRuns int `json:"research_runs,omitempty"`
	// Stamp changes with anything its pane shows of its cards, see Cards,
	// and is "" for a story with none, so the window reads the story open
	// again also when nothing else of its row changed: a sentence a check
	// turned red, issue 589.
	Stamp string `json:"stamp,omitempty"`
}

// Today says how Today shows brief, or an empty Today for "".
func (r *Review) Today(brief string) (Today, error) {
	if brief == "" {
		return Today{InBrief: []Row{}, Queued: []Row{}, LeftOut: []Row{}, Tagging: map[string]string{}, TagsABrief: store.TagsABrief}, nil
	}
	b, err := r.Store.Brief(brief)
	if err != nil {
		return Today{}, err
	}
	t := Today{Brief: brief, Date: b.Day().Format("2 January 2006"), Step: b.Step, Link: b.Link,
		InBrief: []Row{}, Queued: []Row{}, LeftOut: []Row{}, DroppedAfter: store.FreshDays, Tagging: map[string]string{}, TagsABrief: store.TagsABrief}
	if b.Out() {
		t.Went, t.SentAt = brief, b.SendAt
	} else if t.Tagging, err = thebrief.Tagging(r.Store, &b); err != nil {
		return Today{}, err
	} else {
		t.CashtagsAPost = r.cashtags()
	}
	if t.Prev, t.Next, t.Earlier, err = r.neighbours(brief); err != nil {
		return Today{}, err
	}
	r.Store.Read(func(d *store.Data) {
		t.Cap, t.Drafts = thebrief.CapOf(d, &b), stories.DraftsWanted(d.Int(stories.VariantsSetting))
		t.Least, t.Most = d.Int(stories.StoryCountMin), d.Int(stories.StoryCountMax)
	})
	t.Undo, t.Redo, t.Last, err = r.stepsOf(brief, &b)
	if err != nil {
		return Today{}, err
	}
	dropped, err := r.dropped(brief)
	if err != nil {
		return Today{}, err
	}
	srcs := r.sources()
	at := itemsAt(&b)
	byID := map[string]store.Story{}
	for _, s := range b.Stories {
		byID[s.ID] = s
	}
	// unsent marks a row of a story the newest brief did not send, once
	// it went out.
	unsent := func(row Row, s store.Story) Row {
		row.Unsent = !t.Earlier && Unsent(&b, s)
		return row
	}
	for n, id := range InOrder(&b) {
		row := rowOf(&b, byID[id], srcs, at)
		row.Number = n + 1
		t.Seconds += row.Seconds
		t.InBrief = append(t.InBrief, row)
	}
	for _, s := range queued(&b, &r.hacks) {
		t.Queued = append(t.Queued, unsent(rowOf(&b, *s, srcs, at), *s))
	}
	for _, s := range leftOut(&b, &r.hacks) {
		row := unsent(rowOf(&b, *s, srcs, at), *s)
		row.Dropped = s.State == "" && dropped[s.ID]
		t.LeftOut = append(t.LeftOut, row)
	}
	return t, nil
}

// queued is the stories of Queued, in the order Today shows them: the
// better first, stories.Better, then Tim's own order, where he dragged
// the list or moved a story into it, on top, under the stories done, see
// arrived. A
// story his order does not hold yet, one the app queued, stands first
// under the stories done, so what arrives is seen arriving, and the rest
// follow in the order he gave them.
//
// They are the brief's own stories, not copies: a story is large, and
// this is asked at every act.
func queued(b *store.Brief, hacks *stories.Hacks) []*store.Story {
	out := inGroup(b, GroupQueued)
	if len(out) > 1 {
		slices.SortStableFunc(out, hacks.Better(stories.Items(b)))
	}
	hand := b.Hand[GroupQueued]
	if len(hand) == 0 {
		return out
	}
	// The places in hand are the odd numbers, and what it does not hold
	// yet stands on the even one under the lowest story done.
	fresh := 2 * stories.Under(b, hand, stories.Done)
	at := func(s *store.Story) int {
		if i := slices.Index(hand, s.ID); i >= 0 {
			return 2*i + 1
		}
		return fresh
	}
	slices.SortStableFunc(out, func(a, b *store.Story) int { return cmp.Compare(at(a), at(b)) })
	return out
}

// inGroup is the stories of b whose list is g, in the order b holds them.
func inGroup(b *store.Brief, g string) []*store.Story {
	var out []*store.Story
	for i := range b.Stories {
		if s := &b.Stories[i]; Group(*s) == g {
			out = append(out, s)
		}
	}
	return out
}

// leftOut is the stories of Rejected, in the order Today shows them: the
// stories Tim moved there, the last first, then the rest from the best
// to the worst, as Tim asked on 14 December 2026, by stories.Better,
// which hacks remembers: a hack the judge proposed before them all, then
// what happened before what only talks, as he asked on 23 December 2026,
// so the stories the judge proposes head it, then those that tell the
// news of a recent brief again, by score too, see store.Story.Again, then
// the stories of changes to code alone, which are not judged, the largest
// first, as Tim chose on 17 December 2026, then a story not about
// Ethereum whose items name it, and last a story grouping set aside as
// not about crypto at all, as he asked on 16 December 2026. A wire's
// story about another chain that hardly speaks of Ethereum is not shown,
// as he asked on 21 December 2026, until it is acted on, see
// store.Story.Unlisted. It takes no drag. They are the brief's own
// stories, as in queued.
func leftOut(b *store.Brief, hacks *stories.Hacks) []*store.Story {
	out := slices.DeleteFunc(inGroup(b, GroupLeftOut), func(s *store.Story) bool { return s.Unlisted })
	items := stories.Items(b)
	moved := make(map[string]int, len(b.Hand[GroupLeftOut]))
	for i, id := range b.Hand[GroupLeftOut] {
		moved[id] = i + 1
	}
	// at is the place of a story Tim moved there, from 1, and the
	// rest follow them. Each is worked out once.
	type placed struct {
		*store.Story
		at, code int
	}
	order := make([]placed, len(out))
	for i, s := range out {
		order[i] = placed{s, cmp.Or(moved[s.ID], len(moved)+1), boolInt(stories.Code(*s, items))}
	}
	better := hacks.Better(items)
	slices.SortStableFunc(order, func(a, b placed) int {
		if c := cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(boolInt(a.Aside), boolInt(b.Aside)), cmp.Compare(boolInt(a.Elsewhere), boolInt(b.Elsewhere)), cmp.Compare(a.code, b.code), cmp.Compare(boolInt(a.Again != nil), boolInt(b.Again != nil))); c != 0 {
			return c
		}
		return better(a.Story, b.Story)
	})
	for i, p := range order {
		out[i] = p.Story
	}
	return out
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// listIDs is the IDs of ss, in order.
func listIDs(ss []*store.Story) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.ID
	}
	return out
}

// Forgotten is the headline of a story whose words were taken out of its brief
// once that was 60 days old. They are kept beside it, see store.Forget.
const Forgotten = "Not shown after 60 days"

func rowOf(b *store.Brief, s store.Story, srcs map[int64]source, at map[string]int) Row {
	from := map[int64]bool{}
	find := []string{s.Headline}
	// The story's items in the brief's order, found by where each is
	// rather than by reading every item of the brief for every row.
	var its []int
	for _, id := range s.Items {
		if i, ok := at[id]; ok {
			its = append(its, i)
		}
	}
	slices.Sort(its)
	gone := len(its) > 0
	items := make([]*store.Item, 0, len(its))
	for _, i := range slices.Compact(its) {
		it := &b.Items[i]
		items = append(items, it)
		gone = gone && it.Forgotten()
		from[it.Source] = true
		find = append(find, it.Title, it.Author, srcs[it.Source].name, siteOf(it.URL))
	}
	row := Row{ID: s.ID, Headline: s.Headline, Section: stories.SectionName(s.Section), Sources: len(from), Group: Group(s),
		Accepted: s.Done, Rejected: s.State == store.StateReject, Queued: s.State == store.StateQueued, Own: s.Own(), Kind: stories.KindOf(&s, items, func(source int64) bool { return srcs[source].bookmarks }), ToDraft: stories.ToDraft(s),
		Outgrown: !b.Out() && stories.Outgrown(&s, func(id string) *store.Item {
			if i, ok := at[id]; ok {
				return &b.Items[i]
			}
			return nil
		})}
	if f := s.Found(); f != nil {
		row.ResearchRuns = f.Runs
	}
	if cards := Cards(&s); len(cards) > 0 {
		row.Stamp = stamp(cards)
	}
	if d, ok := s.Wording(); ok {
		row.Headline, row.Seconds, row.Drafted = d.Headline, thebrief.Seconds(d), true
		find = append(find, d.Headline, d.Blurb)
	} else if s.Own() {
		row.Headline = firstLine(s.Note)
	} else if row.Headline == "" && gone {
		// A story an old brief did not run has had its words taken out,
		// its headline with them, see store.Forget.
		row.Headline = Forgotten
	}
	if s.Own() {
		// Its row is named by its note's first line until Write words it,
		// and the search finds it by what its row shows.
		find = append(find, firstLine(s.Note))
		for _, link := range stories.NoteLinks(s.Note) {
			find = append(find, siteOf(link))
		}
	}
	row.Find = strings.Join(slices.DeleteFunc(find, func(w string) bool { return w == "" }), " · ")
	return row
}

// stamp is short and other for other cards, whatever of them changed.
func stamp(cards []Card) string {
	h := fnv.New64a()
	// Neither a card nor a hash can fail here.
	_ = json.NewEncoder(h).Encode(cards)
	return strconv.FormatUint(h.Sum64(), 36)
}

// itemsAt is where each item of b is in b.Items, by its ID, the first
// where two share one.
func itemsAt(b *store.Brief) map[string]int {
	at := make(map[string]int, len(b.Items))
	for i, it := range b.Items {
		if _, ok := at[it.ID]; !ok {
			at[it.ID] = i
		}
	}
	return at
}

// firstLine is what a story of Tim's own is called in the list before
// Write gives it a headline: the first line of his note, cut short, as
// Notes names a note by its first line. The window names it the same as
// it is typed, in lib/today.ts, held to it by testdata/typed.json.
func firstLine(note string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(note), "\n")
	line = strings.Join(strings.Fields(line), " ")
	if r := []rune(line); len(r) > firstLineMost {
		line = strings.TrimSpace(string(r[:firstLineMost])) + "…"
	}
	return line
}

// firstLineMost is how much of the note's first line names a story of
// Tim's own, in letters: a note is often a pasted page, and the row
// needs only its start.
const firstLineMost = 120

// siteOf is the site of a link, without www., "" for none.
func siteOf(link string) string {
	if u, err := url.Parse(link); err == nil {
		return strings.TrimPrefix(u.Host, "www.")
	}
	return ""
}

// source is what a row says of a source: its name, and whether it is
// Tim's bookmarks on X.
type source struct {
	name      string
	bookmarks bool
}

// sources is every source by its ID.
func (r *Review) sources() map[int64]source {
	out := map[int64]source{}
	r.Store.Read(func(d *store.Data) {
		for _, src := range d.Sources {
			out[src.ID] = source{name: src.Name, bookmarks: src.Kind == store.KindBookmarks}
		}
	})
	return out
}

// Story is one story as its pane shows it.
type Story struct {
	Row
	Note string `json:"note"`
	// Items are what it was built from, the first first.
	Items []Item `json:"items"`
	// Cards are its drafts as the pane shows them, see Cards.
	Cards []Card `json:"cards"`
	// Polishes says Tim's own wording is picked, so Write's split button
	// shows Polish first, and Write behind its icon, see stories.Polishes.
	Polishes bool `json:"polishes"`
	// Checks are the checks of a story in the brief that failed or have
	// not run yet, shown in its pane, where the story is, rather than
	// over the email, see the spec's Checks before publishing.
	Checks []thebrief.Finding `json:"checks"`
	// Unread are the links of Tim's note that could not be read for the
	// drafts shown, each with why, see store.Draft.Unread.
	Unread []string `json:"unread"`
	// Research is what research did on it, nil before any run or once
	// Undo set it aside, see store.Story.Found.
	Research *ResearchLine `json:"research,omitempty"`
	// Later and Earlier are the stories of other days it is one running story
	// with, the newest first, see running, on top of what research did and at
	// its foot, as the user chose on 27 December 2026.
	Later   []Continued `json:"later,omitempty"`
	Earlier []Continued `json:"earlier,omitempty"`
}

// ResearchLine is what research did on a story, as the line at the foot of
// its pane lists it: each run, the newest first, with the pages it
// read, the newest first, as Tim chose on 17 December 2026. At is when
// the last run ended.
type ResearchLine struct {
	At   time.Time     `json:"at"`
	Runs []ResearchRun `json:"runs"`
}

// ResearchRun is one run of research, N from 1, with when it started
// and when its drafts landed, zero where it was not kept.
type ResearchRun struct {
	N       int        `json:"n"`
	Start   time.Time  `json:"start,omitzero"`
	Drafted time.Time  `json:"drafted,omitzero"`
	Pages   []ReadPage `json:"pages"`
	// Steps is what it came to that is no page, the newest first, said
	// here and nowhere else on the pane, as Tim asked on 25 December 2026.
	Steps []store.Step `json:"steps,omitempty"`
}

// ReadPage is a page a run read: how many facts it gave, none for a page
// with nothing new, how many of other news were left out, Strayed, and
// Failed for one that could not be read.
type ReadPage struct {
	Link    string    `json:"link"`
	At      time.Time `json:"at,omitzero"`
	Facts   int       `json:"facts"`
	Strayed int       `json:"strayed,omitempty"`
	Failed  bool      `json:"failed,omitempty"`
}

// PageOf is a page research read as the pane lists it.
func PageOf(r store.Read) ReadPage {
	return ReadPage{Link: r.Link, At: r.At, Facts: r.Facts, Strayed: r.Strayed, Failed: r.Failed != ""}
}

// StepsOf is the steps of a run as the pane lists them, the newest first.
func StepsOf(r store.Ran) []store.Step {
	steps := slices.Clone(r.Steps)
	slices.Reverse(steps)
	return steps
}

// researchLine lists what research did on s for its pane. A page read
// before runs were kept goes under the first run, and a run before their
// times were kept has none.
func researchLine(s *store.Story) *ResearchLine {
	f := s.Found()
	if f == nil || f.Runs == 0 {
		return nil
	}
	runs := make([]ResearchRun, f.Runs)
	untimed := f.Runs - len(f.Ran)
	for i := range runs {
		runs[i] = ResearchRun{N: i + 1, Pages: []ReadPage{}}
		if j := i - untimed; j >= 0 {
			runs[i].Start, runs[i].Drafted, runs[i].Steps = f.Ran[j].Start, f.Ran[j].Drafted, StepsOf(f.Ran[j])
		}
	}
	for _, r := range f.Trail {
		i := min(max(r.Run, 1), f.Runs) - 1
		runs[i].Pages = append(runs[i].Pages, PageOf(r))
	}
	for i := range runs {
		slices.Reverse(runs[i].Pages)
	}
	slices.Reverse(runs)
	return &ResearchLine{At: f.At, Runs: runs}
}

// Item is one item of a story, as the pane lists it under Sources.
type Item struct {
	// ID names it, for SetMain, and Main says the headline links to it.
	ID   string `json:"id"`
	Main bool   `json:"main"`
	// Source is the name of the source it came from, or the site.
	Source string    `json:"source"`
	Kind   string    `json:"kind"`
	Author string    `json:"author"`
	At     time.Time `json:"at"`
	URL    string    `json:"url"`
	Title  string    `json:"title"`
	Text   string    `json:"text"`
}

// Story says how the pane shows the story id of brief.
func (r *Review) Story(brief, id string) (Story, error) {
	b, err := r.Store.Brief(brief)
	if err != nil {
		return Story{}, err
	}
	s, err := story(&b, id)
	if err != nil {
		return Story{}, err
	}
	srcs := r.sources()
	out := Story{Row: rowOf(&b, *s, srcs, itemsAt(&b)), Note: s.Note, Items: []Item{}, Cards: Cards(s), Polishes: stories.Polishes(*s), Checks: []thebrief.Finding{}, Unread: []string{}, Research: researchLine(s)}
	if out.Later, out.Earlier, err = r.running(brief, s); err != nil {
		return Story{}, err
	}
	if shown := s.Shown(); len(shown) > 0 && s.Drafts[shown[0]].Unread != "" {
		out.Unread = strings.Split(s.Drafts[shown[0]].Unread, "\n")
	}
	if out.Group == GroupBrief {
		out.Number = slices.Index(InOrder(&b), id) + 1
		_, _, found, err := r.checked(&b)
		if err != nil {
			return Story{}, err
		}
		for _, f := range found {
			if f.Story == id {
				out.Checks = append(out.Checks, f)
			}
		}
	}
	byID := map[string]store.Item{}
	for _, it := range b.Items {
		byID[it.ID] = it
	}
	// The main item first, the one the headline links to, see
	// brief.Main, then the rest it is told from, then those that tell
	// other news, each in the story's own order.
	main := thebrief.Main(&b, s, byID)
	told := s.Told()
	ids := slices.Clone(told)
	for _, i := range s.Items {
		if !slices.Contains(told, i) && !byID[i].Forgotten() {
			ids = append(ids, i)
		}
	}
	if main != "" {
		ids = append([]string{main}, slices.DeleteFunc(ids, func(i string) bool { return i == main })...)
	}
	if s.Own() {
		// Its sources are the links of the note, in Tim's order, each
		// named as the email credits it.
		for n, l := range thebrief.Links(&b, s, byID, nil) {
			out.Items = append(out.Items, Item{ID: fmt.Sprintf("note-%d", n), Main: n == 0, Source: l.Name, Kind: "page", URL: l.URL, Title: l.URL})
		}
	}
	for _, itemID := range ids {
		it, ok := byID[itemID]
		if !ok {
			continue
		}
		from := srcs[it.Source].name
		if u, err := url.Parse(it.URL); err == nil && from == "" {
			from = strings.TrimPrefix(u.Host, "www.")
		}
		out.Items = append(out.Items, Item{ID: it.ID, Main: it.ID == main, Source: from, Kind: it.Kind, Author: it.Author, At: it.At, URL: it.URL, Title: it.Title, Text: it.Text})
	}
	return out, nil
}

// ItemLink is the address of item n of the story id, as the pane lists
// them, for the browser to open. Only a web page's address is given: an
// item's address came from outside, and the browser is never handed
// another kind of link, like a file or an app's own.
func (r *Review) ItemLink(brief, id string, n int) (string, error) {
	s, err := r.Story(brief, id)
	if err != nil {
		return "", err
	}
	if n < 0 || n >= len(s.Items) {
		return "", fmt.Errorf("the story has no item %d", n)
	}
	u, err := url.Parse(s.Items[n].URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", errors.New("the item has no web page to open")
	}
	return u.String(), nil
}

// ReadLink is a page research read on story id, as the line at the foot
// of its pane lists it, to open in the browser. The link must be one
// the story's research kept, so the window opens only what research
// read, never a link it makes up.
func (r *Review) ReadLink(brief, id, link string) (string, error) {
	s, err := r.Story(brief, id)
	if err != nil {
		return "", err
	}
	if link == "" || s.Research == nil || !slices.ContainsFunc(s.Research.Runs, func(run ResearchRun) bool {
		return slices.ContainsFunc(run.Pages, func(p ReadPage) bool { return p.Link == link }) ||
			slices.ContainsFunc(run.Steps, func(s store.Step) bool { return s.Link == link })
	}) {
		return "", errors.New("research read no such page")
	}
	return WebLink(link)
}

// WebLink is link as the browser opens it, refused when it is no web
// address, http or https with a host.
func WebLink(link string) (string, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", errors.New("the page has no web address to open")
	}
	return u.String(), nil
}

// Preview is the brief as Preview shows it, the email itself, with its
// checks and how far publishing got.
type Preview struct {
	Brief string `json:"brief"`
	// Title is the email's subject as it goes out, TitleTyped what Tim
	// typed in its place, empty for the brief's own.
	Title      string `json:"title"`
	TitleTyped string `json:"title_typed"`
	// HTML is the email, the very HTML the newsletter service sends.
	HTML     string             `json:"html"`
	Stories  int                `json:"stories"`
	Seconds  int                `json:"seconds"`
	Cap      int                `json:"cap"`
	Findings []thebrief.Finding `json:"findings"`
	// VersionNow names what the preview shows, the email sent now, dated
	// today, so Publish sends only that, see internal/publish. Version is
	// the same email dated the day it goes out by Settings.
	Version    string `json:"version"`
	VersionNow string `json:"version_now"`
	// SendAt is when it goes out by Settings, or when it was sent or
	// scheduled, and Step and Link how far publishing got.
	SendAt time.Time `json:"send_at"`
	Step   string    `json:"step"`
	Link   string    `json:"link"`
	// Stopped says the service stopped its email, see store.Brief.Stopped.
	Stopped bool `json:"stopped"`
	// Substack is its page on Substack, found with Ghost switched on too,
	// see store.Brief.Substack.
	Substack string `json:"substack"`
	// Places are the places the brief goes out to, as Settings switches
	// them, see store.PublishGhost.
	Places Places `json:"places"`
	// CashtagsAPost is as Today's: the email shows a story's cashtags
	// past it in red, and Publish waits until none is, see
	// brief.CheckCashtags.
	CashtagsAPost int `json:"cashtags_a_post"`
	// Threads is how the brief's thread on each social network stands,
	// once it went out, see publish.Share, and NoEmail says it went out
	// on them alone, with no email, see publish.PostOnly.
	Threads []PreviewThread `json:"threads"`
	NoEmail bool            `json:"no_email"`
	// Tags is whom the email tags, each with the story whose blurb tags
	// them, so the menu of a tag in the preview takes it out of that
	// story's draft. Empty once the brief went out, since what went out
	// stays as it went.
	Tags []PreviewTag `json:"tags"`
	// Fields are the stories whose words may be typed into where they
	// stand in the email. Empty once the brief went out, as Tags is.
	Fields []PreviewField `json:"fields"`
	// Made counts the previews the app made for Preview to read or be
	// told, in order, so the window keeps the newest, as Today's Made.
	// The app sets it, and 0 is a preview another act answered with.
	Made int64 `json:"made"`
	// Test is the last test sent of the brief since the app opened, nil for
	// none. The app sets it.
	Test *PreviewTest `json:"test,omitempty"`
}

// PreviewTest is a test email and what became of it, as far as the
// newsletter service has heard: the address it went to, when it was sent,
// and its Status, one of publish.Arrival's.
type PreviewTest struct {
	To     string    `json:"to"`
	At     time.Time `json:"at"`
	Status string    `json:"status"`
}

// PreviewTag is a tag of the email: the story whose blurb tags whom,
// by the handle the email names them by.
type PreviewTag struct {
	Story  string `json:"story"`
	Handle string `json:"handle"`
}

// previewTags is whom the brief b tags, in its order.
func previewTags(b *thebrief.Brief) []PreviewTag {
	out := []PreviewTag{}
	for _, e := range b.Stories() {
		if e.Tag != nil {
			out = append(out, PreviewTag{Story: e.Story, Handle: e.Tag.Handle})
		}
	}
	return out
}

// PreviewField is a story of the email whose words may be typed into: At
// is its place among the email's stories, from 0, and Headline what its
// headline reads there, so the preview puts a field only on the story it
// is of. Draft is the draft its words stand on, see store.Story.StandsOn,
// which EditEmail is told, since drafts may land while the email is typed
// into. A story with no wording yet has none: its drafts are still to
// come.
type PreviewField struct {
	Story    string `json:"story"`
	At       int    `json:"at"`
	Headline string `json:"headline"`
	Draft    int    `json:"draft"`
}

// previewFields is the stories of the email of b, out, that may be typed
// into.
func previewFields(b *store.Brief, out *thebrief.Brief) []PreviewField {
	fields := []PreviewField{}
	for i, e := range out.Stories() {
		if s, err := story(b, e.Story); err == nil && e.Drafted {
			fields = append(fields, PreviewField{Story: e.Story, At: i, Headline: oneLine(e.Headline), Draft: s.StandsOn()})
		}
	}
	return fields
}

// PreviewThread is how the brief's thread on one network stands: each
// post by its first line, the title of the brief or a story's
// headline, and whether it is posted, why posting stopped, and whether
// it is posting now, which the app fills in. Link is the page of its
// first post once that is out, which the app fills in too, as each
// network makes it, and the head of the preview lists with the brief's
// own page.
type PreviewThread struct {
	Network string        `json:"network"`
	Posts   []PreviewPost `json:"posts"`
	Failed  string        `json:"failed"`
	Posting bool          `json:"posting"`
	Link    string        `json:"link"`
}

// PreviewPost is one post of a thread as the preview names it. Words
// are the whole post, given only for the one the thread stopped at,
// which the user may change, see publish.Reword.
type PreviewPost struct {
	Line   string `json:"line"`
	Posted bool   `json:"posted"`
	Words  string `json:"words"`
}

// threadsOf is how the threads of b stand at now, once its email is
// due, when publish.Share may post them.
func threadsOf(b *store.Brief, now time.Time) []PreviewThread {
	threads := []PreviewThread{}
	if !b.Due(now) {
		return threads
	}
	for _, t := range b.Threads {
		pt := PreviewThread{Network: store.NetworkTitle(t.Network), Failed: t.Failed, Posts: []PreviewPost{}}
		at := t.Stopped()
		for j, p := range t.Posts {
			line, _, _ := strings.Cut(p.Text, "\n")
			post := PreviewPost{Line: line, Posted: p.ID != ""}
			if j == at {
				post.Words = p.Text
			}
			pt.Posts = append(pt.Posts, post)
		}
		threads = append(threads, pt)
	}
	return threads
}

// EmailLink gives link back when it is a link of the brief's email as
// the preview shows it, on the web, so a click in the preview opens only
// what the email itself links to, in the browser, and nothing a page
// could name.
func (r *Review) EmailLink(brief, link string) (string, error) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("%q is no link on the web", link)
	}
	p, err := r.Preview(brief)
	if err != nil {
		return "", err
	}
	if !strings.Contains(p.HTML, `href="`+html.EscapeString(link)+`"`) {
		return "", errors.New("the email has no such link")
	}
	return link, nil
}

// Places are the places Publish sends the brief to, each switched on
// or off in Settings: Ghost by its API, Substack by copy and paste.
type Places struct {
	Ghost    bool `json:"ghost"`
	Substack bool `json:"substack"`
	// X and Farcaster are posted to as well, once the email went out,
	// or alone when Ghost and Substack are both off. Review knows of
	// Farcaster the switch alone, and the app whether it is set up.
	X         bool `json:"x"`
	Farcaster bool `json:"farcaster"`
}

// onX says whether the brief is posted on X, see Review.OnX.
func (r *Review) onX() bool {
	if r.OnX != nil {
		return r.OnX()
	}
	var on bool
	r.Store.Read(func(d *store.Data) { on = d.On(store.PublishX) })
	return on
}

// cashtags is how many cashtags a story may hold where the brief is
// posted, 0 for as many as it likes.
func (r *Review) cashtags() int {
	if r.onX() {
		return store.CashtagsAPost
	}
	return 0
}

// Preview says how Preview shows brief.
func (r *Review) Preview(brief string) (Preview, error) {
	b, err := r.Store.Brief(brief)
	if err != nil {
		return Preview{}, err
	}
	out, is, found, err := r.checked(&b)
	if err != nil {
		return Preview{}, err
	}
	var places Places
	r.Store.Read(func(d *store.Data) {
		places = Places{Ghost: d.On(store.PublishGhost), Substack: d.On(store.PublishSubstack), Farcaster: d.On(store.PublishFarcaster)}
	})
	places.X = r.onX()
	if b.Out() && b.Sent != nil {
		// What went out, as it went: no checks, and no other version.
		v := thebrief.Version(b.Sent.Subject, b.Sent.HTML)
		return Preview{Brief: brief, Title: b.Sent.Subject, TitleTyped: b.Title, HTML: b.Sent.HTML,
			Version: v, VersionNow: v,
			Stories: len(out.Stories()), Seconds: out.Seconds, Cap: out.Cap,
			Findings: []thebrief.Finding{}, SendAt: is.Day, Step: b.Step, Link: b.Link, Stopped: b.Stopped, Substack: b.Substack, Places: places, Threads: threadsOf(&b, r.Store.Now()), NoEmail: b.Sent != nil && b.Sent.NoEmail, Tags: []PreviewTag{}, Fields: []PreviewField{}}, nil
	}
	html := thebrief.Email(out)
	// Publish sends at the press, with today's date, which is not the send
	// day's after a collection past the send time. So the email shown is
	// the one dated today, see brief.GoesOut: it was dated the send day until
	// 29 December 2026, when a box still stood between the press and the send.
	// The email is made a second time only when the days differ.
	version := thebrief.Version(out.Title, html)
	versionNow := version
	if at := thebrief.GoesOut(r.Store, &b); !at.IsZero() && at.In(store.Berlin).Format(time.DateOnly) != is.Day.Format(time.DateOnly) {
		dated, err := thebrief.IssueAt(r.Store, &b, at)
		if err != nil {
			return Preview{}, err
		}
		out = thebrief.Of(&b, dated)
		html = thebrief.Email(out)
		versionNow = thebrief.Version(out.Title, html)
	}
	return Preview{Brief: brief, Title: out.Title, TitleTyped: b.Title,
		HTML: html, Version: version, VersionNow: versionNow,
		Stories: len(out.Stories()), Seconds: out.Seconds, Cap: out.Cap,
		Findings: found, SendAt: is.Day, Step: b.Step, Link: b.Link, Stopped: b.Stopped, Substack: b.Substack, Places: places, Threads: threadsOf(&b, r.Store.Now()), NoEmail: b.Sent != nil && b.Sent.NoEmail,
		Tags: previewTags(&out), Fields: previewFields(&b, &out), CashtagsAPost: r.cashtags()}, nil
}

// checked is the brief b as it goes out, what it knows of itself, and
// every check of it that failed or has not run yet.
func (r *Review) checked(b *store.Brief) (thebrief.Brief, thebrief.Issue, []thebrief.Finding, error) {
	is, err := thebrief.IssueOf(r.Store, b)
	if err != nil {
		return thebrief.Brief{}, is, nil, err
	}
	out := thebrief.Of(b, is)
	return out, is, thebrief.Findings(b, out, r.cashtags()), nil
}
