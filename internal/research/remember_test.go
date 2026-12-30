package research

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/engine/reader"
	"ethertimes/internal/graph"
	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A question nobody answered is asked of all the app holds, on pages that never
// name the story too. What the model picks is kept for the user and answers
// nothing by itself: the question stays open, no fact is added, and so nothing
// reaches a draft.
func TestAQuestionIsAskedOfAllTheAppHolds(t *testing.T) {
	t.Parallel()
	const page, answer = "https://labs.example/audit", "Acme Labs audited the deposit contract for $2 million."
	const question = "Who audited the deposit contract?"
	of := store.Sentence{Page: page, Words: answer}.ID()
	for name, c := range map[string]struct {
		says   string
		item   store.Item
		graded int
		shown  bool
		held   bool
	}{
		"the model picks it":       {says: answer, item: store.Item{URL: page}, shown: true, held: true},
		"the model picks none":     {item: store.Item{URL: page}, shown: true},
		"the user said it's wrong": {says: answer, item: store.Item{URL: page}, graded: store.GradeWrong},
		"it is a change to code":   {says: answer, item: store.Item{URL: page, Code: true}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			s.Headline, items[0].Title, items[0].Text = "The client Lodestar passes a test", "The client Lodestar passes a test", "The client Lodestar passes a test of the foundation."
			s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: question, Own: true, State: store.QuestionOpen}}}
			c.item.Title, c.item.Text = "Acme Labs in 2026", answer
			shown := false
			m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` },
				again: func(user string) string {
					shown = shown || strings.Contains(user, "The question: "+question+"\n") && strings.Contains(user, "[Acme Labs in 2026] "+answer)
					return c.says
				}}
			var chosen []store.Choice
			run := Run{Model: m.ask, Read: pages{}.read, Archive: ArchiveFrom(slices.Values([]store.Brief{{Items: []store.Item{c.item}}}), nil),
				Chose:  func(c []store.Choice) { chosen = c },
				Graded: func(string) map[string]int { return map[string]int{of: c.graded} },
			}
			res, got, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if shown != c.shown || (got.Remembered == 1) != c.shown {
				t.Errorf("the sentence was shown: %v, %d questions asked, want %v", shown, got.Remembered, c.shown)
			}
			q := res.Questions[slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Text == question })]
			if q.State == store.QuestionAnswered || q.Best != 0 || len(q.Answer) != 0 || len(res.Facts) != 0 {
				t.Errorf("the question is %+v with the facts %+v, want it open", q, res.Facts)
			}
			if !c.held {
				if len(chosen) != 0 || len(q.Held) != 0 || got.Offered != 0 {
					t.Errorf("kept for the user: %+v and %+v", chosen, q.Held)
				}
				return
			}
			if len(chosen) != 1 || !FromEverywhere(chosen[0]) || !chosen[0].Doubted || chosen[0].About != store.AskedOf(s.ID, q) || chosen[0].Of[chosen[0].Best-1] != of || got.Offered != 1 {
				t.Errorf("the choice kept is %+v", chosen)
			}
			if len(q.Held) != 1 || q.Held[0].Words != answer || q.Held[0].Page != page || q.Held[0].Title != "Acme Labs in 2026" {
				t.Errorf("held for the user is %+v", q.Held)
			}
		})
	}
}

// What the story's own pages, those the run read and earlier briefs say was looked
// through before, or is the app's own word.
func TestEverywhereLeavesOutWhatWasLookedThrough(t *testing.T) {
	t.Parallel()
	s, items := story()
	const words = "Acme Labs audited the deposit contract."
	st := newState(&store.Research{Trail: []store.Read{{Link: "https://read.example"}}}, s, items, nil, nil)
	st.own["https://own.example"] = true
	var all []store.Item
	for _, link := range []string{"https://own.example", "https://read.example", "https://other.example"} {
		all = append(all, store.Item{URL: link, Text: words})
	}
	run := Run{Archive: ArchiveFrom(slices.Values([]store.Brief{{Items: all}}), nil)}
	got := run.kept(st, store.Question{ID: 1, Text: "Who audited the deposit contract?"})
	if len(got) != 1 || got[0].page != "https://other.example" || got[0].words != words {
		t.Errorf("it gives %+v, want the other page alone", got)
	}
	// Why a story happened is looked for in its own way.
	st.res.Questions = []store.Question{{ID: 1, Text: "Why was the deposit contract audited?", Reason: true, State: store.QuestionOpen}}
	var c Counts
	run.Model = (&model{}).ask
	if run.remember(t.Context(), st, &c, st.openOnes()); c.Remembered != 0 {
		t.Errorf("%d questions were asked, want none", c.Remembered)
	}
}

// Every question left open is asked, one with a link nobody read too, but no more
// than a run may, and none that has a pick for the user already. Each sentence is
// placed behind its page's title, and says whom its page never names and its day.
func TestWhichQuestionsAreAskedOfMemory(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Headline, items[0].Title, items[0].Text = "The client Lodestar passes a test", "The client Lodestar passes a test", "The client Lodestar passes a test of the foundation."
	const words = "Acme Labs audited the deposit contract."
	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	var kept []store.Item
	for i := range 2 {
		kept = append(kept, store.Item{URL: fmt.Sprintf("https://a%d.example", i), Title: "Audits of 2026", Text: fmt.Sprintf("%s It took %d weeks to audit the contract.", words, i+2), At: day})
	}
	st := newState(&store.Research{}, s, items, nil, nil)
	st.res.Questions = nil
	for i := range 7 {
		st.res.Questions = append(st.res.Questions, store.Question{ID: i + 1, Text: fmt.Sprintf("Who audited the deposit contract in week %d?", i), Own: true, State: store.QuestionUnfound})
	}
	st.res.Questions[1].State = store.QuestionAnswered
	st.res.Frontier = []store.Lead{{Link: "https://later.example", For: []int{1}}}
	st.chose = []store.Choice{{Kind: store.ChoiceAnswers, About: store.AskedOf(s.ID, st.res.Questions[2]), Of: []string{"a"}, Best: 1, Doubted: true}}
	var placed []string
	run := Run{Model: (&model{again: func(string) string { return words }}).ask, Archive: ArchiveFrom(slices.Values([]store.Brief{{Items: kept}}), nil),
		Embed: func(_ context.Context, texts []string) ([][]float32, error) {
			placed = append(placed, texts...)
			out := make([][]float32, len(texts))
			for i := range out {
				out[i] = []float32{1, 0}
			}
			return out, nil
		}}
	var c Counts
	run.remember(t.Context(), st, &c, st.openOnes())
	run.lookAgain(t.Context(), st, &c, 0)
	var asked []int
	for _, q := range st.res.Questions {
		if len(q.Held) == 0 {
			continue
		}
		asked = append(asked, q.ID)
		for _, h := range q.Held {
			if !slices.Contains(h.Unnamed, "Lodestar") || !h.Day.Equal(day) {
				t.Errorf("held is %+v, want whom its page never names and its day", h)
			}
		}
	}
	if want := []int{1, 4, 5, 6}; !slices.Equal(asked, want) || c.Remembered != 4 || c.Offered != 4 || len(st.chose) != 5 {
		t.Errorf("the questions %v were asked, want %v: %+v", asked, want, c)
	}
	if !slices.Contains(placed, "Audits of 2026 | "+words) {
		t.Errorf("placed were %q", placed)
	}
}

// The sentences with the rarest words come first, a page's title counts for each of
// them, one that tells the same under the same title comes once, and a page of few
// of the words is reached where the better ones give too little.
func TestTheArchiveGivesItsSentences(t *testing.T) {
	t.Parallel()
	pages := []store.Item{
		{URL: "https://a.example", Title: "Markets", Text: "The bridge is open today. Nothing else happened."},
		{URL: "https://b.example", Title: "Audits", Text: "Acme audited the bridge. The weather was fine."},
		{URL: "https://c.example", Title: "Acme and the bridge", Text: "They audited it in May. It was fine."},
		{URL: "https://d.example", Title: "Audits", Text: "Acme audited the bridge."},
	}
	for i := range 20 {
		pages = append(pages, store.Item{URL: fmt.Sprintf("https://x%d.example", i), Title: "Markets", Text: fmt.Sprintf("The bridge has lane %d.", i)})
	}
	a := ArchiveFrom(slices.Values([]store.Brief{{Items: pages}}), nil)
	words := func(most int) (out []string) {
		for _, l := range a.said(a.asks("Who audited the bridge of Acme?"), most, func(p Page) bool { return p.Link == "https://x3.example" }) {
			out = append(out, l.words)
		}
		return out
	}
	if got, want := words(4), []string{"Acme audited the bridge.", "They audited it in May.", "It was fine.", "The bridge is open today."}; !slices.Equal(got, want) {
		t.Errorf("it gives %q, want %q", got, want)
	}
	if all := words(100); len(all) != 23 || slices.Contains(all, "The bridge has lane 3.") || slices.Contains(all, "The weather was fine.") {
		t.Errorf("all of them are %q", all)
	}
	// One rare word says more than two that are everywhere.
	lanes := append(slices.Clone(pages[4:]), store.Item{URL: "https://e.example", Title: "Markets", Text: "Acme rose."})
	rare := ArchiveFrom(slices.Values([]store.Brief{{Items: lanes}}), nil)
	if got := rare.said(rare.asks("Which lane of the bridge is of Acme?"), 1, nil); len(got) != 1 || got[0].words != "Acme rose." {
		t.Errorf("the best sentence is %+v, want the one with the rare word", got)
	}
	// A link two briefs have is read as the newer has it, and a row of a table that
	// lost its columns says nothing.
	twice := ArchiveFrom(slices.Values([]store.Brief{
		{Items: []store.Item{{URL: "https://a.example", Text: "Acme audited the farm.\n\n" + store.RowMark + "Acme audited bridges for 3 years"}}},
		{Items: []store.Item{{URL: "https://a.example", Text: "Acme audited the bank."}}},
	}), nil)
	if got := twice.said(twice.asks("Who audited it, Acme?"), 9, nil); len(got) != 1 || got[0].words != "Acme audited the farm." {
		t.Errorf("of a link kept twice it gives %+v", got)
	}
	// All its words on one page say less than two of them in one sentence.
	spread := ArchiveFrom(slices.Values([]store.Brief{{Items: []store.Item{
		{URL: "https://a.example", Title: "Markets", Text: "The bridge is open today. Prices of Acme rose. Somebody audited a bank."},
		{URL: "https://b.example", Title: "Markets", Text: "Acme audited a farm."},
	}}}), nil)
	if got := spread.said(spread.asks("Who audited the bridge of Acme?"), 1, nil); len(got) != 1 || got[0].words != "Acme audited a farm." {
		t.Errorf("the best sentence is %+v", got)
	}
	if got := a.said(a.asks("Who pays?"), 4, nil); len(got) != 0 {
		t.Errorf("a question that shares no word gives %+v", got)
	}
	if got := (*Archive)(nil).said(rarity{}, 4, nil); len(got) != 0 {
		t.Errorf("no archive gives %+v", got)
	}
}

// One question asked of 6,800 pages, as many as the app held on 29 December 2026.
func BenchmarkSaid(b *testing.B) {
	var items []store.Item
	for i := range 6800 {
		items = append(items, store.Item{URL: fmt.Sprintf("https://a%d.example", i), Title: fmt.Sprintf("News %d of the network", i),
			Text: strings.Repeat(fmt.Sprintf("Client %d of the network changed how it pays for storage. A team of %d people audited the contract%d. ", i%90, i%17, i%700), 5)})
	}
	a := ArchiveFrom(slices.Values([]store.Brief{{Items: items}}), nil)
	for b.Loop() {
		if len(a.said(a.asks("Which team audited contract42 of client 42 for the network?"), rememberRead, nil)) == 0 {
			b.Fatal("nothing found")
		}
	}
}

// A run asks memory and the tools while its first page loads, so what they say costs
// it no time. What memory says is held against the story's own page once that is
// read, and the better of the two is the answer.
func TestMemoryAndToolsAreAskedWhileThePagesLoad(t *testing.T) {
	t.Parallel()
	s, items := story()
	const kept, own = "Metric runs devnet 3 with Acme.", "Metric runs devnet 3 with Acme and the foundation."
	s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: "Who runs devnet 3 on Metric, by volume?", Own: true, State: store.QuestionOpen}}}
	remembered, looked := make(chan struct{}), make(chan struct{})
	box, points, asked := lookups(t, data.Answer{Outcome: data.Nothing})
	for i, tool := range box.Tools {
		if tool.Name == "trades" {
			box.Tools[i].Ask = func(ctx context.Context, q data.Question) data.Answer {
				defer close(looked)
				return tool.Ask(ctx, q)
			}
		}
	}
	var once sync.Once
	best := func(user string) string {
		if strings.Contains(user, own) {
			return own
		}
		if strings.Contains(user, kept) {
			once.Do(func() { close(remembered) })
			return kept
		}
		return ""
	}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` }, again: best}
	run := Run{Model: m.ask, Embed: points, Tools: box, Slots: 2, Archive: ArchiveFrom(slices.Values(briefs(nil, []store.Item{{ID: "k", URL: "https://kept.example", Title: "Devnet 3", Text: kept}})), nil),
		Read: func(ctx context.Context, link string) (Page, error) {
			// No page is there before both were asked.
			<-remembered
			<-looked
			return Page{Link: link, Title: "Devnet 3", Text: own}, nil
		}}
	res, c, err := run.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	q := res.Questions[0]
	at := slices.IndexFunc(res.Facts, func(f store.Fact) bool { return f.ID == q.Best })
	if q.State != store.QuestionAnswered || c.Remembered != 1 || at < 0 || res.Facts[at].Quote != own {
		t.Errorf("the question is %+v with the facts %+v after %+v, tools %q", q, res.Facts, c, asked())
	}
}

