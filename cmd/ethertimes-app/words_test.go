package main

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// toMend is the number of a sentence the fact check asks to be put right.
var toMend = regexp.MustCompile(`"n":\{"const":(\d+)\}`)

// howMany is how many sentences an ask of the fact check is of.
var howMany = regexp.MustCompile(`"minItems":(\d+)`)

// checksWords is a language model that, asked to check sentences, says
// the sources say otherwise of the one that has the words wrong, and
// agrees with the rest. Everything else it answers as standInModel does.
func checksWords(wrong string, asked func(ctx context.Context, sentences string)) stories.Model {
	return func(ctx context.Context, a stories.Ask) (string, error) {
		_, list, ok := strings.Cut(a.User, "The sentences to check:\n")
		if !ok && a.Choices != nil && !howMany.MatchString(a.Schema) {
			// A pick of one thing, the first choice being none of them.
			return "[[1" + strings.Repeat(",0", len(a.Choices)-1) + "]]", nil
		}
		if !ok && a.Choices != nil {
			// The reading of the numbers alone finds each right.
			n, err := strconv.Atoi(howMany.FindStringSubmatch(a.Schema)[1])
			return "[" + strings.TrimSuffix(strings.Repeat("[1,0],", n), ",") + "]", err
		}
		if !ok {
			return standInModel(ctx, a)
		}
		if a.Choices == nil {
			// Asked to put the wrong ones right, it changes each.
			var mends []string
			for _, n := range toMend.FindAllStringSubmatch(a.Schema, -1) {
				mends = append(mends, fmt.Sprintf(`{"n":%s,"says":"x","instead":"The sources say otherwise."}`, n[1]))
			}
			return `{"mends":[` + strings.Join(mends, ",") + `]}`, nil
		}
		if asked != nil {
			asked(ctx, list)
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
		}
		// The odds of right, wrong, unsaid and opinion, for each.
		var odds []string
		for line := range strings.Lines(list) {
			var n int
			if _, err := fmt.Sscanf(line, "%d. ", &n); err != nil {
				continue
			}
			if strings.Contains(line, wrong) {
				odds = append(odds, "[0,1,0,0]")
			} else {
				odds = append(odds, "[1,0,0,0]")
			}
		}
		return "[" + strings.Join(odds, ",") + "]", nil
	}
}

// What the user types is checked against the story's sources once they
// leave the field, as they asked on 23 December 2026, and the sentence
// the sources say otherwise turns red on their card. Left again with the
// same words, nothing is asked, and a sentence put right loses its mark.
// Leaving the field is answered with Today, and a mark the check found
// after it is told.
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
		told  bool
	}
	for _, c := range []typed{
		{"The devnet starts on a Tuesday. I like it.", 1, []string{"The devnet starts on a Tuesday."}, true},
		{"The devnet starts on a Tuesday. I like it.", 1, []string{"The devnet starts on a Tuesday."}, false},
		{"The devnet starts on a Monday. I like it.", 2, []string{}, false},
	} {
		before := len(told())
		if err := s.EditDraft(s.newest(), id, 0, "Devnet date set", c.blurb); err != nil {
			t.Fatal(err)
		}
		if _, err := s.EditDone(s.newest(), id); err != nil {
			t.Fatal(err)
		}
		if got := marks(); len(asked) != c.asks || !slices.Equal(got, c.marks) {
			t.Errorf("%q: %d checks asked, marked %q, want %d and %q", c.blurb, len(asked), got, c.asks, c.marks)
		}
		if got := len(told()) > before; got != c.told {
			t.Errorf("%q: the window was told %v, want %v", c.blurb, got, c.told)
		}
	}
	if strings.Contains(asked[0], "Devnet date set") {
		t.Errorf("the model's own headline is checked again:\n%s", asked[0])
	}
}

// Connecting a story with one of another day changes no words, so Undo and Redo
// of it ask the model nothing, also of a brief whose words nobody can change
// and which were not checked since the app started.
func TestConnectingChecksNoWords(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	s.xSign.background = func(fn func()) { fn() }
	first, id := s.newest(), mustToday(t, s).InBrief[0].ID
	if err := s.EditDraft(first, id, 0, "Devnet date set", "The devnet starts on a Tuesday."); err != nil {
		t.Fatal(err)
	}
	asked := 0
	s.askModel = checksWords("on a Tuesday", func(context.Context, string) { asked++ })
	next, err := s.store.data.NewBrief(testNow.Add(48*time.Hour), testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(next.ID, func(b *istore.Brief) error {
		b.Stories, b.Order = []istore.Story{{ID: "later", State: istore.StateBrief}}, []string{"later"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ShowBrief(first); err != nil {
		t.Fatal(err)
	}
	for _, do := range []func() (review.Today, error){func() (review.Today, error) { return s.Connect(id, next.ID, "later") }, s.UndoAct, s.RedoAct} {
		if _, err := do(); err != nil {
			t.Fatal(err)
		}
	}
	if st, err := s.Story(id); err != nil || len(st.Later) != 1 || asked != 0 {
		t.Errorf("the model was asked %d times, and the story goes on in %+v, %v", asked, st.Later, err)
	}
}

// Undo and Redo bring words back without the marks a check put on them,
// since the log keeps an act as it was made, so the marks are put back,
// and what was found before is not asked again. A note is a source, so
// once it changed the words are checked against it.
func TestTheMarksComeBackWithTheWords(t *testing.T) {
	s, idle, _ := todayWith(t)
	collected(t, s, idle)
	s.xSign.background = func(fn func()) { fn() }
	id := mustToday(t, s).InBrief[0].ID
	asked, wrong := 0, "on a Tuesday"
	s.askModel = func(ctx context.Context, a stories.Ask) (string, error) {
		return checksWords(wrong, func(context.Context, string) { asked++ })(ctx, a)
	}
	marked := func() bool {
		t.Helper()
		st, err := s.Story(id)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(st.Cards, func(c review.Card) bool {
			return c.Picked && slices.Contains(c.Unstated, "The devnet starts on a Tuesday.")
		})
	}
	note := func(text string) func() error {
		return func() error {
			brief := s.shown()
			if err := s.Note(brief, id, text); err != nil {
				return err
			}
			_, err := s.NoteDone(brief, id)
			return err
		}
	}
	for _, c := range []struct {
		name  string
		do    func() error
		mark  bool
		asked int
	}{
		{"typed", func() error {
			if err := s.EditDraft(s.newest(), id, 0, "Devnet date set", "The devnet starts on a Tuesday."); err != nil {
				return err
			}
			_, err := s.EditDone(s.newest(), id)
			return err
		}, true, 1},
		{"undone", func() error { _, err := s.UndoAct(); return err }, false, 1},
		{"done again", func() error { _, err := s.RedoAct(); return err }, true, 1},
		{"noted", func() error { wrong = "nothing"; return note("Its makers moved it to Tuesday.")() }, false, 2},
		{"noted no more", func() error { return note("")() }, true, 2},
	} {
		if err := c.do(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := marked(); got != c.mark || asked != c.asked {
			t.Errorf("%s: marked %v after %d asks, want %v after %d", c.name, got, asked, c.mark, c.asked)
		}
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
		if err := s.EditDraft(s.newest(), id, 0, "Devnet date set", blurb); err != nil {
			t.Fatal(err)
		}
		if _, err := s.EditDone(s.newest(), id); err != nil {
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
