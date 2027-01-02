package memory

import (
	_ "embed"
	"math/rand/v2"
	"testing"

	"ethertimes/internal/lab/rules"
	"ethertimes/internal/lab/space"
)

//go:embed testdata/teach.txt
var teachText []byte

//go:embed testdata/judge.txt
var judgeText []byte

// poured is a memory poured with the first texts of the training, as many as
// a test needs, since pouring is what takes its time.
func poured(t *testing.T, texts int) (*Corpus, *Gym, *Memory) {
	t.Helper()
	c := Read(teachText, judgeText)
	c.Train = c.Train[:min(texts, len(c.Train))]
	g := NewGym(c, 200)
	m := NewMemory(len(c.Word), rules.NewCounting(), rules.NewCounting(), rules.NewCounting())
	for _, text := range c.Train {
		m.Pour(text)
	}
	return c, g, m
}

// A word covered in a text the memory was poured with is found among the
// first ten guesses more often than by guessing the ten commonest words,
// by the light alone.
func TestLightFindsWhatWasPoured(t *testing.T) {
	t.Parallel()
	c, g, m := poured(t, 150)
	r := rand.New(rand.NewPCG(1, 2))
	scores := make([]float32, len(g.target))
	right, common := 0, 0
	for _, gap := range g.Gaps(c.Train, 100, 3)[OneWord] {
		if above, _ := g.Ask(m, gap, r, scores); above < found {
			right++
		}
		if gap.Truth < found {
			common++
		}
	}
	if right <= common {
		t.Errorf("found %d of 100, the ten commonest words %d", right, common)
	}
}

// Asking changes nothing in the spaces: only pouring and being told do.
func TestAskingChangesNothing(t *testing.T) {
	t.Parallel()
	c, g, m := poured(t, 50)
	before := counts(m)
	r := rand.New(rand.NewPCG(1, 2))
	scores := make([]float32, len(g.target))
	for _, gap := range g.Gaps(c.Judge, 20, 5)[Sentence] {
		g.Ask(m, gap, r, scores)
	}
	if after := counts(m); after != before {
		t.Errorf("asking changed the spaces from %v to %v", before, after)
	}
}

func counts(m *Memory) [3][4]int {
	var out [3][4]int
	for i, s := range []*space.Space{m.Info, m.Behavior, m.Cause} {
		a, b, c, d := s.Counts()
		out[i] = [4]int{a, b, c, d}
	}
	return out
}

// Being told the truth pours behavior with the ways that led light to it, so
// the steps of those ways grow stronger than the ones of ways that did not.
func TestBehaviorLearnsTheWaysThatLedRight(t *testing.T) {
	t.Parallel()
	c, g, m := poured(t, 100)
	r := rand.New(rand.NewPCG(1, 2))
	scores := make([]float32, len(g.target))
	startFollow := m.Behavior.Share(Start, Follow, 1)
	for _, gap := range g.Gaps(c.Train, 100, 3)[OneWord] {
		_, guessed := g.Ask(m, gap, r, scores)
		g.Tell(m, gap, guessed)
	}
	// Following is the one step that brings light to the covered place from
	// the start, so it is the one taken first more often.
	if after := m.Behavior.Share(Start, Follow, 1); after <= startFollow {
		t.Errorf("start then follow %.2f, before %.2f", after, startFollow)
	}
}
