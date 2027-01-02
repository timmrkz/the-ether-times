package core

import (
	"context"
	"maps"
	"math"
	"slices"
	"strings"
)

// Spaces are what steers the light through information. They are two more instances of the one space there is, and each is
// filled with what it is for. Behavior takes in the moves the light makes, and causation what was told and what that
// answered, in the order it came. Each says how well the next step belongs, and both learn from the same comparison with a
// text that was hidden.
type Spaces struct {
	behavior, causation *Space
	// moves, asks and acts find the nodes of the two.
	moves map[move]Word
	asks  map[Place]Word
	acts  map[Word]Word
}

// move is something the light can do, and the place it does it at, or nowhere.
type move struct {
	does moving
	at   Place
}

type moving string

const (
	shines  moving = "shine"   // light falls on it, in the round of that number
	from    moving = "from"    // light goes on from a word that was last said there
	to      moving = "to"      // to where that word stands now
	fresh   moving = "new"     // it says something new there, and nothing stood there in what was told of the same words
	another moving = "another" // it says something new there, and something else stood there
	again   moving = "again"   // it says there what was told already
	behind  moving = "behind"  // it is tied to what was told, by that small word
	before  moving = "before"  // what was told is tied to it, and it stood before that
	covers  moving = "covers"  // how much of what it says the story's own words say, as a share
	meets   moving = "meets"   // the same, all together, so that one word of a story is less than four
	anyStep moving = "step"    // any step at all
	used    moving = "used"    // how much of the story's own light is used up
	follows moving = "follows" // how much likelier what it tells and answers is after what was told and answered
	dims    moving = "dims"    // how much less light falls on anything than at the start
)

// newSpaces has a node for everything that can be done and asked in w.
func newSpaces(ctx context.Context, w *Web) Spaces {
	s := Spaces{Pour(ctx, nil, 0), Pour(ctx, w.asked(), goesOver), map[move]Word{}, map[Place]Word{}, map[Word]Word{}}
	places := []Place{nowhere, lensed, itself}
	for p := range w.Places {
		places = append(places, Place(p))
	}
	name := func(p Place) string {
		return w.named(p)
	}
	for _, p := range places {
		for _, does := range []moving{from, to, fresh, another, again, behind, before} {
			s.moves[move{does, p}] = s.behavior.At(string(does) + name(p))
		}
		s.asks[p] = s.causation.At(strings.TrimSpace(name(p)))
	}
	for round := range around {
		s.moves[move{shines, Place(round)}] = s.behavior.At(string(shines) + string(rune('1'+round)))
	}
	for _, does := range []moving{covers, meets, follows, anyStep, used, dims} {
		s.moves[move{does, nowhere}] = s.behavior.At(string(does))
	}
	for _, u := range slices.Sorted(maps.Keys(w.asAct)) {
		s.acts[u] = s.causation.At(w.Words[u])
	}
	return s
}

// step is what the light does to get to a happening: the moves it makes, and what that tells and answers.
type step struct{ moves, asks []Lit }

func (s *Spaces) moved(to *step, does moving, at Place, much float64) {
	if u, ok := s.moves[move{does, at}]; ok {
		to.moves = lights(to.moves, u, much)
	}
}

// lights lights u by much more.
func lights(had []Lit, u Word, much float64) []Lit {
	for i := range had {
		if had[i].Word == u {
			had[i].Much += much
			return had
		}
	}
	return append(had, Lit{u, much})
}

// goesOver is how often causation goes over all texts.
const goesOver = 3

// dim is how much of a step is still lit at each step after it.
const dim = .5

// since is what is lit once another step was taken.
func since(had, now []Lit) []Lit {
	var out []Lit
	for _, l := range had {
		if l.Much *= dim; math.Abs(l.Much) > .02 {
			out = append(out, l)
		}
	}
	for _, l := range now {
		out = lights(out, l.Word, l.Much)
	}
	all := 0.0
	for _, l := range out {
		all += math.Abs(l.Much)
	}
	for i := range out {
		out[i].Much /= max(all, 1)
	}
	return out
}

// offer is what was offered after what was told, and how right each was.
type offer struct {
	moved, asked []Lit
	moves, asks  [][]Lit
	right        []float64
}

// fits is how well each of the steps belongs after what was told, from 0 to 1.
func (s *Spaces) fits(l *offer) []float64 {
	out := s.behavior.Fit(l.moved, l.moves)
	for i := range out {
		out[i] = 1 / (1 + math.Exp(-out[i]))
	}
	return out
}

// follow lights in each of the steps how much likelier what it tells and answers is after what was told, by how all texts
// go on. That is what causation says to behavior, which learns what it is worth.
func (s *Spaces) follow(l *offer) {
	after, alone := s.causation.Fit(l.asked, l.asks), s.causation.Fit(nil, l.asks)
	for i := range l.moves {
		x := after[i] - alone[i]
		l.moves[i] = lights(l.moves[i], s.moves[move{follows, nowhere}], x/(4+math.Abs(x)))
	}
}

// told has behavior learn from how wrong it is of each now, the less the calmer. How wrong it was when the text was told
// says nothing any more, since others taught it in between: with that, all of them push it the same way, far past what is right.
func (s *Spaces) told(l *offer, calm float64) {
	wrong := s.fits(l)
	for i := range wrong {
		wrong[i] = (l.right[i] - wrong[i]) * calm
	}
	s.behavior.Told(l.moved, l.moves, wrong)
}

// named is what a place is called among the nodes.
func (w *Web) named(p Place) string {
	switch p {
	case nowhere:
		return ""
	case lensed:
		return " story"
	case itself:
		return " act"
	}
	return " " + w.Places[p]
}

// asked is how every text went on, as causation takes it in: what happened and the questions that answered, where and
// from whom, then what happened next, to the end of the text.
func (w *Web) asked() []Text {
	var out []Text
	for _, path := range w.Paths {
		var line []string
		for _, h := range path {
			act, sure := surest(w.Haps[h].Act, earlier)
			if sure > 0 {
				line = append(line, w.Words[act])
			}
			for _, p := range slices.Sorted(maps.Keys(w.Haps[h].At)) {
				line = append(line, w.Places[p])
			}
		}
		out = append(out, Text{strings.Join(line, " ")})
	}
	return out
}
