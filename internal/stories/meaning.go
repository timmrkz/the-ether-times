package stories

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"sync"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// Grouping by meaning, beside the ties of keys and words, as Tim asked
// on 15 December 2026: two items that tell one piece of news in their
// own words share few words, and the embedding model puts them close
// together. The two kinds of tie feed one clustering, see Plan's near.

// Embed gives each text its point, of unit length, see engine.Embed.
// Each text carries its instruction, see Meant.
type Embed func(ctx context.Context, texts []string) ([][]float32, error)

// The instructions the embedding model is given, as its maker asks:
// Instruct, the task, then Query and the text. eventTask is grouping's,
// and both texts of a pair get it, since neither is the question.
// topicTask is the one that asks what a text is about, see aside.go.
const (
	eventTask = "Instruct: Find the news items that report the same event\nQuery:"
	topicTask = "Instruct: Decide whether this news is about cryptocurrency, blockchains or Ethereum\nQuery:"
)

// meaningRunes is the most of a text that is embedded, about 600
// tokens: what an item is about is said at its start.
const meaningRunes = 2400

// Meant is text as the embedding model is asked about it for task: the
// instruction, then the text's start.
func Meant(task, text string) string { return task + runes.Prefix(text, meaningRunes) }

// SameEvent is text as it is asked about when what matters is whether
// two texts tell the same news, as grouping asks.
func SameEvent(text string) string { return Meant(eventTask, text) }

// meaningTie is the cosine of two items' points from which they are
// tied. Measured on the first runs on the Mac, 15 December 2026: pairs
// at 0.75 and more were the same news retold, and pairs from 0.70 news
// of one theme, like Bitcoin's exposed coins or Ethereum's move to
// post-quantum keys. Tim chose themes, since stories may rather be too
// wide than too narrow and he splits them by hand. The log names the
// pairs of items around it, see Result.Pairs.
const meaningTie = 0.70

// nearSteps are the cosines Result.Near counts the pairs of items from.
var nearSteps = [...]float32{0.70, 0.75, 0.80, 0.85, 0.90}

// Points keeps what the embedding model said of the open brief's
// texts, so a grouping asks it only of the items new since: each item's
// point for grouping, and for an item that names nothing of crypto its
// point for what it is about, with the examples it is held against, see
// aside.go. Each point is kept by the hash of the text as the model was
// asked it, so an item whose text changed is asked again. They are kept
// in the brief's folder, store.Points, so a restart, which comes between
// nearly every two Collects, loses none, as Tim asked on 15 December
// 2026, and in memory while the app runs, so the file is read once. It
// is the app's, and safe from several goroutines.
type Points struct {
	mu sync.Mutex
	// brief is the brief kept holds the points of, empty before the
	// first grouping.
	brief string
	kept  store.Points
}

// meaningText is what an item is embedded from: its title and its text.
func meaningText(it store.Item) string {
	if it.Title == "" {
		return it.Text
	}
	return it.Title + "\n" + it.Text
}

// meanings is what the embedding model said of a brief's items: the
// point of each for grouping, event, and of those that name nothing of
// crypto for what they are about, topic, by item ID, and the centres of
// the examples, nil when no item needed them. Kept is how many of the
// points were kept from before rather than asked, and Unkept why the
// points could not be kept for the next time, for the log.
type meanings struct {
	event, topic map[string][]float32
	centres      *poles
	kept         int
	unkept       string
}

