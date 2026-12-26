package research

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A question is answered by what the run read already, before the archive,
// a place or the web is asked: here by a sentence far below the 3,000 letters
// the model was given of the page. The sentence becomes a fact, one is
// enough, and nobody else is asked.
func TestAQuestionIsAnsweredByWhatWasReadAlready(t *testing.T) {
	t.Parallel()
	s, items := story()
	const page, answer = "https://devnet.example/p", "Devnet 3 holds 12 million ETH in its test validators."
	items[0].Links = []string{page}
	text := strings.Repeat("Devnet 3 is a network for tests. ", 100)
	for name, c := range map[string]struct {
		says string
		want string
	}{
		"the answer":               {`{"q1":{"from":%d,"says":"12 million ETH","answers":"yes"}}`, store.QuestionAnswered},
		"a number nobody said":     {`{"q1":{"from":%d,"says":"15 million ETH","answers":"yes"}}`, ""},
		"nothing but the question": {`{"q1":{"from":%d,"says":"the ETH devnet 3 holds","answers":"yes"}}`, ""},
		"something is missing":     {`{"q1":{"from":%d,"says":"12 million ETH","misses":"who holds it","answers":"yes"}}`, ""},
		"nothing is missing":       {`{"q1":{"from":%d,"says":"12 million ETH","misses":"nothing","answers":"yes"}}`, store.QuestionAnswered},
		"no answer":                {`{"q1":{"answer":"","from":0}}`, ""},
		"a passage there is not":   {`{"q1":{"from":9%d,"says":"12 million ETH","answers":"yes"}}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var shown []string
			m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` },
				again: func(user string) string {
					shown = append(shown, user)
					for l := range strings.Lines(user) {
						var n int
						if _, err := fmt.Sscanf(l, "%d.", &n); err == nil && strings.Contains(l, answer) {
							if !strings.Contains(l, "[Devnet 3 in numbers]") {
								t.Errorf("shown %q, want the title of its page too", l)
							}
							if strings.Contains(c.says, "%d") {
								return fmt.Sprintf(c.says, n)
							}
						}
					}
					return c.says
				}}
			sought := 0
			run := Run{Model: m.ask, Read: pages{page: {Title: "Devnet 3 in numbers", Text: text, Whole: text + answer}}.read,
				Seek: func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
					if slices.ContainsFunc(open, func(q store.Question) bool { return q.ID == 1 }) {
						sought++
					}
					return nil
				}}
			s := s
			s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: "How much ETH does devnet 3 hold?", Own: true, State: store.QuestionOpen}}}
			res, got, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if len(shown) == 0 || !strings.Contains(shown[0], "q1: How much ETH does devnet 3 hold?") {
				t.Fatalf("the model was shown %q", shown)
			}
			q := res.Questions[0]
			if c.want == "" {
				if q.State == store.QuestionAnswered || got.Again != 0 || len(res.Facts) != 0 || sought == 0 {
					t.Errorf("the question is %+v with the facts %+v, sought %d times, want it still wanted", q, res.Facts, sought)
				}
				return
			}
			if q.State != c.want || got.Again != 1 || sought != 0 {
				t.Errorf("the question is %+v, %d answered, sought %d times, want it answered and nobody asked", q, got.Again, sought)
			}
			if len(res.Facts) != 1 || res.Facts[0].Quote != answer || res.Facts[0].Page != page || !slices.Equal(q.Answer, []int{res.Facts[0].ID}) {
				t.Errorf("the facts are %+v and the answer %v, want the page's sentence", res.Facts, q.Answer)
			}
		})
	}
}

