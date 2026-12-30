package store

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/grammar"
)

// Research is what research found on a story and where it stands, kept
// on the story so Research again starts where the last run stopped,
// see internal/research. Everything in it came from a page read, the
// file's facts each name theirs.
type Research struct {
	// Maker is the team, company or project whose own work the news is,
	// as research named it, which Find sources looks for the home of once
	// two kept stories name it, see discover's homes.
	Maker string `json:"maker,omitempty"`
	// Core is the news of the story in the words of its source, see
	// stories.News, for research to know what it looks for. Until 28 December
	// 2026 the model wrote it.
	Core string `json:"core,omitempty"`
	// Course is how the number of a data story moved, day by day, worked
	// out from the dashboard's own days, never by the model, see
	// data.Course. Empty for news, and where the days could not be read.
	// CourseDay is the day it broke, zero when no one day did.
	Course    string    `json:"course,omitempty"`
	CourseDay time.Time `json:"course_day,omitzero"`
	// Who is who made the number of a data story move, a line for each, in
	// sentences the app wrote from what the chain or the dashboard says, never
	// by the model, see data.Behind. The drafts read it as it stands, and each
	// is given one of the lines to tell, see stories.movers: noted from a page like any
	// other fact, it was one of 30 and reached one draft of 12. Nobody is
	// what there was to see where nobody worth naming did, for the user alone.
	Who    string `json:"who,omitempty"`
	Nobody string `json:"nobody,omitempty"`
	// Happened is the day the story's news happened and the page that says
	// so, kept only where it was old as research read it, see FreshDays: a
	// post may tell a hack of January as if it were today's. nil for any
	// other story.
	Happened *Happened `json:"happened,omitempty"`
	// Continues are the stories of earlier briefs this one goes on from, the
	// newest first, see research.Continues.
	Continues []Continued `json:"continues,omitempty"`
	// Near are the stories of earlier briefs closest to this one, the closest
	// first, whether it goes on from them or not: the user connects one the
	// app missed from there, see Data.Connected.
	Near []Near `json:"near,omitempty"`
	// Known is what research found for an earlier part of the storyline and the
	// reader needs, in the words of its page, nil for nothing, see
	// memory.Before.
	Known *Known `json:"known,omitempty"`
	// Is says what the thing the story is about is, for one draft to tell,
	// nil where nothing the app reads says so, see research's whatItIs.
	Is *Is `json:"is,omitempty"`
	// Facts are the facts of the file, each with the page behind it.
	Facts []Fact `json:"facts,omitempty"`
	// Bridges holds the one that says why the story happened, none where no
	// page does. A research of before 28 December 2026 has others too, which
	// joined its facts, and nothing reads those.
	Bridges []Bridge `json:"bridges,omitempty"`
	// Questions is every question research asked, open, answered or
	// dead, so none is asked twice.
	Questions []Question `json:"questions,omitempty"`
	// Passed is the questions the story raised that others were asked before,
	// nobody looks for their answers. Which were taken a ChoiceWorth says.
	Passed []Question `json:"passed,omitempty"`
	// Note is Tim's note as it stood when it was last split into its
	// questions, so a note not changed since is not asked about again.
	Note string `json:"note,omitempty"`
	// NoteWay is the way research read that note, counted up when it reads
	// one better, so a note read before is read again.
	NoteWay int `json:"note_way,omitempty"`
	// Trail is every page read, Frontier every link seen but not read.
	Trail    []Read `json:"trail,omitempty"`
	Frontier []Lead `json:"frontier,omitempty"`
	// NewsPages is the links of the pages read that tell the news best beside
	// the story's own, the closest first, for Write and the fact check to read
	// whole, see stories.Nearest. NewsPicked says its last run looked for them, so none
	// means that none is close. One that was stopped did not, and Write looks.
	NewsPages  []string `json:"news_pages,omitempty"`
	NewsPicked bool     `json:"news_picked,omitempty"`
	// Runs is how many runs researched the story, Turns their turns.
	Runs  int `json:"runs,omitempty"`
	Turns int `json:"turns,omitempty"`
	// Ran is when each run started and its drafts landed, the first
	// first, so the story's pane lists what happened when, as Tim chose
	// on 17 December 2026. A research from before then has fewer than
	// Runs, the first runs untimed.
	Ran []Ran `json:"ran,omitempty"`
	// At is when the last run ended.
	At time.Time `json:"at"`
	// Aside says Undo set it aside, as Tim asked on 15 December 2026:
	// Write drafts from the items again, Find sources learns nothing from
	// it, Research again starts afresh, and Redo brings it back.
	Aside bool `json:"aside,omitempty"`
}

