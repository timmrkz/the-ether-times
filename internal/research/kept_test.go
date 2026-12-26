package research

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// The app looks through what it kept before the web is asked, though the
// story still has links to read, and the web is asked only for what is open
// after that. "Before Exa is consulted, the app should actually look
// internally because maybe we already have answered the question", as the
// user asked on 25 December 2026.
func TestTheArchiveIsReadBeforeTheWebIsAsked(t *testing.T) {
	t.Parallel()
	// One page of a forum settles a question, where news takes two.
	const team, web = "https://forum.relays.example/who", "https://forum.example/who"
	for _, c := range []struct {
		name, words, kept, says string
		order                   []string
	}{
		{"it answers", "Who runs devnet 3", `{"q1":[1]}`, "The testing team of the foundation runs devnet 3 on its own machines.", []string{team}},
		{"its page does not", "who runs devnet 3?", `{"q1":[1]}`, "Nobody has said a word on who it is that runs devnet 3 for now.", []string{team, "asked", web}},
		{"no passage fits", "Who runs devnet 3?", `{"q1":[]}`, "Nobody has said a word on who it is that runs devnet 3 for now.", []string{"asked", web}},
		{"an answer that does not fit", "Who runs devnet 3?", `none`, "Nobody has said a word on who it is that runs devnet 3 for now.", []string{"asked", web}},
		// A question made from words the note does not have stays on the Mac.
		{"not the user's words", "Who pays for devnet 3?", `{"q1":[1]}`, "Nobody has said a word on who it is that runs devnet 3 for now.", []string{team}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			s.Note = "Who runs devnet 3?"
			read := pages{web: {Title: "Devnet 3", Text: "The testing team of the foundation runs devnet 3 on its own machines."}}
			for i := range 20 {
				link := fmt.Sprintf("https://devnet%d.example/p", i)
				read[link] = Page{Title: "Devnet 3", Text: fmt.Sprintf("Devnet 3 has client number %d on it.", i)}
				items[0].Links = append(items[0].Links, link)
			}
			// The sentence was found for another story of the same day, which
			// the user rejected.
			today := store.Brief{ID: "2026-12-20", Stories: []store.Story{{ID: "other", Research: &store.Research{Facts: []store.Fact{{ID: 1, Quote: c.says, Page: team}}}}}}
			// What the archive has on the headline, which the questions with
			// no lead left are given, says nothing of the note's question.
			earlier := []store.Item{
				{URL: "https://old.example/1", Title: "Devnet 3 starts soon", Text: "Devnet 3 starts when the clients are ready."},
				{URL: "https://old.example/2", Title: "Devnet 3 starts late", Text: "Devnet 3 starts a week late."},
			}
			var order []string
			m := &model{narrow: keepAll, split: func(string) string {
				return `{"questions":[{"words":"` + c.words + `","question":"Who runs devnet 3?","subject":["devnet 3"],"asks":"other"}],"part":"none"}`
			}, kept: func(user string) string {
				if !strings.Contains(user, "q1: Who runs devnet 3?\n1. \""+c.says+"\"") {
					t.Errorf("asked of the archive:\n%s", user)
				}
				return c.kept
			}, plan: func(user string) string {
				return `{"open":[` + answered(user, 7, "The testing team of the foundation runs devnet 3") + `],"own":[]}`
			}, note: func(user string) string {
				page := strings.SplitN(strings.SplitN(user, "Page: ", 2)[1], "\n", 2)[0]
				if page == team || page == web {
					order = append(order, page)
				}
				if says := "The testing team of the foundation runs devnet 3"; strings.Contains(user, says) {
					return `{"facts":[{"quote":"` + says + `","answers":[7]}],"links":[],"note":"who runs it"}`
				}
				if i := strings.Index(user, "Devnet 3 has client number"); i >= 0 {
					return `{"facts":[{"quote":"` + strings.SplitN(user[i:], ".", 2)[0] + `","answers":[]}],"links":[],"note":"a client"}`
				}
				return `{"facts":[],"links":[],"note":"nothing"}`
			}}
			run := Run{Model: m.ask, Read: read.read, Archive: ArchiveFrom(slices.Values([]store.Brief{today, {Items: earlier}}), nil),
				Questions: []string{"Compared to what?", "Why this way?", "What does it cost?", "Who else does it?", "What comes next?", "Who is against it?"},
				Seek: func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
					if len(open) == 0 || open[0].ID != 7 {
						// The story's reason alone is left.
						return nil
					}
					order = append(order, "asked")
					return []store.Lead{{Link: web, Step: 1, For: []int{7}}}
				}}
			res, got, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(order, c.order) {
				t.Errorf("read and asked %q, want %q", order, c.order)
			}
			if q := res.Questions[slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Note })]; q.State != store.QuestionAnswered && c.name != "not the user's words" {
				t.Errorf("the question is %+v, want it answered", q)
			}
			if asks := m.asks["kept"]; got.Turns > maxTurns || asks == 0 || asks > tries {
				t.Errorf("%d turns and %d asks of the archive, want at most %d and one, and one more for an answer that does not fit", got.Turns, asks, maxTurns)
			}
			if picked := c.kept == `{"q1":[1]}`; picked != (got.Kept == 1) {
				t.Errorf("%d pages of the archive counted", got.Kept)
			}
			// What the archive gave is not counted as the web's.
			if web := len(c.order) > 1; web != (len(got.Answer) > 0) {
				t.Errorf("the web is said to have answered with %+v", got.Answer)
			}
		})
	}
}