// A note written once a story was researched is answered by what the run
// before read, its article or the story's own post, though neither is read
// again, and the web is not searched for it.
// The sentence becomes a fact, which is what Write is given.
func TestANewNoteIsAnsweredByWhatWasReadBefore(t *testing.T) {
	t.Parallel()
	const post, article = "https://news.example/devnet", "https://blog.example/swarm"
	const answer = "The storage is paid for by a contract on mainnet."
	for name, c := range map[string]struct {
		said   string
		before []store.ResearchPage
		page   string
	}{
		"the post, whose page lacks it": {"It starts on Monday. " + answer, []store.ResearchPage{{Link: post, Title: "Devnet 3 starts", Text: "Devnet 3 starts."}}, post},
		"the article read before":       {"Devnet 3 starts.", []store.ResearchPage{{Link: article, Title: "Devnet 3 and its storage", Text: "Devnet 3 started. " + answer}}, article},
		"the story's own post":          {"Devnet 3 starts. " + answer, nil, post},
		"nothing says it":               {"Devnet 3 starts.", []store.ResearchPage{{Link: article, Title: "Devnet 3", Text: "Devnet 3 started."}}, ""},
		"a page never read":             {"Devnet 3 starts.", []store.ResearchPage{{Link: "https://other.example/p", Text: answer}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			items[0].Text, items[0].Links = c.said, nil
			s.Note = "How is the storage paid for?"
			s.Research = &store.Research{Runs: 1, Trail: []store.Read{{Link: post}, {Link: article, Lead: &store.Lead{Why: whyLinked, Step: 1}}},
				Frontier: []store.Lead{{Link: "https://new.example/devnet", Step: 1}}}
			m := &model{narrow: keepAll, plan: noPlan,
				split: func(string) string {
					return `{"questions":[{"words":"how is the storage paid for","question":"How is the storage of devnet 3 paid for?","subject":["devnet 3"]}]}`
				},
				note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` },
				again: func(user string) string {
					for l := range strings.Lines(user) {
						var n int
						if _, err := fmt.Sscanf(l, "%d.", &n); err == nil && strings.Contains(l, answer) {
							return fmt.Sprintf(`{"q1":{"from":%d,"says":"by a contract on mainnet","answers":"yes"}}`, n)
						}
					}
					return `{}`
				}}
			sought := false
			run := Run{Model: m.ask, Read: pages{"https://new.example/devnet": {Text: "Client teams started devnet 3 on Monday with every change of the fork."}}.read, Before: c.before,
				Seek: func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
					sought = sought || slices.ContainsFunc(open, func(q store.Question) bool { return q.Note })
					return nil
				}}
			res, got, err := run.Research(t.Context(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			qs := noteQuestions(res)
			if len(qs) != 1 {
				t.Fatalf("the note's questions are %+v, want one", qs)
			}
			if c.page == "" {
				if qs[0].State != store.QuestionUnfound || got.Again != 0 || !sought {
					t.Errorf("the question is %+v, %d answered, sought %v, want it not found though the web was asked", qs[0], got.Again, sought)
				}
				return
			}
			if got.Again != 1 || sought {
				t.Errorf("answered %d, sought %v, want it answered with no search", got.Again, sought)
			}
			i := slices.IndexFunc(res.Facts, func(f store.Fact) bool { return f.Quote == answer })
			if i < 0 || res.Facts[i].Page != c.page || qs[0].State != store.QuestionAnswered || !slices.Equal(qs[0].Answer, []int{res.Facts[i].ID}) {
				t.Errorf("the question is %+v with the facts %+v, want the sentence of %s", qs[0], res.Facts, c.page)
			}
		})
	}
}

// A page read before counts as it did when it was read: the one the app knew
// would answer is about the story though it names nothing of it, and one that
// nothing led to so is not.
func TestAPageReadBeforeIsAboutTheStoryAsItWas(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Headline, items[0].Title, items[0].Text = "Today Swarm moves its storage", "Today Swarm moves its storage", "Today Swarm moves its storage."
	trail := []store.Read{{Link: "https://dash.example/p", Lead: &store.Lead{Why: FromPlace}}, {Link: "https://other.example/p", Lead: &store.Lead{Why: FromWeb}}}
	st := newState(&store.Research{Trail: trail}, s, items, nil, nil)
	st.remember([]store.ResearchPage{{Link: "https://dash.example/p", Text: "It holds $4 billion."}, {Link: "https://other.example/p", Text: "It holds $9 billion."}})
	var got []string
	for _, p := range st.passages() {
		if p.page != items[0].URL {
			got = append(got, p.words)
		}
	}
	if !slices.Equal(got, []string{"It holds $4 billion."}) {
		t.Errorf("the passages are %q, want those of the page that was to answer alone", got)
	}
}

// A number read on an earlier day is shown with that day, and the model is told
// what it means, since how much is held now is not what was held four days ago.
// What is of today is shown with no day.
func TestWhatWasReadOnAnEarlierDaySaysSo(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, store.Berlin)
	const page, told = "https://blog.example/devnet", ", or of the day its line is as of"
	for name, c := range map[string]struct {
		at  time.Time
		day string
	}{
		"four days before": {now.AddDate(0, 0, -4), "(as of 22 December 2026) "},
		"earlier today":    {now.Add(-3 * time.Hour), ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := story()
			shown := ""
			m := &model{again: func(user string) string { shown = user; return `{}` }}
			st := newState(&store.Research{Trail: []store.Read{{Link: page}}, Questions: []store.Question{{ID: 1, Text: "How much ETH does devnet 3 hold?", Own: true, State: store.QuestionOpen}}}, s, items, nil, nil)
			st.remember([]store.ResearchPage{{Link: page, Text: "Devnet 3 holds 12 million ETH.", At: c.at}})
			Run{Model: m.ask, Now: func() time.Time { return now }}.lookAgain(t.Context(), st, new(Counts), againQuestions)
			if !strings.Contains(shown, `. `+c.day+`"Devnet 3 holds 12 million ETH."`) || strings.Contains(shown, told) != (c.day != "") {
				t.Errorf("the model was shown\n%s\nwant the page's line with the day %q", shown, c.day)
			}
		})
	}
}

// A second look goes only through the pages read since the first, and none
// is asked for with nothing new.
func TestASecondLookIsOfNewPagesAlone(t *testing.T) {
	t.Parallel()
	s, items := story()
	var shown []string
	m := &model{again: func(user string) string { shown = append(shown, user); return `{}` }}
	st := newState(&store.Research{Questions: []store.Question{{ID: 1, Text: "Who runs devnet 3?", Own: true, State: store.QuestionOpen}},
		Facts: []store.Fact{{ID: 1, Quote: "Devnet 3 has a budget.", Page: "https://a.example"}}}, s, items, nil, nil)
	st.res.Questions = []store.Question{{ID: 1, Text: "Who runs devnet 3?", Own: true, State: store.QuestionOpen}}
	run := Run{Model: m.ask}
	var c Counts
	st.had = []Page{{Link: "https://b.example", Text: "Devnet 3 runs on Monday."}}
	run.lookAgain(t.Context(), st, &c, againQuestions)
	run.lookAgain(t.Context(), st, &c, againQuestions)
	st.had = append(st.had, Page{Link: "https://c.example", Text: "Devnet 3 runs on Tuesday."})
	run.lookAgain(t.Context(), st, &c, againQuestions)
	if len(shown) != 2 {
		t.Fatalf("%d looks, want one for each time there was something new", len(shown))
	}
	for i, want := range [][]string{{"budget", "Monday"}, {"Tuesday"}} {
		for _, w := range []string{"budget", "Monday", "Tuesday"} {
			if strings.Contains(shown[i], w) != slices.Contains(want, w) {
				t.Errorf("look %d was shown %q, want %q alone", i+1, shown[i], want)
			}
		}
	}
}

// A dashboard's text is one long line of numbers with no full stop. It is
// cut into pieces that overlap, each the page's own words, so no number
// loses the name before it.
func TestALongLineIsCutIntoPieces(t *testing.T) {
	t.Parallel()
	var words []string
	for i := range 200 {
		words = append(words, fmt.Sprintf("Row%d $%dm", i, i))
	}
	text := strings.Join(words, " ")
	got := pieces("Upshift holds $633m. " + text)
	if got[0] != "Upshift holds $633m." || len(got) < 10 {
		t.Fatalf("%d pieces, the first %q", len(got), got[0])
	}
	for i, p := range got[1:] {
		if !strings.Contains(text, p) || len([]rune(p)) > againMost {
			t.Errorf("the piece %q is not the page's own, or over %d letters", p, againMost)
		}
		if i > 0 && strings.Index(text, p) >= strings.Index(text, got[i])+len(got[i]) {
			t.Errorf("the piece %q does not overlap the one before", p)
		}
	}
	if last := got[len(got)-1]; !strings.HasSuffix(text, last) {
		t.Errorf("the last piece is %q, want the end of the text", last)
	}
}

// The page that would answer a question is read before the web is searched,
// in the turn before the last, and the web is not asked once it answered.
// The web is asked while there is no such page.
func TestThePlaceThatWouldKnowIsAskedBeforeTheWeb(t *testing.T) {
	t.Parallel()
	const place, web = "https://defillama.com/protocol/relay", "https://web.example/relay"
	for _, answers := range []bool{true, false} {
		t.Run(fmt.Sprint(answers), func(t *testing.T) {
			t.Parallel()
			s, items := story()
			items[0].Links = nil
			says := "The relay earns nothing at all."
			if answers {
				says = "The relay earns $4 million a year."
			}
			var order []string
			m := &model{narrow: keepAll, plan: func(user string) string {
				return `{"open":[` + answered(user, 1, "earns $4 million") + `],"own":[]}`
			}, note: func(user string) string {
				page := strings.SplitN(strings.SplitN(user, "Page: ", 2)[1], "\n", 2)[0]
				if page == place || page == web {
					order = append(order, page)
				}
				if page == place && answers {
					return `{"facts":[{"quote":"The relay earns $4 million a year.","answers":[1]}],"links":[],"note":"what it earns"}`
				}
				return `{"facts":[],"links":[],"note":"nothing"}`
			}}
			run := Run{Model: m.ask, Read: pages{place: {Title: "Relay", Text: says}, web: {Title: "Devnet 3", Text: "Devnet 3 has a relay."}}.read,
				Place: func(_ context.Context, _ store.Research, open []store.Question, fresh func(string) bool) []store.Lead {
					if !fresh(place) {
						t.Error("the place is asked for once it was read")
					}
					return []store.Lead{{Link: place, Why: FromPlace, Step: 1, For: []int{1}}}
				},
				Seek: func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
					if open[len(open)-1].ID != 1 {
						return nil
					}
					order = append(order, "asked")
					return []store.Lead{{Link: web, Why: FromWeb, Step: 1, For: []int{1}}}
				}}
			s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: "How much does the relay earn?", Own: true, State: store.QuestionUnfound}}}
			res, got, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			want := []string{place}
			if !answers {
				want = []string{place, "asked", web}
			}
			if !slices.Equal(order, want) {
				t.Errorf("read and asked %q, want %q", order, want)
			}
			if got.Placed != 1 || len(got.Answer) != 0 || (res.Questions[0].State == store.QuestionAnswered) != answers {
				t.Errorf("%d placed, the web's answer %+v, the question %+v", got.Placed, got.Answer, res.Questions[0])
			}
		})
	}
}

// The pages read since the look before the places are looked through too,
// before the web is paid: the answer stands far down the page of the last
// turn but one, where no note of it reaches.
func TestTheLastPagesAreLookedThroughBeforeTheWebIsPaid(t *testing.T) {
	t.Parallel()
	const place, says = "https://defillama.com/protocol/relay", "The relay earns $4 million a year."
	s, items := story()
	items[0].Links = nil
	top := strings.Repeat("The relay is one of many. ", 200)
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` },
		again: func(user string) string {
			for l := range strings.Lines(user) {
				var n int
				if _, err := fmt.Sscanf(l, "%d.", &n); err == nil && strings.Contains(l, says) {
					return fmt.Sprintf(`{"q1":{"from":%d,"says":"$4 million a year","misses":"nothing","answers":"yes"}}`, n)
				}
			}
			return `{"q1":{"from":1,"says":"","misses":"all","answers":"no"}}`
		}}
	paid := 0
	run := Run{Model: m.ask, Read: pages{place: {Title: "Relay", Text: top, Whole: top + says}}.read,
		Place: func(context.Context, store.Research, []store.Question, func(string) bool) []store.Lead {
			return []store.Lead{{Link: place, Why: FromPlace, Step: 1, For: []int{1}}}
		},
		Seek: func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
			if slices.ContainsFunc(open, func(q store.Question) bool { return q.ID == 1 }) {
				paid++
			}
			return nil
		}}
	s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: "How much does the relay earn?", Own: true, State: store.QuestionUnfound}}}
	res, got, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if paid != 0 || got.Again != 1 || res.Questions[0].State != store.QuestionAnswered {
		t.Errorf("the web was paid %d times, %d answered by the look, the question %+v, want it answered from its page", paid, got.Again, res.Questions[0])
	}
}

