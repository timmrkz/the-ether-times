// Package lens tells a story out of the one memory of all stories. The lens of a story is the words
// it stands in. Laid over the information space it lights the lines that hold many of them, so the
// light needs no place to start from. What the light tells next is settled over both spaces at once:
// by the lens, by how much of what was told is reflected in a line, by how much of it is new, and by
// what stories do next, the Behavior. Light that was told is spent, so it fades by itself, and when
// what is left no longer shines enough to go on, the story is over.
//
// How a line is weighed against another, how long a story is, when it is over and what is of the story
// are learned from stories that were told, the pages that came in and the briefs the user sent, see
// Learn. What a line has to hold to be told is still set by hand, in some forty numbers beside the code
// that uses them, and is to be learned. See docs/decisions/2027-01-01-one-memory-of-words.md.
package lens

import (
	"math"
	"slices"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
	"ethertimes/internal/weigh"
)

// The hints a next line is weighed by, and those of being over.
const (
	// seen is how much of the lens falls on the line, and around how much of the light that the
	// lens throws back from the lines it lights.
	seen = iota
	around
	// company is how bright the lines said right before and after it are.
	company
	// fresh is how much of the line is not told yet, and again how much one told line says the same.
	fresh
	again
	// reflect is how much of the line before it throws back, reflect+1 the one before that, and
	// reflect+2 the brightest of all earlier ones: how light fades over the steps.
	reflect
	_
	_
	// opens is how close to the top of its page it stands, goes whether it is the line after the one
	// told last, and long and longer how long it is.
	opens
	goes
	long
	longer
	// place and follows are how well what it does fits the step and the step before it.
	place
	follows
	// strays is how much of the light on the line lies on words that are of another side there than in the story, as
	// Binance in a theft and Binance in an airdrop.
	strays
	// over is the end itself, told how long the story is by then, dark how little light is left.
	over
	told
	dark
	hints
)

// Hints are the names of the weights, in their order, for a log or a page.
var Hints = [hints]string{"lens", "around", "company", "new", "again", "last step", "step before", "earlier", "opens", "goes on", "long", "longer", "place", "follows", "another side", "over", "told", "dark"}

// Lens is a story's words, each with how much it is the story's.
type Lens map[uint32]float32

// Grind is the lens of a story by its own lines, its title first.
func (w *Web) Grind(own []string) Lens {
	out := Lens{}
	for i, l := range own {
		had := map[uint32]bool{}
		for _, spelled := range grammar.Words(l) {
			u, ok := w.find(spelled)
			if !ok || had[uint32(u)] {
				continue
			}
			had[uint32(u)] = true
			x := float32(.5)
			if i == 0 {
				x = 1
			}
			// A word the story says twice is wholly its own.
			out[uint32(u)] = min(1, out[uint32(u)]+x)
		}
	}
	return out
}

// Weights is what light goes by, learned.
type Weights struct {
	weigh.Weights
	behavior *Behavior
	// cuts is what is left out of a line, and least how likely a part has to be to stay, see cut.
	cuts  weigh.Weights
	least float64
	// enough is when a story has more to tell.
	enough enough
}

// telling is a story being told.
type telling struct {
	w        *Web
	behavior *Behavior
	// light is the lens on every line, wide that of what the lens throws back, each against its
	// brightest, and held how bright each line asked about is among those it is connected to.
	light, wide map[uint32]float32
	// back is what the brightest lines throw back: the words many of them hold beside the story's.
	back Lens
	// names is that light on the titles, which are no step of a story and say its news all the same.
	names map[uint32]float32
	held  map[uint32]float64
	// open are the lines that can be told, the brightest.
	open []uint32
	told []uint32
	said map[uint32]bool
	does map[uint32][]string
	lens Lens
	// own are the words of the lens, home the side each has in the story, and stray how much of a line's light
	// is of another, once it was asked.
	own   []bubbles.Word
	home  map[bubbles.Word]int
	stray map[uint32]float64
	// first is the brightest light there was before anything was told.
	first float64
}

// openMost is how many lines are weighed at each step.
const openMost = 150

func (w *Web) begin(lens Lens, b *Behavior) *telling {
	t := &telling{w: w, behavior: b, light: w.only(w.through(lens)), names: map[uint32]float32{}, said: map[uint32]bool{}, does: map[uint32][]string{}, lens: lens, home: map[bubbles.Word]int{}, stray: map[uint32]float64{}, held: map[uint32]float64{}}
	for u := range lens {
		t.own = append(t.own, bubbles.Word(u))
	}
	slices.Sort(t.own)
	for l := range t.light {
		// The name of a page is a headline and no step of a story, and what a site says everywhere is no news.
		if w.title(l) || w.lines[l].worn {
			if !w.lines[l].worn {
				t.names[l] = t.light[l]
			}
			delete(t.light, l)
		}
	}
	top := brightest(t.light, openMost)
	if len(top) == 0 {
		return t
	}
	// What the brightest lines hold beside the story's words is lit too.
	back := Lens{}
	for _, l := range top[:min(30, len(top))] {
		x := t.light[l] / t.light[top[0]]
		for _, u := range w.lines[l].words {
			if !w.small[u] && lens[u] == 0 {
				back[u] += x / 4
			}
		}
	}
	for u, x := range back {
		back[u] = min(1, x)
	}
	t.wide, t.back = w.dimmed(w.through(back)), back
	for l, x := range t.names {
		t.names[l] = min(1, x/t.light[top[0]])
	}
	scale(t.light)
	scale(t.wide)
	t.open = top
	had := map[uint32]bool{}
	for _, l := range top {
		had[l] = true
	}
	for _, l := range brightest(t.wide, openMost/3) {
		if !had[l] && !w.title(l) && !w.lines[l].worn {
			t.open = append(t.open, l)
		}
	}
	return t
}

