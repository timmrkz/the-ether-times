package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/spf13/afero"
)

// BriefsDir is the folder of the briefs in the app's folder, one folder
// for each brief, named by its ID.
const BriefsDir = "briefs"

// BriefFile is the file in a brief's folder that holds the brief with
// everything it is made of.
const BriefFile = "brief.json"

// Item is one thing a collection found: a post, a cast, a forum topic, a
// release, an issue, an article, or a number that stands out in a
// series, a finding. Batch 1 fills them in.
type Item struct {
	ID     string `json:"id"`
	Source int64  `json:"source"`
	Author string `json:"author,omitempty"`
	// Name is the author's own name for their account, as the source
	// gave it, "Lido" for @LidoFinance, empty when it gave none.
	Name  string    `json:"name,omitempty"`
	At    time.Time `json:"at"`
	URL   string    `json:"url"`
	Title string    `json:"title,omitempty"`
	// Text is what it says, in the lines it was written in, see sources.Lines,
	// and on one line for an item read before 2 January 2027. Flat is it for
	// what compares words or asks a model.
	Text string `json:"text,omitempty"`
	// Uncut is all it says, where Text is its start, never written here: it is kept
	// with the brief's texts, see TextsFile, and nothing else reads it.
	Uncut string `json:"-"`
	// Raw is the HTML or the Markdown Uncut was made of, empty where the source
	// gave plain words, never written here either.
	Raw   string   `json:"-"`
	Links []string `json:"links,omitempty"`
	// Linked is what some of Links lead to, as far as the collection
	// read it: what the source sent beside a link, or what the kind that
	// knows its site read behind it. Other people's words, kept as long
	// as Text, see docs/decisions/2026-12-11-what-a-link-leads-to.md.
	Linked []Linked `json:"linked,omitempty"`
	// Later is the links among Links the collection left over, past the
	// most it follows, which the next one reads first, see
	// collect.FollowMost. Empty once each was read or could not be.
	Later []string `json:"later,omitempty"`
	// Continues is the address of the post this one carries on: an X
	// post its author wrote as a reply to their own earlier post, the way
	// a thread is written, or the post Tim bookmarked a reply to, see
	// Answered. Empty for every other item. Grouping puts the
	// two in one story, so a thread's later posts, often the one with the
	// link, are judged with its first, as Tim asked on 16 December 2026.
	Continues string `json:"continues,omitempty"`
	// Kind is post, cast, topic, release, merged, a pull request merged
	// on GitHub, issue, article, finding or event, something that
	// happened on chain, like a hack.
	Kind string `json:"kind"`
	// Series is the series a finding was found in, up to the day it is
	// about, nil for every other item. The judge reads it, so it can tell
	// a turn in the history from the drift of a number that moves daily,
	// see docs/decisions/2026-12-12-stories-told-by-numbers.md.
	Series *Series `json:"series,omitempty"`
	// Given are the small facts it tells that the app read whole, off a dashboard or a
	// list, a finding's own first. Empty for what anybody wrote in words, and for an
	// item read before 30 December 2026.
	Given []Given `json:"given,omitempty"`
	// Place is what a finding is about on its site: the kind of place
	// it was found in, a protocol's fees or a list of layer 2s, then a
	// slash and the place's subject, and for a list another slash and the
	// row, "protocol-fees/aave-v3". Empty for every other item. Findings
	// are grouped by it, not by their page, which many places share, and
	// the walk learns from its kind which kinds of place give stories Tim
	// keeps, see PlaceCounts and internal/sources/data.
	Place string `json:"place,omitempty"`
	// About is what a chart's finding is about by its name on the site,
	// "ZKsync Era", where Place has it by the site's own ID, zksync_era on
	// growthepie and zksync2 on ETHBEAT, so the numbers two sites have of
	// one chain are known as one chain's, see stories.chainKeys. Empty for
	// a list's finding, whose Place ends in the name, for every other item,
	// and for one read before 28 December 2026.
	About string `json:"about,omitempty"`
	// Stands is how strongly a finding stands out, worked out by the
	// reader that found it from its numbers alone, and Section the
	// section of the brief it belongs in, a key of stories.Sections.
	// Both are empty for every other item. A data story, its items all
	// findings, is scored by them, not by the language model, as Tim chose on 16
	// December 2026, see
	// docs/decisions/2026-12-16-numbers-scored-by-their-history.md.
	Stands  float64 `json:"stands,omitempty"`
	Section string  `json:"section,omitempty"`
	// Quiet says a finding is of less going on, a number that went down, or
	// of an older version of an app. It is true, and stands low among the
	// data stories, and the app never queues it by itself, as Tim asked on
	// 26 December 2026.
	Quiet bool `json:"quiet,omitempty"`
	// Measure is what a finding that tells a move moved in, MeasureShare
	// or MeasureWeek, and Moved how far, as a share, 0.05 for five points
	// or 5 %. Both are empty for a finding that tells something else, a
	// record or a new leader, and for every other item. Bars reads them.
	Measure string  `json:"measure,omitempty"`
	Moved   float64 `json:"moved,omitempty"`
	// Code says the item is a change to code: a pull request merged or an
	// issue opened in a repository read whole, set until 21 December 2026.
	// A list Tim named on its own, a repository's pull requests or its
	// issues alone like EIPs or the calls' agendas, is news, and so is a
	// release. Changes to code group only with each other, and a story of
	// them alone is not judged until Tim takes it up, see
	// docs/decisions/2026-12-17-code-changes-kept-apart.md.
	Code bool `json:"code,omitempty"`
	// Fixed says Tim gave the item its URL by hand, see review.FixLink:
	// a collection that reads the item again leaves the URL as he gave it.
	Fixed bool `json:"fixed,omitempty"`
	// Bookmarked says Tim bookmarked the post on X and the app has not
	// taken its story into the brief yet. In a Collect, once grouping
	// put the item in a story, the app takes that story in and the mark
	// goes, so each bookmark counts once: a story he then takes out stays
	// out. See review.TakeBookmarked.
	Bookmarked bool `json:"bookmarked,omitempty"`
	// ByBookmark says Bookmarked was there and went, and stays with the
	// item, so its story still shows on Today where it came from, see
	// review.Row.Kind.
	ByBookmark bool `json:"by_bookmark,omitempty"`
	// Answered says a post Tim bookmarked on X answers this one, which the
	// collection read for it, so the story has what the reply is about, as he
	// asked on 29 December 2026. It leads the story, as a bookmarked post
	// does, and is no bookmark of his.
	Answered bool `json:"answered,omitempty"`
}

// Flat is the text of the item with a space for the end of each line, as the app
// kept it before it kept the lines: what grouping, the judge, research and the
// drafts go by was measured on it, and a short line needs the marks of
// Linked.Laid to be read by itself, which a post has not. Two texts that the app
// put into one, parted by an empty line, which no source gives, stay apart by the
// end of a line.
func (it Item) Flat() string {
	if !strings.Contains(it.Text, "\n") {
		return it.Text
	}
	texts := strings.Split(it.Text, "\n\n")
	for i, t := range texts {
		texts[i] = strings.ReplaceAll(t, "\n", " ")
	}
	return strings.Join(texts, "\n")
}

// Series is a number a source gives day by day: Values, one a day from
// the day First, in Unit, usd or count. A day the source left out has
// the value of the day before it. A series of Step has a value every
// Step instead, an exchange's hourly closes, and a step left out the
// value of the one before.
type Series struct {
	Unit   string        `json:"unit"`
	First  time.Time     `json:"first"`
	Step   time.Duration `json:"step,omitempty"`
	Values []float64     `json:"values"`
	// Whole says the source has no values older than First that it
	// keeps: an exchange's history is read a little at each collection,
	// the newest first, so a long first read never holds one up, and is
	// whole once read back to its start. A series without it, as one a
	// build from before it was written, is read back once more to know.
	Whole bool `json:"whole,omitempty"`
	// Highest and Lowest are the highest and the lowest value the number ever
	// had up to the last of Values, in all the days read, of which Values is
	// the last year. Only an item's series has them, so what is written of the
	// number can be held to its record, see stories.standing. Both are 0 for
	// one read before 28 December 2026.
	Highest float64 `json:"highest,omitempty"`
	Lowest  float64 `json:"lowest,omitempty"`
}

// Day is the day of the value at i, or its moment for a series of Step.
func (s Series) Day(i int) time.Time {
	if s.Step > 0 {
		return s.First.Add(time.Duration(i) * s.Step)
	}
	return s.First.AddDate(0, 0, i)
}

// The marks of a page's lines, see Linked.Laid. FactMark is none of a page's:
// it is a fact research kept of one, which says all of it by itself.
const (
	HeadMark    = "# "
	EntryMark   = "- "
	NumberMark  = "* "
	FactMark    = "= "
	ColumnsMark = "|| "
	LooseMark   = "|- "
	RowMark     = "| "
	CellMark    = " | "
)

// Heading is the heading a line of Linked.Laid is and how many stand over it
// and itself, or 0 for a line that is none.
func Heading(line string) (depth int, text string) {
	text = strings.TrimLeft(line, "#")
	depth = len(line) - len(text)
	if depth == 0 || text != "" && !strings.HasPrefix(text, " ") {
		return 0, ""
	}
	return depth, strings.TrimSpace(text)
}

// Unmarked is a line of Linked.Laid without the mark it starts with.
func Unmarked(line string) string {
	if depth, text := Heading(line); depth > 0 {
		return text
	}
	for _, m := range []string{EntryMark, NumberMark, FactMark, ColumnsMark, LooseMark, RowMark} {
		if s, ok := strings.CutPrefix(line, m); ok {
			return s
		}
	}
	return line
}

// Tabled says a line of Linked.Laid is of a table.
func Tabled(line string) bool {
	return strings.HasPrefix(line, ColumnsMark) || strings.HasPrefix(line, LooseMark) || strings.HasPrefix(line, RowMark)
}

