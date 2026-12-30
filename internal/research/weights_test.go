package research

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// meaningOf is an embedding model that knows two things a text may be about,
// each told by any of a few words parted by a bar, and gives any other text
// a point far from both. It keeps what it was asked.
func meaningOf(asked *[][]string, first, second string) stories.Embed {
	tells := func(text, words string) bool {
		return slices.ContainsFunc(strings.Split(words, "|"), func(w string) bool { return strings.Contains(text, w) })
	}
	return func(_ context.Context, texts []string) ([][]float32, error) {
		*asked = append(*asked, slices.Clone(texts))
		out := make([][]float32, len(texts))
		for i, text := range texts {
			switch {
			case tells(text, first):
				out[i] = []float32{1, 0, 0}
			case tells(text, second):
				out[i] = []float32{0, 1, 0}
			default:
				out[i] = []float32{0, 0, 1}
			}
		}
		return out, nil
	}
}

// A page that means the same as the news, or as a question still open, is
// read before one that shares neither, whatever words they are in, and a
// question answered counts no more.
func TestThePageCloserInMeaningToTheNewsOrAnOpenQuestionIsReadFirst(t *testing.T) {
	news, answer, other := "https://a.example/capacity-of-each-block-grows", "https://b.example/who-pays-the-builders", "https://c.example/a-tool-to-hold-your-keys-safe"
	s := store.Story{ID: "s", Headline: "Ethereum doubles its gas limit", Items: []string{"i"}}
	items := []store.Item{{ID: "i", URL: "https://news.example/i", Title: s.Headline, Links: []string{other, answer, news}}}
	st := newState(&store.Research{}, s, items, []string{"What is new?"}, nil)
	q := store.Question{ID: st.nextQuestion(), Text: "Do builders earn less?", Own: true, State: store.QuestionOpen}
	st.res.Questions = append(st.res.Questions, q)
	var asked [][]string
	embed := meaningOf(&asked, "block grows|gas limit", "builders")
	order := func() []string {
		t.Helper()
		if _, err := st.compare(context.Background(), embed); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, l := range st.ranked(nil) {
			if l.Step > 0 {
				out = append(out, l.Link)
			}
		}
		return out
	}
	if got := order(); len(got) != 3 || got[2] != other {
		t.Fatalf("read in the order %q, want the page of neither last", got)
	}
	if len(asked) != 1 || !slices.Contains(asked[0], stories.PagesThatAnswer(q.Text)) || slices.ContainsFunc(asked[0], func(text string) bool { return strings.Contains(text, "What is new?") }) {
		t.Errorf("asked about %q, want the story's question and none of Settings", asked)
	}
	if w := st.weighed(store.Lead{Link: answer, Step: 1}); w == nil || w.News != 0 || w.Asked != 1 {
		t.Errorf("the page of the question was weighed by %+v, want it to answer and not to tell the news", w)
	}
	st.question(q.ID).State = store.QuestionAnswered
	if got := order(); got[0] != news || len(asked) != 1 {
		t.Errorf("with the question answered read in the order %q, %d asks, want the news first and nothing asked again", got, len(asked))
	}
	if w := st.weighed(store.Lead{Link: answer, Step: 1}); w.Asked != 0 {
		t.Errorf("an answered question still counts, %+v", w)
	}
}

