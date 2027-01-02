package core

import (
	"context"
	"math"
	"sync"
	"testing"
)

// spaced is a space of the news, practised on them.
var spaced = sync.OnceValue(func() *Space { return Pour(context.Background(), news(), 10) })

// Every node is in a bubble, bubbles gather into fewer bubbles, level by level, and each bubble of a level holds bubbles
// of the one below it.
func TestNodesGatherIntoBubblesOfBubbles(t *testing.T) {
	t.Parallel()
	s := spaced()
	if len(s.Levels) < 2 {
		t.Fatalf("%d words gather into %d levels", len(s.Words), len(s.Levels))
	}
	for u := range s.Words {
		if len(s.In(Word(u))) == 0 {
			t.Fatalf("%q is in no bubble", s.Words[u])
		}
	}
	below := len(s.Words)
	for i, level := range s.Levels {
		if len(level) >= below {
			t.Errorf("level %d has %d bubbles of %d", i, len(level), below)
		}
		for _, b := range level {
			for _, m := range b.Of {
				if m.at >= below {
					t.Fatalf("a bubble of level %d holds %d of %d", i, m.at, below)
				}
			}
		}
		below = len(level)
	}
	if top := s.Levels[len(s.Levels)-1]; len(top) > 3 {
		t.Errorf("the highest level has %d bubbles", len(top))
	}
}

// What lies in one bubble lies nearer to each other than to what lies in another.
func TestABubbleHoldsWhatLiesNear(t *testing.T) {
	t.Parallel()
	s := spaced()
	faces := s.faces()
	inside, outside, n, m := float32(0), float32(0), 0, 0
	for _, b := range s.Levels[0][:min(20, len(s.Levels[0]))] {
		for i, x := range b.Of {
			for _, y := range b.Of[i+1:] {
				inside += faces[x.at].along(&faces[y.at])
				n++
			}
		}
	}
	for u := 0; u+1 < len(faces); u += 7 {
		v := (u * 31) % len(faces)
		if s.up[0][u][0].at != s.up[0][v][0].at {
			outside += faces[u].along(&faces[v])
			m++
		}
	}
	if n == 0 || m == 0 || inside/float32(n) <= outside/float32(m) {
		t.Errorf("inside a bubble words lie %.2f alike, in two %.2f", inside/float32(max(n, 1)), outside/float32(max(m, 1)))
	}
}

// Light from a word goes to what came beside it and, through its bubbles, to others of its kind that never stood beside it,
// and all of it together stays as much as began.
func TestLightGoesAlongAndOutToTheKind(t *testing.T) {
	t.Parallel()
	s := spaced()
	u, _ := s.Find("said")
	lit := s.Light(map[Word]float64{u: 1}, 2)
	all := 0.0
	for _, x := range lit {
		all += x
	}
	if all < .999 || all > 1.001 {
		t.Errorf("light went from 1 to %.3f", all)
	}
	if next := s.after[u]; len(next) == 0 || lit[Word(next[0].at)] == 0 {
		t.Error("what came after it is dark")
	}
	beside := map[int]bool{int(u): true}
	for _, m := range append(s.after[u], s.before[u]...) {
		beside[m.at] = true
	}
	kin := false
	for _, b := range s.In(u) {
		for _, m := range b.Of {
			if !beside[m.at] && lit[Word(m.at)] > 0 {
				kin = true
			}
		}
	}
	if !kin {
		t.Error("nothing of its bubbles that never stood beside it is lit")
	}
	if got := s.Brightest(lit, 1); len(got) != 1 || got[0].Word != s.Words[u] {
		t.Errorf("the brightest is %v, not where the light began", got)
	}
}

// Being told which of several offered fits, over and over, makes the right one fit best, for nodes that never stood in a
// sentence too: behavior's steps and causation's questions are learned the same way.
func TestToldWhatFitsItComesToFit(t *testing.T) {
	t.Parallel()
	s := Pour(context.Background(), nil, 0)
	who, what, how := s.At("from who"), s.At("to what"), s.At("new at on")
	hacked, recovered := s.At("hacked"), s.At("recovered")
	around := []Lit{{hacked, 1}, {who, .5}}
	offered := [][]Lit{{{recovered, 1}}, {{what, 1}}, {{how, 1}, {what, .5}}}
	for range 300 {
		fit := s.Fit(around, offered)
		all := 0.0
		for _, f := range fit {
			all += math.Exp(f)
		}
		wrong := make([]float64, len(fit))
		for i, f := range fit {
			wrong[i] = -math.Exp(f) / all
		}
		wrong[0]++
		s.Told(around, offered, wrong)
	}
	fit := s.Fit(around, offered)
	if fit[0] <= fit[1] || fit[0] <= fit[2] {
		t.Errorf("after being told, what fits fits %.2f, the others %.2f and %.2f", fit[0], fit[1], fit[2])
	}
	s.Settle()
	if lit := s.Light(map[Word]float64{hacked: 1}, 1); lit[hacked] == 0 {
		t.Error("the light went out where it began")
	}
}

// Pouring more in reshapes the space it has: new words become nodes in its bubbles, and the connections grow.
func TestPouringMoreReshapesTheSpace(t *testing.T) {
	t.Parallel()
	all := news()
	s := Pour(context.Background(), all[:len(all)/2], 3)
	before := len(s.Words)
	said, _ := s.Find("said")
	ways := len(s.after[said])
	s.More(context.Background(), all[len(all)/2:], 3)
	if len(s.Words) <= before {
		t.Fatalf("%d words before and %d after", before, len(s.Words))
	}
	if len(s.after[said]) <= ways {
		t.Errorf("%q leads on to %d words before and %d after", "said", ways, len(s.after[said]))
	}
	for u := before; u < len(s.Words); u++ {
		if len(s.In(Word(u))) == 0 {
			t.Fatalf("the new %q is in no bubble", s.Words[u])
		}
	}
	if lit := s.Light(map[Word]float64{Word(len(s.Words) - 1): 1}, 2); len(lit) < 2 {
		t.Error("the light of a new word goes nowhere")
	}
}