// Continued is a story of an earlier brief that another goes on from, by the
// IDs of both, with the headline it was told under. Sent says that brief went
// out: one that did not was told on its day all the same, see EarlierFrom.
type Continued struct {
	Brief    string `json:"brief"`
	Story    string `json:"story"`
	Headline string `json:"headline"`
	Sent     bool   `json:"sent,omitempty"`
}

// Near is a story of an earlier brief close to another: how close, Close, as
// research.Continues measures it, and whether the two share a name, Named.
type Near struct {
	Continued
	Close float64 `json:"close"`
	Named bool    `json:"named,omitempty"`
}

// UnmarshalJSON reads a link as no story. For an hour on 28 December 2026 a
// build of another pull request kept NewsPages as Research.Near, and a brief it
// wrote would be damaged for every build since.
func (n *Near) UnmarshalJSON(raw []byte) error {
	type plain Near
	var link string
	if json.Unmarshal(raw, &link) == nil {
		*n = Near{}
		return nil
	}
	return json.Unmarshal(raw, (*plain)(n))
}

// Is says what Name is in Words, a sentence of Page or the part of it that says so, or
// one of the user's own notes, which has no page, and From the place it was found in, one of the
// Is places below.
type Is struct {
	Name  string `json:"name"`
	Words string `json:"words"`
	Page  string `json:"page,omitempty"`
	From  string `json:"from"`
}

// Where the app found what a thing is, in the order it looks.
const (
	IsNoted = "note"
	IsRead  = "page"
	IsNamed = "list"
)

// Happened is the day some news happened, On, as midnight UTC, and Words,
// the sentence of Page that says so. Latest says no page gives the day itself
// and On is the latest it can have been: a page that told of the news came
// out then, or had that day still to come, see stories.PastDue.
type Happened struct {
	On     time.Time `json:"on"`
	Words  string    `json:"words"`
	Page   string    `json:"page"`
	Latest bool      `json:"latest,omitempty"`
}

// HappenedOn is the day research found the news of s happened, or the latest
// it can have been, where that was old already, see Research.Happened, and
// zero for any other story.
func (s *Story) HappenedOn() time.Time {
	if f := s.Found(); f != nil && f.Happened != nil {
		return f.Happened.On
	}
	return time.Time{}
}

// Found is what research found on s, nil when it found nothing yet or
// was set aside, see Research.Aside. Everything that reads research
// reads it through Found.
func (s *Story) Found() *Research {
	if s.Research == nil || s.Research.Aside {
		return nil
	}
	return s.Research
}

// Ran is one run of research: when it started, and when the drafts
// written from what it found landed, zero while none did.
type Ran struct {
	Start   time.Time `json:"start"`
	Drafted time.Time `json:"drafted,omitzero"`
	// Steps is what the run came to that is no page it read, the first
	// first.
	Steps []Step `json:"steps,omitempty"`
}

// Step is one thing a run of research came to that is no page: What names
// its kind, Words says what it looked for, Found whether it was found, and
// Failed that the look itself went wrong, so nobody knows.
// Note is the words of the user's note it was looked for, see
// Question.Words. Answer is what was found, in the words of the page at
// Link, both empty for nothing, but see StepCheck. Asked and Short are
// Words and Answer as a line of the history has room for them, empty where
// they are short themselves or where the model gave none.
type Step struct {
	What   string    `json:"what"`
	Words  string    `json:"words,omitempty"`
	Note   string    `json:"note,omitempty"`
	Asked  string    `json:"asked,omitempty"`
	Found  bool      `json:"found,omitempty"`
	Failed bool      `json:"failed,omitempty"`
	Answer string    `json:"answer,omitempty"`
	Short  string    `json:"short,omitempty"`
	Link   string    `json:"link,omitempty"`
	At     time.Time `json:"at,omitzero"`
}

