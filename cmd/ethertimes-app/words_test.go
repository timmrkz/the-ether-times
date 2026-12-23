package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"ethertimes/internal/review"
	"ethertimes/internal/stories"
)

// checksWords is a language model that, asked to check sentences, says
// the sources say otherwise of the one that has the words wrong, and
// agrees with the rest. Everything else it answers as standInModel does.
func checksWords(wrong string, asked func(ctx context.Context, sentences string)) stories.Model {
	return func(ctx context.Context, a stories.Ask) (string, error) {
		_, list, ok := strings.Cut(a.User, "The sentences to check:\n")
		if !ok {
			return standInModel(ctx, a)
		}
		if asked != nil {
			asked(ctx, list)
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
		}
		var checks []string
		for line := range strings.Lines(list) {
			n, text, ok := strings.Cut(line, ". ")
			if !ok {
				continue
			}
			verdict := "agrees"
			if strings.Contains(text, wrong) {
				verdict = "differs"
			}
			checks = append(checks, fmt.Sprintf(`{"n":%s,"says":"","verdict":%q}`, n, verdict))
		}
		return `{"checks":[` + strings.Join(checks, ",") + `]}`, nil
	}
}

// What the user types is checked against the story's sources once they
// leave the field, as they asked on 23 December 2026, and the sentence
// the sources say otherwise turns red on their card. Left again with the
// same words, nothing is asked, and a sentence put right loses its mark.
func TestTheUsersWordsAreCheckedOnceTheFieldIsLeft(t *testing.T) {
	s, idle, told := todayWith(t)
	collected(t, s, idle)
	s.xSign.background = func(fn func()) { fn() }
	id := mustToday(t, s).InBrief[0].ID
	var asked []string
	s.askModel = checksWords("on a Tuesday", func(_ context.Context, list string) { asked = append(asked, list) })
	marks := func() []string {
		t.Helper()
		st, err := s.Story(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range st.Cards {
			if c.Picked {
				return c.Unstated
			}
		}
		t.Fatalf("no card picked: %+v", st.Cards)
		return nil
	}
	type typed struct {
		blurb string
		asks  int
		marks []string
	}
	for _, c := range []typed{
		{"The devnet starts on a Tuesday. I like it.", 1, []string{"The devnet starts on a Tuesday."}},
		{"The devnet starts on a Tuesday. I like it.", 1, []string{"The devnet starts on a Tuesday."}},
		{"The devnet starts on a Monday. I like it.", 2, []string{}},
	} {
		before := len(told())
		if err := s.EditDraft(id, 0, "Devnet date set", c.blurb); err != nil {
			t.Fatal(err)
		}
		if err := s.EditDone(id); err != nil {
			t.Fatal(err)
		}
		if got := marks(); len(asked) != c.asks || !slices.Equal(got, c.marks) {
			t.Errorf("%q: %d checks asked, marked %q, want %d and %q", c.blurb, len(asked), got, c.asks, c.marks)
		}
		if len(told()) == before {
			t.Errorf("%q: the window was not told", c.blurb)
		}
	}
	if strings.Contains(asked[0], "Devnet date set") {
		t.Errorf("the model's own headline is checked again:\n%s", asked[0])
	}
}

// A check of words the user has changed since ends, and only the check
// of the words that stand marks them.
func TestACheckOfWordsChangedSinceEnds(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	var runs sync.WaitGroup
	s.xSign.background = func(fn func()) { runs.Go(fn) }
	id := mustToday(t, s).InBrief[0].ID
	began, ended := make(chan struct{}), make(chan struct{})
	s.askModel = checksWords("Tuesday", func(ctx context.Context, list string) {
		if strings.Contains(list, "Tuesday") {
			close(began)
			<-ctx.Done()
			close(ended)
		}
	})
	for i, blurb := range []string{"It starts on a Tuesday.", "It starts on a Monday."} {
		if err := s.EditDraft(id, 0, "Devnet date set", blurb); err != nil {
			t.Fatal(err)
		}
		if err := s.EditDone(id); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			<-began
		}
	}
	<-ended
	runs.Wait()
	if len(s.wordChecks.now) != 0 {
		t.Errorf("%d checks still run", len(s.wordChecks.now))
	}
	if st, err := s.Story(id); err != nil || slices.ContainsFunc(st.Cards, func(c review.Card) bool { return len(c.Unstated) > 0 }) {
		t.Errorf("marked %+v, err %v, want no mark for words that are gone", st.Cards, err)
	}
}
