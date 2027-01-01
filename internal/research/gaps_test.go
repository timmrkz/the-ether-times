package research

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// gapsPlaced is an embedding model that puts everything near the news, but for what holds
// one of far, people near people and any two questions apart.
func gapsPlaced(far ...string) stories.Embed {
	return func(_ context.Context, texts []string) ([][]float32, error) {
		out := make([][]float32, len(texts))
		for i, t := range texts {
			v := make([]float32, 64)
			switch {
			case slices.ContainsFunc(far, func(f string) bool { return strings.Contains(t, f) }):
				v[1] = 1
			case slices.Contains(people, t) || strings.HasPrefix(t, "Jane"):
				v[2] = 1
			case slices.Contains(makers, t):
				v[3] = 1
			case strings.HasSuffix(t, "?"):
				v[0], v[4+len(t)%60] = 0.8, 0.6
			default:
				v[0] = 1
			}
			out[i] = v
		}
		return out, nil
	}
}

// gapStory is a story of facts, asked what it leaves open beside what the plan raises.
func gapStory(t *testing.T, r Run, plan string, facts ...string) (*store.Research, *state) {
	t.Helper()
	res := &store.Research{Questions: []store.Question{{ID: 1, Text: "What exactly happened?", State: store.QuestionOpen}}}
	for i, f := range facts {
		res.Facts = append(res.Facts, store.Fact{ID: i + 1, Quote: f, Page: "https://news.example/lido"})
	}
	items := []store.Item{{ID: "i", Title: "Lido changes its fees", URL: "https://news.example/lido"}}
	st := newState(res, store.Story{ID: "s", Headline: "Lido changes its fees", Items: []string{"i"}}, items, []string{"What exactly happened?"}, nil)
	r.Model = func(context.Context, stories.Ask) (string, error) { return plan, nil }
	if _, err := r.ask(t.Context(), st); err != nil && !errors.Is(err, ErrNoFit) {
		t.Fatal(err)
	}
	return res, st
}

func ownOf(all []store.Question) (gap, model []string) {
	for _, q := range all {
		switch {
		case q.Own && q.Gap != "":
			gap = append(gap, q.Text)
		case q.Own:
			model = append(model, q.Text)
		}
	}
	return gap, model
}

const approved, which = "Lido holders approved a governance package.", "Which governance package did Lido holders approve?"

// What a story leaves open is asked beside what the language model raises, and it says
// what it was made of.
func TestAGapIsAskedBesideThePlansQuestions(t *testing.T) {
	t.Parallel()
	res, st := gapStory(t, Run{Embed: gapsPlaced()}, planned("Who audits the Lido vault?|"), approved)
	gap, model := ownOf(res.Questions)
	if !slices.Equal(gap, []string{which}) || !slices.Equal(model, []string{"Who audits the Lido vault?"}) {
		t.Fatalf("asked of gaps %q and by the plan %q", gap, model)
	}
	q := res.Questions[slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Text == which })]
	if q.Gap != store.GapPlace || q.From != 1 || q.Grew.Words != approved {
		t.Errorf("it was made of %q, fact %d, %q", q.Gap, q.From, q.Grew.Words)
	}
	if st.gapsAsked != 1 || len(st.chose) != 1 || len(st.chose[0].Of) != 2 {
		t.Errorf("%d counted, chosen %+v", st.gapsAsked, st.chose)
	}
}

// A question both ask is asked once, with the plan's guess and links.
func TestAQuestionBothAskIsAskedOnce(t *testing.T) {
	t.Parallel()
	res, _ := gapStory(t, Run{Embed: gapsPlaced()}, planned(which+"|LIP-31"), approved)
	gap, model := ownOf(res.Questions)
	if !slices.Equal(gap, []string{which}) || len(model) != 0 || res.Questions[len(res.Questions)-1].Guess != "LIP-31" {
		t.Errorf("asked %+v", res.Questions)
	}
}

// Far from the news it is not asked, and neither is it without the model that says how
// far. The plan's own stand either way, and a plan that did not fit costs no gap.
func TestWhenAGapIsNotAsked(t *testing.T) {
	t.Parallel()
	broken := func(context.Context, []string) ([][]float32, error) { return nil, errors.New("gone") }
	const plans = "Who audits the Lido vault?"
	for name, c := range map[string]struct {
		embed  stories.Embed
		plan   string
		gaps   int
		model  int
		failed int
	}{
		"near":         {gapsPlaced(), planned(plans + "|"), 1, 1, 0},
		"far":          {gapsPlaced("governance package did"), planned(plans + "|"), 0, 1, 0},
		"no model":     {nil, planned(plans + "|"), 0, 1, 0},
		"a broken one": {broken, planned(plans + "|"), 0, 1, 1},
		"a plan unfit": {gapsPlaced(), "no plan", 1, 0, 0},
	} {
		res, st := gapStory(t, Run{Embed: c.embed}, c.plan, approved)
		if gap, model := ownOf(res.Questions); len(gap) != c.gaps || len(model) != c.model || st.gapsFailed != c.failed {
			t.Errorf("%s: of gaps %q, by the plan %q, failed %d", name, gap, model, st.gapsFailed)
		}
	}
}

