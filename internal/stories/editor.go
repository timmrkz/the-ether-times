package stories

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/store"
)

// The stages of the work after a collection, as Progress names them.
const (
	StageGroup = "group"
	StageJudge = "judge"
	StageDraft = "draft"
)

// Progress is how far the work after a collection has come: the stage,
// and Done of Total in it, 0 of 0 for grouping, which is quick. Stories
// are the IDs of the stories the stage still works on: those still to be
// judged or drafted, so Today runs
// the mark of each until its turn is over, as Tim asked on 14 December
// 2026. Grouping names none, since the stories come out of it.
type Progress struct {
	Stage   string   `json:"stage"`
	Done    int      `json:"done"`
	Total   int      `json:"total"`
	Stories []string `json:"stories,omitempty"`
}

// ids is the IDs of ss, in a slice of their own, since the progress is
// read on another goroutine.
func ids(ss []store.Story) []string {
	if len(ss) == 0 {
		return nil
	}
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = s.ID
	}
	return out
}

// Result is what the work did.
type Result struct {
	Brief string `json:"brief"`
	// Stories is how many stories the items made, new and old.
	Stories int `json:"stories"`
	// Judged is how many judgements were made, and Unfit how many answers
	// did not fit, twice.
	Judged int `json:"judged"`
	// Drafted is how many stories got their first drafts, and Drafts
	// how many drafts those got in all, which the log says, so a round
	// with more drafts than Settings asks shows there.
	Drafted int `json:"drafted"`
	Drafts  int `json:"drafts"`
	// DraftAsks is how often the model was asked for those drafts, and
	// OffWords how many of the blurbs kept fall outside the Band of
	// Settings' words, which leaves none out, so the log shows how well
	// the model keeps to the words it is asked for.
	DraftAsks int `json:"draft_asks"`
	OffWords  int `json:"off_words"`
	// Copies is how many drafts were left out as copies of others, see
	// copied.
	Copies int `json:"copies"`
	// Echoes is how many drafts were left out for sharing phrases with
	// another of their round, see echoed.
	Echoes int `json:"echoes"`
	// Explained is how many drafts say what the thing of their story is,
	// where research found it, see explained.
	Explained int `json:"explained"`
	// Paged is how many stories were drafted from whole pages, see whole.
	Paged int `json:"paged"`
	// Hyped is how many drafts were left out for a word of hype,
	// LongHeadlines for too long a headline and Torn for being empty or
	// cut off, and Short how many places of a round nothing filled, see
	// leftOut.
	Hyped         int `json:"hyped"`
	LongHeadlines int `json:"long_headlines"`
	Torn          int `json:"torn"`
	Short         int `json:"short"`
	// OffNews is how many drafts were left out for telling something else
	// than the news of their story, and NewsUnmeasured how many rounds
	// nothing measured, see onNews. Thin is how many drafts kept left a
	// number of the news out, and Made how many tell a number no source
	// states, which their cards mark, see carries and unstatedRule.
	OffNews        int `json:"off_news"`
	NewsUnmeasured int `json:"news_unmeasured"`
	// Unsettled is how many stories the model gave no news for, see Settle.
	Unsettled int `json:"unsettled"`
	// Unkept is how many pages a note links to were read and could not be kept whole,
	// see store.AddTexts.
	Unkept int `json:"unkept"`
	Thin   int `json:"thin"`
	Made   int `json:"made"`
	// Wordless is how many stories in the brief got no drafts since
	// nothing says a word of them, see nothingSaid.
	Wordless int `json:"wordless"`
	// NoStory is how many got none since research found neither who moved
	// their number nor why, see NoStoryYet.
	NoStory int `json:"no_story"`
	// FactChecks is how often the model was asked by the fact check,
	// FactCheckFails how often its answer did not come or did not read,
	// so the drafts went as they were, and FactCheckMS how many
	// milliseconds its answers took, see checked.
	FactChecks     int   `json:"fact_checks"`
	FactCheckFails int   `json:"fact_check_fails"`
	FactCheckMS    int64 `json:"fact_check_ms"`
	// CheckEnd is how the fact check ended, and NoSource each sentence of the
	// drafts that stays, unmarked, though the sources do not say it. Both
	// are for the research log of the one story drafted, see
	// review.FactChecked. The second is words of drafts, which the app's
	// log never holds.
	CheckEnd CheckEnd `json:"-"`
	NoSource []string `json:"-"`
	// Sentences is how many sentences it looked at, Doubted how many of
	// them it doubted, Mended how many of those it wrote otherwise or took
	// out, and Differs how many a card now marks since the sources surely
	// say otherwise. Undated is how many sentences lost a day no page gave
	// to the one they gave it to, before it looked, see Paged, and Lent how
	// many gave one what only a page that never names it says, see Lent.
	Sentences int `json:"sentences"`
	Doubted   int `json:"doubted"`
	Mended    int `json:"mended"`
	Differs   int `json:"differs"`
	Undated   int `json:"undated"`
	Lent      int `json:"lent"`
	// Near is how many pairs of the day's items the embedding model put
	// at each of nearSteps or closer, empty when it was not asked, so the
	// log shows where the tie of meaning belongs. NoMeaning is why the
	// embedding model gave nothing, when it was asked and failed: the
	// items were then grouped without it. Pairs names the pairs at the
	// first of nearSteps or closer, by their items' IDs and cosine, so
	// a report says which pairs a step joins: IDs, never an item's text.
	Near      []int    `json:"near,omitempty"`
	Pairs     []string `json:"pairs,omitempty"`
	NoMeaning string   `json:"no_meaning,omitempty"`
	// NoSame is why posts in doubt could not all be settled, see Editor.Same:
	// the rules of ties went by the rest.
	NoSame string `json:"no_same,omitempty"`
	// PointsKept is how many texts grouping had a point for from before,
	// kept in the brief's folder, rather than asked the embedding model,
	// and PointsUnkept why the points kept could not be read, or the
	// points it has kept for the next time, see meaningsOf.
	PointsKept   int    `json:"points_kept"`
	PointsUnkept string `json:"points_unkept,omitempty"`
	// Looked is how many stories were looked at for whether they could
	// wait, and Waits how many of them could, see waits. NoWaits is why
	// the embedding model gave nothing for it, when it failed.
	Looked  int    `json:"looked"`
	Waits   int    `json:"waits"`
	NoWaits string `json:"no_waits,omitempty"`
	Unfit   int    `json:"unfit"`
	// Numbered is how many data stories were scored by their numbers
	// rather than judged, see byNumbers.
	Numbered int `json:"numbered"`
	// Led is how many stories of many items the judge was asked the lead
	// of, see LeadAsk, LedMS how many milliseconds that took and JudgedMS
	// what the other stories took, Mixed how many told other news too,
	// and Parted the stories made of a further event, each with the story
	// it came from, for the log.
	Led      int      `json:"led"`
	LedMS    int64    `json:"led_ms"`
	JudgedMS int64    `json:"judged_ms"`
	Mixed    int      `json:"mixed"`
	Parted   []Joined `json:"parted,omitempty"`
	// Elsewhere is how many stories this run's judge found are not about
	// Ethereum, Unlisted how many of them Today does not show, Aside how
	// many items grouping set aside as not about crypto, see aside.go,
	// and Joins the stories grouping joined to another, for the log.
	Elsewhere int      `json:"elsewhere"`
	Unlisted  int      `json:"unlisted"`
	Aside     int      `json:"aside"`
	Joins     []Joined `json:"joins,omitempty"`
	// Moved is the items grouping took out of a story of the app's own, since
	// they hold together no longer, see planAgain, for the log.
	Moved []Moved `json:"moved,omitempty"`
	// Again is the stories in the brief that tell the news of a recent
	// brief again, see markAgain, empty when this run grouped nothing.
	Again []Retold `json:"again,omitempty"`
	// NoModel says no language model is there to ask: the items were
	// grouped by what they share, and nothing was judged.
	NoModel bool `json:"no_model"`
	// Stopped says it was stopped. What it did is kept, and the next run
	// carries on from there.
	Stopped bool `json:"stopped"`
}