// Prose is text laid out in lines as it reads with no marks: its headings,
// paragraphs and entries, without the rows of its tables, which say nothing
// once the names of their columns are cut off.
func Prose(text string) string {
	var b strings.Builder
	for l := range strings.Lines(text) {
		if l = strings.TrimSuffix(l, "\n"); !Tabled(l) {
			b.WriteString(Unmarked(l) + "\n")
		}
	}
	return strings.TrimSpace(b.String())
}

// Linked is what one link of an item leads to: the link, as it stands in
// Item.Links, the page's title, and the text that says what it is.
type Linked struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	// Laid is Text with each paragraph, entry of a list and row of a table
	// on a line of its own, for research to point at, never written, and
	// empty where the reader does not give it. A heading starts with
	// HeadMark, or as many # as headings stand over what follows, itself
	// among them, as Markdown has them, and # alone ends them all. An entry
	// starts with EntryMark, a number with its name with NumberMark, and a
	// row with RowMark, its cells CellMark apart. A row that starts with
	// ColumnsMark names the columns of those under it, which have as many
	// cells, and one with LooseMark has numbers the page does not name. Of a
	// page not read for research, page.Reader.Article and Cites, it is Text in
	// its lines with no marks, which research would not know a heading by.
	Laid string `json:"-"`
	// Whole is the page's text further than Text, which is its start, as
	// far as its reader keeps one, laid out as Laid where that is given,
	// never written: research looks through it for the answer to a question,
	// see research.Page.
	Whole string `json:"-"`
	// Uncut is all of the page's text, in its lines, as Laid where its reader gives
	// that, never written here: it is kept with the brief's texts, see TextsFile, and
	// nothing else reads it.
	Uncut string `json:"-"`
	// Raw is the HTML or the Markdown Uncut was made of, where it was no whole web
	// page, never written here either.
	Raw string `json:"-"`
	// Followed says the kind that knows the link's site read it, rather
	// than the item's source saying it beside the link, so a later item
	// with the same link takes it and the link is not read again.
	Followed bool `json:"followed,omitempty"`
	// Links is what the page links to, for research to follow, never
	// written: a brief keeps what a page says, not where it leads, but
	// for the accounts it links to, Profiles.
	Links []string `json:"-"`
	// Said is what the page says around each of Links, the words before it
	// and its own, never written either. Nil where its reader has none.
	Said []string `json:"-"`
	// Paywall says the page itself says it is not free to read, so its
	// text may be the teaser before the wall, never written: only research
	// asks, as it reads the page.
	Paywall bool `json:"-"`
	// Published is when the page says it came out, zero where it does not
	// say, never written: only research asks, for the day old news happened.
	Published time.Time `json:"-"`
	// Profiles is the accounts on X and Farcaster the page links to, or
	// that its source gives it, kept so Tags can suggest them, see
	// Profiles.
	Profiles []string `json:"profiles,omitempty"`
	// Given are the small facts in Text that the app was given whole, see the type,
	// never written: research keeps them with the facts it takes.
	Given []Given `json:"-"`
}

// LinkedTo is what the item's link leads to, and whether it has it.
func (it Item) LinkedTo(link string) (Linked, bool) {
	for _, l := range it.Linked {
		if l.URL == link {
			return l, true
		}
	}
	return Linked{}, false
}

// Draft is one wording of a story's headline and blurb.
type Draft struct {
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
	// Round is the drafting it came from, from 0, one more for each
	// Redraft, and Asked what Tim asked of that round, empty for the
	// first.
	Round int    `json:"round,omitempty"`
	Asked string `json:"asked,omitempty"`
	// Kept is the draft under Tim's own card, carried into a redraft's
	// round from the round he typed into, so his card keeps its place.
	// The model did not write it again.
	Kept bool `json:"kept,omitempty"`
	// Unread are the links of Tim's note that the round was asked with
	// and that could not be read for it, each with why, one a line, as
	// the story's pane says them. Kept on every draft of the round, as
	// Asked is, and text, so a draft is still compared with ==.
	Unread string `json:"unread,omitempty"`
	// Angle is the way the model told the story in it, a key of
	// stories.Angles, empty for a draft from before angles, 14 December
	// 2026. Nothing shows it: it is kept so which way of telling Tim
	// picks can be measured from his briefs.
	Angle string `json:"angle,omitempty"`
	// Unstated are the numbers of the model's draft that none of the
	// sources it was written from states, as it writes them, one a
	// line, which its card marks so Tim takes the rest and leaves them,
	// as he asked on 20 December 2026, and its sentences the sources say
	// otherwise, whole, see stories.Editor's fact check. On his own
	// wording, the numbers a polish of it states and his words before did
	// not, and his own sentences the sources say otherwise, as he asked
	// on 23 December 2026. Text, as Unread is.
	Unstated string `json:"unstated,omitempty"`
	// Mended are the model's sentences the fact check put right or took
	// out, as they were first written, one a line, see stories.Editor's
	// fact check. Nothing shows it: a report holds it, so whether they
	// were wrong can be read. Text, as Unread is.
	Mended string `json:"mended,omitempty"`
	// Checked is how many sentences of the model's draft the fact check
	// read, its headline one of them, 0 for one it never checked and for
	// every draft from before 26 December 2026. Nothing shows it by
	// itself: it is what the sentences put right are counted out of, see
	// quality.Story.
	Checked int `json:"checked,omitempty"`
	// From is what the card read before the polish this wording is, see
	// stories.Polish, zero for every other: so its card shows what the
	// polish changed, and nothing reads it as words Tim wrote. Typing
	// into the card makes the words his and leaves it empty.
	From Words `json:"from,omitzero"`
}

// Words is a headline and a blurb, and nothing of where they came from.
type Words struct {
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
}

// Edit is Tim's wording on a card other than the one in hand, see
// Story.Edits.
type Edit struct {
	Of    int   `json:"of"`
	Draft Draft `json:"draft"`
}

// Hand makes the card of draft at, -1 for wording of Tim's own that
// stands on its own, the card in hand: the wording in hand before goes
// to Edits, and his wording of the card at, if he edited it, comes out
// of Edits into HandEdit. A card he never edited leaves no HandEdit.
// Nothing is lost on the way, so his words on every card stay.
func (s *Story) Hand(at int) {
	if s.HandEdit != nil {
		of := -1
		if s.EditOf != nil {
			of = *s.EditOf
		}
		if of == at {
			return
		}
		s.Edits = append(s.Edits, Edit{Of: of, Draft: *s.HandEdit})
	}
	s.HandEdit, s.EditOf = nil, nil
	for i, e := range s.Edits {
		if e.Of == at {
			d := e.Draft
			s.HandEdit = &d
			if at >= 0 {
				s.EditOf = &at
			}
			s.Edits = slices.Delete(slices.Clone(s.Edits), i, i+1)
			break
		}
	}
	if len(s.Edits) == 0 {
		s.Edits = nil
	}
}

// StandsOn is the draft of Drafts the wording in the brief stands on: the
// one picked, or the one Tim typed his own into, and -1 for wording of
// his that stands on its own.
func (s *Story) StandsOn() int {
	switch {
	case !s.Mine || s.HandEdit == nil:
		return s.Picked
	case s.EditOf != nil:
		return *s.EditOf
	}
	return -1
}

// Edited is every draft of Drafts Tim's wording stands on: the one in
// hand and every other he edited, each once.
func (s *Story) Edited() []int {
	var out []int
	if s.HandEdit != nil && s.EditOf != nil {
		out = append(out, *s.EditOf)
	}
	for _, e := range s.Edits {
		if e.Of >= 0 && !slices.Contains(out, e.Of) {
			out = append(out, e.Of)
		}
	}
	return out
}

// Worded is every wording of Tim's on the story, the card in hand first,
// then every other card he edited.
func (s *Story) Worded() []Draft {
	var out []Draft
	if s.HandEdit != nil {
		out = append(out, *s.HandEdit)
	}
	for _, e := range s.Edits {
		out = append(out, e.Draft)
	}
	return out
}

// On is Tim's wording on the card of draft at, -1 for the one that stands
// on its own, in hand or not, or nil for a card he never edited.
func (s *Story) On(at int) *Draft {
	if s.HandEdit != nil && (s.EditOf == nil && at == -1 || s.EditOf != nil && *s.EditOf == at) {
		return s.HandEdit
	}
	for i := range s.Edits {
		if s.Edits[i].Of == at {
			return &s.Edits[i].Draft
		}
	}
	return nil
}

// MarksOn is the numbers no source states and the sentences the sources
// say otherwise, see Draft's Unstated, that d still says, each once, one a line: its own, which a polish of Tim's
// words made up, then those of the drafts of round, which stay marked on
// words he typed into one, on sentences he dragged in from others and on
// a polish of them, so a number he has not taken out stays marked
// whichever card it came from.
func (s Story) MarksOn(d Draft, round int) string {
	text := d.Headline + "\n" + d.Blurb
	var out []string
	add := func(unstated string) {
		for _, n := range strings.Split(unstated, "\n") {
			if MarkStands(text, n) && !slices.Contains(out, n) {
				out = append(out, n)
			}
		}
	}
	add(d.Unstated)
	for _, o := range s.Drafts {
		if o.Round == round {
			add(o.Unstated)
		}
	}
	return strings.Join(out, "\n")
}

