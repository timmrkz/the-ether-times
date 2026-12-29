package research

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// noReason is the step of a run that found no page that says why the story
// happened.
func noReason(at time.Time) store.Step {
	return store.Step{What: store.StepReason, Words: reasonWords, At: at}
}

// tiedBy ties the news to the first page sentence that holds quote, by says.
func tiedBy(quote, cause, says string) func(string) string {
	return func(user string) string {
		id := 0
		for line := range strings.Lines(user) {
			n, words, _ := strings.Cut(line, ". ")
			if i, err := strconv.Atoi(n); err == nil && id == 0 && strings.Contains(words, quote) {
				id = i
			}
		}
		return fmt.Sprintf(`{"fact":%d,"cause":%q,"says":%q}`, id, cause, says)
	}
}

// A reason worded so that it gives a thing of the news to another is not
// held, "Lido's breach forces Launchnodes to exit", though the fact check is sure
// of it, but what the page says is still why it happened: it stays marked
// as a reason, for the next run to word.
func TestAReasonThatBlamesAnotherIsWordedAgain(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/exit", "Launchnodes left Lido because an investigation found a breach of its own systems."
	it := store.Item{ID: "n", URL: page, Title: "Launchnodes leaves Lido after a breach", At: day, Text: reason}
	core := func(user string) string { return strings.Replace(keepAll(user), "A devnet started", it.Title, 1) }
	m := &model{plan: noPlan, narrow: core, whose: func(string) string { return `{"whose":["Launchnodes"]}` }, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` },
		why:  func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` },
		tied: tiedBy(reason, "a breach", "Launchnodes left because Lido's breach was found by an investigation.")}
	res, c, err := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Read: pages{page: {Text: reason}}.read}.Research(context.Background(), store.Story{ID: "s", Items: []string{"n"}, Headline: it.Title}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Bridges) != 0 || c.ReasonAnother != 1 || !c.ReasonFailed {
		t.Errorf("the bridges are %+v, counted %d, failed %v, want none, one and a reason to word again", res.Bridges, c.ReasonAnother, c.ReasonFailed)
	}
	if !slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.Joins == store.JoinsReason }) {
		t.Errorf("no fact is marked as the reason any more: %+v", res.Facts)
	}
}

// What only a page on another tells is given to nobody else as
// the reason of the story, though the fact check is sure of it. It is there for
// the check with a page that names the story's own.
func TestAReasonGivesNobodyWhatAPageTellsOfAnother(t *testing.T) {
	t.Parallel()
	const own, other = "https://news.example/theft", "https://news.example/other"
	const reason = "The operation lasted a year because victims downloaded infected repositories."
	it := store.Item{ID: "a", URL: own, Title: "Facehawk theft grows", At: day, Text: "The Facehawk theft at an exchange lasted a year."}
	facts := []store.Fact{{ID: 1, Quote: it.Text, Page: own}, {ID: 2, Quote: reason, Page: other, Joins: store.JoinsReason}}
	for name, unnamed := range map[string][]string{"a page that names it": nil, "a page that never does": {"Facehawk"}} {
		res := store.Research{Core: "Facehawk robbed an exchange.", Facts: slices.Clone(facts)}
		res.Facts[1].Unnamed = unnamed
		st := newState(&res, store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, nil, nil)
		m := &model{tied: tiedBy(reason, "downloaded infected repositories", "The Facehawk theft lasted a year because victims downloaded infected repositories.")}
		c := new(Counts)
		why, err := Run{Model: m.ask}.tie(t.Context(), st, c)
		if err != nil {
			t.Fatal(err)
		}
		if want := 1 - len(unnamed); len(why) != want || (c.Lent > 0) != (want == 0) {
			t.Errorf("%s gave the reasons %+v, %d left out, want %d", name, why, c.Lent, want)
		}
	}
}