// decisionBriefs is how many of the newest briefs Tim's decisions are
// read from, as examples for the model.
const decisionBriefs = 14

// Editor is the work after a collection on the open brief: group, judge,
// and draft what the brief holds, each step written before the next starts, so a quit
// or a crash loses nothing and a step can run again.
type Editor struct {
	Store *store.Store
	// Model asks the local model, nil when there is none: then items are
	// grouped by what they share and nothing is judged.
	Model Model
	// Slots says how many asks Model answers at once, engine.Machine.Slots
	// in the app, nil for one, so as many stories are judged side by side.
	Slots func() int
	// Pages reads what a link of Tim's note leads to, for a redraft, nil
	// when nothing is read: then the note goes to the model as he wrote
	// it.
	Pages Pages
	// Drafting says whether Tim's Write is writing the story of the
	// brief now, nil when none is. The first drafts leave such a story
	// to it, so it is not drafted twice, see draft.
	Drafting func(brief, story string) bool
	// Grouped is told the brief once its items are in stories, before
	// any is judged, for what needs a story and no judgement, like a
	// post Tim bookmarked, see review.TakeBookmarked. Nil tells nobody.
	Grouped func(brief string)
	// Embed asks the embedding model what items mean, nil when there is
	// none: then items are grouped by their keys and words alone, see
	// meaning.go. Embedder names what makes its points, see
	// engine.Embedder, so the points kept in a brief's folder are never
	// read as another's.
	Embed    Embed
	Embedder string
	// Same settles which posts in doubt tell one event, nil where nobody does:
	// then the rules of ties do, see doubt.go.
	Same Same
	// Hold starts the embedding model for the texts of a whole Collect or a
	// whole research, see Asking, nil to ask each through Embed.
	Hold Hold
	// HoldReader starts the reading model for the questions of a whole research, see
	// Reading, nil when there is none.
	HoldReader func(ctx context.Context) (Read, func(), error)
}

