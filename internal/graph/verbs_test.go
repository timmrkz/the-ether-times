package graph

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"ethertimes/internal/grammar"
)

// Who operates it is answered by who runs it, once the number space has the two verbs
// side by side, and no verb is placed twice, however many ask at once.
func TestAVerbIsPlacedOnceAndTellsWhatIsAlike(t *testing.T) {
	t.Parallel()
	others := strings.Fields("buy sell open close raise lower join leave win lose build break send keep read write lend borrow vote mint")
	axes := append([]string{"steer"}, others...)
	var placed atomic.Int32
	embed := func(_ context.Context, texts []string) ([][]float32, error) {
		placed.Add(int32(len(texts)))
		out := make([][]float32, len(texts))
		for i, text := range texts {
			out[i] = make([]float32, len(axes))
			for j, verb := range axes {
				if verb == "steer" && (text == grammar.VerbText("operate") || text == grammar.VerbText("run")) || text == grammar.VerbText(verb) {
					out[i][j] = 1
				}
			}
		}
		return out, nil
	}
	asks, says := Ask("", "Who operates Aztec?", day(22)), Take(Fact{Words: "Coinbase runs Aztec."})
	facts := []Fact{asks, says}
	for _, verb := range others {
		facts = append(facts, Fact{Small: []grammar.Fact{{Act: grammar.Act{Word: verb}}}})
	}
	var verbs Verbs
	if err := verbs.Place(t.Context(), embed, facts...); err != nil {
		t.Fatal(err)
	}
	once := placed.Load()
	if once != int32(len(others)+2) {
		t.Fatalf("%d verbs were placed, want %d", once, len(others)+2)
	}
	before := Compare(asks, says, nil)
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			if err := verbs.Place(context.Background(), embed, slices.Clone(facts)...); err != nil {
				t.Error(err)
			}
			if got := Compare(asks, says, &verbs); got.Fit <= before.Fit || got.Filled != "Coinbase" {
				t.Errorf("%q fits %.2f with the verbs placed and %.2f without", got.Filled, got.Fit, before.Fit)
			}
		})
	}
	all.Wait()
	if placed.Load() != once {
		t.Errorf("%d points were asked for again", placed.Load()-once)
	}
}
