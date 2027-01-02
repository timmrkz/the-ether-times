package lab

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"ethertimes/internal/core"
)

// On the real disk: the articles of Wikinews the core's own tests read.
func wikinews(t *testing.T) map[string]core.Text {
	t.Helper()
	body, err := os.ReadFile("../core/testdata/wikinews.txt")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]core.Text{}
	for i, article := range strings.Split(strings.TrimSpace(string(body)), "\n\n") {
		out[fmt.Sprint(i)] = strings.Split(article, "\n")
	}
	return out
}

// knows is a memory that says the same words wherever it is asked, and the hidden one too where it is told to peep.
type knows struct {
	says  []string
	peeps bool
}

func (k knows) Expect(words []string, hidden, n int) []core.Guess {
	said := append([]string{}, k.says...)
	if k.peeps {
		said = append([]string{words[hidden]}, said...)
	}
	return k.guess(said, n)
}

func (k knows) Alike(_ string, n int) []core.Guess { return k.guess(k.says, n) }

func (k knows) guess(said []string, n int) []core.Guess {
	out := []core.Guess{}
	for _, w := range said[:min(n, len(said))] {
		out = append(out, core.Guess{Word: w})
	}
	return out
}

func TestNoHiddenWordStandsInASentenceMemoryPractisedOn(t *testing.T) {
	t.Parallel()
	texts := wikinews(t)
	var practised []core.Text
	h := Hide(t.Context(), texts, func(_ context.Context, on []core.Text, rounds int) Expects {
		practised = on
		return knows{peeps: rounds > 0}
	})
	if h.Apart == 0 || h.Practised+h.Apart != len(texts) || len(practised) != h.Practised {
		t.Fatalf("it practised on %d and kept %d apart, of %d", h.Practised, h.Apart, len(texts))
	}
	lines := map[string]bool{}
	for _, text := range practised {
		for _, line := range text {
			lines[strings.Join(strings.Fields(line), "")] = true
		}
	}
	if len(h.Gaps) == 0 {
		t.Fatal("no word was hidden")
	}
	for _, g := range h.Gaps {
		if lines[strings.Join(g.Words, "")] {
			t.Errorf("memory practised on %q", g.Words)
		}
	}
	word := h.Measures[0]
	if word.After != word.Of || word.Before != 0 || word.Neighbour == 0 || word.Neighbour == word.Of {
		t.Errorf("one that always knows was right %d of %d, before %d, the neighbours %d", word.After, word.Of, word.Before, word.Neighbour)
	}
}

func TestTheVerdictIsTheOneWrittenDownBeforeTheRun(t *testing.T) {
	t.Parallel()
	held := [4]Measure{{Of: 1000, Neighbour: 200, Both: 239, After: 240}, {Of: 100, After: 80}, {Of: 1000, After: 100}, {Of: 95, After: 57}}
	for name, c := range map[string]struct {
		change func(*[4]Measure)
		want   string
	}{
		"all it takes":                     {func(*[4]Measure) {}, "Held"},
		"no better than a neighbour":       {func(m *[4]Measure) { m[0].After = 200 }, "Failed"},
		"a little better than a neighbour": {func(m *[4]Measure) { m[0].After = 239 }, "Open"},
		"no better than both together":     {func(m *[4]Measure) { m[0].Both = 240 }, "Open"},
		"words where a number is hidden":   {func(m *[4]Measure) { m[1].After = 79 }, "Open"},
		"numbers everywhere":               {func(m *[4]Measure) { m[2].After = 101 }, "Open"},
		"months among other words":         {func(m *[4]Measure) { m[3].After = 56 }, "Open"},
	} {
		m := held
		c.change(&m)
		if got := Verdict(m[0], m[1], m[2], m[3]); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}
