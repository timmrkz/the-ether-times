package lab

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// remember puts a brief before the one of opened, with what the app read and
// sent then, and one after it. The one of opened has another item that names the
// threshold, and a fact of the story, neither news to it.
func remember(t *testing.T) (*store.Store, string) {
	t.Helper()
	st, brief := opened(t)
	filled := func(at time.Time, fill func(b *store.Brief)) {
		t.Helper()
		b, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *store.Brief) error { fill(b); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	drafted := func(id, blurb string) store.Story {
		return store.Story{ID: id, Headline: "Of " + id, Mine: true, HandEdit: &store.Draft{Headline: "Of " + id, Blurb: blurb}}
	}
	filled(noon.Add(-48*time.Hour), func(b *store.Brief) {
		b.Items = []store.Item{
			{ID: "old", At: noon.Add(-60 * time.Hour), URL: "https://news.example/wallets", Title: "Wallets get ready", Text: known + " Wallets show it from January."},
			{ID: "code", URL: "https://github.com/example/specs/pull/1", Title: "Name the sweep threshold", Text: "The sweep threshold is a constant of the specification now."},
			{ID: "i", URL: "https://news.example/moved", Title: "Soon", Text: "The sweep threshold is live on a test network."},
			{ID: "copy", URL: "https://news.example/sweep", Title: "Copied", Text: "The sweep threshold is copied from the story."},
		}
		sent, held := drafted("sent", "Our readers knew the sweep threshold from this brief."), drafted("held", "The sweep threshold was left out of the brief.")
		carried := drafted("s", "The sweep threshold is told by the story itself.")
		sent.Research = &store.Research{Facts: []store.Fact{{ID: 1, Quote: "The sweep threshold came up in 2024 already.", Page: "https://blog.example/old", Kind: "blog"},
			{ID: 2, Quote: "The sweep threshold is a field of the state.", Page: "https://github.com/example/specs", Kind: "documentation"}}}
		b.Stories, b.Order, b.Step = []store.Story{sent, held, carried}, []string{"sent", "s"}, store.StepSent
	})
	filled(noon.Add(-96*time.Hour), func(b *store.Brief) {
		b.Stories, b.Order = []store.Story{drafted("unsent", "The sweep threshold never went out.")}, []string{"unsent"}
	})
	filled(noon.Add(48*time.Hour), func(b *store.Brief) {
		b.Items = []store.Item{{ID: "new", URL: "https://news.example/after", Title: "Next", Text: "The sweep threshold was raised the week after."}}
	})
	if err := st.UpdateBrief(brief, func(b *store.Brief) error {
		b.Items = append(b.Items, store.Item{ID: "same", URL: "https://news.example/same", Title: "Same day", Text: "The sweep threshold is told the same day."})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return st, brief
}

const known = "The sweep threshold is the balance above which a validator is paid out."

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

// card is the test of a card with one case.
func card(brief string) Test {
	return Test{Key: "card", try: draftTwice, Cases: []Case{{No: 1, Brief: brief, Story: "s"}}}
}

// answered is a model that asks one question and names the find picks.
func answered(picks string, saw func(finds string)) stories.Model {
	return func(_ context.Context, a stories.Ask) (string, error) {
		if a.Name == "what a newcomer asks" {
			return `{"questions":["What is the sweep threshold?"]}`, nil
		}
		saw(a.User)
		return `{"answer":` + picks + `}`, nil
	}
}

// What the memory gives a story is what the app read before its brief and
// sent, with the day of it, and nothing of its own, of its day, of later, of
// GitHub or never sent. Meaning gives it, and words where meaning has none.
func TestTheMemoryGivesWhatWasReadBefore(t *testing.T) {
	t.Parallel()
	want := []string{"Wallets get ready | " + known, "The sweep threshold came up in 2024 already.", "Of sent | Our readers knew the sweep threshold from this brief."}
	for name, embed := range map[string]stories.Embed{
		"by meaning": points,
		"by words": func(_ context.Context, texts []string) ([][]float32, error) {
			// Meaning is of no help here: only those that name no threshold are close.
			out := make([][]float32, len(texts))
			for i, t := range texts {
				if out[i] = []float32{1, 0}; strings.Contains(t, "threshold") && !strings.HasPrefix(t, "Instruct") {
					out[i] = []float32{0, 1}
				}
			}
			return out, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, brief := remember(t)
			finds := ""
			l := &Lab{Store: st, Memory: &Memory{}, Embed: embed, Model: answered("0", func(f string) { finds = f })}
			// Another case is of a later brief, so the memory has this one's day too.
			test := card(brief)
			test.Cases = append(test.Cases, Case{No: 2, Brief: "2026-12-22"})
			if o, err := l.one(context.Background(), test, test.Cases[0]); err != nil || o.Came != Open {
				t.Fatalf("came to %s, %q, %v", o.Came, o.Why, err)
			}
			for _, w := range want {
				if !strings.Contains(finds, w+"\n") {
					t.Errorf("the memory did not give %q:\n%s", w, finds)
				}
			}
			for _, not := range []string{"test network", "constant", "field of the state", "left out", "never went out", "copied from", "story itself", "same day", "week after"} {
				if strings.Contains(finds, not) {
					t.Errorf("the memory gave what says %q:\n%s", not, finds)
				}
			}
			if slices.ContainsFunc(l.Memory.said, func(s sentence) bool { return s.brief >= "2026-12-22" }) {
				t.Error("points were made of a brief no case may read")
			}
		})
	}
}

// A story is drafted without its card and with it, and what came of it says
// nothing on the page that tells the two apart.
func TestAStoryIsDraftedWithItsCardAndWithout(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		picks  string
		came   string
		drafts int
		why    string
	}{
		"an answer":         {picks: "1", came: Told, drafts: 2},
		"none that answers": {picks: "0", came: Open},
		"no such find":      {picks: "9", came: Failed, why: "named find 9"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st, brief := remember(t)
			var handed [][]stories.Answer
			l := &Lab{Store: st, Memory: &Memory{}, Embed: points, Model: answered(c.picks, func(string) {}),
				Draft: func(_ context.Context, id string, s store.Story, day time.Time, answers []stories.Answer) ([]store.Draft, error) {
					if id != brief || s.ID != "s" || !day.Equal(noon) {
						t.Errorf("drafted %s of %s as of %s", s.ID, id, day)
					}
					handed = append(handed, answers)
					return []store.Draft{{Headline: "One"}}, nil
				}}
			o, err := l.one(context.Background(), card(brief), card(brief).Cases[0])
			if err != nil {
				t.Fatal(err)
			}
			if o.Came != c.came || !strings.Contains(o.Why, c.why) || len(handed) != c.drafts || len(o.Answer) != 0 {
				t.Fatalf("came to %s, %q, %+v after %d draftings, want %s, %q after %d", o.Came, o.Why, o.Answer, len(handed), c.came, c.why, c.drafts)
			}
			if c.came != Told {
				return
			}
			if len(handed[0]) != 0 || len(handed[1]) != 1 || !reflect.DeepEqual(handed[1][0].Fact, store.Fact{Quote: known, Page: "https://news.example/wallets", Kind: "news of 18 December 2026", Before: "Wallets get ready"}) {
				t.Errorf("the draftings were handed %+v", handed)
			}
			if o.Question != "2 of 2 questions answered" || o.Sentences == 0 || len(o.Plain) != 1 || len(o.Carded) != 1 {
				t.Errorf("the outcome says %q with %d sentences, %d and %d drafts", o.Question, o.Sentences, len(o.Plain), len(o.Carded))
			}
			for i, f := range o.Card[0].Finds {
				if (f.Words != "") != (i == 0) || f.Page == "" || f.From == "" {
					t.Errorf("find %d is kept as %+v, want the words of the one that answers alone", i+1, f)
				}
			}
		})
	}
}