// A sentence found as the reason alone keeps whom its page never names.
func TestAReasonKeepsWhomItsPageNeverNames(t *testing.T) {
	t.Parallel()
	const own, other, reason = "https://news.example/exit", "https://news.example/other", "Ravenode left Lido because an investigation found a breach of its own systems."
	it := store.Item{ID: "n", URL: own, Title: "Launchnodes leaves Lido", At: day, Text: "Launchnodes leaves Lido.", Links: []string{other}}
	m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":"a page"}` },
		why: func(user string) string {
			if !strings.Contains(user, reason) {
				return `{"why":[]}`
			}
			return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}`
		},
		tied: tiedBy(reason, "a breach", "Launchnodes left Lido because an investigation found a breach.")}
	res, _, err := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Read: pages{own: {Text: it.Text, Links: it.Links}, other: {Text: reason}}.read}.Research(t.Context(), store.Story{ID: "s", Items: []string{"n"}, Headline: it.Title}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Facts) != 1 || !slices.Equal(res.Facts[0].Unnamed, []string{"Launchnodes"}) {
		t.Errorf("the facts are %+v, want the reason, of a page that never names Launchnodes", res.Facts)
	}
}

// A reason an earlier run kept goes once its page is known to leave out the one
// it gives its words to.
func TestAnOldReasonIsHeldToItsPage(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/other", "The operation lasted because victims downloaded infected repositories."
	it := store.Item{ID: "a", URL: "https://news.example/theft", Title: "Facehawk theft grows", At: day, Text: "The Facehawk theft lasted a year."}
	st := newState(&store.Research{}, store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, nil, nil)
	st.unnamed[page] = []string{"Facehawk"}
	st.res.Facts = []store.Fact{st.factOf(page, reason)}
	old := []store.Bridge{{Words: "The Facehawk theft lasted because victims downloaded infected repositories.", Page: page, Reason: true, Fact: st.res.Facts[0].ID}}
	if got := st.stillHeld(old); len(got) != 0 {
		t.Errorf("the old reason %+v is kept", got)
	}
	st.note = "Victims downloaded infected repositories."
	if got := st.stillHeld(old); len(got) != 1 {
		t.Errorf("an old reason whose words the note has too is gone")
	}
	st.note = ""
	st.res.Facts[0].Unnamed = nil
	if got := st.stillHeld(old); len(got) != 1 {
		t.Errorf("an old reason of a page nobody knows that of is gone")
	}
}

// An answer found on a page later keeps whom that page never names, as every
// fact does.
func TestAnAnswerFoundLaterKeepsWhomItsPageNeverNames(t *testing.T) {
	t.Parallel()
	const page = "https://news.example/other"
	st := newState(&store.Research{}, store.Story{ID: "s"}, nil, nil, nil)
	st.unnamed[page] = []string{"Facehawk"}
	st.res.Questions = []store.Question{{ID: 1, State: store.QuestionOpen}}
	st.answeredBy(1, again{page: page, words: "The operation used fake job interviews."})
	if len(st.res.Facts) != 1 || !slices.Equal(st.res.Facts[0].Unnamed, []string{"Facehawk"}) {
		t.Errorf("the answer is kept as %+v, want whom its page never names", st.res.Facts)
	}
}

// A model that fails as it looks for the reason ends the run as one that
// fails anywhere else does, with what its turns found.
func TestAModelThatFailsAtTheReasonKeepsTheTurns(t *testing.T) {
	t.Parallel()
	s, items, read, m, _ := eigenReason()
	broken := errors.New("the model is gone")
	run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Model: func(ctx context.Context, a stories.Ask) (string, error) {
		if a.System == reasonSystem {
			return "", broken
		}
		return m.ask(ctx, a)
	}}
	res, c, err := run.Research(context.Background(), s, items)
	if !errors.Is(err, broken) || c.Turns == 0 || len(res.Facts) != 2 || res.At.IsZero() {
		t.Errorf("%d turns, %d facts, %v, want the turns kept beside the error", c.Turns, len(res.Facts), err)
	}
}

// Why a story happened is a bridge from the page's sentence to the news, for news and for a data story alike, and the history of research says
// it in the page's words: "we need, that we find bridges for data stories.
// But those bridges obviously must be fact-based and true", and "use the
// research history", the user on 25 December 2026. A sentence in doubt, one
// that says more than the page or one that names no cause leaves the story
// with no reason, in its file and in the history.
func TestTheReasonOfAStoryIsWhatAPageSays(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/rescue", "Titan Builder earned 2,200 ETH on 18 December because a rescue team paid it to be first."
	const says = "Fees paid to Titan Builder rose 236 % in a week because a rescue team paid it 2,200 ETH to be first."
	news := store.Item{ID: "n", URL: page, Title: "Fees paid to Titan Builder up 236 % in a week", At: day, Text: reason}
	finding := news
	finding.Kind, finding.Place = "finding", "protocol-fees/titan-builder"
	for _, c := range []struct {
		name  string
		item  store.Item
		says  string
		cause string
		odds  string
		// kept says the sentence is held as the story's reason.
		kept bool
		// lost is what the log says became of the page's reason.
		lost string
	}{
		{"news", news, says, "a rescue", "", true, ""},
		{"a data story", finding, says, "a rescue", "", true, ""},
		// Fraxtal's token is Frax's, and a reason on it may name either.
		{"by another name", finding, strings.Replace(says, "Titan Builder", "the builder", 1), "a rescue", "", true, ""},
		{"in doubt", finding, says, "a rescue", "[[0.5,0.5,0,0]]", false, LostDoubted},
		{"a number no page says", finding, strings.Replace(says, "2,200", "3,300", 1), "a rescue", "", false, LostUnread},
		{"no cause", finding, says, "", "", false, LostNoCause},
		{"the news again", finding, "Fees paid to Titan Builder rose 236 % in a week because they reached 236 % more than before.", "a rescue", "", false, LostUnread},
		// The cause may state an amount of money the news does.
		{"the same amount", news, "Fees paid to Titan Builder reached 2,200 ETH because a rescue team paid it 2,200 ETH.", "a rescue", "", true, ""},
		// The hack of another week, on a page beside the news of this one.
		{"other news", news, "A protocol compromise occurred because a rescue team was first.", "a rescue", "", false, LostUnread},
		// The headline of a release is often its code name alone.
		{"a name of its items", store.Item{ID: "n", URL: page, Title: "geth: Earl of Earth", At: day, Text: reason}, "The Titan rescue came first because a team paid 2,200 ETH.", "a rescue", "", true, ""},
		{"no because", finding, "Fees paid to Titan Builder rose 236 % in a week.", "a rescue", "", false, LostUnread},
		{"none", finding, "", "", "", false, LostNoCause},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var asked string
			m := &model{plan: noPlan, narrow: keepAll, odds: c.odds, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` },
				why: func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` },
				tied: func(user string) string {
					asked = user
					return tiedBy(reason, c.cause, c.says)(user)
				}}
			post := page
			if c.item.Kind == "finding" {
				post = "https://news.example/post"
			}
			run := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day },
				Archive: Join(ItemsOf(store.Brief{Items: []store.Item{{ID: "p", URL: post, Title: "Titan Builder earned fees for a rescue", At: day, Text: reason}}})),
				Numbers: func(context.Context, store.Item) data.Behind {
					return data.Behind{Course: data.Course{Shape: data.CourseDay, Day: day, Text: "One day made it."}}
				},
				Read: pages{page: {Text: reason}, post: {Text: reason}}.read}
			res, got, err := run.Research(context.Background(), store.Story{ID: "s", Items: []string{"n"}, Headline: c.item.Title}, []store.Item{c.item})
			if err != nil {
				t.Fatal(err)
			}
			if got.Reasons != 1 || !strings.Contains(asked, "The news: "+c.item.Title) || !strings.Contains(asked, "1. "+reason+"\n") {
				t.Fatalf("%d reasons, and the ask reads\n%s", got.Reasons, asked)
			}
			if got.ReasonLost != c.lost {
				t.Errorf("the log says of the reason %q, want %q", got.ReasonLost, c.lost)
			}
			// One day explains itself, not the month, so only its news is
			// told to say what the number did that day.
			if strings.Contains(asked, tiedDay) != (c.item.Kind == "finding") {
				t.Errorf("a %s of one day is asked\n%s", c.item.Kind, asked)
			}
			var want []store.Bridge
			if c.kept {
				want = []store.Bridge{{Words: c.says, Page: post, Reason: true, Fact: 1}}
			}
			if !slices.Equal(res.Bridges, want) {
				t.Errorf("the bridges are %+v, want %+v", res.Bridges, want)
			}
			why := store.Step{What: store.StepReason, Words: reasonWords}
			if c.kept {
				why.Found, why.Answer, why.Link = true, reason, post
			}
			if joins := res.Facts[0].Joins == store.JoinsReason; joins != c.kept {
				t.Errorf("the fact is kept as the reason %v, want %v", joins, c.kept)
			}
			why.At = res.At
			if !slices.Equal(res.Ran[0].Steps, []store.Step{why}) {
				t.Errorf("the history says %+v, want %+v", res.Ran[0].Steps, why)
			}
		})
	}
}

// A note that asks why the news happened has a row of its own in the
// history, so the reason every story has says it no second time. Once the
// note asks something else, it is back.
func TestAReasonTheNoteAsksForIsSaidOnce(t *testing.T) {
	t.Parallel()
	for is, want := range map[string]int{store.QuestionUnfound: 0, store.QuestionAside: 1} {
		st := &state{core: "a number", res: &store.Research{Questions: []store.Question{{ID: 1, Reason: true, Note: true, State: is}}}}
		if got := st.steps(Counts{}); len(got) != want {
			t.Errorf("a question %s gives the rows %+v, want %d", is, got, want)
		}
	}
}

// A reason is held to the words of pages alone. The headline may be the
// model's, and what it made up there is no source: the check of the facts was once sure of a
// loss only the model's own words told.
func TestAReasonIsHeldToThePagesAlone(t *testing.T) {
	t.Parallel()
	s, items, read, m, reason := eigenReason()
	s.Headline = "EigenDA lost its largest customer"
	var held string
	run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Model: func(ctx context.Context, a stories.Ask) (string, error) {
		if a.System == reasonSystem && a.Choices != nil {
			held = a.User
		}
		return m.ask(ctx, a)
	}}
	if _, _, err := run.Research(t.Context(), s, items); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(held, "largest customer") || !strings.Contains(held, reason) {
		t.Errorf("the reason is held to\n%s\nwant the page's words and not the headline", held)
	}
}

// A reason no draft may tell, of a page about something else or one that never
// names whom the story is of, is not said to be found, and its question is open
// to the next run.
func TestAReasonNoDraftMayTellIsNotFound(t *testing.T) {
	t.Parallel()
	const page = "https://news.example/other"
	for name, c := range map[string]struct {
		apart   bool
		unnamed []string
		found   bool
	}{
		"of the story":              {false, []string{}, true},
		"of something else":         {true, []string{}, false},
		"that leaves the story out": {false, []string{"Eigen Labs"}, false},
	} {
		st := &state{res: &store.Research{
			Facts:     []store.Fact{{ID: 1, Quote: "Its customers are too few.", Page: page, Joins: store.JoinsReason, Apart: c.apart, Unnamed: c.unnamed}},
			Bridges:   []store.Bridge{{Reason: true, Fact: 1, Page: page}},
			Questions: []store.Question{{ID: 1, Text: reasonWords, Reason: true, State: store.QuestionAnswered, Answer: []int{1}}},
		}}
		answerReason(st.res)
		if got := st.res.Questions[0].State; (got == store.QuestionAnswered) != c.found || (got == store.QuestionUnfound) == c.found {
			t.Errorf("a reason %s: its question is %s", name, got)
		}
		if steps := st.steps(Counts{}); len(steps) != 1 || steps[0].Found != c.found || strings.Contains(steps[0].Answer, "too few") != c.found {
			t.Errorf("a reason %s: the history says %+v", name, steps)
		}
	}
}

// A look for the reason that goes wrong loses none the file holds, and with
// none the history says it failed, not that no page says why.
func TestALookForTheReasonThatFailsLosesNone(t *testing.T) {
	t.Parallel()
	const page, reason = "https://news.example/plan", "Eigen Labs closes EigenDA because its customers are too few."
	const held = "Eigen Labs closes EigenDA because its customers are too few."
	it := store.Item{ID: "a", URL: page, Title: "Eigen Labs closes EigenDA", Text: reason}
	for _, before := range []bool{false, true} {
		s := store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}
		if before {
			s.Research = &store.Research{Facts: []store.Fact{{ID: 1, Quote: "Its customers are too few.", Page: page, Joins: store.JoinsReason, Unnamed: []string{}}}, Bridges: []store.Bridge{{Words: held, Page: page, Reason: true, Fact: 1}}}
		}
		m := &model{plan: noPlan, narrow: keepAll, tied: func(string) string { return "too few" },
			note: func(string) string {
				return `{"facts":[{"quote":"Eigen Labs closes EigenDA","answers":[]}],"links":[],"note":""}`
			},
			why: func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` }}
		res, c, err := Run{Model: m.ask, Read: pages{page: {Text: reason}}.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, []store.Item{it})
		if err != nil {
			t.Fatal(err)
		}
		if kept := len(res.Bridges) == 1 && res.Bridges[0].Words == held; !c.ReasonFailed || kept != before || res.Ran[0].Steps[0].Found != before || res.Ran[0].Steps[0].Failed == before {
			t.Errorf("with a reason before %v the run keeps %+v and says %+v", before, res.Bridges, res.Ran[0].Steps)
		}
	}
}