// Story is the items about the same news, with what the model and Tim
// made of it. Batch 2 fills them in.
type Story struct {
	// ID is a hash of the first item's normalised link, so the same news
	// keeps one ID across collections and briefs.
	ID    string   `json:"id"`
	Items []string `json:"items"`
	// Beside is the items of Items that tell other news than the event
	// the story is told by, as the judge found in a story of many items,
	// see stories.LeadAsk. They stay the story's sources on its pane and
	// what grouping ties by, and nothing is written from them, see Told.
	// An item that joins later is told until the judge reads it.
	Beside   []string `json:"beside,omitempty"`
	Headline string   `json:"headline,omitempty"`
	// News is the line of its items that says what happened, as the model
	// pointed at it, which its research and its drafts tell, see
	// stories.Settle. Nothing shows it. Empty before the first of them. NewsOf is
	// the items it was picked from, so one that joins later has it picked again.
	News    string   `json:"news,omitempty"`
	NewsOf  []string `json:"news_of,omitempty"`
	Section string   `json:"section,omitempty"`
	// Score is the judge's, from 1 to 5.
	Score int `json:"score,omitempty"`
	// Reach is how many people the news of a story scored 4 or 5
	// touches, from 1 to 5 as the judge says, 0 when it was not asked,
	// and NoEvent that nothing happened in it, it only talks. Both order
	// the lists, see stories.Better, and nothing shows them.
	Reach   int  `json:"reach,omitempty"`
	NoEvent bool `json:"no_event,omitempty"`
	// Judged says what the judge read, see stories.Judged, so a story is
	// judged again when an item joins it or the brief changes. Empty
	// before its first judgement.
	Judged string `json:"judged,omitempty"`
	// State is what Tim decided, accept or reject, empty while he has
	// not.
	State string `json:"state,omitempty"`
	// Done is Tim's own mark that his work on the story is done, Done on
	// its pane or D. It stays with the story wherever it goes,
	// Queued and Rejected too, and comes back into the brief with it, as
	// he asked on 16 December 2026. In the brief a done story is
	// StateAccept, the word every build reads as done, see keepDone.
	Done bool `json:"done,omitempty"`
	// Began is the step at which Research or Write was last pressed on
	// the story, or the app last began to research it by itself, and
	// Landed the step at which the drafts of that work landed, steps
	// counted up within the brief, see review.Work. A story that began
	// after it last landed is worked on now, and only drafts landing on
	// one move it, under the stories done, see review.Work. They stay with
	// the story wherever it goes.
	Began  int64 `json:"began,omitempty"`
	Landed int64 `json:"landed,omitempty"`
	// Apart is the stories Tim split this one from, or split from it,
	// with S on a source of its pane: grouping never puts them together
	// again, see stories.Plan. A story kept apart counts as touched.
	Apart []string `json:"apart,omitempty"`
	// Parted is the stories the app gave a second event of this one's
	// items to, or that this one came from, see stories.part: grouping
	// never puts them together again, as with Apart, but it is no act of
	// Tim's, so the story does not count as touched.
	Parted []string `json:"parted,omitempty"`
	// Merged is the stories Tim merged into this one by hand, see
	// review.Merge. A story that took another in counts as touched.
	Merged []string `json:"merged,omitempty"`
	// Came is the items a merge by hand brought, so what the app learns of a
	// merge is of posts that stood on either side of it, see internal/memory.
	Came []string `json:"came,omitempty"`
	// Default is what the simulations' votes decided of the story in a
	// build before they were removed, only ever read: Brief.fill turns
	// "picked" into the brief, so a past brief keeps the stories it ran.
	Default string `json:"default,omitempty"`
	// Drafts is every draft the model wrote of the story, round after
	// round, only ever added to, see stories.Draft, but for a story
	// nobody touched that took another in, whose drafts are written
	// afresh from all its items, see stories.Join.
	Drafts []Draft `json:"drafts,omitempty"`
	// Round is the round of drafts the story shows, Picked the draft of
	// Drafts that goes into the brief, and Mine says Tim's own wording,
	// HandEdit, goes in instead. All three are Tim's, see review.
	Round  int  `json:"round,omitempty"`
	Picked int  `json:"picked,omitempty"`
	Mine   bool `json:"mine,omitempty"`
	// HandEdit is the draft as Tim typed it, or a polish of the card he
	// asked for, see Draft's From. The model overwrites it only when he
	// presses Polish, and Z brings it back. EditOf is the draft of Drafts
	// it started from, whose card it takes the place of, nil when it
	// stands on its own.
	HandEdit *Draft `json:"hand_edit,omitempty"`
	EditOf   *int   `json:"edit_of,omitempty"`
	// Edits is Tim's wording on every other card he edited, each on the
	// draft it was typed into, Of, or -1 for wording that stands on its
	// own. HandEdit is the one card in hand, the card he types into or
	// picked, and every card keeps his words until he changes them, as
	// he asked on 21 December 2026: picking or typing into another card
	// never puts one back to the model's words. See Hand.
	Edits []Edit `json:"edits,omitempty"`
	Note  string `json:"note,omitempty"`
	// Main is the item the story's headline links to, chosen by hand,
	// empty for the one brief.Main picks: the post Tim bookmarked, or
	// the original before posts about it.
	Main string `json:"main,omitempty"`
	// Again is the story of a recent brief whose news this one tells
	// again, one that brief ran or Tim rejected in it, nil for news of
	// its own. Grouping writes it, by its ties, see stories.markAgain, and
	// a merge or a split that may bring fresh news takes it away:
	// the app takes no such story in by itself and it stands under the
	// other news in Rejected. Nothing shows it: the judge's marks of
	// news a recent brief ran were wrong every time Tim looked, and he
	// had them taken out on 14 December 2026. Briefs written before keep
	// covered, update, covers and covered_by in their file, and nothing
	// reads them.
	Again *Again `json:"again,omitempty"`
	// Elsewhere is a story the judge found is not news of Ethereum or
	// its layer 2s, like one of a protocol on Solana: the judge does not
	// propose it and it waits in Rejected, as Tim asked on 13 December 2026. See
	// stories.Elsewhere for when the judge's answer takes a story out.
	Elsewhere bool `json:"elsewhere,omitempty"`
	// Unlisted is such a story from wires alone whose items hardly speak
	// of Ethereum: Today does not show it, as Tim asked on 21 December
	// 2026, unless it was acted on. It stays in the brief's file and in
	// the log's counts. The judge writes it with Elsewhere, see
	// stories.Unlisted, and any act on the story, Tim's or the app's,
	// takes it away for good, so a story he had is never gone from every
	// list.
	Unlisted bool `json:"unlisted,omitempty"`
	// Share is the part of the industry the story is news of, as the
	// judge found, and Ethereum's share of it on the day, for research
	// and the drafts to say where Ethereum stands. nil for a story of one
	// chain or one project, which most are. The judge writes it.
	Share *Share `json:"share,omitempty"`
	// Aside is a story of one item grouping found is not about crypto at
	// all, by its words, its meaning and its source, as Tim asked on 16
	// December 2026: never grouped, never judged, and at the very foot
	// of Rejected. Taken into the brief or Queued, it is judged and the
	// mark goes. See internal/stories/aside.go.
	Aside bool `json:"aside,omitempty"`
	// Research is what research found on the story, nil before Tim first
	// asked for it, see internal/research. Research again starts from it.
	Research *Research `json:"research,omitempty"`
	// Wait is whether the story could wait a day, as the app judged it
	// after the judge, see stories.Editor's waits. Nil before it was
	// judged so. After a Collect the app queues the best story that
	// could, see stories.WaitsToQueue. Nothing shows it.
	Wait *Wait `json:"wait,omitempty"`
	// QueuedOn is the day in Berlin the story went into Queued,
	// 2006-01-02, the day of the brief it was queued in, see
	// Brief.markQueued. It goes with the story into the next brief, and
	// is empty while it is anywhere else. After a Collect the app takes a
	// story that waited FreshDays in Queued back to Rejected, see
	// review.AutoQueue.
	QueuedOn string `json:"queued_on,omitempty"`
	// WaitedIn is the briefs the story waited in Queued before this one,
	// the first one first, see carryQueued, so its note, logged in one of
	// them, is not logged again as an act of this brief, issue 497, see
	// review's logged.
	WaitedIn []string `json:"waited_in,omitempty"`
	// Resume says a Relaunch ended the story's research, running or
	// waiting its turn, nil when none did, see Resume.
	Resume *Resume `json:"resume,omitempty"`
}

// Again names the story of an earlier brief, by the IDs of both, whose
// news a story tells again.
type Again struct {
	Brief string `json:"brief"`
	Story string `json:"story"`
}

// ID names what the brief told of the story, its headline and blurb, beside
// the IDs of its posts.
func (a Again) ID() string { return a.Brief + "/" + a.Story }

// Wait is what the app found of whether a story could wait a day.
type Wait struct {
	// Of is the judgement, Story.Judged, it was found of, so a story is
	// looked at again when an item joins it.
	Of string `json:"of"`
	// Meaning is how much nearer the examples that can wait than those
	// of the day the headline's point lies, in cosine, and Words how far
	// the words of its items lean toward the day, below zero toward
	// later.
	Meaning float32 `json:"meaning"`
	Words   int     `json:"words"`
	// Would says both checks agree it could wait.
	Would bool `json:"would"`
}

// Told is the items the story is told from: all of Items but those of
// Beside, which tell other news. The item Tim chose for its headline is
// always told. All of them when Beside would leave none.
func (s *Story) Told() []string {
	if len(s.Beside) == 0 {
		return s.Items
	}
	told := make([]string, 0, len(s.Items))
	for _, id := range s.Items {
		if id == s.Main || !slices.Contains(s.Beside, id) {
			told = append(told, id)
		}
	}
	if len(told) == 0 {
		return s.Items
	}
	return told
}

// Touched says Tim acted on the story id of b, by what Tim's acts on
// Today leave in the brief: a decision, a note, a wording of Tim's own, a
// draft or a round picked, a redraft, a main item chosen, a place in a
// list ordered by hand, a story split or merged, Research or Write
// pressed, research asked for,
// or a story Tim added. Every act
// is also a line of the decision log, see Log.Named, which says the same
// once the line is written. A story nobody touched is the model's alone.
func (b *Brief) Touched(id string) bool {
	for _, ids := range b.Hand {
		if slices.Contains(ids, id) {
			return true
		}
	}
	for i := range b.Stories {
		s := &b.Stories[i]
		if s.ID == id {
			return s.State != "" || s.Began > 0 || s.Landed > 0 || s.Own() || s.Note != "" || s.HandEdit != nil || s.EditOf != nil || len(s.Edits) > 0 || s.Main != "" ||
				s.Picked != 0 || s.Round != 0 || s.Mine || len(s.Apart) > 0 || len(s.Merged) > 0 || s.Research != nil
		}
	}
	return false
}

// OwnPrefix starts the ID of a story Tim added himself on Today, see
// Story.Own.
const OwnPrefix = "own-"