// The web gives more pages than are read, the closest first, and the next
// one takes the place of one that lets nobody in. With both open the others
// are not read, so a run reads no page more.
func TestAPageOfTheWebThatIsShutGivesItsPlaceToTheNext(t *testing.T) {
	t.Parallel()
	links := []string{"https://a.example/x", "https://b.example/x", "https://c.example/x", "https://d.example/x"}
	for name, c := range map[string]struct {
		shut int
		want []string
	}{
		"both open":   {0, links[:2]},
		"one is shut": {1, links[1:3]},
		"both shut":   {2, links[2:]},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			read := pages{}
			for i, l := range links[c.shut:] {
				read[l] = Page{Title: "Relay", Text: fmt.Sprintf("Part %d of what the relay does for devnet 3.", i)}
			}
			s, items := story()
			items[0].Links = nil
			var noted []string
			m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
				if page := strings.SplitN(strings.SplitN(user, "Page: ", 2)[1], "\n", 2)[0]; slices.Contains(links, page) {
					noted = append(noted, page)
				}
				if part := regexp.MustCompile(`Part \d of what the relay does for devnet 3\.`).FindString(user); part != "" {
					return `{"facts":[{"quote":"` + part + `","answers":[]}],"links":[],"note":"a part"}`
				}
				return `{"facts":[],"links":[],"note":"nothing"}`
			}}
			run := Run{Model: m.ask, Read: read.read, Seek: func(context.Context, store.Research, []store.Question, func(string) bool) []store.Lead {
				var out []store.Lead
				for _, l := range links {
					out = append(out, store.Lead{Link: l, Why: FromWeb, Step: 1, For: []int{1}})
				}
				return out
			}}
			s.Research = &store.Research{Runs: 1, Questions: []store.Question{{ID: 1, Text: "How much does the relay earn?", Own: true, State: store.QuestionUnfound}}}
			res, got, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			// Nobody found it, whatever pages were to spare.
			if state := res.Questions[0].State; state != store.QuestionUnfound {
				t.Errorf("the question ends %s, want it not found", state)
			}
			if !slices.Equal(noted, c.want) || got.Sought != WebPages {
				t.Errorf("read %q of the web, room for %d, want %q", noted, got.Sought, c.want)
			}
		})
	}
}