// StepReason is why the story's news happened, its answer the sentence of
// the page at its link that says so.
const StepReason = "reason"

// StepWords is the words the drafts are written from, never found: neither
// the story's items nor what research read says what the story is.
const StepWords = "words"

// StepStory is what a data story tells beside its number: who moved it, or
// why. It is in the list only where research found neither and so wrote no
// drafts, its answer what there was to see, see Research.Nobody.
const StepStory = "story"

// StepCheck is the fact check of the drafts, in the list only where it did
// not end whole, Failed, with how far it got in Short, or found no source
// for a sentence that stayed, its Answer, and then again once it found
// nothing. Nothing on the cards says
// it.
const StepCheck = "check"

// StepWhen is the day the story's news happened, in the list only where that
// was old already, see Research.Happened, its answer the sentence of the page
// at its link that says so.
const StepWhen = "when"

// Bridge ties a fact to the story's news: Reason says it is why the news
// happened, and Fact the one of Page that says so, see Research.Why. Words is
// the model's sentence over the two, by which the tie was checked. No draft
// reads it: they get the page's own.
type Bridge struct {
	Words  string `json:"words"`
	Page   string `json:"page"`
	Reason bool   `json:"reason,omitempty"`
	Fact   int    `json:"fact,omitempty"`
	// Short is what the sentence of the fact says, as the history has it on
	// one line.
	Short string `json:"short,omitempty"`
}

// Short is a question of the note with its answer, each in the few words a
// line of the history has room for: Asked, empty where the question is as
// short itself, and Answer, the words of the fact Fact that answer it, or how it begins.
type Short struct {
	Asked  string `json:"asked,omitempty"`
	Answer string `json:"answer,omitempty"`
	Fact   int    `json:"fact"`
}

// StepAnswer is a question of the note, with what answers it. It is kept
// with the run, words and all, so it still says so once the note is changed
// or a later run drops the fact.
const StepAnswer = "answer"

// PageLink is link as a story's research keeps it, so one page under two
// links is one page: https, the host in lower case without www, no fragment,
// no tracking parameters and no slash at the end. Empty for a link that is
// no web page.
func PageLink(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return ""
	}
	u.Scheme = "https"
	u.Host = strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	u.Fragment, u.RawFragment = "", ""
	q := u.Query()
	for k := range q {
		if k = strings.ToLower(k); strings.HasPrefix(k, "utm_") || k == "ref" || k == "ref_src" || k == "fbclid" || k == "gclid" || k == "s" || k == "t" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	if u.Path != "/" {
		u.Path = strings.TrimSuffix(u.Path, "/")
	}
	// A photo or a video of a post on X is the post: its page is the
	// post's text again. 6 of the 16 pages of one story on 21 December
	// 2026 were x.com/<name>/status/<id>/photo/1 to 3, issue 395.
	if u.Host == "x.com" || u.Host == "twitter.com" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) > 3 && parts[1] == "status" && (parts[3] == "photo" || parts[3] == "video") {
			u.Path = "/" + strings.Join(parts[:3], "/")
		}
	}
	return u.String()
}

// Heard says a fact of the file is from the page of link, one the drafts do
// without too, see LeftOut.
func (r *Research) Heard(link string) bool {
	link = PageLink(link)
	return slices.ContainsFunc(r.Facts, func(f Fact) bool { return f.Page == link })
}

// Met says research came across the page of link: it read it, or saw its
// link and left it. A link that is no web page is one it cannot read.
func (r *Research) Met(link string) bool {
	link = PageLink(link)
	return link == "" || slices.ContainsFunc(r.Trail, func(p Read) bool { return p.Link == link }) ||
		slices.ContainsFunc(r.Frontier, func(l Lead) bool { return l.Link == link })
}

