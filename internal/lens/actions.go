package lens

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/gather"
)

// Actions is the acts of all lines a story lit, as a web of the same kind as the words: a text in it is a page, a
// line the acts told in one breath, and bubbles gather those told together. The light does not go by its
// bubbles yet, only by the acts themselves, see acts in words.go.
type Actions struct {
	space    *bubbles.Space
	gathered *gather.Gathered
	// light is how bright the lines are that tell each act, and own says the story's own words tell it.
	light map[string]float64
	own   map[string]bool
	// beside is how often two acts are told in one breath.
	beside map[[2]string]float64
}

// actions pours the acts of the lines s lit.
func (s *speaker) actions() Actions {
	a := Actions{space: &bubbles.Space{}, light: map[string]float64{}, own: map[string]bool{}, beside: map[[2]string]float64{}}
	lines := make([]int, len(s.lines))
	for i := range lines {
		lines[i] = i
	}
	slices.SortFunc(lines, func(x, y int) int {
		return cmp.Or(cmp.Compare(s.lines[x].Of, s.lines[y].Of), cmp.Compare(s.lines[x].Line, s.lines[y].Line))
	})
	var texts []bubbles.Text
	var before []string
	for _, i := range lines {
		l := &s.lines[i]
		if len(texts) == 0 || texts[len(texts)-1].Of != l.Of {
			texts, before = append(texts, bubbles.Text{Of: l.Of, Day: l.Day}), nil
		}
		var does, with []string
		for k, h := range l.words {
			if h.Kind == "VERB" && spoken(l.keys[k]) && !slices.Contains(does, l.keys[k]) {
				does = append(does, l.keys[k])
				a.light[l.keys[k]] += float64(s.t.light[l.line]) * l.voice
				for _, x := range l.kids[k] {
					if as := l.slot(x); core(as) || strings.HasPrefix(as, "nsubj") || strings.HasPrefix(as, "obl") {
						with = append(with, as+" "+l.keys[x])
					}
				}
				a.own[l.keys[k]] = a.own[l.keys[k]] || s.bright(l.keys[k]) > 0
			}
		}
		// A breath is a line and the one before it.
		breath := slices.Concat(before, does)
		for i, u := range breath {
			for _, v := range breath[:i] {
				if u != v {
					a.beside[[2]string{u, v}] += l.voice
					a.beside[[2]string{v, u}] += l.voice
				}
			}
		}
		if len(breath) > 0 {
			texts[len(texts)-1].Lines = append(texts[len(texts)-1].Lines, slices.Concat(breath, with))
		}
		before = does
	}
	for _, t := range texts {
		a.space.Pour(t)
	}
	a.gathered = gather.Gather(a.space, func(bubbles.Telling) bool { return true }, nil, nil)
	return a
}

// Draw is the space of behavior as the light lay on it before each line, and the act it went to.
func (a Actions) Draw(told []Said) Picture {
	light := map[string]float64{}
	for u, x := range a.light {
		light[u] = x
	}
	for _, s := range told {
		for _, act := range s.Acts {
			light[act.Word] += 1000
		}
	}
	words := most(light, 60)
	pic := Picture{Words: []Spot{}, Ties: []Tie{}, Bubbles: [][]int{}, Glow: make([][]int, len(told)+1), Ways: make([][]Went, len(told)+1)}
	at := map[string]int{}
	with := make([]bubbles.Word, 0, len(words))
	for i, u := range words {
		at[u] = i
		pic.Words = append(pic.Words, Spot{Word: u, Own: a.own[u]})
		w, ok := a.space.Find(u)
		if !ok {
			w = bubbles.Word(a.space.Size().Words)
		}
		with = append(with, w)
	}
	was := -1
	for k := range pic.Glow {
		pic.Glow[k], pic.Ways[k] = make([]int, len(words)), []Went{}
		if k > 0 {
			now := -1
			for _, act := range told[k-1].Acts {
				if act.Told {
					now = at[act.Word]
				}
			}
			for _, act := range told[k-1].Acts {
				if i := at[act.Word]; was >= 0 && i != was {
					pic.Ways[k] = append(pic.Ways[k], Went{was, i, percent(act.Light), i == now})
				}
			}
			was = now
		}
		// What lies on the acts now is what the next line can hang on.
		if k < len(told) {
			for _, act := range told[k].Acts {
				pic.Glow[k][at[act.Word]] = percent(act.Light / 2)
			}
		}
		if was >= 0 {
			pic.Glow[k][was] = 100
		}
	}
	near := make([][]float64, len(words))
	for i, u := range words {
		near[i] = make([]float64, len(words))
		for j, v := range words {
			if i != j {
				near[i][j] = a.beside[[2]string{u, v}] / math.Sqrt((a.light[u]+1)*(a.light[v]+1))
			}
		}
	}
	pic.Bubbles = round(a.gathered, with)
	pic.hold(near)
	pic.lay(near, func(i int) float64 {
		if pic.Words[i].Own {
			return .7
		}
		return .2
	})
	return pic
}
