package research

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// A question is answered by what the run read already, before the archive,
// a place or the web is asked: here by a sentence far below the 3,000 letters
// the model was given of the page. The sentence becomes a fact, one is
// enough, and nobody else is asked. What was chosen is kept.
func TestAQuestionIsAnsweredByWhatWasReadAlready(t *testing.T) {
	t.Parallel()
	s, items := story()
	const page, answer = "https://devnet.example/p", "Devnet 3 holds 12 million ETH in its test validators."
	items[0].Links = []string{page}
	text := strings.Repeat("Devnet 3 is a network for tests. ", 100)
	for name, c := range map[string]struct {
		says, answer string
		want         string
		unsaid       bool
		graded       int
		doubts       bool
	}{
		"the answer":                     {says: answer, answer: answer, want: store.QuestionAnswered},
		"none of them":                   {answer: answer},
		"nobody has said it":             {says: "has not disclosed", answer: "The team has not disclosed how much ETH devnet 3 holds.", unsaid: true},
		"what the user taught doubts it": {says: answer, answer: answer, doubts: true},
		"the user said it is wrong":      {says: answer, answer: answer, graded: store.GradeWrong},
		"the user moved it closer":       {says: answer, answer: answer, graded: store.GradeCloser, doubts: true, want: store.QuestionAnswered},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var shown []string
			m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"nothing"}` },
				again: func(user string) string { shown = append(shown, user); return c.says }}
			sought := 0
			var chosen []store.Choice
			run := Run{Model: m.ask, Read: pages{page: {Title: "Devnet 3 in numbers", Text: text, Whole: text + c.answer}}.read,
				Chose: func(c []store.Choice) { chosen = c },
				Graded: func(string) map[string]int {
					return map[string]int{store.Sentence{Page: page, Words: c.answer}.ID(): c.graded}
				},
				Doubts: func(store.Choice) bool { return c.doubts },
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
			if c.graded == store.GradeWrong {
				if slices.ContainsFunc(shown, func(s string) bool { return strings.Contains(s, c.answer) }) || res.Questions[0].State == store.QuestionAnswered {
					t.Errorf("a sentence the user said is wrong was offered again: %q", shown)
				}
				return
			}
			if len(shown) == 0 || !strings.Contains(shown[0], "The question: How much ETH does devnet 3 hold?\n") || !strings.Contains(shown[0], "[Devnet 3 in numbers] "+c.answer) {
				t.Fatalf("the model was shown %q, want the question and the sentence under its page's title", shown)
			}
			q := res.Questions[0]
			if doubted := slices.ContainsFunc(chosen, func(c store.Choice) bool { return c.Doubted }); doubted != (c.doubts && c.graded == 0) || (got.Doubted > 0) != doubted {
				t.Errorf("a pick is doubted: %v, %d counted", doubted, got.Doubted)
			}
			if len(chosen) == 0 || chosen[0].Kind != store.ChoiceAnswers || chosen[0].About != store.AskedOf(s.ID, q) || !slices.Contains(chosen[0].Of, store.Sentence{Page: page, Words: c.answer}.ID()) || len(chosen[0].Hints) != len(chosen[0].Of) {
				t.Errorf("the choice kept is %+v", chosen)
			}
			if c.want == "" {
				if q.State == store.QuestionAnswered || q.Best != 0 || q.Unsaid != c.unsaid || got.Again != 0 || len(res.Facts) != 0 || (sought == 0) != c.unsaid {
					t.Errorf("the question is %+v with the facts %+v, sought %d times", q, res.Facts, sought)
				}
				return
			}
			if q.State != c.want || got.Again != 1 || sought != 0 {
				t.Errorf("the question is %+v, %d answered, sought %d times, want it answered and nobody asked", q, got.Again, sought)
			}
			if len(res.Facts) != 1 || res.Facts[0].Quote != answer || res.Facts[0].Page != page || !slices.Equal(q.Answer, []int{res.Facts[0].ID}) || q.Best != res.Facts[0].ID || q.Sure != 0.9 {
				t.Errorf("the facts are %+v and the question %+v, want the page's sentence", res.Facts, q)
			}
		})
	}
}

// A sentence of the archive held against a question keeps the numbers the app
// knows whole, so the fact it becomes has them, whoever makes it one.
func TestAHeldSentenceKeepsItsNumbers(t *testing.T) {
	t.Parallel()
	const answer = "Devnet 3 holds $2 million in deposits."
	n := store.Number{Of: "Devnet 3", What: "deposits", Much: "$2 million", To: day}
	s, items := story()
	m := &model{again: func(string) string { return answer }}
	st := newState(&store.Research{}, s, items, nil, nil)
	st.res.Questions = []store.Question{{ID: 1, Text: "How much in deposits does devnet 3 hold?", Own: true, State: store.QuestionOpen}}
	run := Run{Model: m.ask, Archive: ArchiveFrom(slices.Values(briefs(nil, []store.Item{{ID: "f", Kind: "finding", URL: "https://list.example", Title: "Devnet 3 leads in deposits", Text: answer, Numbers: []store.Number{n}}})), nil)}
	var c Counts
	run.lookAgain(t.Context(), st, &c, againQuestions, true)
	held := st.res.Questions[0].Held
	if len(held) != 1 || !slices.Equal(held[0].Numbers, []store.Number{n}) || len(st.res.Facts) != 1 || !slices.Equal(st.res.Facts[0].Numbers, []store.Number{n}) {
		t.Errorf("held %+v, and the facts are %+v, want %+v on both", held, st.res.Facts, n)
	}
}

// A second look goes only through the pages read since the first, and none
// is asked for with nothing new.
func TestASecondLookIsOfNewPagesAlone(t *testing.T) {
	t.Parallel()
	s, items := story()
	var shown []string
	m := &model{again: func(user string) string { shown = append(shown, user); return "" }}
	st := newState(&store.Research{Questions: []store.Question{{ID: 1, Text: "Who runs devnet 3?", Own: true, State: store.QuestionOpen}},
		Facts: []store.Fact{{ID: 1, Quote: "Devnet 3 has a budget.", Page: "https://a.example"}}}, s, items, nil, nil)
	st.res.Questions = []store.Question{{ID: 1, Text: "Who runs devnet 3?", Own: true, State: store.QuestionOpen}}
	run := Run{Model: m.ask}
	var c Counts
	st.had = []Page{{Link: "https://b.example", Text: "Devnet 3 runs on Monday."}}
	run.lookAgain(t.Context(), st, &c, againQuestions, false)
	run.lookAgain(t.Context(), st, &c, againQuestions, false)
	st.had = append(st.had, Page{Link: "https://c.example", Text: "Devnet 3 runs on Tuesday."})
	run.lookAgain(t.Context(), st, &c, againQuestions, false)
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
		again: func(string) string { return says }}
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
	// The place is looked for after every turn but the last two, and the
	// questions give pages for just those.
	const spent = perTurn * (maxTurns - 2)
	for i := range spent / pagesPerQuestion {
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
	if !slices.Equal(order, []string{"place", "web"}) || got.Pages <= spent {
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
	m := &model{again: func(user string) string { shown = append(shown, user); return "" }}
	st := newState(&store.Research{}, s, items, nil, nil)
	st.res.Questions = []store.Question{{ID: 1, Text: "Which models did EthBench test?", Own: true, State: store.QuestionOpen}}
	const link = "https://web.example/a"
	st.had = []Page{{Link: link, Title: "EthBench tests 17 models", Text: "It has three parts. The models it tests come from Acme and five labs more."}}
	st.led[link] = store.Lead{Link: link, Why: FromWeb, For: []int{1}}
	run := Run{Model: m.ask}
	var c Counts
	run.lookAgain(t.Context(), st, &c, againQuestions, false)
	st.res.Questions = append(st.res.Questions, store.Question{ID: 2, Text: "Which labs made the models?", Own: true, State: store.QuestionOpen})
	run.lookAgain(t.Context(), st, &c, againLast, false)
	if len(shown) != 2 || !strings.Contains(shown[0], "come from Acme and five labs more") || !strings.Contains(shown[1], "The question: Which labs made the models?") || !strings.Contains(shown[1], "come from Acme and five labs more") {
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
		Run{Model: m.ask}.lookAgain(b.Context(), st, new(Counts), againQuestions, false)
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

// A sentence says nobody knows only where that is what the question asks.
func TestWhatNobodyKnowsIsWhatWasAsked(t *testing.T) {
	t.Parallel()
	for words, c := range map[string]struct {
		question string
		unsaid   bool
	}{
		"An unknown attacker drained $3 million.":                          {"How much was drained?", false},
		"It is not known who paid, but Acme refunded $4 million.":          {"How much did Acme refund?", false},
		"Acme refunded $4 million, but has not disclosed who paid for it.": {"Who paid for it?", true},
		"Acme bought the bridge for an undisclosed sum.":                   {"What sum did Acme pay for the bridge?", true},
		"The attacker remains unknown.":                                    {"Who is the attacker?", true},
		"The team hasn't said when it opens.":                              {"When does it open?", true},
		"Acme declined to say how many users were hit.":                    {"How many users were hit?", true},
		"The bridge opens on Monday.":                                      {"When does the bridge open?", false},
	} {
		if got := unsaidOf(c.question, words); got != c.unsaid {
			t.Errorf("%q of %q: nobody knows is %v", words, c.question, got)
		}
	}
}