// What research found on the page of an item is found again, by its words and by
// whom it names, under the title and the day of the item, though the item itself
// holds the first lines of that page alone.
func TestWhatResearchFoundOnAnItemsPageIsFoundAgain(t *testing.T) {
	t.Parallel()
	s, items := story()
	const found = "Acme Labs audited the deposit contract."
	on := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	b := store.Brief{
		Items:   []store.Item{{URL: "https://labs.example/audit", Title: "The devnet 3 audit", Text: "An audit is done.", At: on}},
		Stories: []store.Story{{ID: "other", Research: &store.Research{Facts: []store.Fact{{ID: 1, Page: "https://labs.example/audit", Quote: found}}}}},
	}
	a := ArchiveFrom(slices.Values([]store.Brief{b}), nil)
	got := Run{Archive: a}.kept(newState(&store.Research{}, s, items, nil, nil), store.Question{ID: 1, Text: "Who audited the deposit contract?"})
	if len(got) != 1 || got[0].words != found || got[0].title != "The devnet 3 audit" {
		t.Errorf("memory gives %+v", got)
	}
	if f := a.Knows().Find(graph.Ask("", "Who audited devnet 3 for Acme Labs?", time.Time{}), 5); len(f) != 1 || f[0].Fact.Words != found || !f[0].Fact.Day.Equal(on) {
		t.Errorf("the graph gives %+v", f)
	}
	// Not one word of the question is in it, the name is written as two.
	const apart = "Up Shift looks after $412 million."
	b.Stories[0].Research.Facts[0].Quote = apart
	a = ArchiveFrom(slices.Values([]store.Brief{b}), nil)
	got = Run{Archive: a}.kept(newState(&store.Research{}, s, items, nil, nil), store.Question{ID: 1, Text: "How much is managed by Upshift?"})
	if len(got) != 1 || got[0].words != apart {
		t.Errorf("a name in another spelling gives %+v", got)
	}
	// It counts for as much as one spelled alike, or the order made of them drops it.
	b.Stories[0].Research.Facts = append(b.Stories[0].Research.Facts,
		store.Fact{ID: 2, Page: "https://b.example/", Quote: "Upshift holds $411 million."},
		store.Fact{ID: 3, Page: "https://c.example/", Quote: "How much does Upshift look after?"})
	a = ArchiveFrom(slices.Values([]store.Brief{b}), nil)
	got = Run{Archive: a}.kept(newState(&store.Research{}, s, items, nil, nil), store.Question{ID: 1, Text: "How much is managed by Upshift?"})
	if len(got) != 2 || got[0].hints[hintWords] != got[1].hints[hintWords] || got[0].hints[hintWords] == 0 {
		t.Errorf("two spellings of a name, and a page that only asks, give %+v", got)
	}
}