// An answer names what was asked about, whole, and a like name is another thing.
func TestAnAnswerNamesWhatWasAskedAbout(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		question, answer string
		counts           bool
	}{
		{"What is Project Agorá?", "Figure sells a bond | Agora keeps running its own underwriting.", false},
		{"What is Titan Builder?", "The Geth GigaGas Builder", false},
		{"What is Titan Builder?", "Titan Builder's fees | It builds blocks for others.", true},
		{"What is the Bank of Japan Financial Network System (BOJ-NET)?", "BOJ-NET settles payments between banks.", true},
		{"What is the Bank of Japan Financial Network System (BOJ-NET)?", "A bank in Japan joined a network.", false},
		{"Why did Frax’s token jump on Ethereum?", "Ethereum rose too.", false},
		{"Why did Frax’s token jump on Ethereum?", "Frax is ready for a licence.", true},
		{"When is Ethereum safe from quantum computers?", "Bitcoin is not.", false},
		{"What made transactions so cheap?", "Blobs cut the cost.", true},
	} {
		if got := mentionsAny(c.answer, about(c.question)); got != c.counts {
			t.Errorf("%q answers %q: %v, want %v, of %q", c.answer, c.question, got, c.counts, about(c.question))
		}
	}
	st, brief := remember(t)
	l := &Lab{Store: st, Memory: &Memory{}, Embed: points, Model: func(_ context.Context, a stories.Ask) (string, error) {
		if a.Name == "what a newcomer asks" {
			return `{"questions":["What is the sweep threshold of Example Labs?"]}`, nil
		}
		return `{"answer":1}`, nil
	}, Draft: func(_ context.Context, _ string, _ store.Story, _ time.Time, answers []stories.Answer) ([]store.Draft, error) {
		if len(answers) > 0 && answers[0].Question != "What are the limits of the sweep threshold?" {
			t.Errorf("a draft was handed %+v", answers)
		}
		return nil, nil
	}}
	if o, err := l.one(context.Background(), card(brief), card(brief).Cases[0]); err != nil || o.Question != "1 of 2 questions answered" {
		t.Errorf("of a question on what no sentence names came %q, %v", o.Question, err)
	}
}