// The model says why twice, the second time with less of the news in it, and
// the first the check is sure of is the reason: a true one fell with a wrong
// detail of the news beside it, report of 25 December 2026. In doubt of both
// there is none.
func TestAReasonBesideAWrongDetailIsToldWithoutIt(t *testing.T) {
	t.Parallel()
	const full, short = "Eigen Labs and Succinct close EigenDA because its customers are too few.", "Eigen Labs closes EigenDA because its customers are too few."
	for odds, want := range map[string]string{
		"[[1,0,0,0],[1,0,0,0]]":         full,
		"[[0.1,0.9,0,0],[1,0,0,0]]":     short,
		"[[0.1,0.9,0,0],[0.5,0.5,0,0]]": "",
	} {
		s, items, web, m, _ := eigenReason()
		m.odds = odds
		m.tied = func(user string) string {
			return strings.TrimSuffix(tiedBy("too few", "its customers are too few", full)(user), "}") + `,"short":"` + short + `"}`
		}
		res, c, err := Run{Model: m.ask, Read: web.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, b := range res.Bridges {
			got = b.Words
		}
		if got != want || (c.ReasonLost == LostDoubted) != (want == "") {
			t.Errorf("sure by %s, the reason is %q and lost is %q, want %q", odds, got, c.ReasonLost, want)
		}
	}
}

// The short sentence of a number one day moved leaves out the day, and that
// day's news would explain the whole week. A page that says why one number
// changed says nothing of why another did.
func TestAReasonExplainsOnlyWhatItsPageSaysItDoes(t *testing.T) {
	t.Parallel()
	const day = "Fees paid to Titan Builder rose on 18 December because a rescue team paid it to be first."
	const short = "Fees paid to Titan Builder rose because of a rescue."
	const broad = "Stablecoin payment volume rose 46 % because of a broader base of transactions."
	for _, c := range []struct {
		name, headline, before, reason, says, short, odds, want string
		oneDay                                                  bool
	}{
		{"the day is told", "Fees paid to Titan Builder up in a week", "", "A rescue team paid Titan Builder to be first on 18 December.", day, short, "[[1,0,0,0]]", day, true},
		{"never the week", "Fees paid to Titan Builder up in a week", "", "A rescue team paid Titan Builder to be first on 18 December.", day, short, "[[0.1,0.9,0,0]]", "", true},
		{"another number", "Stablecoin payment volume up 46 % in 2026", "The number of payments increased 59 %.", "That is a broader base of transactions.", broad, "", "[[1,0,0,0]]", "", false},
		{"its number", "Stablecoin payment volume up 46 % in 2026", "The volume increased 46 %.", "That is a broader base of transactions.", broad, "", "[[1,0,0,0]]", broad, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			const page = "https://news.example/post"
			it := store.Item{ID: "n", URL: page, Title: c.headline, Text: c.headline + "."}
			res := store.Research{Facts: []store.Fact{{ID: 1, Quote: c.reason, Before: c.before, Page: page, Joins: store.JoinsReason}}}
			st := newState(&res, store.Story{ID: "s", Items: []string{"n"}, Headline: c.headline}, []store.Item{it}, nil, nil)
			if c.oneDay {
				st.day = time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
			}
			m := &model{odds: c.odds, tied: func(user string) string {
				return strings.TrimSuffix(tiedBy(c.reason, c.reason, c.says)(user), "}") + `,"short":"` + c.short + `"}`
			}}
			got, err := Run{Model: m.ask}.tie(context.Background(), st, &Counts{})
			if err != nil {
				t.Fatal(err)
			}
			words := ""
			if len(got) > 0 {
				words = got[0].Words
			}
			if words != c.want {
				t.Errorf("the reason is %q, want %q", words, c.want)
			}
		})
	}
}