// Fact is one thing a page states, in the page's own words, Quote,
// which the page holds, so no fact is made up. Since 21 December 2026
// the quote is the whole sentence, so it keeps what it is about. A fact noted by an
// earlier build also says it in the model's words, Says. The model now
// writes only the quote, the half of a note it wrote twice, as the user
// chose on 19 December 2026. Read it through Words.
type Fact struct {
	// ID is the fact's number in the story's research, never given
	// twice, so a turn's new facts can be counted.
	ID    int    `json:"id"`
	Says  string `json:"says,omitempty"`
	Quote string `json:"quote"`
	// Page is the link of the page it came from, Kind what kind of page
	// that is, see research.KindOf: the closer to the source, the surer.
	Page string `json:"page"`
	Kind string `json:"kind"`
	// Also is every other page that states it, a second source that
	// makes it surer but is no new fact.
	Also []string `json:"also,omitempty"`
	// Joins is how the fact joins the news, as its page says it, one of
	// the kinds below, and empty for a fact of the news itself. It makes no
	// fact the story's reason: that is the one a Bridge holds, see
	// Research.Why.
	Joins string `json:"joins,omitempty"`
	// Before is what the page says right before a fact that joins the news,
	// word for word: "the rescue team had to outbid it" alone says of no
	// one who they are.
	Before string `json:"before,omitempty"`
	// Beside is, for a fact of other news kept beside the story, the page's
	// own sentence that names what the story is about, see
	// research.state.beside. Empty for a fact of the story's own news.
	Beside string `json:"beside,omitempty"`
	// Unnamed is who the story is about that the fact's page never names, as
	// Go read the whole of it. A sentence cut out of its page does not say
	// whose it is: "The operation targeted DevOps personnel" was of another
	// group than the story's, see stories.Lent. Empty for a page that names
	// them all, and nil where that is not known, of a fact kept before this was.
	Unnamed []string `json:"unnamed,omitzero"`
	// Apart says the embedding model puts the fact's page far from the story,
	// see stories.MarkApart. It stays in the file, and no draft is given it,
	// see Research.LeftOut.
	Apart bool `json:"apart,omitempty"`
	// Given are the small facts in Quote the app knows whole, off a dashboard or a
	// list it read itself, for this story or an earlier one. Empty for what anybody
	// else wrote.
	Given []Given `json:"given,omitempty"`
	// Refused says a page gave it as why the news happened and the check found nothing in
	// it that ties to the news, so it is not looked at for that again.
	Refused bool `json:"refused,omitempty"`
	// First is, for a fact read off an earlier brief's story, the fact of that story it
	// is, with the page that said it. Nil for one off any other page.
	First *Known `json:"first,omitempty"`
}

// Known is a fact of an earlier story, as its page says it. Day is when the page
// was published, or else the day of the brief that told the story.
type Known struct {
	Brief string `json:"brief"`
	Story string `json:"story"`
	Fact  int    `json:"fact"`
	Quote string `json:"quote"`
	// Before is the sentence before it on the page, as Fact.Before.
	Before string `json:"before,omitempty"`
	Page   string `json:"page"`
	// Title is the page's own, where the run that read it kept one.
	Title string    `json:"title,omitempty"`
	Day   time.Time `json:"day,omitzero"`
}

// ID names the fact among all stories, in a Choice.
func (k Known) ID() string { return fmt.Sprintf("%s/%d", k.Story, k.Fact) }

// PageOf is the title and the day of the page at link, as the run that read it kept them,
// or as they stood with a sentence of it a question was held against: one from memory or
// off a tool comes of no page the run read. Both are empty where neither has them.
func (r *Research) PageOf(link string) (title string, day time.Time) {
	if i := slices.IndexFunc(r.Trail, func(on Read) bool { return on.Link == link }); i >= 0 {
		title, day = r.Trail[i].Title, r.Trail[i].Day
	}
	for _, q := range r.Questions {
		if i := slices.IndexFunc(q.Held, func(s Sentence) bool { return s.Page == link && s.Title != "" }); title == "" && i >= 0 {
			title, day = q.Held[i].Title, q.Held[i].Day
		}
	}
	return title, day
}

// LeftOut says the drafts of the story do without f: its page is about
// something else, and it is not why the story happened.
func (r *Research) LeftOut(f Fact) bool {
	return f.Apart && !slices.ContainsFunc(r.Bridges, func(b Bridge) bool { return b.Reason && b.Fact == f.ID })
}