// Own says the story is one Tim added himself on Today, with no items:
// what it is about is his note and the pages its links lead to, see
// review.Add. Nothing judges it, counts it or drafts it but
// his Write, and its links are its sources, see stories.NoteLinks. The
// mark is its ID, which every build keeps, so a brief written whole by
// an older build after Updates went back keeps it too.
func (s *Story) Own() bool { return strings.HasPrefix(s.ID, OwnPrefix) }

// What Tim decides of a story, Story.State.
const (
	StateAccept = "accept"
	StateReject = "reject"
	// StateQueued is a story Tim queued, with Q, the Queue button or a
	// drop on Queued's tab, or one the app queued by itself after a
	// Collect, ActAutoQueue, until it has waited three days, Story.QueuedOn
	// and ActAutoUnqueue, or its news is too old, Brief.Aged: it
	// waits in
	// Queued, and when the brief goes out or its day is over the next
	// brief starts with it, see OpenBrief. Tim asked for it on 14 December 2026, in place of
	// Undecided, see
	// docs/decisions/2026-12-14-a-queued-story-carries-into-the-next-brief.md.
	StateQueued = "queued"
	// defaultPicked is what an older build's votes wrote of a story
	// they picked, see Story.Default.
	defaultPicked = "picked"
	// stateUndecided is a story put in Undecided by hand, as a build
	// before Queued wrote it, read as queued, see Brief.fill.
	stateUndecided = "undecided"
	// StateBrief is a story in the brief and not done: taken in by Tim,
	// or by the app after a Collect, ActAutoTakeIn, or Done pressed again.
	// It stays where it was, as the user expects of a toggle, report of
	// 11 December 2026, 17:14.
	StateBrief = "brief"
	// StateRemoved is a story of Tim's own taken back, its add undone:
	// in no list and in no brief, and back as it was when the add is
	// done again, see Story.Own.
	StateRemoved = "removed"
)

// keepDone makes State and Done say the same of a story in the brief:
// StateAccept is done, so a story a build before Done wrote as accepted
// is done, and a done story in the brief is StateAccept, so a build
// before Done reads it as done. Out of the brief State says where it
// is, Queued or Rejected, and Done alone that it is done. Brief.fill calls
// it on every brief read and written, so the code that moves a story
// only sets State and Done.
func (s *Story) keepDone() {
	switch {
	case s.State == StateAccept:
		s.Done = true
	case s.State == StateBrief && s.Done:
		s.State = StateAccept
	}
}

// Window is what a brief covers: from the last brief to the latest
// collection.
type Window struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// Brief is one issue of the newsletter, and the file it lives in holds
// everything it is made of. Each step writes its result before the next
// starts, so a quit or a crash loses nothing.
type Brief struct {
	Version int       `json:"version"`
	ID      string    `json:"id"`
	Window  Window    `json:"window"`
	SendAt  time.Time `json:"send_at,omitzero"`
	// Title is the title as Tim typed it, empty for the one the brief
	// gives itself, see brief.Title.
	Title string `json:"title,omitempty"`
	// Order is the stories in the brief, in order, by ID.
	Order []string `json:"order"`
	// Hand is the order Tim gave the stories of a list outside the
	// brief, by ID, under the list's key. Under "queued", "undecided" in
	// a brief from before Queued, the order he dragged Queued into or
	// moved a story into: a story of the list that is not in it shows
	// first, where its list would put it. Under "left out", the stories
	// he moved into Rejected, the last first, over the rest in the
	// judge's order. See review's listed.
	Hand    map[string][]string `json:"hand,omitempty"`
	Items   []Item              `json:"items"`
	Stories []Story             `json:"stories"`
	// Shares is how much of each part of the industry runs on Ethereum,
	// as the brief's latest collection read it, by which the judge reads
	// news of the whole industry. Empty where no dashboard was read.
	Shares []Share `json:"shares,omitempty"`
	// Post is the ID of the brief's broadcast in the newsletter service,
	// and Step how far publishing got, one of the Step constants,
	// written before each call so a retry never sends twice, with
	// SendAt, when it goes or went out. Link is the brief on the web
	// once it is out.
	Post string `json:"post,omitempty"`
	Step string `json:"step,omitempty"`
	Link string `json:"link,omitempty"`
	// Stopped says the service stopped the brief's email after it took the
	// send, so readers may not have it. It goes once the service sends it
	// after all, as when the user asks it to there.
	Stopped bool `json:"stopped,omitempty"`
	// Asked is when the service was last asked for a send it has not
	// answered, zero once it is known what became of it. The send may
	// still land for a while after, see publish's lateMost.
	Asked time.Time `json:"asked,omitzero"`
	// Substack is the brief's page on Substack, found before Ghost sent
	// it with both switched on. The brief is not out by it, as it is by
	// a Link: Ghost still sends it, issue 496.
	Substack string `json:"substack,omitempty"`
	// Copied is the email copied for Substack, set aside while Ghost sends
	// the brief, whose own email Sent holds then. A send Ghost refuses
	// puts it back, since that email may be out already, issue 518. nil
	// at any other time.
	Copied *Copied `json:"copied,omitempty"`
	// Sent is the email as it went out, written with StepSending, so a
	// brief that went out shows the subject and the email its readers
	// got, whatever Settings says since.
	Sent *Email `json:"sent,omitempty"`
	// Threads are the brief told post by post on a social network, one
	// for each network the app was signed in to when Publish was
	// pressed, posted once the email went out, or at once when it went
	// out with no email, see internal/publish's Share and PostOnly.
	Threads []Thread `json:"threads,omitempty"`
	// Checks is what the checks before publishing found, see brief.Check.
	Checks []Check `json:"checks,omitempty"`
	Note   string  `json:"note,omitempty"`
}

// Email is an email as it went out: its subject and its HTML, and Cap,
// the longest Settings let it take to read then, so Today says the
// reading time against the cap it was sent under, whatever Settings say
// later. 0 for a brief sent before the cap was kept, see brief.CapOf.
type Email struct {
	Subject string `json:"subject"`
	HTML    string `json:"html"`
	Cap     int    `json:"cap,omitempty"`
	// Markdown is the email's text as it was copied for Substack, what
	// the decision log keeps once it is marked sent, empty for a brief
	// sent through Ghost, whose log line is written at the send.
	Markdown string `json:"markdown,omitempty"`
	// Order is the stories in the email copied for Substack, in order,
	// by ID, what went out once it is marked sent, see WentAsCopied. Empty
	// for a brief sent through Ghost, which no act reaches during the send,
	// see Store.Hold, and for one copied by a build before this was kept.
	Order []string `json:"order,omitempty"`
	// NoEmail is a brief that went out on the social networks alone, no
	// place that emails being switched on, see publish.PostOnly.
	NoEmail bool `json:"no_email,omitempty"`
	// Tags are the handles the brief tagged as it went out, by Key, so
	// the next briefs leave them a while, see TagDays.
	Tags []string `json:"tags,omitempty"`
}

// Thread is the brief as a thread of posts on one network, as the
// texts were when Publish was pressed. Failed is why posting stopped,
// empty while it has not.
type Thread struct {
	Network string       `json:"network"`
	Posts   []ThreadPost `json:"posts"`
	Failed  string       `json:"failed,omitempty"`
}

// ThreadPost is one post of a thread. Asked is written before the call
// that posts it and ID after, so a post asked for with no ID is looked
// for before it is posted again, and nothing is posted twice. Text is
// as long as an account that pays for long posts may post, and Short
// the post as every account may, empty when Text is that already: the
// thread takes Short in place of Text once the network refuses a post
// as too long. Was is the words before the user changed them, once a
// post did not go out, kept until it is asked for with the new ones: the
// post that may be out already says Was, so that is what is looked for.
// Unanswered is a post asked for whose answer never came, so it may be
// out, where one the network refused is not: it goes out in other words
// only once it is found not to be, see publish.Share.
type ThreadPost struct {
	Text  string `json:"text"`
	Was   string `json:"was,omitempty"`
	Short string `json:"short,omitempty"`
	Asked bool   `json:"asked,omitempty"`
	ID    string `json:"id,omitempty"`

	Unanswered bool `json:"unanswered,omitempty"`
}

// Due says whether the brief's email is out at now, or on its way and
// sent now, so its threads may be posted: never a brief whose time to
// go is still ahead, whatever step it was last read at. A send for now
// on its way keeps the time Publish was pressed, or none. See
// publish.Shareable, which also asks that the service took the send.
func (b Brief) Due(now time.Time) bool {
	switch b.Step {
	case StepSent:
		return true
	case StepSending:
		return !b.SendAt.After(now.Add(time.Minute))
	}
	return false
}

// NetworkFarcaster is Farcaster as Brief.Threads names it. X is named
// PaidX, as its budget is.
const NetworkFarcaster = "farcaster"

// NetworkTitle is a network of Brief.Threads as people name it.
func NetworkTitle(name string) string {
	switch name {
	case PaidX:
		return "X"
	case NetworkFarcaster:
		return "Farcaster"
	}
	return name
}

// Stopped is the index of the post t stopped at, the first that is not
// out, once posting it was tried or the user reworded it, and -1 for a
// thread posted whole or never begun.
func (t Thread) Stopped() int {
	j := slices.IndexFunc(t.Posts, func(p ThreadPost) bool { return p.ID == "" })
	if j < 0 || t.Failed == "" && !t.Posts[j].Asked && t.Posts[j].Was == "" {
		return -1
	}
	return j
}

// Posted says whether every post of t has its ID.
func (t Thread) Posted() bool {
	for _, p := range t.Posts {
		if p.ID == "" {
			return false
		}
	}
	return true
}

// How far publishing a brief got, Brief.Step. Each is written before the
// call it names, so after a failure the app knows what it may have
// done and asks the service before it tries again, see internal/publish.
const (
	// StepCreating is a draft being made in the service, whose ID may
	// not have come back.
	StepCreating = "creating"
	// StepDraft is a draft in the service, Post, kept equal to the brief.
	StepDraft = "draft"
	// StepSending is a send or a schedule asked for, not known to be
	// taken.
	StepSending = "sending"
	// StepScheduled is a brief that goes out at SendAt, and StepSent one
	// that went out.
	StepScheduled = "scheduled"
	StepSent      = "sent"
	// StepEmailCopied is a brief whose email was copied for a service
	// with no way for an app to post, Substack, which Sent keeps as it
	// was copied. It is not out, since only the service knows whether
	// it went, see Publisher.MarkSent in internal/publish.
	StepEmailCopied = "email copied"
)

