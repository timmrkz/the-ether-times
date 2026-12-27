package lab

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// remember puts a brief before the one of opened, with what the app read then.
func remember(t *testing.T) (*store.Store, string) {
	t.Helper()
	st, brief := opened(t)
	before, err := st.NewBrief(noon.Add(-48*time.Hour), noon.Add(-72*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(before.ID, func(b *store.Brief) error {
		b.Items = []store.Item{
			{ID: "old", URL: "https://news.example/wallets", Title: "Wallets get ready", Text: "The sweep threshold is the balance above which a validator is paid out. Wallets show it from January."},
			{ID: "code", URL: "https://github.com/example/specs/pull/1", Title: "Name the sweep threshold", Text: "The sweep threshold is a constant of the specification now."},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return st, brief
}

// points puts a text about the threshold beside every other such text.
func points(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		if out[i] = []float32{0, 1}; strings.Contains(t, "threshold") {
			out[i] = []float32{1, 0}
		}
	}
	return out, nil
}

// A story is drafted without its card and with it, and the card has a sentence
// of an earlier brief under a question a newcomer would ask, never one of the
// story itself nor one of GitHub's.
func TestAStoryIsDraftedWithItsCardAndWithout(t *testing.T) {
	t.Parallel()
	const known = "The sweep threshold is the balance above which a validator is paid out."
	for name, c := range map[string]struct {
		embed  stories.Embed
		picks  string
		came   string
		drafts int
		why    string
	}{
		"an answer":          {embed: points, picks: "1", came: Told, drafts: 2},
		"none that answers":  {embed: points, picks: "0", came: Open},
		"no embedding model": {picks: "1", came: Failed, why: "needs the embedding model"},
		"points missing":     {embed: func(context.Context, []string) ([][]float32, error) { return nil, nil }, picks: "1", came: Failed, why: "gave 0 points"},
		"no such find":       {embed: points, picks: "9", came: Failed, why: "named find 9"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, brief := remember(t)
			var drafted []store.Story
			l := &Lab{Store: st, Embed: c.embed, Model: func(_ context.Context, a stories.Ask) (string, error) {
				if a.Name == "what a newcomer asks" {
					return `{"questions":["What is the sweep threshold?"]}`, nil
				}
				if strings.Contains(a.User, "is live") || strings.Contains(a.User, "constant") || !strings.Contains(a.User, "1. Wallets get ready | "+known) {
					t.Errorf("the finds shown are not those of the day before:\n%s", a.User)
				}
				return `{"answer":` + c.picks + `}`, nil
			}, Draft: func(_ context.Context, id string, s store.Story, day time.Time) ([]store.Draft, error) {
				if id != brief || !day.Equal(noon) {
					t.Errorf("drafted as of %s for %s, want %s for %s", day, id, noon, brief)
				}
				drafted = append(drafted, s)
				return []store.Draft{{Headline: "One"}}, nil
			}}
			o, err := l.one(context.Background(), Test{Key: "card", try: draftTwice}, Case{No: 1, Brief: brief, Story: "s"})
			if err != nil {
				t.Fatal(err)
			}
			if o.Came != c.came || !strings.Contains(o.Why, c.why) || len(drafted) != c.drafts {
				t.Fatalf("came to %s, %q, after %d draftings, want %s, %q after %d", o.Came, o.Why, len(drafted), c.came, c.why, c.drafts)
			}
			if c.came != Told {
				return
			}
			if n := len(drafted[0].Research.Facts); n != 0 {
				t.Errorf("the first drafting was handed %d facts", n)
			}
			if f := drafted[1].Research.Facts; len(f) != 1 || f[0].Quote != known || f[0].Kind != "news of 18 December 2026" {
				t.Errorf("the second drafting was handed %+v", f)
			}
			if o.Question != "2 of 2 questions answered" || o.Sentences == 0 || len(o.Plain) != 1 || len(o.Carded) != 1 {
				t.Errorf("the outcome says %q with %d sentences, %d and %d drafts", o.Question, o.Sentences, len(o.Plain), len(o.Carded))
			}
		})
	}
}

// The points take minutes, and a story of the user's gets the turn meanwhile.
func TestTheMemoryIsMadeWithTheTurnGivenBack(t *testing.T) {
	t.Parallel()
	st, brief := remember(t)
	held := 0
	stop := errors.New("stopped")
	l := &Lab{Store: st, Turn: func(context.Context) (func(), error) { held++; return func() { held-- }, nil },
		Embed: func(context.Context, []string) ([][]float32, error) {
			if held != 0 {
				t.Errorf("%d turns were held while the points were made", held)
			}
			return nil, stop
		}}
	if o, err := l.one(context.Background(), Test{Key: "card", try: draftTwice}, Case{No: 1, Brief: brief, Story: "s"}); err != nil || o.Came != Failed || held != 0 {
		t.Errorf("came to %s with %d turns held, %v", o.Came, held, err)
	}
}
