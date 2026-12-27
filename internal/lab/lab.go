// Package lab tries out on the user's Mac what no other machine can: a way of
// finding an answer, tried on stories the app researched, with its own language
// model, its keys and its connection. The user asked for it on 27 December
// 2026: "a bunch of automated tests in the app as a separate page and step, so
// that I can check out a pull request, run the tests, use the internet
// connections that I have". The Laboratory runs them once they are pressed for,
// and a report of a problem carries what came of them. See
// docs/decisions/2026-12-27-a-laboratory-in-the-app.md.
//
// A test comes with the pull request whose question it answers, and goes once
// it is answered: Tests is the whole list, and with none in it the page is not
// in the app. The repository is public, so a case names its story and its
// question by their IDs, and never holds a word of a brief.
package lab

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"ethertimes/engine/trace"
	"ethertimes/internal/research"
	"ethertimes/internal/sources/github"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Test is one thing to find out, over the cases it is tried on.
type Test struct {
	Key string `json:"key"`
	// Tab is its short name, Name the question it answers, Does what it does
	// with each case and Costs what it costs beside time.
	Tab   string `json:"tab"`
	Name  string `json:"name"`
	Does  string `json:"does"`
	Costs string `json:"costs"`
	// Seconds is about how long a case takes, worked out from the timings of
	// the user's Mac before the test ever ran there.
	Seconds int    `json:"seconds"`
	Cases   []Case `json:"-"`
	try     func(ctx context.Context, l *Lab, s asked, c Case) (Outcome, error)
}

// Case is a question research left open.
type Case struct {
	// No is its number in the list the cases were checked by hand in.
	No           int
	Brief, Story string
	// Question is its ID, 0 for a case that is a whole story.
	Question int
	// Pages are the pages known to have the answer, none for a question no
	// page is known for.
	Pages []string
	// Says are the ways the answer may be told: one of them whose every part
	// stands in the sentences research kept, as whole words.
	Says [][]string
}

// What came of a case.
const (
	// Right is an answer that says what was known, Aside such an answer from a
	// page a run of research would have left unread as other news, Other one
	// that does not say it, and Open none. Guess is an answer to a question
	// none was known for, and Had one from what research had, where the pages
	// a search found were tried.
	Right = "right"
	Aside = "aside"
	Had   = "had"
	Other = "other"
	Open  = "open"
	Guess = "guess"
	// Told is a story drafted twice, with what the memory answered and without,
	// and one it answered nothing of is Open.
	Told = "told"
	// Gone is a story or a question no brief has any more, and Failed work
	// that went wrong.
	Gone   = "gone"
	Failed = "failed"
)

// Outcome is what came of one case, as the page shows it and a report carries
// it.
type Outcome struct {
	No       int    `json:"no"`
	Headline string `json:"headline"`
	Question string `json:"question"`
	Came     string `json:"came"`
	Why      string `json:"why,omitempty"`
	Ms       int64  `json:"ms"`
	// Answer is the sentences research kept as the answer. Again says only
	// the look through all it had read found it.
	Answer []Said `json:"answer"`
	Again  bool   `json:"again,omitempty"`
	// Looks are what the language model said each time it was asked of all that
	// was read, in the test of whole pages.
	Looks []research.Look `json:"looks,omitempty"`
	// Searches are the searches made, Picked the pages of theirs the model
	// chose, and Offered and Chosen say a page known to have the answer was
	// among what they gave, and among those chosen.
	Searches []Search `json:"searches,omitempty"`
	Picked   []string `json:"picked,omitempty"`
	Offered  bool     `json:"offered,omitempty"`
	Chosen   bool     `json:"chosen,omitempty"`
	// Read is what became of each page read.
	Read []Page `json:"read,omitempty"`
	// Card is each question a story was asked and what the memory gave, and
	// Plain and Carded its drafts without the answers and with them, see
	// draftTwice. Sentences is how many the memory has and PointsMs how long
	// their points took, for the case that made it.
	Card      []Asked       `json:"card,omitempty"`
	Plain     []store.Draft `json:"plain,omitempty"`
	Carded    []store.Draft `json:"carded,omitempty"`
	Sentences int           `json:"sentences,omitempty"`
	PointsMs  int64         `json:"points_ms,omitempty"`
}