// settings are what the editor reads of Settings for one run.
type settings struct {
	brief    string
	style    string
	variants int
	words    int
	// house is how the house writes the words of Settings' House
	// words, which every draft is written with, see houseWords.apply.
	house houseWords
}

// knowing is the house style as the drafting reads it: Tim's style, then
// the words his reader knows, from Settings beside it, which the format
// says a draft never explains. None when he leaves them empty.
func knowing(style, known string) string {
	if known = oneLine(known); known != "" {
		style = strings.TrimSpace(style) + "\n\nThe reader knows these words: " + known + "."
	}
	return style
}

func (e *Editor) settings() settings {
	var s settings
	e.Store.Read(func(d *store.Data) {
		house := parseHouseWords(d.Text(store.HouseWords))
		style := d.Text(store.HouseStyle)
		if said := houseSaid(house); said != "" {
			style = strings.TrimSpace(style) + "\n\n" + said
		}
		s = settings{brief: d.Text(store.EditorialBrief), style: knowing(style, d.Text(store.ReaderKnows)), variants: d.Int(VariantsSetting), words: BlurbWords(d.Int(BlurbWordsSetting)), house: house}
	})
	s.variants = DraftsWanted(s.variants)
	return s
}

// Shown is the ID of the brief Today shows: the newest, also once it
// went out, so the brief that was sent stays on Today, read only, until
// the next collection opens the next one, as Tim chose on 11 December
// 2026. "" when there is none yet.
func Shown(st *store.Store) (string, error) {
	ids, err := st.Briefs()
	if err != nil || len(ids) == 0 {
		return "", err
	}
	return ids[len(ids)-1], nil
}

// Current is the ID of the brief the work is on: the newest that has not
// started going out, "" when there is none.
func Current(st *store.Store) (string, error) {
	ids, err := st.Briefs()
	if err != nil {
		return "", err
	}
	for i := len(ids) - 1; i >= 0; i-- {
		b, err := st.Brief(ids[i])
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !b.Out() {
			return b.ID, nil
		}
		break
	}
	return "", nil
}

// Copied is the ID of every brief whose email was copied for Substack
// and that is not marked sent, newest first: the newest, and those its
// day left behind since the last brief that went out, see store.Brief.Over.
func Copied(st *store.Store) ([]string, error) {
	ids, err := st.Briefs()
	if err != nil {
		return nil, err
	}
	var copied []string
	for i := len(ids) - 1; i >= 0; i-- {
		b, err := st.Brief(ids[i])
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return copied, err
		}
		if b.Out() {
			break
		}
		if b.Step == store.StepEmailCopied {
			copied = append(copied, b.ID)
		}
	}
	return copied, nil
}

// briefsBefore reads the briefs before id, newest first: at most n, and
// only those that went out when sent says so.
func briefsBefore(st *store.Store, id string, n int, sent bool) ([]store.Brief, error) {
	ids, err := st.Briefs()
	if err != nil {
		return nil, err
	}
	var out []store.Brief
	for i := len(ids) - 1; i >= 0 && len(out) < n; i-- {
		if ids[i] == id {
			continue
		}
		b, err := st.Brief(ids[i])
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !sent || b.Out() {
			out = append(out, b)
		}
	}
	return out, nil
}