// OwnNews is r with the facts of the story's own news alone, without
// those of other news kept beside them, see Fact.Beside, and those of a page
// about something else, see LeftOut. Why the story
// happened is its own, whatever the page tells it beside.
func (r Research) OwnNews() Research {
	why, _ := r.Why()
	r.Facts = slices.DeleteFunc(slices.Clone(r.Facts), func(f Fact) bool { return (f.Beside != "" || r.LeftOut(f)) && f.ID != why.ID })
	return r
}

// Why is the fact that says why the story's news happened, the one its
// Bridge of the reason holds, false for none. A page gives a sentence as the
// reason, Fact.Joins, before the look for it checked it, and a run that is
// stopped or fails never checks it: such a sentence is a fact like any
// other. Whoever asks for the reason asks here, and nowhere else.
func (r *Research) Why() (Fact, bool) {
	for _, b := range r.Bridges {
		if !b.Reason {
			continue
		}
		if i := slices.IndexFunc(r.Facts, func(f Fact) bool { return f.ID == b.Fact }); i >= 0 {
			return r.Facts[i], true
		}
	}
	return Fact{}, false
}

// How a fact joins the news of its story. The page says it, in the words
// kept: a fact out on the same day joins nothing.
const (
	// JoinsReason is why it happened, what caused it or made it possible.
	JoinsReason = "reason"
	// JoinsLed is an earlier event that led up to it.
	JoinsLed = "led"
	// JoinsAdds is what a page says of this very news beyond what its items do, picked for
	// Write beside them. No question asked for it.
	JoinsAdds = "adds"
)

// Words is what the fact states: the model's words for it when it has
// them, from an earlier build, and else the page's own.
func (f Fact) Words() string {
	if f.Says != "" {
		return f.Says
	}
	return f.Quote
}

// What a question that no language model wrote was made of, see Question.Gap: an empty
// place of a fact, who did it or which one, or a name nobody in the story explains.
const (
	GapPlace = "place"
	GapName  = "name"
)