// Most sentences of a page name nobody. Whom they are about says its title, which
// research keeps with the page and its day, so such a fact is found by that name too.
// Of a page read before it did, the pages the app kept say it.
func TestAFactIsFoundByWhomItsPageIsAbout(t *testing.T) {
	t.Parallel()
	const page = "https://client0.example/devnet"
	s, items, read, m := clients(1)
	of := read[page]
	of.Title, of.At = "Upshift opens its books", day
	read[page] = of
	res, _, err := Run{Model: m.ask, Read: read.read}.Research(t.Context(), s, items)
	at := slices.IndexFunc(res.Facts, func(f store.Fact) bool { return f.Page == page })
	if err != nil || at < 0 || strings.Contains(res.Facts[at].Quote, "Upshift") {
		t.Fatalf("the run found %+v, %v", res.Facts, err)
	}
	old := res
	old.Trail = slices.Clone(res.Trail)
	for i := range old.Trail {
		old.Trail[i].Title, old.Trail[i].Day = "", time.Time{}
	}
	for name, was := range map[string]store.Research{"kept with the page": res, "read before": old} {
		st := &shelfBriefs{ids: []string{"2026-12-20"}, read: map[string]int{}, writes: map[string]uint64{},
			briefs: map[string]store.Brief{"2026-12-20": {ID: "2026-12-20", Stories: []store.Story{{ID: "s", Research: &was}}}},
			pages:  map[string][]store.ResearchPage{"s": {{Link: page, Title: of.Title, Day: day}}}}
		var shelf Shelf
		_, a, _, err := shelf.For(st, "2026-12-21", day)
		if err != nil {
			t.Fatal(err)
		}
		got := a.Knows().Find(graph.Ask("", "How many clients does Upshift have?", time.Time{}), 5)
		if len(got) == 0 || got[0].Fact.Words != res.Facts[at].Quote || got[0].Fact.Title != of.Title || !got[0].Fact.Day.Equal(day) {
			t.Errorf("%s: the graph gives %+v, want %q", name, got, res.Facts[at].Quote)
		}
		sentences := Run{Archive: a}.kept(newState(&store.Research{}, store.Story{ID: "new"}, nil, nil, nil), store.Question{ID: 1, Text: "How many clients does Upshift have?"})
		if !slices.ContainsFunc(sentences, func(f found) bool { return f.words == res.Facts[at].Quote && f.title == of.Title }) {
			t.Errorf("%s: memory gives %+v", name, sentences)
		}
	}
	// The next run of the story knows it as well.
	if got := newState(&res, s, items, nil, nil); got.titles[page] != of.Title || !got.published(page).Equal(day) {
		t.Errorf("the next run has the title %q of %v", got.titles[page], got.published(page))
	}
}

