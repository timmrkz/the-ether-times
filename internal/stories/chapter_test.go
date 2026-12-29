package stories

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

func chapters() (Chapter, []Chapter) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	return Chapter{day(26), "The lender closes its bridge", "Deposits stop\ntoday."},
		[]Chapter{{day(21), "A lender votes on closing its bridge", "Holders decide until Tuesday."}, {day(23), "Another lender opens a bridge.", ""}}
}

// The model picks one of the earlier stories by its letter, or none, and one it
// is not sure of, of an earlier one or of none, says nothing.
func TestTheEarlierStoryOneGoesOnFrom(t *testing.T) {
	later, earlier := chapters()
	var asked Ask
	for answer, want := range map[string]int{`[[0.01,0.98,0.01]]`: 0, `[[0,0,1]]`: 1, `[[1,0,0]]`: -1, `[[0.3,0.6,0.1]]`: Unsure, `[[0.6,0.4,0]]`: Unsure} {
		got, _, err := GoesOnFrom(context.Background(), func(_ context.Context, a Ask) (string, error) { asked = a; return answer, nil }, later, earlier)
		if err != nil || got != want {
			t.Errorf("%s is read as %d, %v, want %d", answer, got, err, want)
		}
	}
	for _, want := range []string{"a. 21 December: A lender votes on closing its bridge. Holders decide until Tuesday.\n", "b. 23 December: Another lender opens a bridge. \n", "The new story, 26 December: The lender closes its bridge. Deposits stop today.\n"} {
		if !strings.Contains(asked.User, want) {
			t.Errorf("the ask leaves out %q:\n%s", want, asked.User)
		}
	}
	if !slices.Equal(asked.Choices, []string{"none", "a", "b"}) {
		t.Errorf("it picks from %q", asked.Choices)
	}
}

// An answer of one choice ends by itself, however the model lays it out: cut off
// before its end it has no odds, which stopped Grow on 29 December 2026.
func TestAnAnswerOfOneChoiceHasRoomToEnd(t *testing.T) {
	later, earlier := chapters()
	for _, a := range []Ask{ChapterAsk(later, earlier), HappenedAsk(store.Item{Title: later.Headline}, "", []Dated{{On: later.Day, Facts: []store.Fact{{Says: "It closed."}}}})} {
		// Every letter a token of its own, on lines of their own, and as much
		// again around it.
		if laid := "{\n  \"story\": \"none\"\n}"; a.MaxTokens < 2*len(laid) {
			t.Errorf("%s has room for %d tokens, and an answer may take %d", a.Name, a.MaxTokens, 2*len(laid))
		}
	}
}

func FuzzParseChapter(f *testing.F) {
	f.Add(`[[0,1,0]]`)
	f.Add(`[[2,-1]]`)
	f.Add(`{}`)
	f.Fuzz(func(t *testing.T, answer string) {
		if at, _, err := ParseChapter(answer, 2); at < Unsure || at > 1 || err != nil && at != -1 {
			t.Errorf("%q is read as %d, %v", answer, at, err)
		}
	})
}