// meaningsOf gives the points of every item of b that has one, asking
// embed, in one call, of the texts with no point kept yet from model,
// and keeps the points of b's texts in its folder, and none of texts b
// no longer has.
func (ps *Points) meaningsOf(ctx context.Context, st *store.Store, b *store.Brief, embed Embed, model string) (meanings, error) {
	type asked struct {
		into map[string][]float32
		id   string
		sum  [32]byte
	}
	m := meanings{event: map[string][]float32{}, topic: map[string][]float32{}}
	var all []asked
	add := func(into map[string][]float32, id, text string) {
		all = append(all, asked{into, id, sha256.Sum256([]byte(text))})
	}
	var texts []string
	unworded := false
	for _, it := range b.Items {
		if it.Kind == "finding" {
			// A finding is numbers of a dashboard, told by its place.
			continue
		}
		text := meaningText(it)
		texts = append(texts, SameEvent(text))
		add(m.event, it.ID, texts[len(texts)-1])
		if CryptoWords(it) {
			continue
		}
		unworded = true
		texts = append(texts, Meant(topicTask, text))
		add(m.topic, it.ID, texts[len(texts)-1])
	}
	if unworded {
		for _, text := range topicExamples.texts() {
			texts = append(texts, text)
			add(nil, "", text)
		}
	}
	// Held while the model answers too, so a second grouping of the
	// brief waits for the first and then finds every point kept.
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if ps.brief != b.ID || ps.kept.Model != model {
		kept, err := st.Points(b.ID)
		if err != nil || kept.Model != model || kept.Of == nil {
			// Points that cannot be read are asked again, and so are
			// another model's: they mean nothing to this one.
			kept = store.Points{Model: model, Of: map[[32]byte][]float32{}}
		}
		ps.brief, ps.kept = b.ID, kept
	}
	var ask []string
	var askOf [][32]byte
	needs := map[[32]byte]bool{}
	for i, a := range all {
		if needs[a.sum] {
			continue
		}
		needs[a.sum] = true
		if _, ok := ps.kept.Of[a.sum]; ok {
			m.kept++
			continue
		}
		ask, askOf = append(ask, texts[i]), append(askOf, a.sum)
	}
	if len(ask) > 0 {
		got, err := embed(ctx, ask)
		if err != nil {
			return meanings{}, err
		}
		if len(got) != len(ask) {
			return meanings{}, fmt.Errorf("the embedding model gave %d points for %d texts", len(got), len(ask))
		}
		for i, sum := range askOf {
			ps.kept.Of[sum] = got[i]
		}
	}
	gone := 0
	for sum := range ps.kept.Of {
		if !needs[sum] {
			delete(ps.kept.Of, sum)
			gone++
		}
	}
	var examples [][]float32
	for _, a := range all {
		p := ps.kept.Of[a.sum]
		if a.into == nil {
			examples = append(examples, p)
			continue
		}
		a.into[a.id] = p
	}
	if unworded {
		m.centres = topicExamples.poles(examples)
	}
	if len(ask) > 0 || gone > 0 {
		// A brief that went out meanwhile is grouped no more, and keeps
		// no points.
		err := st.WritePoints(b.ID, ps.kept)
		if err != nil && !errors.Is(err, store.ErrOut) && !errors.Is(err, store.ErrEarlier) {
			m.unkept = err.Error()
		}
	}
	return m, nil
}

// nearFor is Plan's near over the items of b, by their points: two items
// mean the same when the cosine of their points is meaningTie or more.
// nil when no item has a point.
func nearFor(b *store.Brief, points map[string][]float32) func(i, j int) bool {
	if len(points) == 0 {
		return nil
	}
	of := make([][]float32, len(b.Items))
	for i, it := range b.Items {
		of[i] = points[it.ID]
	}
	return func(i, j int) bool { return Dot(of[i], of[j]) >= meaningTie }
}

// nearCounts counts the pairs of items of b at each of nearSteps, and
// names those at the first step or closer, each as the IDs of its items
// and their cosine, the closest first.
func nearCounts(b *store.Brief, points map[string][]float32) ([]int, []string) {
	counts := make([]int, len(nearSteps))
	var ids []string
	var ps [][]float32
	for _, it := range b.Items {
		if p := points[it.ID]; p != nil {
			ids, ps = append(ids, it.ID), append(ps, p)
		}
	}
	type pair struct {
		name string
		c    float32
	}
	var pairs []pair
	for i := range ps {
		for j := i + 1; j < len(ps); j++ {
			c := Dot(ps[i], ps[j])
			for k, step := range nearSteps {
				if c >= step {
					counts[k]++
				}
			}
			if c >= nearSteps[0] && len(pairs) < maxPairs {
				pairs = append(pairs, pair{fmt.Sprintf("%s %s %.2f", ids[i], ids[j], c), c})
			}
		}
	}
	slices.SortStableFunc(pairs, func(x, y pair) int { return cmp.Compare(y.c, x.c) })
	names := make([]string, len(pairs))
	for i, p := range pairs {
		names[i] = p.name
	}
	return counts, names
}

// maxPairs is the most pairs one log line names, so a day of near
// copies cannot make it huge: about 40 KB.
const maxPairs = 1000

// Dot is the cosine of two points of unit length, 0 when either is
// missing or they differ in length.
func Dot(a, b []float32) float32 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
