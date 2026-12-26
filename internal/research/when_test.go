package research

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// truebit is a post of 24 December 2026 that tells the hack of 8 January as
// new, and the page that dates it.
func truebit() (store.Story, []store.Item, pages) {
	it := store.Item{ID: "a", URL: "https://x.example/post", Kind: "post", Title: "A hacker drained $26 million from Truebit", Text: "A hacker drained $26 million from Truebit with tokens he got for free.",
		At: time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC), Links: []string{"https://blocksec.example/truebit"}}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, pages{
		"https://blocksec.example/truebit": {Title: "The Truebit incident", Text: "On January 8, 2026, the Truebit Protocol was exploited for $26 million."},
	}
}

func truebitNotes(user string) string {
	if strings.Contains(user, "On January 8, 2026, the Truebit") {
		return `{"facts":[{"quote":"On January 8, 2026, the Truebit Protocol was exploited for $26 million.","answers":[1]}],"links":[]}`
	}
	return `{"facts":[],"links":[]}`
}

// whenRun researches s with a model that answers the ask for the day of the
// news by day, and says how often it was asked.
func whenRun(t *testing.T, s store.Story, items []store.Item, read pages, notes func(string) string, answer string) (store.Research, Counts, int, error) {
	t.Helper()
	m := &model{narrow: keepAll, plan: noPlan, note: notes}
	asked := 0
	run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Model: func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.User, "The days its pages name:\n") {
			asked++
			if a.Name == "" || a.Try != asked || a.Fits == nil {
				t.Errorf("ask %d is %q, try %d, and says how it went %v", asked, a.Name, a.Try, a.Fits != nil)
			}
			if answer == "" {
				return "", errors.New("the model stopped")
			}
			return answer, nil
		}
		return m.ask(ctx, a)
	}}
	res, c, err := run.Research(context.Background(), s, items)
	return res, c, asked, err
}

// Research says when old news happened, in the list of what it did alone,
// with the page's own sentence, and asks no second time.
func TestResearchFindsTheDayOldNewsHappened(t *testing.T) {
	t.Parallel()
	s, items, read := truebit()
	res, c, asked, err := whenRun(t, s, items, read, truebitNotes, `[[0.03,0.97]]`)
	if err != nil {
		t.Fatal(err)
	}
	const says, page = "On January 8, 2026, the Truebit Protocol was exploited for $26 million.", "https://blocksec.example/truebit"
	if h := res.Happened; asked != 1 || c.Dates != 1 || c.WhenFailed || h == nil || h.On.Format(time.DateOnly) != "2026-01-08" || h.Words != says || h.Page != page {
		t.Fatalf("asked %d times, counts %+v, it keeps %+v", asked, c, h)
	}
	steps := res.Ran[0].Steps
	if got, want := steps[len(steps)-1], (store.Step{What: store.StepWhen, Words: "When did it happen?", Found: true, Answer: says, Short: "8 January 2026, old news", Link: page, At: day}); got != want {
		t.Errorf("the history says %+v, want %+v", got, want)
	}
	s.Research = &res
	again, _, asked, err := whenRun(t, s, items, read, truebitNotes, `[[1,0]]`)
	if err != nil || asked != 0 || again.Happened == nil {
		t.Errorf("a second run asked %d times and keeps %+v, %v", asked, again.Happened, err)
	}
}

// News that is news, or that nothing dates, stays as it was and says
// nothing, and so does one the model gave no fit answer on.
func TestNewsOfTheDayIsNotOld(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer string
		undated      bool
		asked        int
		failed       bool
	}{
		{"the day is of something else", `[[0.9,0.1]]`, false, 1, false},
		{"no answer fits", `[[1]]`, false, tries, true},
		{"nothing names an old day", `[[0,1]]`, true, 0, false},
	} {
		s, items, read := truebit()
		notes := truebitNotes
		if c.undated {
			notes = func(string) string { return `{"facts":[],"links":[]}` }
		}
		res, counts, asked, err := whenRun(t, s, items, read, notes, c.answer)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if asked != c.asked || counts.WhenFailed != c.failed || res.Happened != nil {
			t.Errorf("%s: asked %d times, failed %v, keeps %+v", c.name, asked, counts.WhenFailed, res.Happened)
		}
		for _, step := range res.Ran[0].Steps {
			if step.What == store.StepWhen {
				t.Errorf("%s: the history says %+v", c.name, step)
			}
		}
	}
}

// A story is old by the day of its brief: one of the 14th, researched four
// days later and still open, has news of the 13th.
func TestNewsIsOldByTheDayOfItsBrief(t *testing.T) {
	t.Parallel()
	s, items, _ := truebit()
	const says = "On December 13, 2026, the Truebit Protocol was exploited."
	read := pages{"https://blocksec.example/truebit": {Title: "The Truebit incident", Text: says}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string {
		return `{"facts":[{"quote":"` + says + `","answers":[1]}],"links":[]}`
	}}
	for of, want := range map[time.Time]int{day: 0, day.AddDate(0, 0, 4): 1} {
		run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Day: of, Now: func() time.Time { return day.AddDate(0, 0, 4) }, Model: func(ctx context.Context, a stories.Ask) (string, error) {
			if strings.Contains(a.User, "The days its pages name:\n") {
				return `[[1,0]]`, nil
			}
			return m.ask(ctx, a)
		}}
		if _, c, err := run.Research(context.Background(), s, items); err != nil || c.Dates != want {
			t.Errorf("for the brief of %s it asked about %d days, %v, want %d", of.Format(time.DateOnly), c.Dates, err, want)
		}
	}
}

// The user's own story is what he says it is, and a model that stops keeps
// what the run found.
func TestTheDayIsNotAskedOfTheUsersOwnStory(t *testing.T) {
	t.Parallel()
	s, items, read := truebit()
	own := s
	own.ID = store.OwnPrefix + "mine"
	if res, _, asked, err := whenRun(t, own, items, read, truebitNotes, `[[0,1]]`); err != nil || asked != 0 || res.Happened != nil {
		t.Errorf("asked %d times, %+v, %v", asked, res.Happened, err)
	}
	if res, _, _, err := whenRun(t, s, items, read, truebitNotes, ""); err == nil || len(res.Facts) != 1 {
		t.Errorf("stopped, it keeps %d facts, %v", len(res.Facts), err)
	}
}
