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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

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
	Question     int
	// Pages are the pages known to have the answer, none for a question no
	// page is known for, and Says what only the answer says there, any of
	// them.
	Pages, Says []string
}

// What came of a case.
const (
	// Right is an answer that says what was known, Other one that does not,
	// and Open none. Guess is an answer to a question none was known for.
	Right = "right"
	Other = "other"
	Open  = "open"
	Guess = "guess"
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
	// Searches are the searches made, Picked the pages of theirs the model
	// chose, and Offered and Chosen say a page known to have the answer was
	// among what they gave, and among those chosen.
	Searches []Search `json:"searches,omitempty"`
	Picked   []string `json:"picked,omitempty"`
	Offered  bool     `json:"offered,omitempty"`
	Chosen   bool     `json:"chosen,omitempty"`
	// Read is what became of each page read.
	Read []Page `json:"read,omitempty"`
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

// Page is a page read, how many facts it gave, and why none.
type Page struct {
	Link  string `json:"link"`
	Facts int    `json:"facts"`
	Why   string `json:"why,omitempty"`
}

// Kept is the last run, as it is kept: the build it ran on, and what came of
// the cases of each test, by its key.
type Kept struct {
	Build string               `json:"build"`
	Began time.Time            `json:"began"`
	Ended time.Time            `json:"ended,omitzero"`
	Came  map[string][]Outcome `json:"came"`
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
}

// asked is the question of a case with its story.
type asked struct {
	brief    string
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
	if kept.Left(tests) == 0 {
		kept = Kept{}
	}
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

// one tries the case c of t. Its error is that of a run that was stopped.
func (l *Lab) one(ctx context.Context, t Test, c Case) (Outcome, error) {
	if l.Turn != nil {
		give, err := l.Turn(ctx)
		if err != nil {
			return Outcome{}, err
		}
		defer give()
	}
	ctx, step := trace.Start(ctx, "try a case", trace.Word("test", t.Key), trace.Int("case", c.No))
	began := l.Store.Now()
	s, err := l.find(c)
	o := Outcome{Came: Gone}
	if err == nil {
		if o, err = t.try(ctx, l, s, c); err != nil {
			o.Came = Failed
		}
	}
	step.End(err)
	if ctx.Err() != nil {
		return Outcome{}, ctx.Err()
	}
	if err != nil {
		o.Why = err.Error()
	}
	o.No, o.Headline, o.Question, o.Ms = c.No, s.story.Headline, s.question.Text, l.Store.Now().Sub(began).Milliseconds()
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
	out := asked{brief: home, story: b.Stories[i]}
	for _, q := range out.story.Found().Questions {
		if q.ID == c.Question {
			out.question = q
		}
	}
	if out.question.Text == "" {
		return out, errors.New("its research does not have the question any more")
	}
	for _, it := range b.Items {
		if slices.Contains(out.story.Told(), it.ID) {
			out.items = append(out.items, it)
		}
	}
	return out, nil
}

// ask asks research the question of s again on the pages links, and says what
// came of it.
func (l *Lab) ask(ctx context.Context, s asked, c Case, links []string, o Outcome) (Outcome, error) {
	run := research.Run{Model: l.Model, Slots: l.Slots, Read: l.Read, Now: l.Store.Now}
	if l.Archive != nil {
		run.Archive = l.Archive(s.brief)
	}
	got, err := run.Try(ctx, s.story, s.items, s.question.ID, links)
	if err != nil {
		return o, err
	}
	o.Again = got.Again
	for _, f := range got.Answer {
		o.Answer = append(o.Answer, Said{Words: f.Words(), Page: f.Page})
	}
	for _, r := range got.Read {
		why := r.Failed
		if why == "" {
			why = r.Note
		}
		o.Read = append(o.Read, Page{Link: r.Link, Facts: r.Facts, Why: why})
	}
	o.Came = c.judge(o.Answer)
	return o, nil
}

// judge says what answer is worth.
func (c Case) judge(answer []Said) string {
	switch {
	case len(answer) == 0:
		return Open
	case len(c.Says) == 0:
		return Guess
	}
	for _, a := range answer {
		words := strings.ToLower(a.Words)
		if slices.ContainsFunc(c.Says, func(w string) bool { return strings.Contains(words, strings.ToLower(w)) }) {
			return Right
		}
	}
	return Other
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