// Copied is what a brief whose email was copied keeps of it: when it was
// copied, the email and its threads, see StepEmailCopied.
type Copied struct {
	At      time.Time `json:"at"`
	Email   *Email    `json:"email"`
	Threads []Thread  `json:"threads,omitempty"`
}

// Check is one check before publishing and what it found, see the spec's
// Checks before publishing.
type Check struct {
	// Kind is links, the one check kept, see brief.Checker. A brief
	// from before 11 December 2026 may hold backed, which nothing reads.
	Kind string `json:"kind"`
	// Story is the story it is about, empty for the whole brief.
	Story string `json:"story,omitempty"`
	// Says is what failed, in words, empty when it passed.
	Says string `json:"says,omitempty"`
	// Of is what it checked, so a check of something that changed since
	// is made again.
	Of string `json:"of"`
}

// fill gives every list a value, so the file says [] rather than null.
func (b *Brief) fill() {
	b.Version = Version
	if b.Order == nil {
		b.Order = []string{}
	}
	if b.Items == nil {
		b.Items = []Item{}
	}
	if b.Stories == nil {
		b.Stories = []Story{}
	}
	// A story the votes of an older build picked, and Tim left, stays
	// in the brief, as it stood when the brief was made.
	for i := range b.Stories {
		st := &b.Stories[i]
		if st.Items == nil {
			st.Items = []string{}
		}
		if st.State == "" && st.Default == defaultPicked {
			st.State = StateBrief
		}
		st.Default = ""
		st.keepDone()
	}
	// What Undecided by hand was is queued now, and so is its order, in
	// a brief that has not gone out. In one that went out it stays
	// behind, read as Rejected: Tim never queued it, and the next brief
	// must not start with it.
	if !b.Out() {
		for i := range b.Stories {
			if b.Stories[i].State == stateUndecided {
				b.Stories[i].State = StateQueued
			}
		}
		if old, ok := b.Hand[stateUndecided]; ok {
			if _, has := b.Hand[StateQueued]; !has {
				b.Hand[StateQueued] = old
			}
			delete(b.Hand, stateUndecided)
		}
	}
	b.markQueued()
}

// markQueued gives each story in Queued that has no day yet the day of
// b, and takes it off every story that is not in Queued. So whatever put
// a story in Queued, an act of Tim's, the app's, an undo or the carry
// into the next brief, its day is the day it went in, and a story that
// leaves Queued and comes back starts again. A story queued before
// there were days gets the day of the brief it is first read in.
func (b *Brief) markQueued() {
	if b.Window.To.IsZero() {
		return
	}
	day := b.Day().Format(time.DateOnly)
	for i := range b.Stories {
		st := &b.Stories[i]
		switch {
		case st.State != StateQueued:
			st.QueuedOn = ""
		case st.QueuedOn == "":
			st.QueuedOn = day
		}
	}
}

