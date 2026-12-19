package stories

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sync"
)

// known gives the point of each of texts, from what known holds by the
// hash of each text as the model was asked it, asking embed, in one
// call, only about the texts it does not hold, each once. keep is the
// point of every text of texts, by its hash, and none other, what is
// kept for the next time, and kept how many of them known held. The one
// rule of the points kept from before, for grouping's points on the
// disk, see meaningsOf, and research's in memory, see Memo.
func known(ctx context.Context, embed Embed, texts []string, held map[[32]byte][]float32) (points [][]float32, keep map[[32]byte][]float32, kept int, err error) {
	sums := make([][32]byte, len(texts))
	keep = make(map[[32]byte][]float32, len(texts))
	var ask []string
	var askOf [][32]byte
	for i, t := range texts {
		sums[i] = sha256.Sum256([]byte(t))
		if _, ok := keep[sums[i]]; ok {
			continue
		}
		if p, ok := held[sums[i]]; ok {
			keep[sums[i]] = p
			kept++
			continue
		}
		keep[sums[i]] = nil
		ask, askOf = append(ask, t), append(askOf, sums[i])
	}
	if len(ask) > 0 {
		got, err := embed(ctx, ask)
		if err != nil {
			return nil, nil, 0, err
		}
		if len(got) != len(ask) {
			return nil, nil, 0, fmt.Errorf("the embedding model gave %d points for %d texts", len(got), len(ask))
		}
		for i, sum := range askOf {
			keep[sum] = got[i]
		}
	}
	points = make([][]float32, len(texts))
	for i, sum := range sums {
		points[i] = keep[sum]
	}
	return points, keep, kept, nil
}

// Memo keeps the points an Embed gave in memory, by the rule of known,
// for the next call to ask only what is new, issue 234: each research
// asked the embedding model about every story of the earlier briefs
// again, about 50 texts that never change, beside the few of its own
// story. A call whose texts are all known asks nothing, so the model is
// not even started, as for Research again on a story. It keeps the
// points of the last call's texts and no others, so what it holds is one
// call's worth, about 1.5 MB for the 360 stories of 30 briefs. The zero
// Memo is ready, and one Memo is safe to share.
type Memo struct {
	mu       sync.Mutex
	embedder string
	of       map[[32]byte][]float32
}

// Embed is embed asking only for the texts m does not know, by
// embedder, the name of what makes the points, see engine.Embedder:
// points of another embedder mean nothing to this one, so a new
// embedder starts m afresh. A nil embed gives nil.
func (m *Memo) Embed(embed Embed, embedder string) Embed {
	if embed == nil {
		return nil
	}
	return func(ctx context.Context, texts []string) ([][]float32, error) {
		m.mu.Lock()
		if m.embedder != embedder {
			m.embedder, m.of = embedder, nil
		}
		// The map is replaced whole and never changed, so it is read
		// without the lock.
		held := m.of
		m.mu.Unlock()
		points, keep, _, err := known(ctx, embed, texts, held)
		if err != nil {
			return nil, err
		}
		m.mu.Lock()
		if m.embedder == embedder {
			m.of = keep
		}
		m.mu.Unlock()
		return points, nil
	}
}