// Question is one question research serves: one of the research
// questions of Settings, Tim's note, or one the story raised.
type Question struct {
	ID   int    `json:"id"`
	Text string `json:"text"`
	// Whole is the question as the language model wrote it, where Text is a
	// shorter one made of it, see grammar.Short.
	Whole string `json:"whole,omitempty"`
	// Parts is Text taken apart, what it asks for, of what, who does it and to
	// whom, and which of these are in doubt. Made as a run ends, nil
	// for a question kept from before 30 December 2026.
	Parts *grammar.Parts `json:"parts,omitempty"`
	// Serves is the research question of Settings it hangs under,
	// counted from 1, 0 for one of Settings itself or Tim's note.
	Serves int `json:"serves,omitempty"`
	// Own says the story raised it, Note that it is Tim's note.
	Own  bool `json:"own,omitempty"`
	Note bool `json:"note,omitempty"`
	// Gap says it was made of what the story leaves open, with no language model, see
	// research.Run.gaps: GapPlace or GapName. Empty for one the model raised.
	Gap string `json:"gap,omitempty"`
	// Reason says it is the story's one question for why it happened, made
	// by the app, asked of every page and answered only by a fact that
	// joins the news as its reason, see Fact.Joins. A story whose news names
	// nothing to ask why of has none, and its pages are asked all the same. It is Note too while the
	// user's note asks just that, so it is never asked twice.
	Reason bool `json:"reason,omitempty"`
	// Subject is what a question of the note is about, a name or a term
	// of the note or the headline, one or two: only a fact that names
	// one answers it, see research's state.answer. None for every other
	// question, and for a note that could not be split.
	Subject []string `json:"subject,omitempty"`
	// Words is the words of the user's note a question of it asks, as the
	// note has them, so whoever reads the question can hold it to them.
	// Empty where the language model gave none the note holds, and such a
	// question never goes to the web.
	Words string `json:"words,omitempty"`
	// Share is Ethereum's share of the part of the industry the story is
	// about, for a question of the note on what the news means for
	// Ethereum, nil for every other: a dashboard's numbers, which back an
	// answer where no page gives one.
	Share *Share `json:"share,omitempty"`
	// From is the fact it grows from, Guess the model's guess at the
	// answer, both for one the story raised.
	From  int    `json:"from,omitempty"`
	Guess string `json:"guess,omitempty"`
	// Grew is what From stated, kept with the question since the fact may leave the
	// file: it is what says what the question was asked of.
	Grew Sentence `json:"grew,omitzero"`
	// Had is the last fact there was when the story raised it, so an answer no newer
	// than that was in hand already, see research.CameOf. 0 for one kept from before
	// 30 December 2026.
	Had int `json:"had,omitempty"`
	// State is open, answered, unfound when no page had a lead to it,
	// dead after DeadPages pages read for it gave nothing, or aside for one
	// nobody asks any more, by the user's word on Memory too.
	State string `json:"state"`
	// Answer is the facts that answer it, once it is answered, and until
	// then those the notes on a page attached to it. For a question of the note,
	// Beside is those of them about something else than its Subject, which
	// the plan tied to it: the file keeps them, and they answer nothing.
	Answer []int `json:"answer,omitempty"`
	Beside []int `json:"beside,omitempty"`
	Short  Short `json:"short,omitzero"`
	// Pages is how many pages were read for it, Dead how many of them
	// gave nothing.
	Pages int `json:"pages,omitempty"`
	Dead  int `json:"dead,omitempty"`
	// Best is the fact the language model picked out of the sentences closest to
	// it as what answers it best, and Sure how sure it was, see ChoiceAnswers. 0
	// for one not held against them, or that none of them answers, whatever
	// Answer has. It is what Write is handed.
	// Day is when the page of it was published, zero where that is not known.
	Best int       `json:"best,omitempty"`
	Sure float64   `json:"sure,omitempty"`
	Day  time.Time `json:"day,omitzero"`
	// Goes says the app goes by Best though another story brought it, on a page that
	// never names whom this one is about: the user said so, or what they said of others
	// speaks for it. So Write is handed it like any other.
	Goes bool `json:"goes,omitempty"`
	// Likely says Best is a guess: one source says so, and neither a second one nor the
	// user has. The question stays open, so research looks on,
	// and no later question takes the answer over. Write is handed it only
	// once the user says it is right, see Confirmed.
	Likely bool `json:"likely,omitempty"`
	// Same names the question of another story it was surely the same as, see AskedOf,
	// whose answer it took with nobody asked, empty for every other. It stays when the
	// user takes that answer away, so their word reaches the first one too.
	Same string `json:"same,omitempty"`
	// Held is the sentences it was held against last, the best first, for the
	// user to say on Memory how near each comes to answering it.
	Held []Sentence `json:"held,omitempty"`
	// Unsaid says a page says that nobody knows it yet or that it was not told,
	// so nobody else is asked in that run. It is no answer.
	Unsaid bool `json:"unsaid,omitempty"`
	// Was is how the app had it before what the user said on Memory changed it,
	// nil where they changed nothing, see review.Guided.
	Was *Guided `json:"was,omitempty"`
}

// HasAnswer says a page answers q, for sure or likely, see Likely.
func (q Question) HasAnswer() bool {
	return q.State == QuestionAnswered || q.Likely && q.State != QuestionAside
}

// OfSettings says q is one of the research questions of Settings.
func (q Question) OfSettings() bool { return !q.Own && !q.Note && !q.Reason }

// OfStory says q is about this story alone, one it raised, the one for
// its reason or one the user's note asks, and may be searched for on the
// web: those of Settings ask for context any page may give. The note's
// were kept from the web until 25 December 2026, so what the user asked
// was the one thing nobody looked for: of the 23 questions of their notes
// in the report of the day before, 7 were answered. The note itself is
// never sent, only its question as it stands, see discover.Finder.Seek.
func (q Question) OfStory() bool { return q.Own || q.Reason || q.Note }

// Asked says q is a question of the note as it stands: one of a note
// rewritten since is set aside.
func (q Question) Asked() bool { return q.Note && q.State != QuestionAside }

// Confirmed says the user said on Memory that Best answers q: the app itself is
// never as sure of an answer, and Was is there where they changed something.
func (q Question) Confirmed() bool { return q.Was != nil && q.Best > 0 && q.Sure == 1 }