// Run does the work on the current brief, telling told how far it came,
// from the goroutine that runs it.
func (e *Editor) Run(ctx context.Context, told func(Progress)) (Result, error) {
	tell := func(p Progress) {
		if told != nil {
			told(p)
		}
	}
	id, err := e.current(ctx)
	if err != nil || id == "" {
		return e.ended(ctx, Result{}, err)
	}
	r := Result{Brief: id}
	set := e.settings()

	tell(Progress{Stage: StageGroup})
	at, step := trace.Start(ctx, "group")
	seen, err := e.group(at, id, &r)
	step.End(err)
	if err != nil {
		return e.ended(ctx, r, err)
	}
	if e.Grouped != nil {
		_, step = trace.Start(ctx, "take in the bookmarked")
		e.Grouped(id)
		step.End(nil)
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return r, err
	}
	r.Stories = len(b.Stories)
	if e.Model == nil {
		r.NoModel = true
		return r, nil
	}
	at, step = trace.Start(ctx, "judge")
	err = e.judge(at, id, set, seen, &r, tell)
	step.End(err)
	if err != nil {
		return e.ended(ctx, r, err)
	}
	at, step = trace.Start(ctx, "draft")
	err = e.draft(at, id, set, &r, tell)
	step.End(err)
	if err != nil {
		return e.ended(ctx, r, err)
	}
	at, step = trace.Start(ctx, "mark what can wait")
	err = e.waits(at, id, &r)
	step.End(err)
	if err != nil {
		return e.ended(ctx, r, err)
	}
	return r, nil
}

// current is Current once no send is under way: a brief being sent says
// it is on its way, and is the one to work on again when the send fails.
func (e *Editor) current(ctx context.Context) (string, error) {
	id, err := Shown(e.Store)
	if err != nil {
		return "", err
	}
	if err := store.AfterSend(ctx, func() error { return e.Store.Free(id) }); err != nil {
		return "", err
	}
	return Current(e.Store)
}

// update is store.UpdateOpen for the editor's own work, which waits for a
// send of the brief to have its answer rather than ending on it, see
// store.AfterSend.
func (e *Editor) update(ctx context.Context, id string, fn func(b *store.Brief) error) error {
	return store.AfterSend(ctx, func() error { return e.Store.UpdateOpen(id, fn) })
}

// work is update through store.UpdateWork, for what the drafting of a
// story writes.
func (e *Editor) work(ctx context.Context, id, story string, fn func(b *store.Brief) error) error {
	return store.AfterSend(ctx, func() error { return e.Store.UpdateWork(id, story, fn) })
}

// ended is the run that ended with err, which is no failure when it was
// stopped.
func (e *Editor) ended(ctx context.Context, r Result, err error) (Result, error) {
	if ctx.Err() != nil {
		r.Stopped = true
		return r, nil
	}
	// The brief went out while the work ran: what went out stays as it
	// was, and the next collection opens the next brief.
	if errors.Is(err, store.ErrOut) {
		return r, nil
	}
	return r, err
}

// group puts every item in no story into one, by the ties between
// items, joins the stories a tie reaches, see Plan, and groups again those
// that are the app's alone, see planAgain. With no item in
// no story there is nothing to group, since the same items group the
// same, so a take-in that drafts holds nothing up. The plan is worked
// out before the brief is held, so a key pressed on Today meanwhile
// waits on none of it, and again under the hold only when the brief
// changed in between.
func (e *Editor) group(ctx context.Context, id string, r *Result) (groupWork, error) {
	if err := ctx.Err(); err != nil {
		return groupWork{}, err
	}
	seen, err := e.Store.Brief(id)
	if err != nil {
		return groupWork{}, err
	}
	if !hasLoose(&seen) {
		return groupWork{}, nil
	}
	named, err := e.Store.Decisions().Named(id)
	if err != nil {
		return groupWork{}, err
	}
	before, err := earlierNews(e.Store, &seen)
	if err != nil {
		return groupWork{}, err
	}
	var m meanings
	if e.Embed != nil {
		got, err := meaningsOf(ctx, e.Store, &seen, before, e.Embed, e.Embedder)
		switch {
		case ctx.Err() != nil:
			return groupWork{}, ctx.Err()
		case err != nil:
			r.NoMeaning = err.Error()
		default:
			m = got
			r.Near, r.Pairs = nearCounts(&seen, m.event)
			r.PointsKept, r.PointsUnkept = m.kept, m.unkept
		}
	}
	aside := setAside(&seen, m)
	acts, err := e.Store.Decisions().All()
	if err != nil {
		return groupWork{}, err
	}
	open := opened(&seen, m.event, store.WorkedOn(acts))
	said, err := e.settle(ctx, &seen, before, m.event, aside, open, named)
	if ctx.Err() != nil {
		return groupWork{}, ctx.Err()
	}
	if err != nil {
		r.NoSame = err.Error()
	}
	if said == nil {
		open = nil
	}
	g := plannedApart(&seen, named, m.event, aside, said, open)
	back := retold(&seen, before, m.event, said)
	// The marks are asked about before the brief is held, of the stories as grouping
	// leaves them.
	was := shape(&seen)
	_, _ = groupInto(&seen, g, aside, named)
	yes, err := e.agreed(ctx, &seen, before, back, named)
	if ctx.Err() != nil {
		return groupWork{}, ctx.Err()
	}
	if err != nil {
		r.NoSame = err.Error()
	}
	err = e.update(ctx, id, func(b *store.Brief) error {
		if shape(b) != was {
			aside = setAside(b, m)
			g = plannedApart(b, named, m.event, aside, said, stillOpen(b, m.event, open))
			back = retold(b, before, m.event, said)
			yes = yes.both(back)
		}
		r.Moved = g.Moved
		r.Joins, r.Aside = groupInto(b, g, aside, named)
		// Last, once the stories are whole.
		r.Again = markAgain(b, before, yes, named, len(m.event) > 0)
		return nil
	})
	return groupWork{points: m.event, before: before, back: back}, err
}