// Without the embedding model, or once it fails, the words a link shares
// with the headline say how close it is, research goes on, and what was
// never compared teaches nothing.
func TestWithoutTheEmbeddingModelTheWordsSayHowCloseALinkIs(t *testing.T) {
	about, repo := "https://site.example/why-the-gas-limit-of-ethereum-rises", "https://github.com/some/tool-for-wallets"
	s := store.Story{ID: "s", Headline: "Ethereum doubles its gas limit", Items: []string{"a"}}
	items := []store.Item{{ID: "a", URL: "https://news.example/a", Title: "Ethereum doubles its gas limit", Links: []string{repo, about}}}
	run := Run{Model: (&model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` }}).ask,
		Read: func(_ context.Context, link string) (Page, error) {
			return Page{Link: link, Text: "Ethereum's gas limit, " + link}, nil
		},
		Embed: func(context.Context, []string) ([][]float32, error) { return nil, errors.New("the model is gone") }}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	var read []string
	for _, r := range res.Trail {
		read = append(read, r.Link)
		if r.Weighed != nil {
			t.Errorf("%s says it was weighed by meaning, %+v", r.Link, r.Weighed)
		}
	}
	if want := []string{"https://news.example/a", about}; len(read) < 2 || !slices.Equal(read[:2], want) {
		t.Errorf("read %q, want the item and then the page on the gas limit", read)
	}
	if c.Compared != 0 || c.CompareFailed == 0 {
		t.Errorf("compared %d, failed %d, want the failure counted", c.Compared, c.CompareFailed)
	}
}

// What a page was picked by stands with it, for the briefs after to learn
// from.
func TestThePageReadKeepsWhatItWasWeighedBy(t *testing.T) {
	link := "https://site.example/why-the-gas-limit-of-ethereum-rises"
	s := store.Story{ID: "s", Headline: "Ethereum doubles its gas limit", Items: []string{"a"}}
	items := []store.Item{{ID: "a", URL: "https://news.example/a", Title: s.Headline, Links: []string{link}}}
	var asked [][]string
	run := Run{Model: (&model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` }}).ask,
		Read: func(_ context.Context, l string) (Page, error) {
			return Page{Link: l, Text: "The gas limit, " + l}, nil
		},
		Embed: meaningOf(&asked, "gas limit", "builders")}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == link })
	if i < 0 || res.Trail[i].Weighed == nil || res.Trail[i].Weighed.News != 1 || res.Trail[i].Weighed.Words != 3 || res.Trail[i].Weighed.Form >= 0 {
		t.Errorf("the trail is %+v, want the link with what it was weighed by", res.Trail)
	}
	if c.Compared == 0 || c.CompareFailed != 0 {
		t.Errorf("compared %d, failed %d", c.Compared, c.CompareFailed)
	}
}

// chosenBriefs is n briefs of ten pages each, two of which paid off, where
// pays gives what is known of a page that did and one that did not.
func chosenBriefs(n int, page func(brief, i int, paid bool) known) []lesson {
	var out []lesson
	for b := range n {
		var story []example
		for i := range 10 {
			story = append(story, example{known: page(b, i, i < 2), paid: i < 2})
		}
		out = append(out, lesson{brief: fmt.Sprint(b), chosen: [][]example{story}})
	}
	return out
}

// Where only closeness to the open questions tells what pays, and the news
// misleads, the briefs teach so, and research weighs by it once enough of
// them show it on pages the weights never saw.
func TestTheBriefsTeachWhatIsWorthMost(t *testing.T) {
	misled := func(b, i int, paid bool) known {
		if paid {
			return known{0.4, 0.55, 0, -2, 1}
		}
		return known{0.65 + 0.01*float64(i%3), 0.4 + 0.005*float64(b%4), 0, -2, 1}
	}
	few, _, trial := taught(chosenBriefs(3, misled))
	if trial.Pairs != 3*16 || trial.Better() {
		t.Errorf("three briefs gave the trial %+v, want 48 pairs and no change yet", trial)
	}
	many, usual, trial := taught(chosenBriefs(20, misled))
	if !(many[1] > few[1] && few[1] > startWeights[1]) || !(many[0] < few[0] && few[0] < startWeights[0]) {
		t.Errorf("the weights went from %v over %v to %v, want the questions to count more with each brief and the news less", startWeights, few, many)
	}
	if !trial.Better() || trial.Start != 0 || trial.Learned != 320 {
		t.Errorf("the trial says %+v, want the learned weights right on every pair", trial)
	}
	uses := func(l *Learned, w Weights, usual float64) bool {
		gotW, gotUsual := l.weigh()
		return gotW == w && gotUsual == usual
	}
	if !uses(&Learned{Weights: many, Usual: usual, Trial: trial}, many, usual) {
		t.Error("research does not use the weights that chose better")
	}
	if !uses(&Learned{Weights: many, Usual: usual, Trial: Trial{Pairs: 1000, Start: 700, Learned: 715, Spread: 10}}, startWeights, startUsual) {
		t.Error("research uses weights that were ahead by what chance gives")
	}
	if !uses(&Learned{Weights: few}, startWeights, startUsual) || !uses(nil, startWeights, startUsual) {
		t.Error("research uses weights nothing speaks for")
	}
}