// Said is a sentence and the page that says it.
type Said struct {
	Words string `json:"words"`
	Page  string `json:"page"`
}

// Search is one search and the pages it gave.
type Search struct {
	In    string   `json:"in"`
	Words string   `json:"words"`
	Gave  []string `json:"gave"`
	Why   string   `json:"why,omitempty"`
}

// Page is a page read, how many facts it gave, and why none. Aside says a run
// of research would have left it unread as other news.
type Page struct {
	Link  string `json:"link"`
	Facts int    `json:"facts"`
	Why   string `json:"why,omitempty"`
	Aside bool   `json:"aside,omitempty"`
}

// Kept is the last run, as it is kept: the build it ran on, and what came of
// the cases of each test, by its key. Before are the runs before it, the latest
// first, since an answer that comes and goes shows only over several.
type Kept struct {
	Build  string               `json:"build"`
	Began  time.Time            `json:"began"`
	Ended  time.Time            `json:"ended,omitzero"`
	Came   map[string][]Outcome `json:"came"`
	Before []Kept               `json:"before,omitempty"`
}

// keptBefore is how many runs before the last are kept.
const keptBefore = 4

// Next is the run a press starts after k: k itself where it has cases of tests
// left, and otherwise a new one with k before it.
func (k Kept) Next(tests []Test) Kept {
	if k.Left(tests) > 0 {
		return k
	}
	last := k
	last.Before = nil
	before := append([]Kept{last}, k.Before...)
	return Kept{Before: before[:min(len(before), keptBefore)]}
}

// Lab runs the tests.
type Lab struct {
	Store *store.Store
	Build string
	// Model is the language model, Slots how many asks it answers at once,
	// and Read reads a page, as research does.
	Model stories.Model
	Slots int
	Read  research.Read
	// Archive is the archive of the story of a brief, for how other news
	// writes a word, nil for none.
	Archive func(brief string) *research.Archive
	// GitHub is GitHub's search and Key the user's token for it.
	GitHub github.Reader
	Key    string
	// Wait waits out GitHub's limit of searches, nil for never.
	Wait func(ctx context.Context, d time.Duration) error
	// Turn waits for the turn of the next case and gives it back, so the
	// user's own research is never held up by more than one. Nil never waits.
	Turn func(ctx context.Context) (func(), error)
	// Embed asks the embedding model, nil without one, Close ends it once the
	// run is over, nil where nothing has to, and Draft drafts a
	// story of a brief as Write would on a day, its drafts telling answers too.
	Embed stories.Embed
	Close func()
	Draft func(ctx context.Context, brief string, s store.Story, day time.Time, answers []stories.Answer) ([]store.Draft, error)
	// Memory is what the test of a card searches, made by its first case.
	Memory *Memory
	// give gives back the turn of the case going, nil for none.
	give func()
}

// take waits for a turn of research, for the case going.
func (l *Lab) take(ctx context.Context) error {
	if l.Turn == nil {
		return nil
	}
	give, err := l.Turn(ctx)
	if err == nil {
		l.give = give
	}
	return err
}

func (l *Lab) giveBack() {
	if l.give != nil {
		l.give()
		l.give = nil
	}
}

// waitOut waits for d with the turn given back, so a story of the user's does
// not wait for GitHub, and takes a turn again.
func (l *Lab) waitOut(ctx context.Context, d time.Duration) error {
	l.giveBack()
	if err := l.Wait(ctx, d); err != nil {
		return err
	}
	return l.take(ctx)
}

// asked is the question of a case with its story.
type asked struct {
	brief string
	// last is the latest brief a case of its test is of.
	last string
	// day is when the brief's collection ended.
	day      time.Time
	story    store.Story
	items    []store.Item
	question store.Question
}

