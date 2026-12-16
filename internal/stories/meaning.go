package stories

import (
	"cmp"
	"context"
	"crypto/sha256"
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

// Points keeps the point of each item, by its ID and its text, so a
// second grouping of the day asks the model only of the items new since.
// It is the app's, kept while it runs, and safe from several goroutines.
type Points struct {
	mu  sync.Mutex
	got map[string]point
}

type point struct {
	sum [32]byte
	p   []float32
}

// meaningText is what an item is embedded from: its title and its text.
func meaningText(it store.Item) string {
	if it.Title == "" {
		return it.Text
	}
	return it.Title + "\n" + it.Text
}

// pointsOf gives the point of every item of b that has one, by item ID,
// asking embed of those not kept yet, and forgets the points of items
// b no longer has.
func (ps *Points) pointsOf(ctx context.Context, b *store.Brief, embed Embed) (map[string][]float32, error) {
	ps.mu.Lock()
	if ps.got == nil {
		ps.got = map[string]point{}
	}
	var ask []store.Item
	var texts []string
	sums := map[string][32]byte{}
	for _, it := range b.Items {
		if it.Kind == "finding" {
			// A finding is numbers of a dashboard, told by its place.
			continue
		}
		text := meaningText(it)
		sum := sha256.Sum256([]byte(text))
		sums[it.ID] = sum
		if have, ok := ps.got[it.ID]; ok && have.sum == sum {
			continue
		}
		ask = append(ask, it)
		texts = append(texts, SameEvent(text))
	}
	ps.mu.Unlock()
	var got [][]float32
	if len(texts) > 0 {
		var err error
		if got, err = embed(ctx, texts); err != nil {
			return nil, err
		}
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for i, it := range ask {
		if i < len(got) {
			ps.got[it.ID] = point{sum: sums[it.ID], p: got[i]}
		}
	}
	out := map[string][]float32{}
	for id, p := range ps.got {
		if sum, ok := sums[id]; !ok || sum != p.sum {
			delete(ps.got, id)
			continue
		}
		out[id] = p.p
	}
	return out, nil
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