// Weights that fit the pages they were trained on and no others are not
// used: each brief is judged by what the others taught. Here the news
// misleads in one brief and the questions in the other, so weights taught by
// both get every pair right, and those of the other brief none.
func TestWeightsThatOnlyFitTheirOwnPagesAreNotUsed(t *testing.T) {
	var lessons []lesson
	for off := range 2 {
		l := lesson{brief: fmt.Sprint(off)}
		for range 10 {
			l.chosen = append(l.chosen, chosenBriefs(1, func(_, _ int, paid bool) known {
				k := known{0.5, 0.5, 0, -2, 1}
				if k[off] = 0.7; paid {
					k[off] = 0.3
				}
				return k
			})[0].chosen...)
		}
		lessons = append(lessons, l)
	}
	w, _, trial := taught(lessons)
	if won(w, lessons[0].chosen[0][0], lessons[0].chosen[0][9]) != 1 || won(w, lessons[1].chosen[0][0], lessons[1].chosen[0][9]) != 1 {
		t.Fatalf("the weights %v do not fit the pages they were trained on, so this shows nothing", w)
	}
	if trial.Pairs != 320 || trial.Learned != 0 || trial.Better() {
		t.Errorf("the trial says %+v, want no pair right on pages the weights never saw", trial)
	}
}

