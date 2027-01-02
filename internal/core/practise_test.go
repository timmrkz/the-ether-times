package core

import (
	"context"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"

	"ethertimes/internal/grammar"
)

// practised is a memory of the news before and after it practised on them.
var practised = sync.OnceValues(func() (before, after *Memory) {
	return Practise(context.Background(), news(), 0), Practise(context.Background(), news(), 10)
})

// Sixty articles are far too few to learn what words are, which shows on the texts the app keeps and not here. Here
// practice has to bring the words it practised on nearer to the front where no tie helps, by where words stand alone.
func TestPractisingBringsHiddenWordsNearer(t *testing.T) {
	t.Parallel()
	a, b := practised()
	first, last := *a, *b
	first.beside, last.beside = nil, nil
	rank := func(m *Memory, words []string, at int) float64 {
		all := m.Expect(words, at, len(m.Words))
		return float64(slices.IndexFunc(all, func(g Guess) bool { return strings.EqualFold(g.Word, words[at]) }) + 1)
	}
	before, after, n := 0.0, 0.0, 0
	for i, text := range news() {
		words := grammar.Words(text[1])
		at := i % len(words)
		before += math.Log(rank(&first, words, at))
		after += math.Log(rank(&last, words, at))
		n++
	}
	if after >= before {
		t.Errorf("%d hidden words stand at %.1f on average after practising, and at %.1f before", n, math.Exp(after/float64(n)), math.Exp(before/float64(n)))
	}
}

func TestWhatIsExpectedIsSureInAllOfOne(t *testing.T) {
	t.Parallel()
	_, m := practised()
	all := m.Expect(grammar.Words("The president said on Monday that the xyzzy would go."), 4, len(m.Words))
	sum := float32(0)
	for i, g := range all {
		sum += g.Sure
		if i > 0 && g.Sure > all[i-1].Sure {
			t.Fatalf("%q is surer than %q and stands behind it", g.Word, all[i-1].Word)
		}
	}
	if math.Abs(float64(sum)-1) > .01 {
		t.Errorf("all together are %v sure, want 1", sum)
	}
	if got := m.Alike("xyzzy", 5); got != nil {
		t.Errorf("%v stand near a word it never met", got)
	}
	if got := m.Alike("monday", 5); len(got) != 5 || slices.ContainsFunc(got, func(g Guess) bool { return strings.EqualFold(g.Word, "monday") }) {
		t.Errorf("%v stand near Monday, want five others", got)
	}
}

func TestTheSamePracticeTeachesTheSame(t *testing.T) {
	t.Parallel()
	a, b := Practise(t.Context(), news()[:10], 2), Practise(t.Context(), news()[:10], 2)
	words := grammar.Words(news()[0][1])
	if x, y := a.Expect(words, 2, 20), b.Expect(words, 2, 20); !slices.Equal(x, y) {
		t.Errorf("it expects %v, and then %v", x, y)
	}
}

func TestPractisingNothingOrCalledOffEnds(t *testing.T) {
	t.Parallel()
	if got := Practise(t.Context(), nil, 3).Expect([]string{"a", "b"}, 1, 5); len(got) != 0 {
		t.Errorf("with nothing heard it expects %v", got)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	off, none := Practise(ctx, news()[:5], 1000), Practise(t.Context(), news()[:5], 0)
	words := grammar.Words(news()[0][1])
	if x, y := off.Expect(words, 2, 20), none.Expect(words, 2, 20); !slices.Equal(x, y) {
		t.Error("called off before it began, it learned something")
	}
}

// A line of dashes, of the kind some pages have between two parts: a word that stands around itself drew itself further
// each time, until no number held it and nothing could be read any more.
func TestALineOfOneWordLeavesMemoryWhole(t *testing.T) {
	t.Parallel()
	m := Practise(t.Context(), append(news()[:20:20], Text{"- -"}), 1)
	dash, _ := m.Find("-")
	line, lot, g, r := slices.Repeat([]Word{dash}, 18), m.lot(), &gap{}, rand.New(rand.NewPCG(1, 2))
	m.at[dash].stretch(5) // as far as both have come after long practice
	for i := range m.turns {
		for k := range m.turns[i] {
			m.turns[i][k] = -2
		}
	}
	for range 100 {
		m.fill(g, line, 9, stride, lot, r)
	}
	for i := range m.at {
		if long := m.at[i].along(&m.at[i]); !(long < 1e4) {
			t.Fatalf("%q lies %v from the middle", m.Words[i], long)
		}
	}
}
