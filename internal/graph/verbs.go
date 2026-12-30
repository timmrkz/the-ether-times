package graph

import (
	"context"
	"slices"
	"sync"

	"ethertimes/internal/grammar"
)

// Verbs is how near the verbs of facts lie in the number space, so what was operated is
// known to have been run. Each verb is placed once and kept as long as the app runs.
// One is shared by whoever compares, and nil knows of no verb.
type Verbs struct {
	mu    sync.Mutex
	space grammar.VerbSpace
}

// Place has embed give the point of each verb of facts that has none yet. Without a
// point a verb is held against another by the dictionary alone.
func (v *Verbs) Place(ctx context.Context, embed func(context.Context, []string) ([][]float32, error), facts ...Fact) error {
	if v == nil || embed == nil {
		return nil
	}
	v.mu.Lock()
	var verbs, texts []string
	add := func(verb string) {
		if verb = grammar.Lemma(verb); !bare[verb] && !v.space.Has(verb) && !slices.Contains(verbs, verb) {
			verbs, texts = append(verbs, verb), append(texts, grammar.VerbText(verb))
		}
	}
	for _, f := range facts {
		if f.Asks != nil {
			add(f.Asks.Act.Word)
		}
		for _, s := range f.Small {
			add(s.Act.Word)
		}
	}
	v.mu.Unlock()
	if len(verbs) == 0 {
		return nil
	}
	points, err := embed(ctx, texts) // Not under the lock: nobody waits for a verb they don't need.
	if err != nil {
		return err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for i, p := range points[:min(len(points), len(verbs))] {
		v.space.Put(verbs[i], p)
	}
	return nil
}

// near is how near two verbs lie, or grammar.Unplaced.
func (v *Verbs) near(a, b string) float64 {
	if v == nil {
		return grammar.Unplaced
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.space.Near(a, b)
}
