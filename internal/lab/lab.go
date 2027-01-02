// Package lab tries out on the user's Mac what no other machine can in the time:
// a new way of working, tried on past stories with its own language model. The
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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/memory"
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
	// Try tries one case with what l has. It writes to no story.
	Try func(ctx context.Context, l *Lab, a Asked) (Outcome, error) `json:"-"`
}

// Words are a test's words for what came of a case, "" for what it never comes
// to. Gone and Failed are said the same of every test.
type Words struct {
	Told  string `json:"told,omitempty"`
	Whole string `json:"whole,omitempty"`
}

// Case is a story a test is tried on, or with no Story all the app kept.
type Case struct {
	No           int
	Brief, Story string
}

// What came of a case.
const (
	// Told is a story the test has its answer for.
	Told = "told"
	// Whole is a story the test finds nothing to try on.
	Whole = "whole"
	// Gone is a story no brief has any more, and Failed work that went wrong.
	Gone   = "gone"
	Failed = "failed"
)

// Outcome is what came of one case, as the page shows it and a report carries
// it.
type Outcome struct {
	No       int    `json:"no"`
	Headline string `json:"headline"`
	// Said is what came of it in numbers.
	Said string `json:"said,omitempty"`
	Came string `json:"came"`
	Why  string `json:"why,omitempty"`
	// Light is how the new memory told the story, for the page to play.
	Light *memory.Shone `json:"light,omitempty"`
	// Hidden is what came of hiding words, for the page to show.
	Hidden *Hidden `json:"hidden,omitempty"`
	Ms     int64   `json:"ms"`
}

// Kept is the last run, as it is kept: the build it ran on, and what came of
// the cases of each test, by its key. Before are the runs before it, the latest
// first, since an answer that comes and goes shows only over several.
type Kept struct {
	Build string `json:"build"`
	// Writer is the language model it ran with, as the app calls it. None is known of a run of an earlier build.
	Writer string               `json:"writer,omitempty"`
	Began  time.Time            `json:"began"`
	Ended  time.Time            `json:"ended,omitzero"`
	Came   map[string][]Outcome `json:"came"`
	Before []Kept               `json:"before,omitempty"`
}

// keptBefore is how many runs before the last are kept.
const keptBefore = 4

// By says whether k ran on this build and with this writer.
func (k Kept) By(build, writer string) bool { return k.Build == build && k.Writer == writer }

// Next is the run a press starts after k: k itself where it has cases of tests
// left and ran on the same build with the same writer, and otherwise a new one
// with k before it, so no run holds what two builds or two models came to.
func (k Kept) Next(tests []Test, build, writer string) Kept {
	if len(k.Came) == 0 || k.Left(tests) > 0 && k.By(build, writer) {
		return k
	}
	last := k
	last.Before = nil
	before := append([]Kept{last}, k.Before...)
	return Kept{Before: before[:min(len(before), keptBefore)]}
}

// Paragraphs are what another writer made of the same first blurbs of a case.
type Paragraphs struct {
	No               int    `json:"no"`
	Writer           string `json:"writer"`
	Written          string `json:"written"`
	SentencesWritten string `json:"sentencesWritten"`
}

// Others is what other writers made, in the runs before k, of the stories told
// in the test called key, each writer's latest. A blurb told otherwise since is
// left out, since then the writer would not be the only difference.
func (k Kept) Others(key string) []Paragraphs {
	out := []Paragraphs{}
	for _, o := range k.Came[key] {
		had := map[string]bool{"": true, k.Writer: true}
		for _, run := range k.Before {
			i := slices.IndexFunc(run.Came[key], func(x Outcome) bool {
				return x.No == o.No && x.Light != nil && o.Light != nil && x.Light.Blurb == o.Light.Blurb && x.Light.Sentences == o.Light.Sentences
			})
			if i < 0 || had[run.Writer] {
				continue
			}
			had[run.Writer] = true
			was := run.Came[key][i].Light
			out = append(out, Paragraphs{No: o.No, Writer: run.Writer, Written: was.Written, SentencesWritten: was.SentencesWritten})
		}
	}
	return out
}

// Lab runs the tests.
type Lab struct {
	Store *store.Store
	Build string
	// Writer is what the app calls Model.
	Writer string
	// Model is the language model.
	Model stories.Model
	// Embed gives the points of texts, and Close lets go of the embedding model
	// once the run ends. Nil Close has nothing to let go of.
	Embed stories.Embed
	Close func()
	// Lenses tells a story by its light, from the memory as it stood that day.
	Lenses *memory.Lenses
	// Anew tells it with the core alone.
	Anew *memory.Anew
	// Turn waits for the turn of the next case and gives it back, so the
	// user's own research is never held up by more than one. Nil never waits.
	Turn func(ctx context.Context) (func(), error)
}

// Asked is the story of a case.
type Asked struct {
	Case Case
	// Day is when the collection of its brief ended.
	Day   time.Time
	Story store.Story
	// Items are those of its brief.
	Items []store.Item
}

// Run runs the cases of tests that kept has nothing of, in their order, or all
// of them anew where it has something of each. It keeps what came of each as it
// ends, so a run stopped goes on from there, and another build tries every case
// anew. told hears it too. A case that goes wrong
// costs no other.
func (l *Lab) Run(ctx context.Context, tests []Test, kept Kept, told func(Kept)) error {
	kept = kept.Next(tests, l.Build, l.Writer)
	kept.Writer = l.Writer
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
		if o, err = t.Try(ctx, l, s); err != nil {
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
	o.No, o.Headline, o.Ms = c.No, cmp.Or(o.Headline, s.Story.Headline), l.Store.Now().Sub(began).Milliseconds()
	return o, nil
}

// find is the story of c in the user's briefs. A story carried on since is
// looked for where it went.
func (l *Lab) find(c Case) (Asked, error) {
	if c.Story == "" {
		return Asked{Case: c}, nil
	}
	home := l.Store.Home(c.Brief, c.Story)
	b, err := l.Store.Brief(home)
	if err != nil {
		return Asked{}, err
	}
	i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == c.Story })
	if i < 0 || b.Stories[i].Found() == nil {
		return Asked{}, errors.New("no brief has this story's research any more")
	}
	return Asked{Case: c, Day: b.Window.To, Story: b.Stories[i], Items: b.Items}, nil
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
