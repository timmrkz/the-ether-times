package core

import (
	"context"
	"maps"
	"slices"
)

// Hidden is a text to tell again: the light of what is left of it, and what happens in it, poured alone into a web that
// shares the words of the other. Had says that other web has the text too. Then the light learns from it what belongs
// together, and nothing from the ties, which would give the text away.
type Hidden struct {
	Lens Lens
	Told *Web
	Had  bool
}

const (
	// turns is how often the texts are told again, since what was learned changes where the light goes.
	turns = 8
	// offered is how many of the brightest answers are compared at each step, and mostTaught how many steps of a text.
	offered    = 24
	mostTaught = 12
	// atOnce is how many texts are told by one law before what they teach goes into it.
	atOnce = 16
)

// Train is what telling the texts again teaches. Each step is compared with the text: how well an answer the light reaches
// fits is how much of what it says stands together in one happening of it. The ways into what fits become worth more, and
// those into the others less. How much a story has to tell is how much these texts say.
func (w *Web) Train(ctx context.Context, texts []Hidden) Law {
	law, s := Law{Spaces: newSpaces(ctx, w)}, w.shine()
	truths := make([]*light, len(texts))
	each(len(texts), func(i int) { truths[i] = texts[i].Told.shine() })
	opens, tells := 0.0, 0.0
	for i, truth := range truths {
		opens, tells = opens+s.begin(texts[i].Lens).opens, tells+s.size(truth)
	}
	law.energy = tells / max(opens, 1e-9)
	for turn := range turns {
		for from := 0; from < len(texts); from += atOnce {
			if ctx.Err() != nil {
				return law
			}
			lessons := make([][]*offer, min(atOnce, len(texts)-from))
			each(len(lessons), func(i int) {
				h := texts[from+i]
				t := s.begin(h.Lens)
				t.untied = h.Had
				// At first it is led through the text, and then it goes its own way and learns from where that went wrong.
				lessons[i] = t.retell(truths[from+i], law, turn == 0)
			})
			calm := max(.02, 1-float64(turn*len(texts)+from)/float64(turns*len(texts)))
			for _, all := range lessons {
				for _, l := range all {
					law.told(l, calm)
				}
			}
		}
	}
	return law
}

// retell tells truth again, and keeps what every step teaches.
func (t *walk) retell(truth *light, law Law, led bool) (lessons []*offer) {
	for len(t.told) < mostTaught {
		next := t.answers(law)
		if len(next) == 0 {
			break
		}
		goes, most := 0, 0.0
		var teaches []answer
		var right []float64
		for i, a := range next {
			_, both := t.closest(a.hap, truth)
			// A right answer teaches however dark it is.
			if i < offered || both > 0 {
				teaches, right = append(teaches, a), append(right, both/max(a.says, 1e-9))
			}
			if x := t.good(a.hap, truth); led && x > most {
				goes, most = i, x
			}
		}
		l := t.offers(teaches)
		l.right = right
		lessons = append(lessons, l)
		t.tell(next[goes])
	}
	return lessons
}

// good is how much h says that is new and that one happening of truth says too, less what it says that this one does not.
// So a single right word is worth little, and a whole happening much.
func (t *walk) good(h Hap, truth *light) float64 {
	_, both := t.closest(h, truth)
	return max(0, 2*both-t.all[h])
}

// closest is the happening of truth that has the most in common with h, and how much that says of what was not told yet.
func (t *walk) closest(h Hap, truth *light) (Hap, float64) { return t.nearest(t.has[h], truth) }

func (t *walk) nearest(has []stood, truth *light) (Hap, float64) {
	both := map[Hap]float64{}
	met := map[Word]bool{}
	for _, x := range has {
		if l := t.lit[x.word]; met[x.word] || l != nil && l.used > 0 {
			continue
		}
		met[x.word] = true
		for _, h := range truth.in[x.word] {
			both[h] += x.sure * t.rare[x.word]
		}
	}
	best, most := Hap(0), 0.0
	for _, h := range slices.Sorted(maps.Keys(both)) {
		if both[h] > most {
			best, most = h, both[h]
		}
	}
	return best, most
}

// size is how much a text says, each word once.
func (s *light) size(truth *light) float64 {
	met, whole := map[Word]bool{}, 0.0
	for _, has := range truth.has {
		for _, x := range has {
			if !met[x.word] {
				met[x.word] = true
				whole += x.sure * s.rare[x.word]
			}
		}
	}
	return whole
}

// one in hides is a text that is kept out of the web to learn from, and shortest how many lines one has to have for that.
// Retold is how many of those the web has are told again beside them.
const (
	hides    = 10
	shortest = 2
	retold   = 400
)

// Train makes a web of texts and what its light goes by. It hides one text in ten and learns by telling those again from
// what the others say, and learns from many that it has what belongs together. Then it pours the hidden ones in as well.
func Train(ctx context.Context, texts []Text) (*Web, Law) {
	w := New(Learn(ctx, texts))
	var kept, hid []Text
	for i, t := range texts {
		if i%hides == hides/2 && len(t) >= shortest {
			hid = append(hid, t)
		} else {
			kept = append(kept, t)
		}
	}
	w.Pour(kept...)
	lessons := w.Hide(hid...)
	for i := 0; i < len(kept); i += 1 + len(kept)/retold {
		if len(kept[i]) >= shortest {
			again := w.Hide(kept[i])
			again[0].Had = true
			lessons = append(lessons, again...)
		}
	}
	law := w.Train(ctx, lessons)
	w.Pour(hid...)
	return w, law
}

// Hide pours each text alone, into a web that shares the words of w, and lights it the way a story is lit.
func (w *Web) Hide(texts ...Text) []Hidden {
	out := make([]Hidden, len(texts))
	for i, t := range texts {
		out[i] = Hidden{Lens: w.Lens(t), Told: w.Empty()}
		out[i].Told.Pour(t)
	}
	return out
}