// groupInto puts g into b, and each item of aside still in no story in one of its own. It
// says which stories it joined and how many items it set aside.
func groupInto(b *store.Brief, g Grouping, aside, named map[string]bool) (joins []Joined, apart int) {
	takeOut(b, g.Moved)
	Apply(b, g.Joinings)
	for _, j := range g.Joins {
		if Join(b, j.Into, j.Story, named) {
			joins = append(joins, j)
		}
	}
	// After the stories grouping made, so FreeID sees their IDs: an
	// item set aside with the link of an item about crypto would take
	// the ID of that item's story, and the item with it.
	return joins, putAside(b, aside)
}

// settle has the pairs of posts in doubt settled that no story of b surely holds
// together: a new post beside any other, two of two stories, which grouping may
// join, and two of one of open, which is grouped again, see opened. A post beside
// one the stories of before told is settled with them, see toldPairs. It gives nil when
// nothing could be settled, and then no story is grouped again: without what was
// settled, the ties that made a wrong story would make it once more.
func (e *Editor) settle(ctx context.Context, b *store.Brief, before []earlier, points map[string][]float32, aside map[string]bool, open map[string][]string, named map[string]bool) (map[[2]string]bool, error) {
	if e.Same == nil {
		return nil, nil
	}
	story, out, passed := map[string]string{}, map[string]bool{}, map[string]bool{}
	for id := range aside {
		out[id] = true
	}
	for i := range b.Stories {
		s := &b.Stories[i]
		for _, id := range s.Items {
			story[id] = s.ID
			out[id] = out[id] || s.Aside
			passed[id] = !markable(b, s, named)
		}
	}
	items := b.Items
	keyed := keyTies(items)
	pairs := doubted(items, meantFor(b, points), func(i, j int) bool {
		a, c := items[i].ID, items[j].ID
		return !keyed[i][j] && !out[a] && !out[c] && (story[a] == "" || story[a] != story[c] || open[story[a]] != nil)
	})
	pairs = append(pairs, toldPairs(b, before, points, func(id string) bool { return !out[id] && !passed[id] })...)
	said, err := e.Same(ctx, b.ID, pairs)
	if said == nil && err == nil {
		said = map[[2]string]bool{}
	}
	return said, err
}

// groupWork is what grouping worked out that the judge needs once it finds
// a story's lead: the points of the items, and the news of the briefs
// before. All empty when there was nothing to group.
type groupWork struct {
	points map[string][]float32
	before []earlier
	back   lookBack
}

// plannedApart is Plan over b without the items set aside, now or before:
// they tie to nothing and nothing ties to them. said is the pairs of posts in
// doubt that are settled, see settle, and the stories of open are grouped again,
// see planAgain.
func plannedApart(b *store.Brief, named map[string]bool, points map[string][]float32, aside map[string]bool, said map[[2]string]bool, open map[string][]string) Grouping {
	out := map[string]bool{}
	for id := range aside {
		out[id] = true
	}
	for _, s := range b.Stories {
		if s.Aside {
			for _, id := range s.Items {
				out[id] = true
			}
		}
	}
	v := *b
	v.Stories = slices.Clone(b.Stories)
	if len(out) > 0 {
		v.Items = slices.DeleteFunc(slices.Clone(b.Items), func(it store.Item) bool { return out[it.ID] })
	}
	g := planAgain(&v, named, withSettled(v.Items, meantFor(&v, points), said), open)
	v.Items = b.Items
	takeOut(&v, g.Moved)
	g.Joinings = besideOf(&v, g.Joinings, points)
	return g
}