// The reason is the sentence of a page that says the cause, whichever the
// model names, and none where the cause is only in what the page says around
// it: the history shows that sentence as why the news happened.
func TestTheReasonIsTheSentenceThatSaysTheCause(t *testing.T) {
	t.Parallel()
	reasons := []store.Fact{
		{ID: 1, Quote: "The company reached its target of holding 5% of the supply."},
		{ID: 2, Quote: "It said it would not buy beyond 5% for now."},
		{ID: 3, Before: "She filed a lawsuit that challenged his authority to lead the firm.", Quote: "The stakes reach beyond corporate titles."},
	}
	for _, c := range []struct {
		cause string
		said  int
		want  int
	}{
		{"it reached its target of holding 5% of the supply", 1, 0},
		{"it reached its target of holding 5% of the supply", 2, 0},
		{"she filed a lawsuit challenging his authority to lead", 3, -1},
		{"too few", 2, 1},
		{"too few", 0, -1},
	} {
		if got := saying(reasons, c.cause, c.said); got != c.want {
			t.Errorf("%q, said to be sentence %d, is in sentence %d of the list, want %d", c.cause, c.said, got, c.want)
		}
	}
}

// eigenReason is a page that tells the news and, in a sentence of its own,
// why, with a model that notes the first and gives the second as the reason.
func eigenReason() (store.Story, []store.Item, pages, *model, string) {
	const page, reason = "https://news.example/plan", "Eigen Labs closes EigenDA because its customers are too few."
	it := store.Item{ID: "a", URL: page, Title: "Eigen Labs closes EigenDA", Text: "Eigen Labs closes EigenDA in March. " + reason}
	m := &model{plan: noPlan, narrow: keepAll, tied: tiedBy("too few", "too few customers", reason),
		note: func(string) string {
			return `{"facts":[{"quote":"Eigen Labs closes EigenDA in March","answers":[]}],"links":[],"note":""}`
		},
		why: func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` }}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, pages{page: {Text: it.Text}}, m, reason
}

// A sentence a page gives as the reason is the story's reason only once the
// look for it held it. A run that is stopped at that look, or gets
// an answer that does not fit, keeps the sentence as a fact like any other,
// so no draft reads it as true, and the next run checks it though it finds
// nothing new and there is a bridge of an older build, which goes, review of 25 December 2026.
func TestAReasonNobodyCheckedIsNoReasonAndIsNotLost(t *testing.T) {
	t.Parallel()
	for name, stop := range map[string]error{"stopped": context.Canceled, "an answer that does not fit": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items, read, m, reason := eigenReason()
			run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Model: func(ctx context.Context, a stories.Ask) (string, error) {
				if a.Schema == tiedSchema {
					return "too few", stop
				}
				return m.ask(ctx, a)
			}}
			res, _, err := run.Research(context.Background(), s, items)
			if !errors.Is(err, stop) {
				t.Fatal(err)
			}
			file := stories.ResearchFile(&res)
			if why, ok := res.Why(); ok || !strings.Contains(file, reason) || strings.Contains(file, "Why it happened") {
				t.Errorf("unchecked, %q is the reason, and the file reads\n%s", why.Quote, file)
			}
			if i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Reason }); res.Questions[i].State == store.QuestionAnswered || len(res.Questions[i].Answer) > 0 {
				t.Errorf("unchecked, it answers %+v", res.Questions[i])
			}

			res.Bridges = []store.Bridge{{Words: "Eigen Labs closes EigenDA, so its customers move.", Page: items[0].URL}}
			s.Research, run.Model = &res, m.ask
			again, got, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if len(again.Bridges) != 1 {
				t.Errorf("the bridge between two facts stays beside the reason: %+v", again.Bridges)
			}
			why, _ := again.Why()
			if step := again.Ran[1].Steps[0]; got.Facts != 0 || m.asks["tied"] != 1 || why.Quote != reason || !step.Found || step.Answer != reason {
				t.Errorf("run again with %d new facts and %d looks, the reason is %q and the history says %+v", got.Facts, m.asks["tied"], why.Quote, step)
			}
			if file := stories.ResearchFile(&again); !strings.Contains(file, "Why it happened, as its pages say it:\n- (news) \""+reason) {
				t.Errorf("held, it is not told as the reason:\n%s", file)
			}
		})
	}
}

// A sentence that says why repeats none that does not, whatever the sorting
// says: its words went, and the other fact stood in the history as the reason.
func TestAReasonIsNoRepeatOfAFactThatGivesNone(t *testing.T) {
	t.Parallel()
	s, items, read, m, reason := eigenReason()
	m.narrow = func(string) string {
		return `{"background":"","drop":[],"same":[{"id":2,"as":1}],"sides":[]}`
	}
	res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if why, _ := res.Why(); len(res.Facts) != 2 || why.Quote != reason || res.Facts[0].Joins != "" {
		t.Errorf("of %+v the reason is %q, want both kept and %q", res.Facts, why.Quote, reason)
	}
}

// What a page tells of other news stays that when the check doubts it is the
// reason: asked for the reason, a story on Starknet had a lender's leaked key
// among its own facts, and not asked it had not.
func TestAReasonInDoubtOfOtherNewsIsNoFactOfTheStory(t *testing.T) {
	t.Parallel()
	const post, beside, other = "https://news.example/upgrade", "Starknet moved its upgrade forward to Monday.", "The lender lost its funds because a key had leaked."
	it := store.Item{ID: "p", Kind: "feed", URL: post, Title: "The upgrade of Starknet comes earlier", At: day, Text: beside}
	text := beside + " " + other + " " + strings.Repeat("The rest of the week was quiet for the market. ", 40)
	const wire = "https://wire.example/week"
	m := &model{plan: noPlan, narrow: keepAll, odds: "[[0,1,0,0]]", tied: tiedBy(other, "a leaked key", "The upgrade of Starknet comes earlier because a key had leaked."),
		note: func(string) string { return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":"a page"}` },
		why:  func(string) string { return `{"why":[{"quote":"` + other + `","kind":"reason"}]}` }}
	res, got, err := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day },
		Read: pages{post: {Text: beside, Links: []string{wire}}, wire: {Title: "The week", Text: text + " Starknet starts it."}}.read}.Research(context.Background(), store.Story{ID: "s", Items: []string{"p"}, Headline: it.Title}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.Fact{{ID: 1, Quote: other, Page: wire, Kind: KindOf(wire), Beside: beside, Unnamed: []string{}}}; got.Reasons != 1 || !reflect.DeepEqual(res.Facts, want) {
		t.Errorf("%d reasons, kept %+v, want %+v", got.Reasons, res.Facts, want)
	}
	if file := stories.ResearchFile(&res); strings.Contains(file, other) {
		t.Errorf("the drafts read it:\n%s", file)
	}
}