// The states of a question. A question set aside is no longer asked: a
// note rewritten or cleared, or a question taken out of Settings. It is
// not served and the file does not name it, and asking it again opens it.
const (
	QuestionOpen     = "open"
	QuestionAnswered = "answered"
	QuestionUnfound  = "unfound"
	QuestionDead     = "dead"
	QuestionAside    = "aside"
)

// Read is a page research read, by its cleaned link and a fingerprint of
// its text, so the same page under two links, or copied onto another
// site, is read once.
type Read struct {
	Link string `json:"link"`
	// Title is the page's own and Day when it was published, both empty where the
	// page says neither and on one read before 30 December 2026. Most sentences of a
	// page name nobody, "The network took in $395k last week", so without them nobody
	// can tell later whom a fact is about, nor of which day it is.
	Title string    `json:"title,omitempty"`
	Day   time.Time `json:"day,omitzero"`
	Print string    `json:"print,omitempty"`
	// Note is why a page that opened was not read, and on one read before
	// 25 December 2026 what it gave, in one line. Facts is how many facts.
	Note  string `json:"note,omitempty"`
	Facts int    `json:"facts,omitempty"`
	// Strayed is how many facts of other news it gave that were left out,
	// since no sentence of the page joins them to the story.
	Strayed int `json:"strayed,omitempty"`
	// Taken says it went into memory whole, to be asked later too, so one that answered
	// nothing yet had something to say all the same.
	Taken bool `json:"taken,omitempty"`
	// Dead says it gave no fact and answered no question, Failed why it
	// could not be read.
	Dead   bool   `json:"dead,omitempty"`
	Failed string `json:"failed,omitempty"`
	// Refused says the site did not let the app read it: it answered with a
	// no, or with a check for robots. What was read then, if anything, is
	// the app's own copy. A paywall or a login is of one page and is said in
	// Failed alone.
	Refused bool `json:"refused,omitempty"`
	// Other says it names nothing the story is about, so the model never
	// read it and it says nothing of its site or its question.
	Other bool `json:"other,omitempty"`
	// Profiles is the accounts on X and Farcaster a page that gave a
	// fact links to, see Profiles, kept so Tags can suggest them.
	Profiles []string `json:"profiles,omitempty"`
	Turn     int      `json:"turn"`
	// Run is the run that read it, from 1, and At when, both zero for a
	// page read before runs kept them, 17 December 2026.
	Run int       `json:"run,omitempty"`
	At  time.Time `json:"at,omitzero"`
	// Lead is how it was found, as its lead stood when it was picked, its
	// Link left out, and Question the question it was read for, so a report
	// says which ways of finding a page pay off. Lead is nil for a page read
	// before 25 December 2026.
	Lead     *Lead `json:"lead,omitempty"`
	Question int   `json:"question,omitempty"`
	// Weighed is what it was picked by, nil where the embedding model did
	// not compare it. Research learns from it, with what the page came to,
	// what each of these is worth.
	Weighed *Weighed `json:"weighed,omitempty"`
}

// Weighed is what was known of a page before it was read: how close it was
// by meaning to the story's news and to the open question it was closest to,
// how many words of the news it shared, and the logarithm of how often pages
// of its form had paid off. How many links away it lay is its Lead's Step.
// Way says how the numbers were made, see weighedWay in internal/research.
type Weighed struct {
	Way   int     `json:"way"`
	News  float64 `json:"news"`
	Asked float64 `json:"asked"`
	Words int     `json:"words"`
	Form  float64 `json:"form"`
}

// Lead is a link research saw and may read: why, from which page, and
// how many links from the story's own items it lies.
type Lead struct {
	Link string `json:"link,omitempty"`
	Why  string `json:"why,omitempty"`
	From string `json:"from,omitempty"`
	// Said is what the page From says where the link stands, where the
	// address has no words of its own, a post's, cut to a line. It is for
	// the run that reads that page and never written: they are the words of
	// others beside a link nobody may open, and a brief keeps its research.
	Said string `json:"-"`
	Step int    `json:"step"`
	// For is the questions it may answer, by ID.
	For []int `json:"for,omitempty"`
}

// TookIn says research took pages of r into memory whole, see Read.Taken, rather than
// having the language model note them.
func (r *Research) TookIn() bool {
	return slices.ContainsFunc(r.Trail, func(p Read) bool { return p.Taken })
}