// Run runs the cases of tests that kept has nothing of, in their order, or all
// of them anew where it has something of each. It keeps what came of each as it
// ends, so a run stopped goes on from there, and tests a newer build brings are
// run without those before them. told hears it too. A case that goes wrong
// costs no other.
func (l *Lab) Run(ctx context.Context, tests []Test, kept Kept, told func(Kept)) error {
	kept = kept.Next(tests)
	kept.Build, kept.Began, kept.Ended = l.Build, l.Store.Now(), time.Time{}
	came := map[string][]Outcome{}
	for key, had := range kept.Came {
		came[key] = slices.Clone(had)
	}
	kept.Came = came
	for _, t := range tests {
		for _, c := range t.Cases {
			if slices.ContainsFunc(came[t.Key], func(o Outcome) bool { return o.No == c.No }) {
				continue
			}
			o, err := l.one(ctx, t, c)
			if err != nil {
				return err
			}
			came[t.Key] = append(came[t.Key], o)
			if err := l.keep(kept); err != nil {
				return err
			}
			told(kept)
		}
	}
	kept.Ended = l.Store.Now()
	if err := l.keep(kept); err != nil {
		return err
	}
	told(kept)
	return nil
}

// one tries the case c of t. Its error is that of a run that was stopped, or
// that no other case could do without either, see errUnmade.
func (l *Lab) one(ctx context.Context, t Test, c Case) (Outcome, error) {
	if err := l.take(ctx); err != nil {
		return Outcome{}, err
	}
	defer l.giveBack()
	ctx, step := trace.Start(ctx, "try a case", trace.Word("test", t.Key), trace.Int("case", c.No))
	began := l.Store.Now()
	s, err := l.find(c)
	o := Outcome{Came: Gone}
	for _, c := range t.Cases {
		s.last = max(s.last, c.Brief)
	}
	if err == nil {
		if o, err = t.try(ctx, l, s, c); err != nil {
			o.Came = Failed
		}
	}
	step.End(err)
	if ctx.Err() != nil {
		return Outcome{}, ctx.Err()
	}
	if errors.Is(err, errUnmade) {
		return Outcome{}, err
	}
	if err != nil {
		o.Why = err.Error()
	}
	o.No, o.Headline, o.Question, o.Ms = c.No, s.story.Headline, cmp.Or(o.Question, s.question.Text), l.Store.Now().Sub(began).Milliseconds()
	if o.Answer == nil {
		o.Answer = []Said{}
	}
	return o, nil
}

// find is the question of c in the user's briefs. A story carried on since is
// looked for where it went.
func (l *Lab) find(c Case) (asked, error) {
	home := l.Store.Home(c.Brief, c.Story)
	b, err := l.Store.Brief(home)
	if err != nil {
		return asked{}, err
	}
	i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == c.Story })
	if i < 0 || b.Stories[i].Found() == nil {
		return asked{}, errors.New("no brief has this story's research any more")
	}
	out := asked{brief: home, day: b.Window.To, story: b.Stories[i]}
	for _, q := range out.story.Found().Questions {
		if q.ID == c.Question {
			out.question = q
		}
	}
	if c.Question != 0 && out.question.Text == "" {
		return out, errors.New("its research does not have the question any more")
	}
	for _, it := range b.Items {
		if slices.Contains(out.story.Told(), it.ID) {
			out.items = append(out.items, it)
		}
	}
	return out, nil
}

// how is how a question is asked again. With found, the pages are what a search
// found, and only an answer from one of them is one. With whole, it is looked
// for in every sentence that was read, and not in the closest alone.
type how struct{ found, whole bool }