// only is w.by where there is one.
func (w *Web) only(light map[uint32]float32) map[uint32]float32 {
	if w.by == nil {
		return light
	}
	out := map[uint32]float32{}
	for l, x := range w.by {
		out[l] = x
	}
	return out
}

// dimmed leaves of light what w.by lets through.
func (w *Web) dimmed(light map[uint32]float32) map[uint32]float32 {
	if w.by == nil {
		return light
	}
	for l := range light {
		if x := w.by[l]; x > 0 {
			light[l] *= x
		} else {
			delete(light, l)
		}
	}
	return light
}

func scale(light map[uint32]float32) {
	most := float32(0)
	for _, x := range light {
		most = max(most, x)
	}
	for l, x := range light {
		light[l] = x / most
	}
}

func lit(x float64) float64 { return math.Log(x + .03) }

// hints weighs the line l as the next to be told.
func (t *telling) hints(l uint32) []float64 {
	out := make([]float64, hints)
	w := t.w
	at := &w.lines[l]
	// What was told is spent: a line shines by what it still has to say.
	left := t.fresh(l)
	out[seen], out[around], out[company] = lit(float64(t.light[l])*left), lit(float64(t.wide[l])*left), lit(t.along(l))
	out[fresh] = left
	for i, was := range t.told {
		x := w.shared(l, was)
		out[again] = max(out[again], x*x)
		switch back := len(t.told) - 1 - i; back {
		case 0, 1:
			out[reflect+back] = math.Sqrt(x)
		default:
			out[reflect+2] = max(out[reflect+2], math.Sqrt(x))
		}
	}
	line := l - w.pages[at.page].first
	out[opens] = 1 / float64(1+line)
	if n := len(t.told); n > 0 && t.told[n-1]+1 == l && line > 0 {
		out[goes] = 1
	}
	out[long] = math.Log(float64(len(at.Places)) / 20)
	out[longer] = out[long] * out[long]
	does, ok := t.does[l]
	if !ok {
		does = w.doing(l)
		t.does[l] = does
	}
	var before []string
	if n := len(t.told); n > 0 {
		before = t.does[t.told[n-1]]
	}
	out[place], out[follows] = t.behavior.fits(w, does, len(t.told), before)
	out[strays] = t.strays(l)
	return out
}

// along is how bright l is with the two brightest of the lines said right before and after it.
func (t *telling) along(l uint32) float64 { return t.with(l, t.w.beside(l)) }

// belongs is how bright l is with the two brightest of the lines it is connected to: a line of other news may be bright by
// a word or two, and what it is connected to is not.
func (t *telling) belongs(l uint32) float64 {
	x, ok := t.held[l]
	if !ok {
		x = t.with(l, t.w.ties(l))
		t.held[l] = x
	}
	return x
}

func (t *telling) with(l uint32, ties []uint32) float64 {
	var one, two float32
	for _, x := range ties {
		x := t.light[x]
		one, two = max(one, x), max(two, min(one, x))
	}
	return float64(max(t.light[l], t.names[l])+one+two) / 3
}

// strays is the share of the light on l that lies on words of another side there than in the story.
func (t *telling) strays(l uint32) float64 {
	if x, ok := t.stray[l]; ok {
		return x
	}
	g := t.w.gathered
	words := make([]bubbles.Word, 0, len(t.w.lines[l].words))
	for _, u := range t.w.lines[l].words {
		words = append(words, bubbles.Word(u))
	}
	all, other := 0.0, 0.0
	for _, u := range words {
		x := float64(t.lens[uint32(u)]) * float64(t.w.says[u])
		if x == 0 {
			continue
		}
		home, ok := t.home[u]
		if !ok {
			home = g.Stands(u, t.own)
			t.home[u] = home
		}
		all += x
		if here := g.Stands(u, words); here >= 0 && home >= 0 && here != home {
			other += x
		}
	}
	x := other / (all + 1e-9)
	t.stray[l] = x
	return x
}

// fresh is the share of what l says that was not told.
func (t *telling) fresh(l uint32) float64 {
	at := &t.w.lines[l]
	left := float32(0)
	for _, u := range at.words {
		if !t.said[u] {
			left += t.w.says[u]
		}
	}
	return float64(left) / (float64(at.mass) + 1e-6)
}

// left is the brightest light not told yet.
func (t *telling) left() float64 {
	most := 0.0
	for _, l := range t.open {
		most = max(most, float64(t.light[l])*t.fresh(l))
	}
	return most
}

// choice is everything the story can go on with, its end the last.
func (t *telling) choice() (lines []uint32, of [][]float64) {
	for _, l := range t.open {
		if !t.has(l) {
			lines = append(lines, l)
			of = append(of, t.hints(l))
		}
	}
	end := make([]float64, hints)
	left := t.left()
	if len(t.told) == 0 {
		t.first = left
	}
	end[over], end[told], end[dark] = 1, float64(len(t.told))/4, 1-left/(t.first+1e-9)
	return lines, append(of, end)
}

func (t *telling) has(l uint32) bool {
	for _, x := range t.told {
		if x == l {
			return true
		}
	}
	return false
}

func (t *telling) tell(l uint32) {
	if _, ok := t.does[l]; !ok {
		t.does[l] = t.w.doing(l)
	}
	t.told = append(t.told, l)
	for _, u := range t.w.lines[l].words {
		t.said[u] = true
	}
}