// The points take minutes, and a story of the user's gets the turn meanwhile.
// Where they cannot all be made the run ends and its story stays to be tried,
// and the next press makes only those that lack.
func TestTheMemoryGoesOnWhereItStopped(t *testing.T) {
	t.Parallel()
	st, brief := remember(t)
	held, made, broken := 0, 0, true
	turn := func(context.Context) (func(), error) { held++; return func() { held-- }, nil }
	mem := &Memory{}
	l := &Lab{Store: st, Memory: mem, Turn: turn, Model: answered("0", func(string) {}), Embed: func(ctx context.Context, texts []string) ([][]float32, error) {
		if strings.HasPrefix(texts[0], "Instruct") {
			return points(ctx, texts)
		}
		if held != 0 {
			t.Errorf("%d turns were held while the points were made", held)
		}
		if broken {
			return nil, errors.New("the server is gone")
		}
		made += len(texts)
		return points(ctx, texts)
	}}
	last := Kept{}
	told := func(k Kept) { last = k }
	tests := []Test{card(brief)}
	if err := l.Run(context.Background(), tests, last, told); err == nil || !strings.Contains(err.Error(), "the server is gone") || last.Left(tests) != 1 || held != 0 {
		t.Fatalf("the run ended with %v, %d stories left and %d turns held", err, last.Left(tests), held)
	}
	// One of the sentences got its point before the server went.
	mem.points = [][]float32{{0, 1}}
	broken = false
	if err := l.Run(context.Background(), tests, last, told); err != nil || last.Left(tests) != 0 || last.Ended.IsZero() {
		t.Fatalf("the next run ended with %v, %d stories left", err, last.Left(tests))
	}
	if made != len(mem.said)-1 {
		t.Errorf("%d points were made, want the %d that lacked", made, len(mem.said)-1)
	}
	if err := (&Lab{Store: st, Memory: &Memory{}}).Run(context.Background(), tests, Kept{}, told); err == nil || !strings.Contains(err.Error(), "needs the embedding model") {
		t.Errorf("without the embedding model the run ended with %v", err)
	}
}