// ask asks research the question of s again on the pages links, and says what
// came of it. No answer where something went wrong is an error, so
// it never reads as an answer that is not there.
func (l *Lab) ask(ctx context.Context, s asked, c Case, links []string, h how, o Outcome) (Outcome, error) {
	run := research.Run{Model: l.Model, Slots: l.Slots, Read: l.Read, Now: l.Store.Now}
	if l.Archive != nil {
		run.Archive = l.Archive(s.brief)
	}
	got, err := run.Try(ctx, s.story, s.items, s.question.ID, links, h.whole)
	if err != nil {
		return o, err
	}
	o.Again, o.Looks = got.Again, got.Looks
	for _, f := range got.Answer {
		o.Answer = append(o.Answer, Said{Words: f.Words(), Page: f.Page})
	}
	wrong := got.Wrong
	if len(wrong) > 0 {
		wrong = []string{"the language model's answer was of no use in " + strings.Join(wrong, " and ")}
	}
	unread := 0
	for _, r := range got.Read {
		o.Read = append(o.Read, Page{Link: r.Link, Facts: r.Facts, Why: cmp.Or(r.Failed, r.Note), Aside: slices.Contains(got.Aside, r.Link)})
		if r.Failed != "" {
			unread++
		}
		if r.Failed != "" && (c.known(r.Link) || unread == len(got.Read)) {
			wrong = append(wrong, r.Link+": "+r.Failed)
		}
	}
	if o.Came = c.judge(o.Answer, o.Read, h.found); o.Came == Open && len(wrong) > 0 {
		return o, errors.New(strings.Join(wrong, ", "))
	}
	return o, nil
}

// judge says what answer is worth, from the pages read or, unless found says
// only those count, from what research had.
func (c Case) judge(answer []Said, read []Page, found bool) string {
	aside, words := false, ""
	for _, a := range answer {
		at := slices.IndexFunc(read, func(p Page) bool { return p.Link == a.Page })
		if at < 0 && found {
			continue
		}
		words += a.Words + "\n"
		aside = aside || at >= 0 && read[at].Aside
	}
	switch {
	case len(answer) == 0:
		return Open
	case words == "":
		return Had
	case len(c.Says) == 0:
		return Guess
	case !slices.ContainsFunc(c.Says, func(parts []string) bool {
		return !slices.ContainsFunc(parts, func(p string) bool { return !says(words, p) })
	}):
		return Other
	case aside:
		return Aside
	}
	return Right
}

// says says part stands in words as a whole: TB is not in outbid, nor 3 TB in
// 2.3 TB or 1.8 in 1.85.
func says(words, part string) bool {
	in, p := []rune(strings.ToLower(words)), []rune(strings.ToLower(part))
	joins := func(edge, next, after rune) bool {
		if unicode.IsDigit(edge) {
			return unicode.IsDigit(next) || (next == '.' || next == ',') && unicode.IsDigit(after)
		}
		return unicode.IsLetter(edge) && unicode.IsLetter(next)
	}
	at := func(i int) rune {
		if i < 0 || i >= len(in) {
			return ' '
		}
		return in[i]
	}
	for i := 0; i+len(p) <= len(in); i++ {
		end := i + len(p)
		if slices.Equal(in[i:end], p) && !joins(p[0], at(i-1), at(i-2)) && !joins(p[len(p)-1], at(end), at(end+1)) {
			return true
		}
	}
	return false
}

// Left is how many cases of tests kept has nothing of.
func (k Kept) Left(tests []Test) int {
	n := 0
	for _, t := range tests {
		for _, c := range t.Cases {
			if !slices.ContainsFunc(k.Came[t.Key], func(o Outcome) bool { return o.No == c.No }) {
				n++
			}
		}
	}
	return n
}

// Last is the last run as it is kept, none where there is none or it cannot
// be read.
func Last(st *store.Store) Kept {
	body, err := st.Lab()
	var k Kept
	if err != nil || json.Unmarshal(body, &k) != nil {
		return Kept{}
	}
	return k
}

func (l *Lab) keep(k Kept) error {
	body, err := json.MarshalIndent(k, "", " ")
	if err != nil {
		return err
	}
	if err := l.Store.KeepLab(body); err != nil {
		return fmt.Errorf("what came of the tests could not be kept: %w", err)
	}
	return nil
}
