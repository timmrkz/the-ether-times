// Package lab tries out on the user's Mac what no other machine can in the time:
// a way of drafting, tried on past stories with its own language model. The
// user asked for it on 27 December 2026: "a bunch of automated tests in the app as a separate page and step, so
// that I can check out a pull request, run the tests, use the internet
// connections that I have". The Laboratory runs them once they are pressed for,
// and a report of a problem carries what came of them. See
// docs/decisions/2026-12-27-a-laboratory-in-the-app.md.
//
// A test comes with the pull request whose question it answers, and goes once
// it is answered: Tests is the whole list, and with none in it the page is not
// in the app. The repository is public, so a case names its story by its
// ID, and never holds a word of a brief.
package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"ethertimes/engine/trace"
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
	// Says is what came of a case in the page's words, Head the head of the
	// column of Outcome.Said, and Means what these words mean, behind the info
	// mark.
	Says  Words  `json:"says"`
	Head  string `json:"head"`
	Means string `json:"means"`
	try   func(ctx context.Context, l *Lab, s asked, c Case) (Outcome, error)
}

// Words are a test's words for what came of a case, "" for what it never comes
// to. Gone and Failed are said the same of every test.
type Words struct {
	Told  string `json:"told,omitempty"`
	Whole string `json:"whole,omitempty"`
	Hole  string `json:"hole,omitempty"`
}

// Case is a story a test is tried on.
type Case struct {
	No           int
	Brief, Story string
}

// What came of a case.
const (
	// Told is a story drafted in every way the test compares, or one whose
	// every detail some page gives.
	Told = "told"
	// Whole is a story all of whose facts are its own, so there is nothing to
	// compare.
	Whole = "whole"
	// Hole is a story research summed up with a detail no page gives, see fillBlanks.
	Hole = "hole"
	// Gone is a story no brief has any more, and Failed work that went wrong.
	Gone   = "gone"
	Failed = "failed"
)

// Outcome is what came of one case, as the page shows it and a report carries
// it.
type Outcome struct {
	No       int    `json:"no"`
	Headline string `json:"headline"`
	// Said is what came of it in numbers, and Apart the pages whose facts were
	// left out, see ownFacts.
	Said  string          `json:"said,omitempty"`
	Apart []stories.Apart `json:"apart,omitempty"`
	Came  string          `json:"came"`
	Why   string          `json:"why,omitempty"`
	Ms    int64           `json:"ms"`
	// Ways are its drafts, by each way they were written.
	Ways []Way `json:"ways,omitempty"`
	// Checks is each sentence research summed the story up in, and what its
	// pages filled in for its details, see fillBlanks.
	Checks []Checked `json:"checks,omitempty"`
}

// Way is one way of drafting a story, by its name, the background it was drafted
// from and the drafts it gave.
type Way struct {
	Name       string        `json:"name"`
	Background string        `json:"background,omitempty"`
	Drafts     []store.Draft `json:"drafts"`
	Ms         int64         `json:"ms"`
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
	// Model is the language model.
	Model stories.Model
	// Embed gives the points of texts, and Close lets go of the embedding model
	// once the run ends. Nil Close has nothing to let go of.
	Embed stories.Embed
	Close func()
	// Turn waits for the turn of the next case and gives it back, so the
	// user's own research is never held up by more than one. Nil never waits.
	Turn func(ctx context.Context) (func(), error)
	// Draft drafts a story of a brief as Write would on a day.
	Draft func(ctx context.Context, brief string, s store.Story, day time.Time) ([]store.Draft, error)
}

// asked is the story of a case.
type asked struct {
	brief string
	// day is when the brief's collection ended.
	day   time.Time
	story store.Story
	// items are those of its brief.
	items []store.Item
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
	o.No, o.Headline, o.Ms = c.No, s.story.Headline, l.Store.Now().Sub(began).Milliseconds()
	return o, nil
}

// find is the story of c in the user's briefs. A story carried on since is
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
	return asked{brief: home, day: b.Window.To, story: b.Stories[i], items: b.Items}, nil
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
