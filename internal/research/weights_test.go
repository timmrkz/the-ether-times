package research

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	few, trial := taught(chosenBriefs(3, misled))
	if trial.Pairs != 3*16 || trial.Better() {
		t.Errorf("three briefs gave the trial %+v, want 48 pairs and no change yet", trial)
	}
	many, trial := taught(chosenBriefs(20, misled))
	if !(many[1] > few[1] && few[1] > startWeights[1]) || !(many[0] < few[0] && few[0] < startWeights[0]) {
		t.Errorf("the weights went from %v over %v to %v, want the questions to count more with each brief and the news less", startWeights, few, many)
	}
	if !trial.Better() || trial.Start != 0 || trial.Learned != 320 {
		t.Errorf("the trial says %+v, want the learned weights right on every pair", trial)
	}
	l := &Learned{Weights: many, Trial: trial}
	if l.weigh() != many {
		t.Error("research does not use the weights that chose better")
	}
	if chance := (&Learned{Weights: many, Trial: Trial{Pairs: 1000, Start: 700, Learned: 715, Spread: 10}}); chance.weigh() != startWeights {
		t.Error("research uses weights that were ahead by what chance gives")
	}
	if (&Learned{Weights: few}).weigh() != startWeights || (*Learned)(nil).weigh() != startWeights {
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
	w, trial := taught(lessons)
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
	s := store.Story{ID: "s", Headline: "Ethereum doubles its gas limit", Items: []string{"a"}}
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
		w, _ := taught(chosenBriefs(20, page))
		for _, v := range w {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Errorf("%s: the weights are %v", name, w)
			}
		}
	}
	if w, trial := taught(nil); w != startWeights || trial != (Trial{}) {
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