// putAside makes each item of aside still in no story a story of its
// own, set aside, and says how many it made.
func putAside(b *store.Brief, aside map[string]bool) int {
	if len(aside) == 0 {
		return 0
	}
	in := map[string]bool{}
	for _, s := range b.Stories {
		for _, id := range s.Items {
			in[id] = true
		}
	}
	n := 0
	for _, it := range b.Items {
		if aside[it.ID] && !in[it.ID] {
			b.Stories = append(b.Stories, store.Story{ID: FreeID(b, it), Items: []string{it.ID}, Headline: Headline(it), Aside: true})
			n++
		}
	}
	return n
}

// hasLoose says whether b has an item in no story.
func hasLoose(b *store.Brief) bool {
	in := map[string]bool{}
	for _, s := range b.Stories {
		for _, id := range s.Items {
			in[id] = true
		}
	}
	return slices.ContainsFunc(b.Items, func(it store.Item) bool { return !in[it.ID] })
}

// shape is what Plan reads of b besides the items' words: which items
// there are, which story holds them and is told from how many, which are the
// app's alone, and which stories are kept apart.
func shape(b *store.Brief) string {
	var w strings.Builder
	for _, it := range b.Items {
		w.WriteString(it.ID)
		w.WriteByte(',')
	}
	for _, s := range b.Stories {
		fmt.Fprintf(&w, "|%s:%s:%s:%t:%t:%d", s.ID, strings.Join(s.Items, ","), strings.Join(slices.Concat(s.Apart, s.Parted), ","), b.Touched(s.ID), appsAlone(s), len(s.Told()))
	}
	return w.String()
}

// judge judges every story whose judgement is not of what it is now.
func (e *Editor) judge(ctx context.Context, id string, set settings, seen groupWork, r *Result, told func(Progress)) error {
	b, err := e.Store.Brief(id)
	if err != nil {
		return err
	}
	named, err := e.Store.Decisions().Named(id)
	if err != nil {
		return err
	}
	items := map[string]store.Item{}
	for _, it := range b.Items {
		items[it.ID] = it
	}
	var todo []store.Story
	lead := map[string]bool{}
	for _, s := range b.Stories {
		// A story of Tim's own has no items to judge: he chose it. A
		// story set aside, or of changes to code alone, is not judged
		// until he takes it up.
		if !s.Own() && !((s.Aside || Code(s, items)) && !takenUp(s)) && s.Judged != Judged(s, set.brief) {
			if lead[s.ID] = leads(&b, s, items, named); lead[s.ID] {
				s.Beside = nil
			}
			todo = append(todo, s)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	if todo, err = e.byNumbers(ctx, id, todo, items, set.brief, r); err != nil || len(todo) == 0 {
		return err
	}
	read, err := e.judging(id, b, set.brief, items)
	if err != nil {
		return err
	}
	wires := map[int64]bool{}
	e.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			wires[s.ID] = s.State == store.Wire
		}
	})
	told(Progress{Stage: StageJudge, Total: len(todo), Stories: ids(todo)})
	// A story the judge gives an event of another is judged after the
	// rest, so todo grows. What each verdict makes of the brief is written
	// in the order of todo, see SideBySide.
	since := read.today
	err = SideBySide(ctx, e.slots(), func(i int) (func(context.Context) verdict, bool) {
		if i >= len(todo) {
			return nil, false
		}
		s := todo[i]
		return func(ctx context.Context) (v verdict) {
			ctx, one := trace.Start(ctx, "judge a story", trace.Word("story", s.ID), trace.Yes("lead", lead[s.ID]))
			defer one.EndWith(&v.err)
			if lead[s.ID] {
				v.read = leadIDs(s, items)
			}
			ask, parse := read.ask(s, v.read)
			v.lead, v.err = askFor(ctx, e.Model, ask, parse, tries)
			v.Judgement = v.lead.Judgement
			return v
		}, true
	}, func(i int, v verdict) error {
		// The time since the verdict before, so two asked at once are not
		// counted twice.
		now := e.Store.Now()
		took := now.Sub(since).Milliseconds()
		since = now
		if lead[todo[i].ID] {
			r.Led++
			r.LedMS += took
		} else {
			r.JudgedMS += took
		}
		switch {
		case errors.Is(v.err, ErrNoFit):
			r.Unfit++
		case v.err != nil:
			return v.err
		default:
			parted, err := e.judged(ctx, id, todo[i], set, v.Judgement, v.lead, v.read, items, wires, seen, named, r)
			if err != nil {
				return err
			}
			todo = append(todo, parted...)
			r.Judged++
		}
		told(Progress{Stage: StageJudge, Done: i + 1, Total: len(todo), Stories: ids(todo[i+1:])})
		return nil
	})
	if err != nil {
		return err
	}
	if r.Led == 0 || seen.before == nil {
		return nil
	}
	// The news of a recent brief is told again by what a story tells,
	// which is known only now. A run stopped before this leaves it to the
	// next Collect's grouping.
	now, err := e.Store.Brief(id)
	if err != nil {
		return err
	}
	yes, err := e.agreed(ctx, &now, seen.before, seen.back, named)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		r.NoSame = err.Error()
	}
	return e.update(ctx, id, func(b *store.Brief) error {
		r.Again = markAgain(b, seen.before, yes, named, len(seen.points) > 0)
		return nil
	})
}