// A second page that gives the same short answer in its own words speaks for a
// sentence, each page once. A copy of it, its own page and one with another answer do not.
func TestASecondPageWithTheSameAnswerSpeaksForIt(t *testing.T) {
	t.Parallel()
	of := func(page, words string) found {
		f := foundOf(again{page: page, words: words}, 1)
		at := strings.Index(words, "$")
		f.read, f.mark = true, reader.Mark{From: at, To: at + strings.Index(words[at:], "illion") + len("illion"), Sure: 0.9}
		return f
	}
	first := of("https://a.example", "Coinbase bought Deribit for $2.93 billion on Monday.")
	all := []found{
		first,
		of("https://a.example", "The exchange got its options business when it paid $2.93 billion."),
		of("https://copy.example", "Coinbase bought Deribit for $2.93 billion on Monday morning."),
		of("https://b.example", "In the largest deal of the year $2.9 billion went to the owners of Deribit."),
		of("https://c.example", "A rival had offered $1.5 billion in cash and stock a month before."),
	}
	got := agreeing(all, all)
	if want := []float64{0.5, 0.5, 2. / 3, 0.5, 0}; !slices.Equal(got, want) {
		t.Errorf("others agree with %v, want %v", got, want)
	}
	for i := range all {
		all[i].read = false
	}
	if got := agreeing(all, all); !slices.Equal(got, make([]float64, len(all))) {
		t.Errorf("with nobody to say what the answer is others agree with %v", got)
	}
}