// A name is asked for only once the app holds enough news to tell that a reader does
// not know it, and a person is asked for with who.
func TestANameIsAskedForWhereTheNewsHardlyKnowsIt(t *testing.T) {
	t.Parallel()
	facts := []string{"The plan of Gondi was backed by Jane Miller.", "The voters of Gondi heard Jane Miller."}
	news := func(n int) *Archive {
		var b store.Brief
		for i := range n {
			b.Items = append(b.Items, store.Item{ID: fmt.Sprint(i), URL: fmt.Sprintf("https://news.example/%d", i), Title: "Lido", Text: "The vault of Lido grew."})
		}
		return ArchiveFrom(slices.Values([]store.Brief{b}), nil)
	}
	for n, want := range map[int][]string{knownTexts: {"What is Gondi?", "Who is Jane Miller?"}, knownTexts / 2: nil} {
		res, _ := gapStory(t, Run{Embed: gapsPlaced(), Archive: news(n)}, planned(), facts...)
		var got []string
		for _, q := range res.Questions {
			if q.Gap == store.GapName {
				got = append(got, q.Text)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("with %d texts it asks %q, want %q", n, got, want)
		}
	}
	if a := news(knownTexts); !a.knowsName("Lido") || a.knowsName("Gondi") {
		t.Error("it knows Gondi or not Lido")
	}
}

// Why the news happened is asked of a post's sentence as it stands on its line, issue
// 784: run together it asked "Why did News from the DAO of Lido Aave retire its old
// market?" What the model reads, and what the story is about, is on one line, as ever.
func TestAPostIsCutAtItsLinesAndReadOnOne(t *testing.T) {
	t.Parallel()
	lined := store.Item{ID: "a", Kind: "post", URL: "https://x.com/a/status/1", Author: "@a", Text: "News from the DAO of Lido\nAave retired its old market"}
	flat := lined
	flat.Text = "News from the DAO of Lido Aave retired its old market"
	s := store.Story{ID: "s", Headline: "Aave: goodbye to the old market", Items: []string{"a"}}
	st, was := newState(&store.Research{}, s, []store.Item{lined}, nil, nil), newState(&store.Research{}, s, []store.Item{flat}, nil, nil)
	if got, want := st.newsWhy(), "Why did Aave retire its old market?"; got != want {
		t.Errorf("it asks %q, want %q", got, want)
	}
	if st.said != was.said || st.story != was.story || !reflect.DeepEqual(st.items, was.items) || !reflect.DeepEqual(st.subject, was.subject) {
		t.Errorf("in lines it is read as %q, %q, %+v, %+v, on one line as %q, %q, %+v, %+v", st.said, st.story, st.items, st.subject, was.said, was.story, was.items, was.subject)
	}
}

// Why the news happened is asked in the news' own words, and of a number by whose it is,
// so that what is asked can be found. Another thing the posts tell is not the news. Where
// the news names nothing to ask about, nothing is asked.
func TestWhyItHappenedNamesTheNews(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		headline, said, core string
		day                  time.Time
		want                 string
	}{
		"the headline":            {headline: "Aave retired its old market", want: "Why did Aave retire its old market?"},
		"what is kept from being": {headline: "The court barred Klarna from misleading users", want: "Why did the court bar Klarna?"},
		"a sentence of the posts": {headline: "Aave: goodbye to the old market", said: "Aave: goodbye to the old market\nLido raised its fee. Aave retired its old market on Monday.", want: "Why did Aave retire its old market?"},
		"no clause of who":        {headline: "The year of hardware wallets, by experts who spoke with Kraken", want: ""},
		"a sure one first":        {headline: "Lido Refunds $9,000 to 700 Addresses After a Bug in Its Chat", said: "Lido Refunds $9,000 to 700 Addresses After a Bug in Its Chat\nLido closed the chat with the bug.", want: "Why did Lido close the chat with the bug?"},
		"a doubted one at last":   {headline: "Lido Refunds $9,000 to 700 Addresses After a Bug in Its Chat", want: "Why does Lido refund $9,000 after a Bug in Its Chat?"},
		"not another thing":       {headline: "Goodbye to the old market", said: "Goodbye to the old market\nLido raised its fee.", want: ""},
		"a number":                {headline: "Fees on Ink up 24 % in a week", core: "Fees on Ink up 24 % in a week", said: "Fees on Ink up 24 % in a week\nFees on Ink was $12 million on 13 December 2026.", want: "What moved Fees on Ink?"},
		"a number of nobody":      {headline: "Up 24 % in a week", core: "Up 24 % in a week", said: "Up 24 % in a week"},
		"a coin off its peg":      {headline: "USDX lost its peg to the dollar", core: "USDX lost its peg to the dollar", said: "USDX lost its peg to the dollar.", want: "Why did USDX lose its peg to the dollar?"},
		"a number of one day":     {headline: "Ink enters the top 10", core: "Ink enters the top 10", day: day, said: "Ink: $294 million now, 9th of 54.", want: "What moved Ink so much on " + day.Format("2 January 2006") + "?"},
	} {
		st := &state{res: &store.Research{}, headline: c.headline, said: c.said, lines: c.said, core: c.core, day: c.day}
		st.askReason()
		asked := ""
		if q := st.reason(); q != nil {
			asked = q.Text
		}
		if asked != c.want {
			t.Errorf("%s: it asks %q, want %q", name, asked, c.want)
		}
	}
}