// judging is what the judge reads beside a story: the editorial brief,
// Tim's decisions, Ethereum's share of each part of the industry, the day,
// the items and the names of their sources.
type judging struct {
	brief, decisions string
	shares           []store.Share
	today            time.Time
	items            map[string]store.Item
	names            map[int64]Source
}

// judging gathers it for the stories of b, the brief id.
func (e *Editor) judging(id string, b store.Brief, brief string, items map[string]store.Item) (judging, error) {
	recent, err := briefsBefore(e.Store, id, decisionBriefs, false)
	if err != nil {
		return judging{}, err
	}
	log, err := e.Store.Decisions().All()
	if err != nil {
		return judging{}, err
	}
	briefs := append([]store.Brief{b}, recent...)
	return judging{
		brief: brief, decisions: Decisions(briefs, AppsPicks(briefs, log)), shares: b.Shares,
		today: e.Store.Now(), items: items, names: e.sourceNames(),
	}, nil
}

// ask is the question that judges s, and what reads its answer. With read,
// the items leadIDs gives, it is asked for its lead first, see LeadAsk.
func (j judging) ask(s store.Story, read []string) (Ask, func(string) (Lead, error)) {
	if read == nil {
		return JudgeAsk(s, j.brief, j.decisions, j.shares, j.today, j.items, j.names), func(text string) (Lead, error) {
			v, err := ParseJudgement(text)
			return Lead{Judgement: v}, err
		}
	}
	picked := slices.Index(read, pickedIn(s, j.items))
	return fit(LeadAsk(s, j.brief, j.decisions, j.shares, j.today, j.items, j.names, picked)), func(text string) (Lead, error) {
		return ParseLead(text, len(read))
	}
}

// ToJudge is the question the judge is asked of a story of the brief id as
// it is first judged, and what reads its answer, for the test of the
// prompts, see internal/prompts, which writes nothing.
func (e *Editor) ToJudge(id, story string) (Ask, func(string) (Standing, error), error) {
	b, err := e.Store.Brief(id)
	if err != nil {
		return Ask{}, nil, err
	}
	i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == story })
	if i < 0 {
		return Ask{}, nil, fmt.Errorf("%s: the brief has no such story", story)
	}
	items := Items(&b)
	j, err := e.judging(id, b, e.settings().brief, items)
	if err != nil {
		return Ask{}, nil, err
	}
	s := b.Stories[i]
	s.Beside = nil
	read := leadIDs(s, items)
	if len(read) < leadItems {
		read = nil
	}
	ask, parse := j.ask(s, read)
	return ask, func(text string) (Standing, error) {
		l, err := parse(text)
		if err != nil {
			return Standing{}, err
		}
		as := s
		out := settle(&as, l.Judgement, l, read, items, nil)
		as.Score, as.Elsewhere = max(l.Score, proposedScore), out
		return Standing{Judgement: l.Judgement, Elsewhere: out, Hack: forward(as, items)}, nil
	}, nil
}

// Standing is what decides where a story stands on Today once the judge has
// answered.
type Standing struct {
	Judgement
	// Elsewhere says it is not news of Ethereum, see the function Elsewhere,
	// and Hack that it is a hack put before other news once it is scored
	// high enough to be proposed, see forward.
	Elsewhere, Hack bool
}

// settle makes s tell the lead l where it was asked for one, read not nil,
// and says whether the judgement j puts it elsewhere.
func settle(s *store.Story, j Judgement, l Lead, read []string, items map[string]store.Item, points map[string][]float32) bool {
	if read != nil {
		tell(s, l, read, items, points)
	}
	return Elsewhere(j.Chain, j.Subject, *s, items)
}

// verdict is what the judge said of one story, or why it said nothing: its
// judgement, and for a story of many items its lead and the items the judge
// read for it.
type verdict struct {
	Judgement
	lead Lead
	read []string
	err  error
}