// briefID is the shape of a brief's ID: the date in Berlin, with a number
// after it for a second brief the same day. Nothing else names a folder,
// so an ID can never lead out of the briefs folder.
var briefID = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(-\d{1,3})?$`)

// ErrNoBrief is a brief the app does not have.
var ErrNoBrief = errors.New("there is no such brief")

// briefPath is the file of the brief id, or an error for an id that is
// no brief's.
func (s *Store) briefPath(id string) (string, error) {
	if !briefID.MatchString(id) {
		return "", fmt.Errorf("%q is no brief: %w", id, ErrNoBrief)
	}
	return filepath.Join(s.dir, BriefsDir, id, BriefFile), nil
}

// Briefs lists the IDs of every brief, oldest first.
func (s *Store) Briefs() ([]string, error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.briefIDs()
}

// briefIDs lists the folders that hold a brief's file. A folder without
// one is no brief: the app quit between making it and writing into it,
// and the next brief of its day is written into it, issue 232. Nor is one
// whose brief is damaged, see damaged.go.
func (s *Store) briefIDs() ([]string, error) {
	all, err := s.everyBrief()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(id string) bool { x := s.index[id]; return x != nil && x.Damaged }), nil
}

// everyBrief is briefIDs with the damaged briefs, whose index is
// then in memory and says so: the counts still count them, and no new brief
// takes the ID of one.
func (s *Store) everyBrief() ([]string, error) {
	dir := filepath.Join(s.dir, BriefsDir)
	entries, err := afero.ReadDir(s.files, dir)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		id := e.Name()
		if !e.IsDir() || !briefID.MatchString(id) {
			continue
		}
		if _, ok := s.index[id]; !ok {
			has, err := afero.Exists(s.files, filepath.Join(dir, id, BriefFile))
			if err != nil {
				return nil, err
			}
			if !has {
				aside, err := s.isAside(id)
				if err != nil {
					return nil, err
				}
				if !aside {
					continue
				}
				s.holdIndex(s.asideIndex(id))
			}
		}
		ids = append(ids, id)
	}
	// A date sorts by its text. A second brief of a day, -2, after the
	// first, which has no number.
	slices.SortFunc(ids, func(a, b string) int {
		if len(a) != len(b) && a[:10] == b[:10] {
			return len(a) - len(b)
		}
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
		return 0
	})
	return ids, nil
}

// BriefBytes is the file of the brief id as it is on the disk, read
// under the lock a brief is written under, so it is always whole. A
// report of a problem carries it, and a brief this build cannot read, or
// that is damaged, is carried too, since it may be the fault.
func (s *Store) BriefBytes(id string) ([]byte, error) {
	path, err := s.briefPath(id)
	if err != nil {
		return nil, err
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	raw, err := afero.ReadFile(s.files, path)
	if errors.Is(err, fs.ErrNotExist) {
		return afero.ReadFile(s.files, filepath.Join(filepath.Dir(path), DamagedFile))
	}
	return raw, err
}

// Brief reads the brief id. One that is damaged is answered with
// ErrDamaged, now and each time after, see passOver, and what reads several briefs
// passes over it.
func (s *Store) Brief(id string) (Brief, error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.readBrief(id)
}

func (s *Store) readBrief(id string) (Brief, error) {
	path, err := s.briefPath(id)
	if err != nil {
		return Brief{}, err
	}
	raw, err := afero.ReadFile(s.files, path)
	if errors.Is(err, fs.ErrNotExist) {
		if aside, _ := s.isAside(id); aside {
			return Brief{}, errDamaged(id)
		}
		return Brief{}, fmt.Errorf("%s: %w", id, ErrNoBrief)
	}
	if err != nil {
		return Brief{}, err
	}
	var b Brief
	if err := json.Unmarshal(raw, &b); err != nil {
		// A newer build may have made it, whose fields this one cannot
		// read, so the version is asked for alone.
		var made struct{ Version int }
		whole := json.Unmarshal(raw, &made)
		if whole != nil || made.Version <= Version {
			return Brief{}, s.passOver(id, path, !json.Valid(raw))
		}
		b.Version = made.Version
	}
	if b.Version > Version {
		return Brief{}, fmt.Errorf("%s was written by a newer The Ether Times, version %d. Update the app", path, b.Version)
	}
	b.fill()
	b.ID = id
	s.keepIndex(&b)
	return b, nil
}

// NewBrief starts a brief for the day of at in Berlin, covering what came
// since from, and gives it. A second brief the same day is numbered.
func (s *Store) NewBrief(at, from time.Time) (Brief, error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	ids, err := s.everyBrief()
	if err != nil {
		return Brief{}, err
	}
	return s.newBrief(ids, at, from, nil)
}

// newID is the ID of a new brief for the day of at in Berlin, numbered
// when the day has one already.
func newID(ids []string, at time.Time) (string, error) {
	day := at.In(Berlin).Format(time.DateOnly)
	id := day
	for n := 2; slices.Contains(ids, id); n++ {
		if n > 999 {
			return "", fmt.Errorf("%s has too many briefs", day)
		}
		id = fmt.Sprintf("%s-%d", day, n)
	}
	return id, nil
}

// newBrief is NewBrief with the lock held and the briefs there are.
func (s *Store) newBrief(ids []string, at, from time.Time, last *Brief) (Brief, error) {
	id, err := newID(ids, at)
	if err != nil {
		return Brief{}, err
	}
	b := Brief{ID: id, Window: Window{From: from, To: at}}
	b.fill()
	if last != nil {
		// In its first and only write, so a brief never stands on the
		// disk without the stories queued for it.
		carryQueued(last, &b)
		b.markQueued()
	}
	// The briefs before are never grouped again, so none keeps its
	// points, see PointsFile: the last one's move to the brief that
	// starts, whose queued stories and whose news of the days before,
	// see stories.markAgain, are texts the model said already. Every
	// brief's before it go, not only the last one's: an older build may
	// have started a brief without taking them away.
	for _, old := range ids {
		if last != nil && old == last.ID {
			continue
		}
		if err := s.removePoints(old); err != nil {
			return Brief{}, err
		}
	}
	if err := s.writeBrief(b); err != nil {
		return Brief{}, err
	}
	if last != nil && last.ID != "" {
		// The work running on a story carried goes on in b, see Home.
		went := carried{brief: b.ID, stories: map[string]bool{}}
		for _, st := range b.Stories {
			went.stories[st.ID] = true
		}
		if s.carried == nil {
			s.carried = map[string]carried{}
		}
		s.carried[last.ID] = went
		if err := s.movePoints(last.ID, b.ID); err != nil {
			return Brief{}, err
		}
	}
	return b, nil
}

// ErrOut is a change to a brief that went out, or is on its way: what
// was sent stays as it was sent.
var ErrOut = errors.New("this brief went out already, and stays as it went out")

// ErrSending is an act on a brief Publish is sending: what goes out is
// the brief as Publish read it, so nothing in it may change until the
// newsletter service answers. Tim's act says it, in its own words, and
// work running in the background waits for the answer and tries again,
// see AfterSend, since a send that fails leaves the brief open. It is an
// ErrOut too, for what only asks whether the brief takes a change now.
var ErrSending error = sendingError{}

// sendingError is ErrSending, with over closed once the send that refused
// the change has its answer.
type sendingError struct{ over <-chan struct{} }

func (sendingError) Error() string {
	return "this brief is being sent, and takes no change until the newsletter service answers"
}

func (sendingError) Is(target error) bool { return target == ErrOut || target == ErrSending }

// AfterSend runs work, and once more each time a send refused it, see
// ErrSending, as soon as that send has its answer: work in the background
// on a brief whose send fails goes on where it was, issue 563, and on one
// that went out it is refused with ErrOut. It gives ctx's error when ctx
// ends the wait. Never for Tim's act, which is told at once, and never
// called holding a lock his acts take.
func AfterSend(ctx context.Context, work func() error) error {
	for {
		err := work()
		var sending sendingError
		if !errors.As(err, &sending) || sending.over == nil {
			return err
		}
		select {
		case <-sending.over:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// Free refuses with ErrSending the brief id while Publish sends it, for
// work that reads how far the brief got before it writes: a brief being
// sent says it is on its way, and is open again when the send fails.
func (s *Store) Free(id string) error {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.free(id)
}

// free is Free with the lock held.
func (s *Store) free(id string) error {
	if over, ok := s.held[id]; ok {
		return sendingError{over}
	}
	return nil
}

// Hold closes the brief id to every act, UpdateOpen and UpdateUnsent,
// until release is called, so the email Publish sends is the brief as
// it stands and stays: an act during the send changed the brief and not
// the email, and a story that went out could then go out again in the
// next brief. Publish holds the brief before it reads it, and releases
// it once the brief says how the send went, a step that went out or one
// that is open again. One hold at a time: a second is refused.
func (s *Store) Hold(id string) (release func(), err error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	if err := s.free(id); err != nil {
		return nil, err
	}
	if s.held == nil {
		s.held = map[string]chan struct{}{}
	}
	over := make(chan struct{})
	s.held[id] = over
	return func() {
		s.briefs.Lock()
		defer s.briefs.Unlock()
		if s.held[id] == over {
			delete(s.held, id)
			close(over)
		}
	}, nil
}

// ErrEarlier is a change to a brief that is not the newest: an earlier
// brief is only read, as Today shows it when it is chosen in the title
// bar.
var ErrEarlier = errors.New("an earlier brief is only read, only the newest takes changes")

// UpdateOpen is UpdateBrief for the work on a brief, the model's and
// Tim's, refused with ErrOut once the brief went out, and with
// ErrEarlier when it is not the newest, so no act on it reaches the
// decision log. The research and the drafting of a story, which may
// still run then, write through UpdateWork. While Publish sends it,
// see Hold, it is refused with ErrSending, also once the brief says it is
// on its way, since the send may still fail. Publishing writes a brief
// that is out, through UpdateBrief, and Queue and Reject reach a story
// it did not send, through UpdateUnsent.
func (s *Store) UpdateOpen(id string, fn func(b *Brief) error) error {
	return s.UpdateBrief(id, func(b *Brief) error {
		if err := s.free(id); err != nil {
			return err
		}
		if b.Out() {
			return ErrOut
		}
		if err := s.newest(id); err != nil {
			return err
		}
		return fn(b)
	})
}

// UpdateUnsent is UpdateOpen for an act that may also reach the stories
// a brief that went out did not send, Queue, Reject and their take back,
// as Tim asked on 15 December 2026: a story found in Rejected after
// Publish is queued for the next brief, which starts with it, see
// carryQueued. Only the newest brief takes it, and only while no
// collection has opened the next one. What went out stays as it went:
// a change to it, or to a story it sent, is refused with ErrOut.
func (s *Store) UpdateUnsent(id string, fn func(b *Brief) error) error {
	return s.UpdateBrief(id, func(b *Brief) error {
		if err := s.newest(id); err != nil {
			return err
		}
		if err := s.free(id); err != nil {
			return err
		}
		if !b.Out() {
			return fn(b)
		}
		return b.keepingSent(fn, ErrOut)
	})
}

// sentPart is b as it went out: everything but the stories it did not
// send and the order Tim dragged Queued into, as bytes to compare.
func (b *Brief) sentPart() ([]byte, error) {
	c := *b
	c.Hand = nil
	c.Stories = nil
	for _, st := range b.Stories {
		if slices.Contains(b.Order, st.ID) {
			c.Stories = append(c.Stories, st)
		}
	}
	return json.Marshal(c)
}

// Newest refuses with ErrEarlier a brief that is not the newest, for
// what logs an act without changing the brief, like a note done.
func (s *Store) Newest(id string) error {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.newest(id)
}

// newest is Newest with the lock held.
func (s *Store) newest(id string) error {
	ids, err := s.briefIDs()
	if err != nil {
		return err
	}
	if len(ids) == 0 || ids[len(ids)-1] != id {
		return ErrEarlier
	}
	return nil
}

// UpdateBrief reads the brief id, hands it to fn and writes it whole when
// fn returns nil. Briefs are written one at a time, so two changes never
// lose one another.
func (s *Store) UpdateBrief(id string, fn func(b *Brief) error) error {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.updateBrief(id, fn)
}

// updateBrief is UpdateBrief with the lock held.
func (s *Store) updateBrief(id string, fn func(b *Brief) error) error {
	b, err := s.readBrief(id)
	if err != nil {
		return err
	}
	if err := fn(&b); err != nil {
		return err
	}
	b.ID = id
	b.fill()
	return s.writeBrief(b)
}

// writeBrief writes b whole into its folder, made when it is not there.
func (s *Store) writeBrief(b Brief) error {
	path, err := s.briefPath(b.ID)
	if err != nil {
		return err
	}
	if err := s.files.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := write(s.files, path, b); err != nil {
		return err
	}
	was := s.index[b.ID]
	s.keepIndex(&b)
	// How far it got is what a damaged brief must still say, so its number
	// and its news never go out again, see damaged.go.
	if was != nil && (was.Step != b.Step || was.Out != b.Out()) {
		if info, err := s.files.Stat(path); err == nil {
			s.putIndex(filepath.Join(filepath.Dir(path), IndexFile), info, s.index[b.ID])
		}
	}
	s.wrote(b.ID)
	return nil
}

// wrote counts one more write of the brief id, with the briefs lock held.
func (s *Store) wrote(id string) {
	if s.writes == nil {
		s.writes = map[string]uint64{}
	}
	s.writes[id]++
}

// Writes is how often the brief id was written since the app started,
// so what is made from a brief and kept in memory, see PerBrief, is made
// again when it changed.
func (s *Store) Writes(id string) uint64 {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.writes[id]
}

// Out says the brief has started going out, or is out: from then on it
// takes no more items, and the next collection starts the next brief. A
// draft in the service is not out.
func (b *Brief) Out() bool {
	switch b.Step {
	case StepSending, StepScheduled, StepSent:
		return true
	}
	return b.Link != ""
}

// Used is the items b is done with: those of the stories it ran, or may
// have run, see copied, and those Tim rejected, told of each, see
// Story.Told. A post Tim bookmarked that a brief did not use still counts,
// see collect's carry.
func (b *Brief) Used() map[string]bool {
	used := map[string]bool{}
	for _, s := range b.Stories {
		if slices.Contains(b.Order, s.ID) || s.State == StateReject || b.copied(s) {
			for _, id := range s.Told() {
				used[id] = true
			}
		}
	}
	return used
}

// copied says st is in the email copied last for Substack, itself or
// through a story merged into it since, while the brief is not marked
// sent: the email may be out, and only Tim or the feed can say so.
func (b *Brief) copied(st Story) bool {
	if b.Step != StepEmailCopied || b.Sent == nil {
		return false
	}
	return slices.ContainsFunc(b.Sent.Order, st.is)
}

// is says id names st, or a story merged into it.
func (s Story) is(id string) bool { return s.ID == id || slices.Contains(s.Merged, id) }

// WentAsCopied makes b hold the stories of the email copied last, in its
// order, since that email is what went out, whatever Tim did on Today
// between the copy and Mark sent: a story he took out in
// between is in the brief again, so no later brief sends it a second
// time, and one he took in is queued, so the next brief starts with it.
// Only publishing calls it, as it marks b sent.
func (b *Brief) WentAsCopied() {
	if b.Sent == nil || len(b.Sent.Order) == 0 {
		return
	}
	order := []string{}
	for _, id := range b.Sent.Order {
		i := slices.IndexFunc(b.Stories, func(s Story) bool { return s.is(id) })
		if i >= 0 && !slices.Contains(order, b.Stories[i].ID) {
			order = append(order, b.Stories[i].ID)
		}
	}
	for i := range b.Stories {
		s := &b.Stories[i]
		in := s.State == StateAccept || s.State == StateBrief
		switch sent := slices.Contains(order, s.ID); {
		case sent && !in:
			s.State = StateBrief
		case !sent && in:
			s.State = StateQueued
		}
	}
	for list, ids := range b.Hand {
		b.Hand[list] = slices.DeleteFunc(ids, func(id string) bool { return slices.Contains(order, id) })
	}
	b.Order = order
}

// Day is the day the brief belongs to, in Berlin, as the head of Today
// and its calendar say it: the day of its latest collection, since the day
// Tim works on it is the day he looks for, 12 December 2026. A brief
// takes no collection once it is out, nor on a later day, see Over, so
// its day stays, and a newer brief never has an earlier day. The day of
// the email is another, see brief.SendDay.
func (b *Brief) Day() time.Time { return dayOf(b.Window.To) }

// dayOf is the day of a brief whose window ends at to, see Day.
func dayOf(to time.Time) time.Time { return to.In(Berlin) }

// FreshDays is how many days news stays news, as Tim asked on 21
// December 2026: after that nothing is dragged along, whoever made it
// and whatever it is about. They asked for 5 days then and for 3 on the 27th.
// A story whose news began that many days
// before the brief takes no new items, see stories.Plan, the app picks
// none, and one in Queued goes back to Rejected after a Collect, as
// does one that waited that many days there, see review.AutoQueue, so
// the next brief starts without it. See Aged.
const FreshDays = 3

// DatedBehind is how many days later than a post a finding or a hack grows
// old. Its site dates it by the day it tells of and lists it afterwards: of
// 186 findings the app found from 10 to 27 December 2026, 81 were 2 days
// old when they came. With FreshDays alone they would be news for one day,
// and 31 never.
const DatedBehind = 2

// ToldDays is how many days back a story is held against what was told or
// rejected, see stories' earlierNews. It is longer than FreshDays on purpose:
// the longer the app looks back, the less comes back.
const ToldDays = 5

// FreshFrom is the first day whose news is still news at now, by the
// dates in Berlin, as midnight UTC.
func FreshFrom(now time.Time) time.Time { return DateOf(now).AddDate(0, 0, 1-FreshDays) }

// NumbersFrom is FreshFrom for what a site dates by the day it tells of.
func NumbersFrom(now time.Time) time.Time { return FreshFrom(now).AddDate(0, 0, -DatedBehind) }

// Old says at is FreshDays or more days before the day of b, by their
// dates in Berlin. A zero time is never old.
func (b *Brief) Old(at time.Time) bool {
	return !at.IsZero() && DateOf(at).Before(FreshFrom(b.Day()))
}

// OldItem says the news of it is too old for b: Old by the time it gives,
// or DatedBehind days later for a finding or an event.
func (b *Brief) OldItem(it Item) bool {
	if it.Kind == "finding" || it.Kind == "event" {
		return !it.At.IsZero() && DateOf(it.At).Before(NumbersFrom(b.Day()))
	}
	return b.Old(it.At)
}

// Aged is the stories of b whose news is too old for b: one of its items is,
// a post, a release, a finding or an event alike, see OldItem, as Tim asked
// on 21 December 2026. An item with no time says nothing, so a story of
// Tim's own, whose links are no items, ages only in Queued. So is one whose
// items are new and whose news is not, by the pages research read, see
// Story.HappenedOn. A post that a bookmark answers ages no story that tells
// the reply too: the reply is what is new, and Tim picked it today.
func (b *Brief) Aged() map[string]bool {
	old, answered := make(map[string]bool, len(b.Items)), map[string]bool{}
	for _, it := range b.Items {
		if it.Answered {
			answered[it.ID] = true
		}
		if b.OldItem(it) {
			old[it.ID] = true
		}
	}
	out := map[string]bool{}
	for _, s := range b.Stories {
		if b.Old(s.HappenedOn()) {
			out[s.ID] = true
			continue
		}
		told := s.Told()
		alone := !slices.ContainsFunc(told, func(id string) bool { return !answered[id] })
		for _, id := range told {
			if old[id] && (alone || !answered[id]) {
				out[s.ID] = true
				break
			}
		}
	}
	return out
}

// DateOf is the date of at in Berlin, as midnight UTC, so the dates of
// two times are always whole days of 24 hours apart.
func DateOf(at time.Time) time.Time {
	y, m, d := at.In(Berlin).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Over says the brief's day is over at now without it having gone out:
// now is a later day in Berlin than its latest collection. A collection
// then starts the next brief rather than adding to it, so a brief Tim
// could not send, or did not, stays whole on its own day, as he asked
// on 18 December 2026 after Kit refused a send and the next day's
// Collect moved the brief to that day. See BriefToCollect.
func (b *Brief) Over(now time.Time) bool {
	return !b.Out() && now.In(Berlin).Format(time.DateOnly) > b.Day().Format(time.DateOnly)
}

// FirstWindow is how far back the first brief there is reaches.
const FirstWindow = 24 * time.Hour

// OpenBrief is the brief a collection at now adds to: the newest, while
// it has not started going out and its day is not over, see Brief.Over,
// or else a new one, whose window starts where the last one's ended, or
// FirstWindow before now for the first. A new brief starts with the
// stories queued in the one before, see carryQueued. While Publish sends
// the newest it is refused with ErrSending: which of the two it is shows
// only once the send has its answer, and a next brief begun before a send
// that fails would leave the last one never sent.
func (s *Store) OpenBrief(now time.Time) (Brief, error) {
	b, _, err := s.BriefToCollect(now)
	return b, err
}

// BriefToCollect is OpenBrief, and whether it opened the brief now, so
// a collection can say so before it reads a source.
func (s *Store) BriefToCollect(now time.Time) (b Brief, opened bool, err error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	last, out, ids, err := s.lastBrief()
	if err != nil {
		return Brief{}, false, err
	}
	if err := s.free(last.ID); err != nil {
		return Brief{}, false, err
	}
	from := now.Add(-FirstWindow)
	if last.ID != "" {
		if !last.Out() && !last.Over(now) && out.IsZero() {
			return last, false, nil
		}
		if last.Window.To.Before(now) {
			from = last.Window.To
		}
	}
	if !out.IsZero() && out.Before(now) {
		from = out
	}
	b, err = s.newBrief(ids, now, from, &last)
	return b, err == nil, err
}

// lastBrief is the newest brief that can be read, the zero Brief for none,
// and every brief there is, the damaged ones too. out is the end of the
// window of the newest damaged one after it that went out, zero for none.
func (s *Store) lastBrief() (last Brief, out time.Time, all []string, err error) {
	if all, err = s.everyBrief(); err != nil {
		return Brief{}, out, nil, err
	}
	for _, id := range slices.Backward(all) {
		if last, err = s.readBrief(id); !errors.Is(err, ErrDamaged) {
			return last, out, all, err
		}
		if x := s.index[id]; out.IsZero() && x != nil && x.Out {
			out = x.To
		}
	}
	return Brief{}, out, all, nil
}

// carryQueued starts next with the stories queued in last, whole: the
// items they have, the note, the drafts, the draft picked and Tim's own
// wording, each still queued, in Queued's order. The stories last took
// in stay in it, whether it went out or not: what was in the brief on
// its day is what counts, as Tim chose on 19 December 2026 after Kit
// refused the brief of the 17th and its stories came back the next day.
// So does one queued after the email it is in was copied, see copied.
// One taken in after that copy is not in the email, so it is queued in
// next, whenever Tim marks last sent.
// The same news keeps one story ID across briefs, so grouping joins the
// new items of a queued story's news to it, until its news is FreshDays
// old, see Aged. A story whose news turns that old here is carried once
// more, and the next Collect takes it back to Rejected, see
// review.AutoQueue. Only the store writes it,
// as it starts next: nothing above it knows a story came from the brief
// before, as Tim asked on 14 December 2026, but for its note, which
// review finds in the log by Story.WaitedIn, see
// docs/decisions/2026-12-14-a-queued-story-carries-into-the-next-brief.md.
func carryQueued(last, next *Brief) {
	var queued []Story
	need := map[string]bool{}
	for _, st := range last.Stories {
		late := last.Step == StepEmailCopied && last.Sent != nil && len(last.Sent.Order) > 0 && (st.State == StateBrief || st.State == StateAccept)
		if st.State != StateQueued && !late || last.copied(st) {
			continue
		}
		st.State = StateQueued
		st.Items = slices.Clone(st.Items)
		st.Beside = slices.Clone(st.Beside)
		st.Parted = slices.Clone(st.Parted)
		st.Drafts = slices.Clone(st.Drafts)
		st.Apart = slices.Clone(st.Apart)
		st.WaitedIn = append(slices.Clone(st.WaitedIn), last.ID)
		queued = append(queued, st)
		for _, id := range st.Items {
			need[id] = true
		}
	}
	if len(queued) == 0 {
		return
	}
	have := map[string]bool{}
	for _, it := range next.Items {
		have[it.ID] = true
	}
	for _, it := range last.Items {
		if need[it.ID] && !have[it.ID] {
			next.Items = append(next.Items, it)
			have[it.ID] = true
		}
	}
	next.Stories = append(next.Stories, queued...)
	if hand := slices.Clone(last.Hand[StateQueued]); len(hand) > 0 {
		if next.Hand == nil {
			next.Hand = map[string][]string{}
		}
		next.Hand[StateQueued] = hand
	}
}

// briefsSince hands fn the index of every brief of a day from the day
// of since on, in Berlin, oldest first, reading a brief only the first
// time.
func (s *Store) briefsSince(since time.Time, fn func(x *briefIndex)) error {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	ids, err := s.everyBrief()
	if err != nil {
		return err
	}
	day := since.In(Berlin).Format("2006-01-02")
	for _, id := range ids {
		if id[:10] < day {
			continue
		}
		x, err := s.indexOf(id)
		if err != nil {
			return err
		}
		fn(x)
	}
	return nil
}

// PlaceRests is how many briefs after one that ran a place of a dashboard a
// new number of it is no news, see RanPlaces. Tim asked for 5 briefs rather
// than 7 on 19 December 2026: one in a brief is reported.
const PlaceRests = 5

// RanPlaces is the places, Item.Place, of the findings in the stories
// of the back briefs before the brief id, Brief.Order, or of the last
// back briefs when there is no brief id. A brief that did not go out
// counts as one that did: what was in the brief on its day is what
// matters, not whether a mail service sent it, as Tim said on 19
// December 2026 of the brief of the 17th that Kit refused. From their
// index, see indexOf.
func (s *Store) RanPlaces(id string, back int) (map[string]bool, error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	ids, err := s.everyBrief()
	if err != nil {
		return nil, err
	}
	at := slices.Index(ids, id)
	if at < 0 {
		at = len(ids)
	}
	ran := map[string]bool{}
	for _, other := range ids[max(0, at-back):at] {
		x, err := s.indexOf(other)
		if err != nil {
			return nil, err
		}
		if len(x.Briefed) == 0 {
			continue
		}
		places := make(map[string]string, len(x.Items))
		for _, it := range x.Items {
			if it.Place != "" {
				places[it.ID] = it.Place
			}
		}
		for _, story := range x.Briefed {
			for _, item := range story {
				if place := places[item]; place != "" {
					ran[place] = true
				}
			}
		}
	}
	return ran, nil
}

// OutBefore counts the briefs before the brief id that went out, from
// their index, see indexOf.
func (s *Store) OutBefore(id string) (int, error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	ids, err := s.everyBrief()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, other := range ids {
		if other >= id {
			break
		}
		x, err := s.indexOf(other)
		if err != nil {
			return 0, err
		}
		if x.Out {
			n++
		}
	}
	return n, nil
}

// BriefDay is one brief as the calendar shows it: its ID, its day, see
// Brief.Day, how far publishing got, Brief.Step, and whether it went out,
// Brief.Out.
type BriefDay struct {
	ID   string
	Day  time.Time
	Step string
	Out  bool
}

// BriefDays is every brief there is to open, the oldest first, from their index,
// see indexOf, so the calendar opens without reading one whole, issue
// 479.
func (s *Store) BriefDays() ([]BriefDay, error) {
	var out []BriefDay
	err := s.briefsSince(time.Time{}, func(x *briefIndex) {
		if !x.Damaged {
			out = append(out, BriefDay{x.ID, dayOf(x.To), x.Step, x.Out})
		}
	})
	return out, err
}

// Sent is when each brief that went out ended its window, the oldest
// first, from their index, see indexOf. A source's life is counted in
// them, see Data.Age.
func (s *Store) Sent() ([]time.Time, error) {
	var out []time.Time
	err := s.briefsSince(time.Time{}, func(x *briefIndex) {
		if x.Out {
			out = append(out, x.To)
		}
	})
	slices.SortFunc(out, func(a, b time.Time) int { return a.Compare(b) })
	return out, err
}

// Tagged is when each handle was last tagged, by Key, by the briefs
// that went out from the day of since on, but the brief except, from
// their index, see indexOf. A brief going out again is not counted
// against itself.
func (s *Store) Tagged(since time.Time, except string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	err := s.briefsSince(since, func(x *briefIndex) {
		if x.ID == except {
			return
		}
		for _, h := range x.Tagged {
			if at, had := out[h]; !had || x.SendAt.After(at) {
				out[h] = x.SendAt
			}
		}
	})
	return out, err
}

// ItemIDs is the ID of every item of the briefs from the day of since on,
// so a collection drops what it saw before. The items of a brief that was
// damaged before it went out reached nobody, so they are not among them.
func (s *Store) ItemIDs(since time.Time) (map[string]bool, error) {
	seen := map[string]bool{}
	err := s.briefsSince(since, func(x *briefIndex) {
		if x.Damaged && !x.Out {
			return
		}
		for _, it := range x.Items {
			seen[it.ID] = true
		}
	})
	return seen, err
}

// RanItems is the items of every story that was in a brief before the
// brief id, from the day of since on, whether it went out or not, see
// RanPlaces.
func (s *Store) RanItems(id string, since time.Time) (map[string]bool, error) {
	ran := map[string]bool{}
	err := s.briefsSince(since, func(x *briefIndex) {
		if x.ID == id {
			return
		}
		for _, items := range x.Briefed {
			for _, it := range items {
				ran[it] = true
			}
		}
	})
	return ran, err
}

// SourceCount is what one source gave in a stretch of time, as Sources
// shows it.
type SourceCount struct {
	// Items is how many items it gave.
	Items int `json:"items"`
	// InBriefs is how many stories of briefs that went out had an item
	// of it, and Last the end of the window of the newest of those
	// briefs.
	InBriefs int       `json:"in_briefs"`
	Last     time.Time `json:"-"`
	// Judged are the stories with an item of it the judge scored or
	// grouping set aside, each
	// by the end of its brief's window, the oldest first, for Data.Age,
	// see Store.Judged. SourceCounts leaves them out, since Sources does
	// not show them.
	Judged []Judged `json:"-"`
}

// Judged is a story the judge scored or grouping set aside: the end of its brief's window, and
// whether it was weak, see Story.Weak.
type Judged struct {
	At   time.Time
	Weak bool
}

// Weak says the judge found s is not news of Ethereum, or gave it the
// lowest score, or grouping set it aside as not about crypto. A source whose stories are mostly weak is noise in
// Today's lists, see Data.Age.
func (s *Story) Weak() bool { return s.Elsewhere || s.Aside || (s.Score > 0 && s.Score <= WeakScore) }

// WeakScore is the judge's lowest score, the one a weak story has.
const WeakScore = 1

// weakIn is how many of c's judged stories since t there are, and how
// many of them were weak.
func (c SourceCount) weakIn(t time.Time) (judged, weak int) {
	for _, j := range c.Judged {
		if !j.At.After(t) {
			continue
		}
		judged++
		if j.Weak {
			weak++
		}
	}
	return judged, weak
}

// PlaceKind is the kind of place of Item.Place, "" for an item that is
// no finding.
func PlaceKind(place string) string {
	kind, _, _ := strings.Cut(place, "/")
	return kind
}

// PlaceAbout is what a finding's place is about, the last part of
// Item.Place, a chart's subject or a list's row, in small letters with
// a dash for each space, so a list's row "Base" and a chart's "base" are
// about one thing. Two sites that name one thing apart, like
// "Arbitrum One" and "arbitrum", stay two.
func PlaceAbout(place string) string {
	return Named(place[strings.LastIndex(place, "/")+1:])
}

// Named is the name of a chain or an app as two sites are compared by it, in
// small letters with a dash for each space.
func Named(name string) string {
	return strings.ReplaceAll(strings.ToLower(name), " ", "-")
}

// PlaceCount is how the findings of one kind of place fared: how many
// were offered, each once however many briefs carried it, and how many
// ran in a brief.
type PlaceCount struct {
	Offered, Ran int
}

// PlaceCounts is how the findings of each kind of place of each source
// fared in the briefs that went out since since, see PlaceCount. A walk
// draws by it, see internal/sources/data.
func (s *Store) PlaceCounts(since time.Time) (map[int64]map[string]PlaceCount, error) {
	type finding struct {
		source int64
		kind   string
		ran    bool
	}
	findings := map[string]*finding{}
	err := s.briefsSince(since, func(x *briefIndex) {
		if !x.Out || !x.To.After(since) {
			return
		}
		for _, it := range x.Items {
			if kind := PlaceKind(it.Place); kind != "" && findings[it.ID] == nil {
				findings[it.ID] = &finding{source: it.Source, kind: kind}
			}
		}
		for _, story := range x.sent() {
			for _, id := range story {
				if f := findings[id]; f != nil {
					f.ran = true
				}
			}
		}
	})
	out := map[int64]map[string]PlaceCount{}
	for _, f := range findings {
		if out[f.source] == nil {
			out[f.source] = map[string]PlaceCount{}
		}
		c := out[f.source][f.kind]
		c.Offered++
		if f.ran {
			c.Ran++
		}
		out[f.source][f.kind] = c
	}
	return out, err
}

// SourceCounts counts, for every source, the items of the briefs from the
// day of since on, and the stories of those that went out.
func (s *Store) SourceCounts(since time.Time) (map[int64]SourceCount, error) {
	counts := map[int64]SourceCount{}
	// An item in several briefs, a finding offered again, is one item.
	counted := map[string]bool{}
	err := s.briefsSince(since, func(x *briefIndex) {
		from := make(map[string]itemRef, len(x.Items))
		for _, it := range x.Items {
			if it.At.Before(since) {
				continue
			}
			from[it.ID] = it
			if counted[it.ID] {
				continue
			}
			counted[it.ID] = true
			c := counts[it.Source]
			c.Items++
			counts[it.Source] = c
		}
		for _, story := range x.sent() {
			// A story with two items of one source counts once for it.
			once := map[int64]bool{}
			for _, id := range story {
				it, ok := from[id]
				if !ok {
					continue
				}
				c := counts[it.Source]
				if x.To.After(c.Last) {
					c.Last = x.To
				}
				if !once[it.Source] {
					once[it.Source] = true
					c.InBriefs++
				}
				counts[it.Source] = c
			}
		}
	})
	return counts, err
}

// Judged gives, for every source, the stories of the briefs from the day
// of since on that the judge scored or grouping set aside, with an item
// of it from then on,
// each once, by the end of its brief's window, the oldest first. Age
// reads them, see SourceCount.Judged.
func (s *Store) Judged(since time.Time) (map[int64][]Judged, error) {
	out := map[int64][]Judged{}
	// A story in several briefs, one carried over, is judged once.
	seen := map[string]bool{}
	err := s.briefsSince(since, func(x *briefIndex) {
		from := make(map[string]int64, len(x.Items))
		for _, it := range x.Items {
			if !it.At.Before(since) {
				from[it.ID] = it.Source
			}
		}
		for _, story := range x.Judged {
			if seen[story.ID] {
				continue
			}
			seen[story.ID] = true
			once := map[int64]bool{}
			for _, id := range story.Items {
				src, ok := from[id]
				if !ok || once[src] {
					continue
				}
				once[src] = true
				out[src] = append(out[src], Judged{At: x.To, Weak: story.Weak})
			}
		}
	})
	return out, err
}

// Wording is the headline and blurb s runs in: the draft chosen, see
// Chosen, or its own headline and no blurb while it has no draft, and
// whether it has one.
func (s *Story) Wording() (Draft, bool) {
	if d, ok := s.Chosen(); ok {
		return d, true
	}
	return Draft{Headline: s.Headline}, false
}

// Chosen is the wording of s that goes into the brief: Tim's own when he
// chose it, else the draft picked, and false before the first draft.
func (s *Story) Chosen() (Draft, bool) {
	if s.Mine && s.HandEdit != nil {
		return *s.HandEdit, true
	}
	if s.Picked >= 0 && s.Picked < len(s.Drafts) {
		return s.Drafts[s.Picked], true
	}
	return Draft{}, false
}

// Shown is the drafts of s its pane shows as cards: those of Round, by
// their place in Drafts.
func (s *Story) Shown() []int {
	var out []int
	for i, d := range s.Drafts {
		if d.Round == s.Round {
			out = append(out, i)
		}
	}
	return out
}