// A page is shown to the model by the sentences that say most of what the
// question asks, not by its first.
func TestAPassageIsWhereAPageSpeaksOfTheQuestion(t *testing.T) {
	t.Parallel()
	const text = "Markets rose on Monday. The foundation pays for the devnet. Nobody else was named. It pays the client teams of the devnet each month."
	if got, want := passage(text, "Who pays the client teams for the devnet?"), "The foundation pays for the devnet. It pays the client teams of the devnet each month."; got != want {
		t.Errorf("the passage is %q, want %q", got, want)
	}
	// A row kept as a fact is shown whole, its numbers at its end too, and
	// without its mark.
	row := "Base, DEX Volume (24h): $558.31m, " + strings.Repeat("DEX Volume (7d): $3.721b, ", 8) + "DEX Volume (30d): $25.135b"
	if got := passage(store.FactMark+row, "How large is the DEX volume on Base?"); got != row {
		t.Errorf("the passage is %q, want %q", got, row)
	}
}

// What research found in a table for one story is a fact for the next one
// too: as plain text such a row reads like one that lost its columns.
func TestAFactOfATableIsOneAgainFromTheArchive(t *testing.T) {
	t.Parallel()
	facts := []store.Fact{
		{Quote: "Uniswap 50 chains, DEX Volume (24h): $558.31m, DEX Volume (7d): $3.721b, Change (7d): -15.40%, DEX Volume (30d): $25.135b", Page: "https://defillama.example"},
		{Quote: "Ink, Key Metrics: RWA Active AUM $35.4m", Page: "https://defillama.example"},
	}
	got := FactsOf(store.Brief{Stories: []store.Story{{ID: "1", Research: &store.Research{Facts: facts}}}})
	lines := linesOf("", got.pages[0].Text)
	if len(lines) != 2 || lines[0].fact != facts[0].Quote || lines[1].fact != facts[1].Quote || lines[0].text != facts[0].Quote {
		t.Errorf("the lines are %q, want the facts as they were kept", lines)
	}
}

// What a page says of the story is told by the drafts, so it is one of its
// sentences, without the marks its lines have.
func TestWhatAPageSaysOfTheStoryHasNoMarks(t *testing.T) {
	t.Parallel()
	st := &state{subject: subject{names: []string{"Aave"}}, first: map[string]bool{}}
	for text, want := range map[string]string{
		"# Aave pauses its markets after the attack\nIt was a bad week.":       "Aave pauses its markets after the attack",
		"- Aave Horizon now holds $550m of collateral\nMore":                   "Aave Horizon now holds $550m of collateral",
		"|| Chain | Loss of the week | Share\n| Aave on Base | $1m | 5% of it": "",
	} {
		if got := st.beside("https://a.example", Page{Text: text}); got != want {
			t.Errorf("of %q it says %q, want %q", text, got, want)
		}
	}
}

// Facts found for any story are in the archive, each page with all the
// stories kept from it, but none that an earlier brief's story told, which is
// there itself, or that Undo set aside.
func TestTheArchiveHoldsTheFactsOfEveryStory(t *testing.T) {
	t.Parallel()
	a, b := "Goliath quotes its own prices.", "Goliath runs on Ethereum."
	brief := store.Brief{Stories: []store.Story{
		{ID: "1", Research: &store.Research{Facts: []store.Fact{{Quote: a, Page: "https://goliath.example"}, {Quote: "Goliath was told.", Page: "brief:2026-12-18/g"}}}},
		{ID: "2", Research: &store.Research{Facts: []store.Fact{{Quote: b, Page: "https://goliath.example"}, {Quote: a, Page: "https://goliath.example"}}}},
		{ID: "3", Research: &store.Research{Aside: true, Facts: []store.Fact{{Quote: "Goliath is gone.", Page: "https://aside.example"}}}},
	}}
	got := Join(FactsOf(brief)).Search("Goliath", 5, nil)
	if len(got) != 1 || got[0].Link != "https://goliath.example" || got[0].Text != store.FactMark+a+"\n"+store.FactMark+b {
		t.Errorf("the archive has %+v", got)
	}
}