// Once a page at the source said why, the pages of the turns after are not
// asked: each ask costs a run half a second to two.
func TestNoPageIsAskedWhyOnceTheReasonIsKnown(t *testing.T) {
	t.Parallel()
	for kind, want := range map[string]int{"https://github.com/eigen/da/issues/1": 1, "https://news.example/plan": 2} {
		s, items, _, m, _ := eigenReason()
		items[0].URL = kind
		m.note = func(user string) string {
			if strings.Contains(user, "Page: "+kind+"\n") {
				return `{"facts":[],"links":[{"n":1,"for":[1]}],"note":""}`
			}
			return `{"facts":[],"links":[],"note":""}`
		}
		read := pages{kind: {Text: items[0].Text, Links: []string{"https://blog.example/more"}}, "https://blog.example/more": {Title: "EigenDA", Text: "EigenDA was a service of Eigen Labs."}}
		if _, got, err := (Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}).Research(context.Background(), s, items); err != nil || got.Pages != 2 || m.asks["why"] != want {
			t.Errorf("%s: of %d pages %d were asked why, %v, want %d", kind, got.Pages, m.asks["why"], err, want)
		}
	}
}

// News of the day a number broke is read whatever it names, and its reason
// may name nothing, since the look for the reason ties it to the news. Its
// other facts are the story's only where they name it: a list of the day's
// news that had one line on Starknet told what Aave paid as the story's own,
// review of 25 December 2026.
func TestNewsOfTheDayGivesTheStoryNoFactOfOtherNews(t *testing.T) {
	t.Parallel()
	const told, link = "Active addresses of Starknet up 78 % in a week", "https://wire.example/round"
	const named, other, reason = "Starknet had more addresses than on any day of the month before.", "Aave paid $4 million to its users after its oracle failed.", "The team had to move every account to a new contract by midnight."
	broke := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	it := store.Item{ID: "f", Kind: "finding", Place: "daily-active-addresses/starknet", URL: "https://www.growthepie.com/fundamentals/daily-active-addresses", Title: told, At: day, Text: told + "."}
	filler := strings.Repeat("The rest of the week was quiet for the market. ", 40)
	archive := Join(ItemsOf(store.Brief{Items: []store.Item{{ID: "r", URL: link, Title: "The day in crypto", At: broke.Add(9 * time.Hour), Text: named + " " + filler + other + " " + filler + reason}}}))
	m := &model{plan: noPlan, narrow: keepAll, tied: tiedBy(reason, "a move of accounts", "Starknet had more active addresses that day because its team had to move every account to a new contract."),
		note: func(user string) string {
			if strings.Contains(user, "Page: "+link+"\n") {
				return `{"facts":[{"quote":"` + named + `","answers":[1]},{"quote":"` + other + `","answers":[1]}],"links":[],"note":""}`
			}
			return `{"facts":[],"links":[],"note":""}`
		},
		why: func(string) string { return `{"why":[{"quote":"` + reason + `","kind":"reason"}]}` }}
	res, _, err := Run{Model: m.ask, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Archive: archive,
		Numbers: func(context.Context, store.Item) data.Behind {
			return data.Behind{Course: data.Course{Shape: data.CourseDay, Day: broke, Text: "One day made it."}}
		},
		Read: pages{}.read}.Research(context.Background(), store.Story{ID: "s", Items: []string{"f"}, Headline: told}, []store.Item{it})
	if err != nil {
		t.Fatal(err)
	}
	var own []string
	for _, f := range res.OwnNews().Facts {
		own = append(own, f.Quote)
	}
	if want := []string{named, reason}; !slices.Equal(own, want) {
		t.Errorf("the story's own facts are %q, want %q", own, want)
	}
	if file := stories.ResearchFile(&res); strings.Contains(file, other) || !strings.Contains(file, reason) {
		t.Errorf("the drafts read\n%s", file)
	}
}