// How a thing stands today, as a tool says it, comes before how it stood when the app
// kept it. Both are asked beside the first page, and memory's is the answer only where
// nobody else has one.
func TestWhatIsKeptIsNoAnswerWhereTodaysIsThere(t *testing.T) {
	t.Parallel()
	const old = "Weekly volume on Metric: $1.4 billion in the 7 days to 1 November 2026."
	for name, c := range map[string]struct {
		tool data.Answer
		want string
	}{
		"a tool says it too": {said(metricVolume, metricPage), metricVolume},
		"no tool knows":      {data.Answer{Outcome: data.Nothing}, old},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			s.Headline, items[0].Title, items[0].Text = "Metric opens a pool", "Metric opens a pool", "Metric opens a pool today."
			s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: "How much volume does Metric have?", Own: true, State: store.QuestionOpen}}}
			box, points, _ := lookups(t, c.tool)
			var shown []string
			m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` },
				again: func(user string) string {
					shown = append(shown, user)
					for _, words := range []string{old, metricVolume} {
						if strings.Contains(user, words) {
							return words
						}
					}
					return ""
				}}
			kept := store.Item{ID: "k", URL: "https://kept.example", Title: "Metric in numbers", Text: old, At: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
			run := Run{Model: m.ask, Read: pages{}.read, Embed: points, Tools: box, Archive: ArchiveFrom(slices.Values(briefs(nil, []store.Item{kept})), nil)}
			res, _, err := run.Research(t.Context(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			q := res.Questions[0]
			at := slices.IndexFunc(res.Facts, func(f store.Fact) bool { return f.ID == q.Best })
			if q.State != store.QuestionAnswered || at < 0 || res.Facts[at].Quote != c.want {
				t.Errorf("the question is %+v with the facts %+v, want %q", q, res.Facts, c.want)
			}
			if !slices.ContainsFunc(shown, func(s string) bool { return strings.Contains(s, "[Metric in numbers, 1 November 2026] "+old) }) {
				t.Errorf("nobody was shown how old it is: %q", shown)
			}
		})
	}
}

// A question the first pages raise is asked of memory while the second pages load.
func TestMemoryIsAskedBesideEveryTurn(t *testing.T) {
	t.Parallel()
	s, items := story()
	const kept = "The deposit contract is audited by Acme."
	const next = "https://news.example/second"
	remembered := make(chan struct{})
	var once sync.Once
	m := &model{narrow: keepAll, note: func(string) string {
		return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[]}],"links":[{"n":1,"for":[]}],"note":"a post"}`
	},
		plan: func(string) string {
			return `{"open":[],"own":[{"text":"Who audits the deposit contract?","serves":1,"from":1,"guess":"a team","links":[]}]}`
		},
		again: func(user string) string {
			if strings.Contains(user, kept) {
				once.Do(func() { close(remembered) })
				return kept
			}
			return ""
		}}
	run := Run{Model: m.ask, Slots: 2, Questions: []string{"What exactly happened?", "What comes next?"}, Archive: ArchiveFrom(slices.Values(briefs(nil, []store.Item{{ID: "k", URL: "https://kept.example", Title: "The deposit contract", Text: kept}})), nil),
		Read: func(ctx context.Context, link string) (Page, error) {
			if link == next {
				<-remembered
			}
			return Page{Link: link, Title: "Devnet 3", Text: "Client teams started devnet 3 on Monday.", Links: []string{next}}, nil
		}}
	res, c, err := run.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Text == "Who audits the deposit contract?" })
	if at < 0 || len(res.Questions[at].Held) == 0 || c.Turns < 2 || c.Remembered != 1 {
		t.Errorf("after %+v the questions are %+v", c, res.Questions)
	}
}

