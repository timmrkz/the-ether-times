// Package lab tries out on the user's Mac what no other machine can: a way of
// drafting, tried on past stories, with its own language model and what it read
// before. The user asked for it on 27 December
// 2026: "a bunch of automated tests in the app as a separate page and step, so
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
	try     func(ctx context.Context, l *Lab, s asked, c Case) (Outcome, error)
}

// Case is a story a test is tried on.
type Case struct {
	No           int
	Brief, Story string
}

// What came of a case.
const (
	// Told is a story drafted twice, with what the memory answered and without,
	// and Open one it answered nothing of.
	Told = "told"
	Open = "open"
	// Gone is a story no brief has any more, and Failed work
	// that went wrong.
	Gone   = "gone"
	Failed = "failed"
)

// Outcome is what came of one case, as the page shows it and a report carries
// it.
type Outcome struct {
	No       int    `json:"no"`
	Headline string `json:"headline"`
	// Question says how many of its questions were answered.
	Question string `json:"question"`
	Came     string `json:"came"`
	Why      string `json:"why,omitempty"`
	Ms       int64  `json:"ms"`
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

// asked is the story of a case.
type asked struct {
	brief string
	// last is the latest brief a case of its test is of.
	last string
	// day is when the brief's collection ended.
	day   time.Time
	story store.Story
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
	out := asked{brief: home, day: b.Window.To, story: b.Stories[i]}
	for _, it := range b.Items {
		if slices.Contains(out.story.Told(), it.ID) {
			out.items = append(out.items, it)
		}
	}
	return out, nil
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