// slots is how many asks go to the model at once, one when nobody says.
func (e *Editor) slots() int {
	if e.Slots == nil {
		return 1
	}
	return e.Slots()
}

// judged writes what the judge said of s, j, on the story, and for a
// story of many items its lead l, whose places are among read, see tell.
// It gives the stories made of its further events, for the judge to read,
// see part. s is the story as the judge read it: one that changed since is
// left to the next run, and so is one asked for its lead that somebody
// acted on since, whose event is theirs now, see leads. The words of
// items are compared before the brief is held, so a key pressed on Today
// meanwhile waits on none of it.
func (e *Editor) judged(ctx context.Context, id string, s store.Story, set settings, j Judgement, l Lead, read []string, items map[string]store.Item, wires map[int64]bool, seen groupWork, named map[string]bool, r *Result) ([]store.Story, error) {
	out := settle(&s, j, l, read, items, seen.points)
	unlisted := out && Unlisted(j.Chain, s, items, wires)
	var share *store.Share
	fp := Judged(s, set.brief)
	var parted []store.Story
	further, err := e.further(id, s, l, read, seen.points)
	if err != nil {
		return nil, err
	}
	err = e.update(ctx, id, func(b *store.Brief) error {
		k := slices.IndexFunc(b.Stories, func(st store.Story) bool { return st.ID == s.ID })
		if k < 0 || Judged(b.Stories[k], set.brief) != fp || read != nil && !leads(b, b.Stories[k], items, named) {
			return nil
		}
		// A hack is news of what was hacked, whatever part it is of.
		if !out && !Hack(s, items) {
			share = ShareIn(j.Subject, b.Shares)
		}
		st := &b.Stories[k]
		st.Section, st.Score, st.Share = j.Section, j.Score, share
		st.Reach, st.NoEvent = j.Reach, j.Reach > 0 && !j.Event
		// A story Today showed after it was judged, or one Tim acted on,
		// is never gone from it when it is judged again.
		was := (st.Judged != "" && !st.Unlisted) || b.Touched(st.ID)
		st.Elsewhere, st.Unlisted = out, unlisted && !was
		if st.Unlisted {
			r.Unlisted++
		}
		// Judged, it is a story like any other: grouped, in Rejected by
		// its score, weak only by it.
		st.Aside = false
		if read != nil {
			st.Beside, st.Headline = s.Beside, s.Headline
			for _, ids := range further {
				if fresh := part(b, s.ID, ids); fresh != "" {
					parted = append(parted, b.Stories[len(b.Stories)-1])
					r.Parted = append(r.Parted, Joined{Story: fresh, Into: s.ID})
				}
			}
			st = &b.Stories[k]
			if len(st.Beside) > 0 {
				r.Mixed++
			}
		}
		st.Judged = Judged(*st, set.brief)
		return nil
	})
	if out {
		r.Elsewhere++
	}
	return parted, err
}

// further is the items of each further event of l, the lead of the story
// s, whose places are among read, that gets a story of its own: one that
// scores as well as what the judge proposes, and that no other story of
// the brief id tells already, by the ties news of a recent brief is told
// by, see tellNewsOf, so an event never stands on Today twice.
func (e *Editor) further(id string, s store.Story, l Lead, read []string, points map[string][]float32) ([][]string, error) {
	var out [][]string
	if !slices.ContainsFunc(l.Others, func(o Event) bool { return o.Score >= proposedScore }) {
		return nil, nil
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return nil, err
	}
	items := Items(&b)
	var told []store.Item
	for i := range b.Stories {
		if o := &b.Stories[i]; o.ID != s.ID {
			for _, id := range o.Told() {
				if it, ok := items[id]; ok {
					told = append(told, it)
				}
			}
		}
	}
	for _, o := range l.Others {
		if o.Score < proposedScore {
			continue
		}
		var ids []string
		var its []store.Item
		for _, at := range o.Items {
			if it, ok := items[read[at]]; ok {
				ids, its = append(ids, it.ID), append(its, it)
			}
		}
		if len(its) == 0 || sameNewsAs(its, told, points) {
			continue
		}
		out, told = append(out, ids), append(told, its...)
	}
	return out, nil
}

// sourceNames is every source by its address, as the model reads where an
// item came from. Never by the name Tim typed over it, since what he
// calls a source is his own and is not what the judge weighs.
func (e *Editor) sourceNames() map[int64]Source {
	names := map[int64]Source{}
	e.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			names[s.ID] = Source{Name: s.Address}
		}
	})
	return names
}