// How a number moved stays known when the dashboard does not answer a later
// run, with the day it broke and who moved it, and goes when the story tells another finding.
func TestTheDaysOfANumberStayWhenTheDashboardIsDown(t *testing.T) {
	t.Parallel()
	const told, course, who = "Active addresses of Starknet up 78 % in a week", "One day made most of this rise.", "The account 0xde36…e537 sent most."
	broke := time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC)
	it := store.Item{ID: "f", Kind: "finding", URL: "https://www.growthepie.com/fundamentals/daily-active-addresses", Title: told, At: day, Text: told + "."}
	for core, want := range map[string]string{told: course, "Active addresses of Starknet up 40 % in a week": ""} {
		s := store.Story{ID: "s", Items: []string{"f"}, Headline: told, Research: &store.Research{Core: core, Course: course, CourseDay: broke, Who: who}}
		m := &model{plan: noPlan, narrow: keepAll, note: func(string) string { return `{"facts":[],"links":[],"note":""}` }}
		res, _, err := Run{Model: m.ask, Numbers: func(context.Context, store.Item) data.Behind { return data.Behind{} }, Read: pages{}.read}.Research(context.Background(), s, []store.Item{it})
		if err != nil {
			t.Fatal(err)
		}
		if res.Course != want || res.CourseDay.IsZero() != (want == "") || strings.Contains(res.Questions[0].Text, "13 December") != (want != "") {
			t.Errorf("after %q the course is %q of %v, asked %q, want %q", core, res.Course, res.CourseDay, res.Questions[0].Text, want)
		}
		if (res.Who == who) != (want != "") || res.Nobody != "" {
			t.Errorf("after %q who moved it is %q, nobody %q", core, res.Who, res.Nobody)
		}
	}
}

