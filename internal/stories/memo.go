package stories

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sync"
)

// Memo keeps the points an Embed gave, by the hash of each text as the
// model was asked it, for the next call to ask only what is new, issue
// 234: each research asked the embedding model about every story of the
// earlier briefs again, about 50 texts that never change, beside the
// few of its own story. A call whose texts are all known asks nothing,
// so the model is not even started, as for Research again on a story.
// It keeps the points of the last call's texts and no others, so what
// it holds is one call's worth, about 1.5 MB for the 360 stories of 30
// briefs. The zero Memo is ready, and one Memo is safe to share.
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
		sums := make([][32]byte, len(texts))
		for i, t := range texts {
			sums[i] = sha256.Sum256([]byte(t))
		}
		m.mu.Lock()
		if m.embedder != embedder {
			m.embedder, m.of = embedder, nil
		}
		known := m.of
		m.mu.Unlock()
		var ask []string
		var askOf [][32]byte
		asking := map[[32]byte]bool{}
		for i, sum := range sums {
			if _, ok := known[sum]; ok || asking[sum] {
				continue
			}
			asking[sum] = true
			ask, askOf = append(ask, texts[i]), append(askOf, sum)
		}
		got := map[[32]byte][]float32{}
		if len(ask) > 0 {
			points, err := embed(ctx, ask)
			if err != nil {
				return nil, err
			}
			if len(points) != len(ask) {
				return nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(ask))
			}
			for i, sum := range askOf {
				got[sum] = points[i]
			}
		}
		out := make([][]float32, len(texts))
		keep := make(map[[32]byte][]float32, len(texts))
		for i, sum := range sums {
			p, ok := got[sum]
			if !ok {
				p = known[sum]
			}
			out[i], keep[sum] = p, p
		}
		m.mu.Lock()
		if m.embedder == embedder {
			m.of = keep
		}
		m.mu.Unlock()
		return out, nil
	}
}
