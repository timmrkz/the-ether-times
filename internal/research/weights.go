package research

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
	"ethertimes/internal/weigh"
)

// How a link is weighed before its page is read: by how close it is in
// meaning to the story's news and to its open questions, and by what the
// briefs before taught of what each of these is worth. See
// docs/decisions/2026-12-25-research-learns-which-pages-pay-off.md.

// known is what is known of a page before it is read, each as a number: how
// close it is by meaning to the news and to the open question closest to it,
// how many words of the news it shares, the logarithm of how often its form
// pays off, and how many links it lies from the story's items.
type known [5]float64

// Weights is what each part of known is worth.
type Weights known

// startWeights is what research weighs by until the briefs teach better.
// Tried on the 859 pages research chose for the stories of 16 to 24 December
// 2026: of two pages of one story, one whose fact went out and one without,
// they put the one that paid first 74 times in 100, the words a link shares
// with the headline 68 times, and the kind of site alone, as until then, 49.
var startWeights = Weights{4, 4, 0, 1, -0.5}

// startUsual is how often a page pays off beside startWeights, see chance:
// fitted to 694 of the same pages, 92 of which paid. Put in eight groups by
// their chance, those told 5 in 100 paid 2 to 10 times and those told 33
// paid 26.
const startUsual = -3.6

// knownOf is w as a page weighed step links away.
func knownOf(w store.Weighed, step int) known {
	return known{w.News, w.Asked, float64(w.Words), w.Form, float64(step)}
}

// of is how likely a page is to give the story a fact it goes out with. The
// more, the likelier, and state.chance says how likely that is.
func (w Weights) of(k known) float64 {
	sum := 0.0
	for i := range w {
		sum += w[i] * k[i]
	}
	return sum
}

// weigh is the weights research uses, and how often a page pays off beside
// them: the ones the briefs taught once they chose better than the ones it
// started with, on pages they never saw.
func (l *Learned) weigh() (w Weights, usual float64) {
	if l != nil && l.Trial.Better() {
		return l.Weights, l.Usual
	}
	return startWeights, startUsual
}

// nearness is how close a lead is by meaning to the story's news, and to
// the open question it is closest to.
type nearness struct{ news, asked float64 }

// The words a lead shares with the headline stand in for its closeness
// where the embedding model gave none: farApart for none, and up to
// sharedMost of them bring it to what a page on the very news has.
const (
	farApart   = 0.35
	sharedMost = 3
	wordNear   = 0.1
)

// weighedWay is the way the numbers of store.Weighed are made: the embedding
// model, how a page and a question are put to it, what is known of a page
// before it is read, and the forms of page. It is counted up whenever one of
// them changes, so numbers of another way teach nothing, see lessonOf.
const weighedWay = 1

// weighed is what l is weighed by, nil when the embedding model did not
// compare it: what the words stand in for teaches nothing of meaning.
func (st *state) weighed(l store.Lead) *store.Weighed {
	c, ok := st.close[l.Link]
	if !ok {
		return nil
	}
	return &store.Weighed{Way: weighedWay, News: c.news, Asked: c.asked, Words: min(st.shared(l), sharedMost), Form: math.Log(st.learned.rate(formOf(l.Link)))}
}

// worth is how likely the page of l is to give the story a fact it goes out
// with.
func (st *state) worth(l store.Lead) float64 {
	w := st.weighed(l)
	if w == nil {
		n := min(st.shared(l), sharedMost)
		near := farApart + wordNear*float64(n)
		w = &store.Weighed{News: near, Asked: near, Words: n, Form: math.Log(st.learned.rate(formOf(l.Link)))}
	}
	weights, _ := st.learned.weigh()
	return weights.of(knownOf(*w, l.Step))
}

// chance is how likely the page of l is to give the story a fact it goes
// out with, from 0 to 1.
func (st *state) chance(l store.Lead) float64 {
	_, usual := st.learned.weigh()
	return logistic(st.worth(l) + usual)
}

func logistic(x float64) float64 { return weigh.Logistic(x) }

// turnLeast is the least chance the best link of a turn after the first
// needs for the turn to be taken. On the 73 stories researched from 16 to
// 25 December 2026 it would have left out 1 of 100 turns in the order they
// were read then, with none of the 92 pages that paid off, and 11 of 100
// with the best links read first, with 2 of the 92. A turn takes about 21
// seconds on an M2 Max, issue 578.
const turnLeast = 0.04

// best is the chance of the best link of picks, of those it can be told of.
// always says that one of them is read whatever its chance: what the story
// was handed, what was searched for, what may answer the user's note, and
// one the embedding model did not compare.
func (st *state) best(picks []pick) (chance float64, always bool) {
	for _, p := range picks {
		if p.weighed == nil || p.lead.Step == 0 || st.first[p.lead.Link] || st.sought[p.lead.Link] || st.servesNote(p.lead) {
			always = true
		}
		if p.weighed != nil {
			chance = max(chance, st.chance(p.lead))
		}
	}
	return chance, always
}

// worthy is the next n pages of those worth a turn, the best first.
func (st *state) worthy(n int) []pick {
	open := st.openIDs()
	var out []pick
	for _, l := range st.ranked(open) {
		p := pick{lead: l, question: st.forQuestion(l, open, out), weighed: st.weighed(l)}
		if chance, always := st.best([]pick{p}); len(out) < n && (always || chance >= turnLeast) {
			out = append(out, p)
		}
	}
	return out
}

// shared is how many words of the story's news stand in what is known of
// l's page before it is read, each counted once.
func (st *state) shared(l store.Lead) int {
	said := map[string]bool{}
	for _, w := range stories.Terms(st.saidOf(l)) {
		if st.newsWords[w] {
			said[w] = true
		}
	}
	return len(said)
}