// A page the search of the web brings is compared like any other, before it
// is picked.
func TestAPageSearchedForIsComparedToo(t *testing.T) {
	s := store.Story{ID: "s", Headline: "The team raised the gas limit of Ethereum", Items: []string{"a"}}
	items := []store.Item{{ID: "a", URL: "https://news.example/a", Title: s.Headline}}
	found := "https://site.example/why-the-gas-limit-of-ethereum-rises"
	var asked [][]string
	run := Run{Model: (&model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"a page"}` }}).ask,
		Questions: []string{"What is new?"}, Embed: meaningOf(&asked, "gas limit", "builders"),
		Seek: func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
			return []store.Lead{{Link: found, Step: 1, For: []int{open[0].ID}}}
		},
		Read: func(_ context.Context, l string) (Page, error) {
			return Page{Link: l, Text: "Ethereum doubles its gas limit, " + l}, nil
		}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(res.Trail, func(r store.Read) bool { return r.Link == found })
	if i < 0 || res.Trail[i].Weighed == nil {
		t.Errorf("the trail is %+v, want the page searched for with what it was weighed by", res.Trail)
	}
}

// Whatever the briefs hold, the weights stay numbers.
func TestTheWeightsStayNumbersWhateverTheBriefsHold(t *testing.T) {
	t.Parallel()
	for name, page := range map[string]func(b, i int, paid bool) known{
		"pages all alike": func(int, int, bool) known { return known{0.5, 0.5, 0, -2, 1} },
		"one tells all": func(_, _ int, paid bool) known {
			if paid {
				return known{1, 1, 3, 0, 1}
			}
			return known{}
		},
		"not a number":  func(int, int, bool) known { return known{math.NaN(), 1, 1, 1, 1} },
		"far too large": func(_, i int, _ bool) known { return known{1e200 * float64(i), 1, 1, 1, 1} },
	} {
		w, _, _ := taught(chosenBriefs(20, page))
		for _, v := range w {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Errorf("%s: the weights are %v", name, w)
			}
		}
	}
	if w, usual, trial := taught(nil); w != startWeights || usual != startUsual || trial != (Trial{}) {
		t.Errorf("no brief taught %v, %+v", w, trial)
	}
}

// The weights are learned from the briefs as they are kept: only pages
// research chose, compared by meaning, of stories that ran.
func TestTheWeightsAreLearnedFromTheBriefsAsKept(t *testing.T) {
	page := func(link string, asked float64) store.Read {
		r := followed(link, day)
		r.Weighed = &store.Weighed{Way: weighedWay, News: 0.5, Asked: asked, Form: -2}
		return r
	}
	docs, wall := "https://docs.example/exits", "https://news.example/other"
	trail := []store.Read{page(docs, 0.7), page(wall, 0.3), followed("https://news.example/never-compared", day)}
	facts := []store.Fact{{ID: 1, Quote: "The exit queue shrinks from 45 days to 9 days.", Page: docs}}
	b := store.Brief{ID: "2026-12-10", Order: []string{"a"}, Step: store.StepSent, Stories: []store.Story{
		ranStory("a", "The queue falls from 45 days to nine.", trail, facts...), ranStory("rejected", "The queue falls from 45 days to nine.", trail, facts...)}}
	var sh Shelf
	l := learnedFrom(t, &sh, shelfOf(b, store.Brief{ID: "2026-12-11"}), "2026-12-11")
	if l.Trial.Pairs != 1 || l.Trial.Start != 1 || l.Weights[1] <= startWeights[1] || l.Weights[1] > startWeights[1]+1 {
		t.Errorf("learned %v from %+v, want one pair, and the questions to count a little more", l.Weights, l.Trial)
	}
}

// The plan is shown the links a page just gave in the order of what they
// mean, since it names the ones read next.
func TestThePlanIsShownTheLinksClosestInMeaningFirst(t *testing.T) {
	near, far := "https://a.example/capacity-of-each-block-grows", "https://c.example/a-tool-to-hold-your-keys-safe"
	s := store.Story{ID: "s", Headline: "Ethereum doubles its gas limit", Items: []string{"a"}}
	items := []store.Item{{ID: "a", URL: "https://news.example/a", Title: s.Headline}}
	var plans []string
	var asked [][]string
	run := Run{Model: (&model{narrow: keepAll, plan: func(user string) string {
		plans = append(plans, user)
		return noPlan(user)
	}, note: func(string) string {
		return `{"facts":[],"links":[{"n":1,"for":[1]},{"n":2,"for":[1]}],"note":"a page"}`
	}}).ask,
		Questions: []string{"What is new?"}, Embed: meaningOf(&asked, "block grows|gas limit", "builders"),
		Read: func(_ context.Context, l string) (Page, error) {
			return Page{Link: l, Text: "Ethereum doubles its gas limit, " + l, Links: []string{far, near}}, nil
		}}
	if _, _, err := run.Research(context.Background(), s, items); err != nil {
		t.Fatal(err)
	}
	if len(plans) == 0 {
		t.Fatal("no plan was asked for")
	}
	_, links, _ := strings.Cut(plans[0], "Links not read yet:")
	if a, b := strings.Index(links, near), strings.Index(links, far); a < 0 || b < 0 || a > b {
		t.Errorf("the plan was shown %q, want the page on the news first", links)
	}
}

// weakLinks is a story whose one item links near pages on its very news and
// far ones on something else, with the pages behind them, none of which
// answers anything.
func weakLinks(near, far int) (store.Story, []store.Item, pages) {
	s := store.Story{ID: "s", Headline: "Ethereum doubles its gas limit", Items: []string{"a"}}
	it := store.Item{ID: "a", URL: "https://news.example/a", Title: s.Headline, Text: "Ethereum doubles its gas limit today."}
	read := pages{it.URL: {Title: s.Headline, Text: it.Text}}
	add := func(link string) {
		read[link] = Page{Title: "Ethereum", Text: "Ethereum and its gas limit, told at " + link + "."}
		it.Links = append(it.Links, link)
	}
	for i := range far {
		add(fmt.Sprintf("https://far%d.example/a-tool-to-hold-your-keys-safe", i))
	}
	for i := range near {
		add(fmt.Sprintf("https://near%d.example/capacity-of-each-block-grows", i))
	}
	return s, []store.Item{it}, read
}

// everyTurnAdds is a model that finds a fact on every page, so nothing but
// the links left ends a run, and leaves every question open with all of the
// links for it.
func everyTurnAdds() *model {
	return &model{narrow: keepAll, note: func(user string) string {
		_, rest, _ := strings.Cut(user, "in numbered lines:\n1. ")
		quote, _, _ := strings.Cut(rest, "\n")
		return `{"facts":[{"quote":"` + quote + `","answers":[]}],"links":[]}`
	}, plan: func(string) string {
		return `{"open":[{"question":1,"says":"","facts":[],"links":[1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16]}],"own":[]}`
	}}
}

// A run ends once every link left is far from the news and from its
// questions, and goes on while one of them is close: the user waits about 20
// seconds for each turn. Before it ends the web is asked, and what it gives
// is read.
func TestARunEndsWhereNoLinkLeftIsWorthATurn(t *testing.T) {
	t.Parallel()
	const found = "https://found.example/a-page-nobody-can-tell-from-its-address"
	for _, c := range []struct {
		name          string
		near, far     int
		web, unweigh  bool
		turns         int
		stopped, last string
	}{
		{"all far", 0, 12, false, false, 1, StopWeak, ""},
		{"close ones for one more turn", 4, 12, false, false, 2, StopWeak, ""},
		{"close ones for every turn", 16, 0, false, false, maxTurns, StopTurns, ""},
		{"the web has a page", 0, 12, true, false, 2, StopWeak, found},
		{"nothing says how close a link is", 0, 16, false, true, maxTurns, StopTurns, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, items, read := weakLinks(c.near, c.far)
			read[found] = Page{Title: "Ethereum", Text: "Ethereum raised its gas limit on Monday."}
			var asked [][]string
			var told []Turn
			run := Run{Model: everyTurnAdds().ask, Read: read.read, Questions: []string{"What is new?", "Compared to what?", "Why this way?", "Who gains?", "Who loses?", "What next?", "How much?", "Since when?"},
				Embed: meaningOf(&asked, "block grows|gas limit", "builders"),
				Told:  func(t Turn) { told = append(told, t) }}
			if c.unweigh {
				run.Embed = nil
			}
			if c.web {
				// The web is asked why the news happened, so it names what to ask why of.
				s.Headline, items[0].Title = "The team raised the gas limit of Ethereum", "The team raised the gas limit of Ethereum"
				run.Seek = func(context.Context, store.Research, []store.Question, func(string) bool) []store.Lead {
					return []store.Lead{{Link: found, Step: 1, For: []int{1}}}
				}
			}
			res, got, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if got.Turns != c.turns || got.Stopped != c.stopped {
				t.Errorf("%d turns, stopped %q, want %d and %q, told %+v, left %v", got.Turns, got.Stopped, c.turns, c.stopped, told, got.Left)
			}
			if weak := got.Left > 0 && got.Left < turnLeast; weak != (c.stopped == StopWeak) {
				t.Errorf("the turn not taken had the chance %v", got.Left)
			}
			// What the log says of each turn is what it was taken by.
			for _, turn := range told[1:] {
				if turn.Always != (c.unweigh || c.web) || !turn.Always && turn.Chance < turnLeast {
					t.Errorf("turn %d was taken at the chance %v, whatever it was %v", turn.Turn, turn.Chance, turn.Always)
				}
			}
			if c.last != "" && !slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == c.last }) {
				t.Errorf("read %+v, want the page of the web too", res.Trail)
			}
		})
	}
}

// A turn that added nothing has the next one explore the links nobody asked
// for. Where those are not worth a turn and a link for an open question is,
// that link is read, and the run does not end over it.
func TestATurnThatWasToExploreReadsTheLinksWorthOne(t *testing.T) {
	t.Parallel()
	s, items, read := weakLinks(6, 8)
	m := everyTurnAdds()
	adds := m.note
	// Only the close links may answer the question left open.
	m.plan = func(user string) string {
		var close []string
		for _, l := range regexp.MustCompile(`(?m)^(\d+)\. .*near`).FindAllStringSubmatch(user, -1) {
			close = append(close, l[1])
		}
		return `{"open":[{"question":1,"says":"","facts":[],"links":[` + strings.Join(close, ",") + `]}],"own":[]}`
	}
	pages := 0
	m.note = func(user string) string {
		if pages++; pages <= perTurn {
			return `{"facts":[],"links":[]}`
		}
		return adds(user)
	}
	var asked [][]string
	var told []Turn
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What is new?", "Compared to what?", "Why this way?", "Who gains?", "Who loses?", "What next?", "How much?", "Since when?"},
		Embed: meaningOf(&asked, "block grows|gas limit", "builders"), Told: func(t Turn) { told = append(told, t) }}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if len(told) < 2 || told[0].Facts != 0 {
		t.Fatalf("told %+v, stopped %q, want a turn after the first, which adds nothing", told, c.Stopped)
	}
	if told[1].Explore || told[1].Chance < turnLeast || told[1].Facts == 0 {
		t.Errorf("the second turn is %+v, want one of the close links", told[1])
	}
	if left := slices.ContainsFunc(res.Frontier, func(l store.Lead) bool { return strings.Contains(l.Link, "near") }); left || c.Stopped != StopWeak {
		t.Errorf("stopped %q with close links left %v, want every one of them read first", c.Stopped, left)
	}
}

// Research pressed again always reads one turn further, however far the
// links left are.
func TestResearchAgainReadsOnWhateverIsLeft(t *testing.T) {
	t.Parallel()
	s, items, read := weakLinks(0, 12)
	var asked [][]string
	run := Run{Model: everyTurnAdds().ask, Read: read.read, Questions: []string{"What is new?", "Compared to what?", "Why this way?"}, Embed: meaningOf(&asked, "block grows|gas limit", "builders")}
	first, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if c.Stopped != StopWeak {
		t.Fatalf("the first run stopped %q, so this shows nothing", c.Stopped)
	}
	s.Research = &first
	second, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if c.Turns != 1 || len(second.Trail) <= len(first.Trail) {
		t.Errorf("%d turns and %d pages after %d, want one turn further", c.Turns, len(second.Trail), len(first.Trail))
	}
}

// What the story was handed, what was searched for and what may answer the
// user's note is read however far it looks.
func TestSomeLinksAreReadHoweverFarTheyLook(t *testing.T) {
	far := store.Lead{Link: "https://far.example/a-tool-to-hold-your-keys-safe", Step: 1}
	near := store.Lead{Link: "https://near.example/capacity-of-each-block-grows", Step: 1}
	s, items, _ := weakLinks(0, 0)
	st := newState(&store.Research{}, s, items, []string{"What is new?"}, nil)
	st.res.Questions = append(st.res.Questions, store.Question{ID: 7, Text: "Who pays?", Note: true, State: store.QuestionOpen}, store.Question{ID: 8, Text: "Since when?", Note: true, State: store.QuestionAnswered})
	st.close[far.Link], st.close[near.Link] = nearness{}, nearness{1, 1}
	st.sought["https://sought.example/x"], st.first["https://first.example/x"] = true, true
	handed, forNote, answered := far, far, far
	handed.Step, forNote.For, answered.For = 0, []int{7}, []int{8}
	for _, c := range []struct {
		name  string
		leads []store.Lead
		worth bool
	}{
		{"far", []store.Lead{far}, false},
		{"far, for a question of the note answered since", []store.Lead{answered}, false},
		{"near", []store.Lead{near}, true},
		{"near among far", []store.Lead{far, near, far}, true},
		{"never compared", []store.Lead{{Link: "https://new.example/x", Step: 1}}, true},
		{"handed", []store.Lead{handed}, true},
		{"for the note", []store.Lead{forNote}, true},
		{"searched for", []store.Lead{{Link: "https://sought.example/x", Step: 1}}, true},
		{"read first", []store.Lead{{Link: "https://first.example/x", Step: 1}}, true},
	} {
		var picks []pick
		for _, l := range c.leads {
			picks = append(picks, pick{lead: l, weighed: st.weighed(l)})
		}
		if got, always := st.best(picks); (always || got >= turnLeast) != c.worth {
			t.Errorf("%s: the best chance is %v, read whatever it is %v, want it worth a turn %v", c.name, got, always, c.worth)
		}
	}
}

// The chance of a page is one: of the pages the weights learned from, two in
// ten paid off, and the chances say so together.
func TestTheChancesAddUpToThePagesThatPaid(t *testing.T) {
	lessons := chosenBriefs(20, func(b, i int, paid bool) known {
		k := known{0.4 + 0.02*float64((b+i)%7), 0.4 + 0.02*float64((b*3+i)%5), 0, -2, 1}
		if paid {
			k[1] += 0.1
		}
		return k
	})
	w, usual, _ := taught(lessons)
	sum := 0.0
	for _, l := range lessons {
		for _, p := range l.chosen[0] {
			sum += logistic(w.of(p.known) + usual)
		}
	}
	if math.Abs(sum-40) > 0.5 {
		t.Errorf("the chances of 200 pages add up to %.1f, want the 40 that paid", sum)
	}
}