// A run whose pages are spent as the place is found still reads it, and
// before the web is paid.
func TestThePlaceIsReadThoughThePagesAreSpent(t *testing.T) {
	t.Parallel()
	const place = "https://defillama.com/protocol/relay"
	s, items := story()
	items[0].Links = nil
	read := pages{place: {Title: "Relay", Text: "The relay earns nothing at all."}}
	s.Research = &store.Research{Runs: 1}
	for i := range pagesPerQuestion * maxTurns / 2 {
		s.Research.Questions = append(s.Research.Questions, store.Question{ID: i + 1, Text: fmt.Sprintf("How much does relay %d earn?", i+1), Own: true, State: store.QuestionOpen})
	}
	for i := range 12 {
		link := fmt.Sprintf("https://a%d.example/devnet", i)
		read[link] = Page{Title: "Devnet 3", Text: fmt.Sprintf("Devnet 3 has part %d of the fork.", i)}
		s.Research.Frontier = append(s.Research.Frontier, store.Lead{Link: link, Step: 1, For: []int{1, 2, 3, 4}})
	}
	var order []string
	m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
		if strings.Contains(user, "Page: "+place) {
			order = append(order, "place")
		}
		if n := regexp.MustCompile(`part \d+`).FindString(user); n != "" {
			return fmt.Sprintf(`{"facts":[{"quote":"Devnet 3 has %s of the fork.","answers":[]}],"links":[],"note":"a part"}`, n)
		}
		return `{"facts":[],"links":[],"note":"nothing"}`
	}}
	run := Run{Model: m.ask, Read: read.read,
		Place: func(context.Context, store.Research, []store.Question, func(string) bool) []store.Lead {
			return []store.Lead{{Link: place, Why: FromPlace, Step: 1, For: []int{1}}}
		},
		Seek: func(context.Context, store.Research, []store.Question, func(string) bool) []store.Lead {
			order = append(order, "web")
			return nil
		}}
	_, got, err := run.Research(t.Context(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(order, []string{"place", "web"}) || got.Pages < pagesPerQuestion*4 {
		t.Errorf("after %d pages it went to %q, want the place read and then the web asked", got.Pages, order)
	}
}

// A page found for a question is looked through again as what it was read
// for, though it names nothing of the story, and a question raised once the
// others were looked for still sees every page.
func TestEveryQuestionIsLookedForInEveryPage(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Headline, items[0].Title, items[0].Text = "The client Lodestar passes a test", "The client Lodestar passes a test", "The client Lodestar passes a test of the foundation."
	var shown []string
	m := &model{again: func(user string) string { shown = append(shown, user); return `{}` }}
	st := newState(&store.Research{}, s, items, nil, nil)
	st.res.Questions = []store.Question{{ID: 1, Text: "Which models did EthBench test?", Own: true, State: store.QuestionOpen}}
	const link = "https://web.example/a"
	st.had = []Page{{Link: link, Title: "EthBench tests 17 models", Text: "It has three parts. The models it tests come from six labs."}}
	st.led[link] = store.Lead{Link: link, Why: FromWeb, For: []int{1}}
	run := Run{Model: m.ask}
	var c Counts
	run.lookAgain(t.Context(), st, &c, againQuestions)
	st.res.Questions = append(st.res.Questions, store.Question{ID: 2, Text: "Which labs made the models?", Own: true, State: store.QuestionOpen})
	run.lookAgain(t.Context(), st, &c, againLast)
	if len(shown) != 2 || !strings.Contains(shown[0], "come from six labs") || !strings.Contains(shown[1], "q1: Which labs made the models?") || !strings.Contains(shown[1], "come from six labs") {
		t.Errorf("the model was shown %q, want the page for each question once", shown)
	}
}

// A page the web gave for a question is about the story when it names what
// the question names, though the story's headline does not. One that names
// neither is other news.
func TestAPageSearchedForIsAboutItsQuestion(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Headline, items[0].Title, items[0].Text = "The client Lodestar passes a test", "The client Lodestar passes a test", "The client Lodestar passes a test of the foundation."
	st := newState(&store.Research{Questions: []store.Question{{ID: 1, Text: "Which models did EthBench test?", Own: true, State: store.QuestionOpen}}}, s, items, nil, nil)
	lead := store.Lead{Link: "https://web.example/a", Why: FromWeb, For: []int{1}}
	about := Page{Title: "EthBench tests 17 models", Text: "The benchmark has three parts."}
	if !st.aboutStory(lead, about) {
		t.Error("the page on what the question names is put aside")
	}
	if st.aboutStory(lead, Page{Title: "Solana falls", Text: "The price fell."}) {
		t.Error("a page that names nothing of the question is read")
	}
	lead.Why = ""
	if st.aboutStory(lead, about) {
		t.Error("a page nobody searched for is about the story by a question's name")
	}
}

// A story whose headline names nobody is known by its numbers alone, so the
// sentence of a page that states none of those its question names is about
// somebody else.
func TestAnAnswerIsOfTheSameNumbers(t *testing.T) {
	t.Parallel()
	st := newState(&store.Research{}, store.Story{ID: "s", Headline: "This whale swapped 4,408 $BTC"}, nil, nil, nil)
	// What the other items name is no name of its own.
	st.subject = subject{names: []string{"USDT"}}
	st.had = []Page{{Link: "https://other.example", Text: "A whale bought 18,367 ETH for USDT in 2026."}, {Link: "https://same.example", Text: "It swapped 4,408 BTC. It used THORChain."}}
	for link, want := range map[string]bool{"https://other.example": false, "https://same.example": true} {
		if got := st.sameNews("Which exchange was used for the 4,408 BTC in 2026?", link); got != want {
			t.Errorf("%s is about the same swap: %v, want %v", link, got, want)
		}
	}
	for _, q := range []string{"Which exchange was used in 2026?", "What is the score of 68.5 of these 17 whales made of?"} {
		if !st.sameNews(q, "https://other.example") {
			t.Errorf("%q names no amount and is held to one", q)
		}
	}
}

// A question for a time is answered by a time.
func TestWhenIsAnsweredByATime(t *testing.T) {
	t.Parallel()
	const when = "When will borrowing be open again?"
	for words, want := range map[string]bool{
		"Borrowing opens again after these votes of the DAO.": true,
		"Borrowing opens again on Monday.":                    false,
		"Borrowing opens again in the next two weeks.":        false,
		"The act takes effect in early January 2027.":         false,
		"It opens at 14:00.":                                  false,
		"Borrowing may open again after the vote.":            true,
		"Borrowing opens again in May.":                       false,
	} {
		if got := timeless(when, words); got != want {
			t.Errorf("%q says no time: %v, want %v", words, got, want)
		}
		if timeless("Who opens borrowing again?", words) {
			t.Errorf("a question for a name is held to a time by %q", words)
		}
	}
}

// Finding the passages in 16 pages of the longest there are, the model left
// out.
func BenchmarkLookAgain(b *testing.B) {
	s, items := story()
	st := newState(&store.Research{}, s, items, nil, nil)
	st.res.Questions = []store.Question{{ID: 1, Text: "Who runs devnet 3 for the foundation?", Own: true, State: store.QuestionOpen}}
	for i := range 16 {
		st.had = append(st.had, Page{Link: fmt.Sprintf("https://a%d.example", i), Whole: strings.Repeat(fmt.Sprintf("Devnet %d is run by a team of the foundation for the clients. ", i), 400)})
	}
	m := &model{}
	for b.Loop() {
		clear(st.looked)
		Run{Model: m.ask}.lookAgain(b.Context(), st, new(Counts), againQuestions)
	}
}

// The fact an answer is kept as holds the answer, not only the words before
// it that a fact of the file has already.
func TestAnAnswerIsKeptWhole(t *testing.T) {
	t.Parallel()
	const page, words = "https://a.example", "Butter was exploited through its router 0xEE03."
	st := newState(&store.Research{}, store.Story{ID: "s"}, nil, nil, nil)
	st.res.Facts = []store.Fact{{ID: 1, Quote: "Butter was exploited", Page: page}}
	// Fact 1 was only attached to its question by a page's note.
	st.res.Questions = []store.Question{{ID: 1, State: store.QuestionOpen, Answer: []int{1}}, {ID: 2, State: store.QuestionOpen}}
	st.answeredBy(1, again{page: page, words: words})
	st.answeredBy(2, again{page: page, words: "router 0xEE03"})
	if len(st.res.Facts) != 2 || st.res.Facts[1].Quote != words {
		t.Fatalf("the facts are %+v, want the whole sentence kept once", st.res.Facts)
	}
	for _, q := range st.res.Questions {
		if !slices.Equal(q.Answer, []int{2}) {
			t.Errorf("question %d is answered by %v, want the whole sentence", q.ID, q.Answer)
		}
	}
}

// The web is not paid for a question whose answer one page read states, though
// the question stays open for a second page while the run has any left.
func TestTheWebIsNotAskedForWhatAPageStates(t *testing.T) {
	t.Parallel()
	st := newState(&store.Research{}, store.Story{ID: "s"}, nil, nil, nil)
	st.res.Facts = []store.Fact{{ID: 1, Quote: "The relay earns $4 million a year.", Page: "https://a.example", Kind: KindNews}}
	st.res.Questions = []store.Question{{ID: 1, Text: "How much does the relay earn?", Own: true, State: store.QuestionOpen}, {ID: 2, Text: "Who runs the relay?", Own: true, State: store.QuestionOpen}}
	st.fromNotes(map[int][]int{2: {1}})
	st.answer(map[int][]int{1: {1}})
	if st.question(1).State != store.QuestionOpen {
		t.Fatal("one retelling closed the question while pages may be left")
	}
	if got := st.forWeb(nil); len(got) != 1 || got[0].ID != 2 {
		t.Errorf("the web is asked for %+v, want the question no page answers alone", got)
	}
}

// A row of a table far down a page answers with the names of its columns and
// of what the page is about, and one that has lost its columns answers
// nothing: RISE's numbers stood beside Base's name, issue 600.
func TestARowOfAPageAnswersWithItsNames(t *testing.T) {
	t.Parallel()
	st := newState(&store.Research{}, store.Story{ID: "s", Headline: "Uniswap grows"}, nil, nil, nil)
	st.had = []Page{{Link: "https://defillama.com/protocol/uniswap", Title: "Uniswap - DefiLlama", Text: "# Uniswap ($UNI)",
		Whole: "# Uniswap ($UNI)\n* Total Value Locked $2.66b\n#\n|| Name | DEX Volume (24h)\n| Uniswap | $558.31m\n188.53+41.4% 603.98 on 21 Aug 2026 847.46 M+5.23% 1.00 3 Uniswap Chain"}}
	var got []string
	for _, p := range st.passages() {
		got = append(got, p.words)
	}
	want := []string{"Uniswap ($UNI)", "Uniswap ($UNI): Total Value Locked $2.66b", "Uniswap ($UNI), Uniswap, DEX Volume (24h): $558.31m"}
	if !slices.Equal(got, want) {
		t.Errorf("the page tells %q, want %q", got, want)
	}
}