// compare asks the embedding model how close what is known of each lead on
// the frontier is to the story's news and to the questions about the story
// still open, and says how many leads it asked about. A text is asked about
// once a run. A question answered since counts no more, and a new one counts
// for every lead. The questions of Settings are asked of every story, so
// they tell no page from another. Without the model, or when it fails, the
// words count, see worth.
func (st *state) compare(ctx context.Context, embed stories.Embed) (int, error) {
	news := st.news()
	if embed == nil || news == "" {
		return 0, nil
	}
	news = stories.PagesOn(news)
	var texts []string
	need := func(text string) bool {
		if slices.Contains(texts, text) || st.points[text] != nil {
			return false
		}
		texts = append(texts, text)
		return true
	}
	need(news)
	var asked []string
	for _, q := range st.res.Questions {
		if (q.Own || q.Note) && q.State == store.QuestionOpen && q.Text != "" {
			text := stories.PagesThatAnswer(oneLine(q.Text, 300))
			need(text)
			asked = append(asked, text)
		}
	}
	said, leads := map[string]string{}, 0
	for _, l := range st.res.Frontier {
		if text := st.saidOf(l); text != "" {
			said[l.Link] = text
			if need(text) {
				leads++
			}
		}
	}
	if err := st.point(ctx, embed, texts); err != nil {
		return 0, err
	}
	for link, text := range said {
		at := st.points[text]
		c := nearness{news: float64(stories.Dot(st.points[news], at)), asked: -1}
		for _, q := range asked {
			c.asked = max(c.asked, float64(stories.Dot(st.points[q], at)))
		}
		if len(asked) == 0 {
			c.asked = c.news
		}
		st.close[link] = c
	}
	return leads, nil
}

// point has the embedding model give the points of those of texts it was not
// asked about in this run, see state.points.
func (st *state) point(ctx context.Context, embed stories.Embed, texts []string) error {
	if embed == nil {
		return errors.New("no embedding model")
	}
	var fresh []string
	for _, text := range texts {
		if st.points[text] == nil && !slices.Contains(fresh, text) {
			fresh = append(fresh, text)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	points, err := embed(ctx, fresh)
	if err != nil {
		return err
	}
	if len(points) != len(fresh) {
		return fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(fresh))
	}
	for i, text := range fresh {
		st.points[text] = points[i]
	}
	return nil
}

// example is one page research chose: what was known of it, and whether it
// paid off.
type example struct {
	known known
	paid  bool
}

// Trial is how the weights the briefs teach chose beside the ones research
// started with: of Pairs of two pages of one story, one that paid off and
// one that did not, how many each put the right way round, a tie half. Each
// brief is judged by weights the other briefs taught, so none is tried on
// what it learned from. Spread is how far Learned less Start would come out
// by chance, from how much it differs story by story.
type Trial struct {
	Pairs          int
	Start, Learned float64
	Spread         float64
}

// trialLeast is the fewest pairs a trial says anything by: the 65 stories of
// 16 to 24 December 2026 had about 1,000.
const trialLeast = 200

// trialSure is how many times its spread the lead of the weights the briefs
// teach has to be, which chance alone gives 1 time in 20.
const trialSure = 1.6

// Better says the weights the briefs teach are the ones to use.
func (t Trial) Better() bool {
	return t.Pairs >= trialLeast && t.Learned-t.Start > trialSure*t.Spread
}

// taught is the weights lessons teach, how often a page pays off beside
// them, and how such weights chose.
func taught(lessons []lesson) (Weights, float64, Trial) {
	trial := Trial{}
	for i, l := range lessons {
		if len(l.chosen) == 0 {
			continue
		}
		w, _ := train(lessons, i)
		for _, pages := range l.chosen {
			lead := 0.0
			for _, a := range pages {
				for _, b := range pages {
					if a.paid && !b.paid {
						start, learned := won(startWeights, a, b), won(w, a, b)
						trial.Pairs++
						trial.Start += start
						trial.Learned += learned
						lead += learned - start
					}
				}
			}
			trial.Spread += lead * lead
		}
	}
	trial.Spread = math.Sqrt(trial.Spread)
	w, usual := train(lessons, -1)
	return w, usual, trial
}

// won is how right w has it that a is worth more than b.
func won(w Weights, a, b example) float64 {
	switch x, y := w.of(a.known), w.of(b.known); {
	case x > y:
		return 1
	case x < y:
		return 0
	}
	return 0.5
}

// spread is how far each part of known lies apart from page to page, on the
// pages startWeights was tried on, so pull holds each weight alike.
var spread = known{0.11, 0.11, 1.1, 0.4, 0.6}

// pull is how strongly each weight is held to where it started, in pages: a
// few briefs move them little and twenty as far as they show.
const pull = 30

// train is the weights the pages of every lesson but the one at without teach,
// held to startWeights by pull, and how often a page pays off beside them, see
// weigh.Start. Without a page to learn from they are startWeights and
// startUsual.
func train(lessons []lesson, without int) (w Weights, usual float64) {
	var pages []weigh.Case
	for i, l := range lessons {
		if i == without {
			continue
		}
		for _, chosen := range l.chosen {
			for _, p := range chosen {
				pages = append(pages, weigh.Case{Hints: p.known[:], Right: p.paid})
			}
		}
	}
	learned := weigh.Start{Weights: weigh.Weights{Of: startWeights[:], Usual: startUsual}, Spread: spread[:], Pull: pull}.Learn(pages)
	copy(w[:], learned.Of)
	return w, learned.Usual
}