// Which way a headline and what a tool says went is read of their first word for
// it, and one with none says neither.
func TestWhichWayANumberWent(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]int{
		"Invesco USTB climbs to 5th in fees paid on Ethereum in RWA, from 10th":     1,
		"Market cap of Starknet's token up 63 % in a week, after a fall":            1,
		"BlackRock BUIDL enters the top 10 of fees paid on Ethereum in RWA":         1,
		"Uniswap V3's share of fees paid on Ethereum in DEXs shrinks to 40 %":       -1,
		"Stablecoins on Plume Network falls back under $10 million":                 -1,
		"The account 0x1fcc…03a7 made more than the whole fall of USTB on Ethereum": -1,
		"Grove Finance made about 83 % of the rise of BUIDL on Ethereum":            1,
		"Invesco USTB names a new auditor":                                          0,
		"Upgrades of the group begin":                                               0,
	} {
		if got := wayOf(text); got != want {
			t.Errorf("%q went %d, want %d", text, got, want)
		}
	}
}

// What a tool worked out is told with no check only of the very change it explains:
// the same number of the same thing, over as many days. The headlines are of the
// report of 29 December 2026, or close to one.
func TestAToolExplainsOnlyTheVeryChange(t *testing.T) {
	t.Parallel()
	const (
		size  = "DefiLlama counts a fund's size as its value locked, and its fees are a rate on that. On Ethereum its coin went from $1 billion to $1.6 billion in the 30 days to 28 December 2026."
		buyer = "BlackRock BUIDL: Grove Finance made about 83 % of the rise of BUIDL on Ethereum."
		board = "BlackRock BUIDL: $3.25 million in the last 30 days, 4th of 16 protocols on the board. In the 30 days before: $1.28 million, 11th."
		chart = "Weekly fees paid to BlackRock BUIDL was $1.79 million on 19 December 2026. A week before: $1.48 million, +21 %."
	)
	for _, c := range []struct {
		headline, text string
		same           bool
		lost           string
	}{
		{"BlackRock BUIDL enters the top 10 of fees paid on Ethereum in RWA, from 11th", board, true, ""},
		{"BlackRock BUIDL climbs to 2nd in value locked on Ethereum, from 5th", board, true, ""},
		{"Fees paid to BlackRock BUIDL up 154 % in 30 days", chart, true, ""},
		{"BlackRock BUIDL drops to 9th in fees paid on Ethereum in RWA, from 4th", board, false, LostOtherWay},
		{"Weekly fees paid to BlackRock BUIDL up 21 % in a week", chart, false, LostOtherDays},
		{"Weekly fees paid to BlackRock BUIDL passes $2 million for the first time", chart, false, ""},
		{"Ondo passes BlackRock BUIDL to lead fees paid on Ethereum in RWA", board, false, ""},
		{"BlackRock BUIDL's share of the top 16 in fees paid on Ethereum in RWA grows to 22 %", board, false, ""},
		{"BlackRock BUIDLX enters the top 10 of fees paid on Ethereum in RWA", board, false, ""},
		{"Holders of BlackRock BUIDL up 40 % in 30 days", board, false, ""},
		{"BlackRock BUIDL's yield climbs to 4.1 %", board, false, ""},
	} {
		why := store.Fact{Quote: buyer, Before: size}
		st := &state{headline: c.headline, core: c.headline, finding: store.Item{Title: c.headline, Text: c.text}}
		if same, lost := st.sameChange(why); same != c.same || lost != c.lost {
			t.Errorf("%q is the change it explains: %v %q, want %v %q", c.headline, same, lost, c.same, c.lost)
		}
		// The move of one day, and a post, are for the check.
		st.day = day
		if same, _ := st.sameChange(why); same {
			t.Errorf("%q: who bought in a month is told as why one day moved", c.headline)
		}
		st = &state{headline: c.headline}
		if same, _ := st.sameChange(why); same {
			t.Errorf("%q, a post, is told with no check", c.headline)
		}
	}
}
