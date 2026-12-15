package stories

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"sync"

	"ethertimes/internal/store"
)

// Grouping by meaning, beside the ties of keys and words, as Tim asked
// on 15 December 2026: two items that tell one piece of news in their
// own words share few words, and the embedding model puts them close
// together. The two kinds of tie feed one clustering, see Plan's near.

// Embed gives each text its point, of unit length, see engine.Embed.
type Embed func(ctx context.Context, texts []string) ([][]float32, error)

// meaningTie is the cosine of two items' points from which they are
// tied. Reasoned, not measured: the same news retold lands near 0.8 and
// above with models of this kind, and two items on one theme lower. It
// was 0.80 until the first run on the Mac, 15 December 2026, where news
// that one story was about stayed apart, like a devnet's launch and a
// report from it, and stories may rather be too wide than too narrow,
// as Tim asked. The log names the pairs of items around it, see
// Result.Pairs, so a report says which pairs a step joins.
const meaningTie = 0.75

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
		texts = append(texts, text)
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
	return func(i, j int) bool { return dot(of[i], of[j]) >= meaningTie }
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
			c := dot(ps[i], ps[j])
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

// dot is the cosine of two points of unit length, 0 when either is
// missing or they differ in length.
func dot(a, b []float32) float32 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}