// One rule says when the app goes by an answer another story brought, and then Write is
// handed it: once the user moved it closer, or what they said of others speaks for it.
// Else the question stays open and Write gets nothing.
func TestAnAnswerTheAppGoesByReachesWrite(t *testing.T) {
	t.Parallel()
	const page, answer = "https://labs.example/audit", "Acme Labs audited the deposit contract for $2 million."
	of := store.Sentence{Page: page, Words: answer}.ID()
	for name, c := range map[string]struct {
		graded int
		doubts func(store.Choice) bool
		goes   bool
	}{
		"nobody said anything":     {},
		"the user moved it closer": {graded: store.GradeCloser, goes: true},
		"their presses speak for":  {doubts: func(store.Choice) bool { return false }, goes: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			s.Headline, items[0].Title, items[0].Text = "The client Lodestar passes a test", "The client Lodestar passes a test", "The client Lodestar passes a test of the foundation."
			s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: "Who audited the deposit contract?", Own: true, State: store.QuestionOpen}}}
			m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` },
				again: func(string) string { return answer }}
			run := Run{Model: m.ask, Read: pages{}.read, Doubts: c.doubts, Archive: ArchiveFrom(slices.Values([]store.Brief{{Items: []store.Item{{URL: page, Title: "Acme Labs in 2026", Text: answer}}}}), nil),
				Graded: func(string) map[string]int { return map[string]int{of: c.graded} }}
			res, _, err := run.Research(t.Context(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if q := res.Questions[0]; (q.State == store.QuestionAnswered) != c.goes || q.Goes != c.goes {
				t.Errorf("the question is %+v, want it answered: %v", q, c.goes)
			}
			s.Research = &res
			given := stories.DraftAsk(s, "", "", "", stories.Angles[:1], 60, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), map[string]store.Item{items[0].ID: items[0]}, nil, "", nil)
			if strings.Contains(given.User, answer) != c.goes {
				t.Errorf("Write was given it: %v, want %v\n%s", !c.goes, c.goes, given.User)
			}
		})
	}
}
