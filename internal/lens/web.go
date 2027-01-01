package lens

import (
	"cmp"
	"encoding/binary"
	"math"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/gather"
)

// Web is the information space as light sees it: how much each word says, and which lines it
// connects. It is made from a bubbles.Space as it stands, for reading alone.
type Web struct {
	// gathered are the bubbles the words lie in that day, of every size.
	gathered *gather.Gathered
	space    *bubbles.Space
	lines    []line
	pages    []page
	// in is the lines each word stands in, and says how much the word says: nothing where every line
	// has it, the most where one does.
	in   [][]uint32
	says []float32
	// small is the words so many lines have that they tell no story, only how one is told.
	small []bool
	// by is how much of the light each line may take, nil for all of it, see under.
	by map[uint32]float32
	// numbers is the share of lines with a number in them.
	numbers float64
}

type line struct {
	bubbles.Telling
	page uint32
	// words is each of its words once, and mass how much they say together.
	words []uint32
	mass  float32
	// worn says its site has it on many pages. form is the first line its site says with the same words and any numbers,
	// as a dashboard says "up 12 % in a week" of everything.
	worn bool
	form uint32
}

// page is one text, from its first line up to the one before end.
type page struct{ first, end uint32 }

// breath is how many lines in a row count once for a word: what a story is about is said again and again in it, and a word
// of every story is said everywhere.
const breath = 12

// smallIn is the share of those a word stands in to be one that only says how a story is told.
const smallIn = .04

// oftenOn is on how many pages of one site a line stands word for word to be the site's and no news: what its
// links pay, or whom to write to.
const oftenOn = 3

// worn finds those lines, and those that only change their numbers.
func (w *Web) worn() {
	type said struct{ site, words string }
	on, form := map[said][]uint32{}, map[said][]uint32{}
	pour := func(on map[said][]uint32, key said, l int) {
		if same := on[key]; len(same) == 0 || w.lines[same[len(same)-1]].page != w.lines[l].page {
			on[key] = append(same, uint32(l))
		}
	}
	for l := range w.lines {
		at := &w.lines[l]
		at.form = uint32(l)
		u, err := url.Parse(at.Of)
		if err != nil || u.Host == "" {
			continue
		}
		b, blank := make([]byte, 0, 4*len(at.Places)), make([]byte, 0, 4*len(at.Places))
		for _, p := range at.Places {
			b = binary.LittleEndian.AppendUint32(b, uint32(p.Word()))
			if digit(w.space.Spelled(p.Word())) {
				blank = binary.LittleEndian.AppendUint32(blank, math.MaxUint32)
			} else {
				blank = binary.LittleEndian.AppendUint32(blank, uint32(p.Word()))
			}
		}
		pour(on, said{u.Host, string(b)}, l)
		pour(form, said{u.Host, string(blank)}, l)
	}
	for _, same := range form {
		for _, l := range same {
			w.lines[l].form = same[0]
		}
	}
	for _, same := range on {
		if len(same) >= oftenOn {
			for _, l := range same {
				w.lines[l].worn = true
			}
		}
	}
}

// See is the space as it stood on a day: a line known says no to, one that came later, is not in it.
func See(s *bubbles.Space, known func(bubbles.Telling) bool) *Web {
	w := &Web{space: s}
	texts := 0
	last := ""
	for t := range s.All() {
		if !known(t) {
			continue
		}
		if t.Of != last || texts == 0 {
			last = t.Of
			texts++
			w.pages = append(w.pages, page{first: uint32(len(w.lines))})
		}
		l := line{Telling: t, page: uint32(len(w.pages) - 1)}
		l.words = make([]uint32, 0, len(t.Places))
		for _, p := range t.Places {
			l.words = append(l.words, uint32(p.Word()))
		}
		slices.Sort(l.words)
		l.words = slices.Compact(l.words)
		for _, u := range l.words {
			if int(u) >= len(w.in) {
				w.in = append(w.in, make([][]uint32, int(u)+1-len(w.in))...)
			}
			w.in[u] = append(w.in[u], uint32(len(w.lines)))
		}
		if slices.ContainsFunc(l.words, func(u uint32) bool { return digit(s.Spelled(bubbles.Word(u))) }) {
			w.numbers++
		}
		w.lines = append(w.lines, l)
		w.pages[len(w.pages)-1].end = uint32(len(w.lines))
	}
	w.says, w.small = make([]float32, len(w.in)), make([]bool, len(w.in))
	row := min(breath, math.Sqrt(float64(len(w.lines)))) // a memory of a few lines has no rows as long
	for u, in := range w.in {
		if len(in) == 0 {
			continue
		}
		times, last := 0, -row
		for _, l := range in {
			if at := float64(l); at-last >= row {
				times, last = times+1, at
			}
		}
		share := min(1, float64(times)*row/float64(len(w.lines)))
		w.small[u] = share > smallIn
		says := -math.Log(share)
		w.says[u] = float32(says * says)
		if !spoken(s.Spelled(bubbles.Word(u))) {
			w.says[u] = 0
		}
	}
	w.worn()
	w.gathered = gather.Gather(s, known, nil, nil)
	w.numbers = (w.numbers + 1) / float64(len(w.lines)+1)
	for i := range w.lines {
		l := &w.lines[i]
		for _, u := range l.words {
			l.mass += w.says[u]
		}
	}
	return w
}

// under is w where a line takes as much of the light as by says, and none where it says nothing of it.
func (w *Web) under(by map[uint32]float32) *Web {
	out := *w
	out.by = by
	return &out
}

// Bubbles is how many bubbles its words lie in, of every size together.
func (w *Web) Bubbles() int {
	n := 0
	for zoom := range gather.Zooms {
		n += w.gathered.Bubbles(zoom)
	}
	return n
}

// find is a word the web holds. The space may hold more: words of later days, and those poured in since.
func (w *Web) find(spelled string) (bubbles.Word, bool) {
	u, ok := w.space.Find(spelled)
	return u, ok && int(u) < len(w.says)
}

// title says l is what its page is called: the first of several lines, with no full stop.
func (w *Web) title(l uint32) bool {
	p := w.pages[w.lines[l].page]
	places := w.lines[l].Places
	return l == p.first && p.end > p.first+1 && len(places) > 0 && !strings.Contains(".!?", w.space.Spelled(places[len(places)-1].Word()))
}

func digit(w string) bool { return w != "" && w[0] >= '0' && w[0] <= '9' }

// spoken says w is a word, no mark and no link.
func spoken(w string) bool {
	return !strings.HasPrefix(w, "http") && strings.IndexFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0
}

// through is how much light q, a weight for each word, falls on each line it reaches, with the
// strongest of its words left out, since one word alone joins two lines by chance. Long lines hold
// more words and get less for each.
func (w *Web) through(q map[uint32]float32) map[uint32]float32 {
	sum, one := make([]float32, len(w.lines)), make([]float32, len(w.lines))
	var hit []uint32
	for u, x := range q {
		if int(u) >= len(w.in) {
			continue
		}
		x *= w.says[u]
		if x == 0 {
			continue
		}
		for _, l := range w.in[u] {
			if sum[l] == 0 {
				hit = append(hit, l)
			}
			sum[l] += x
			one[l] = max(one[l], x)
		}
	}
	out := make(map[uint32]float32, len(hit))
	for _, l := range hit {
		if x := sum[l] - one[l]; x > 0 {
			out[l] = x / float32(math.Sqrt(float64(w.lines[l].mass)+1e-6))
		}
	}
	return out
}

// shared is how much two lines say that is the same, from 0 to 1.
func (w *Web) shared(a, b uint32) float64 {
	x, y := &w.lines[a], &w.lines[b]
	both := float32(0)
	for i, j := 0, 0; i < len(x.words) && j < len(y.words); {
		switch c := cmp.Compare(x.words[i], y.words[j]); {
		case c < 0:
			i++
		case c > 0:
			j++
		default:
			both += w.says[x.words[i]]
			i++
			j++
		}
	}
	return float64(both) / math.Sqrt(float64(x.mass)*float64(y.mass)+1e-6)
}

// brightest is the n lines of light with the most, the brightest first.
func brightest(light map[uint32]float32, n int) []uint32 {
	type lit struct {
		l uint32
		x float32
	}
	by := func(a, b lit) int { return cmp.Or(cmp.Compare(b.x, a.x), cmp.Compare(a.l, b.l)) }
	// Most of light is faint, so only what is brighter than the n found so far is sorted in, n at a time.
	top := make([]lit, 0, min(2*n, len(light)))
	floor := float32(math.Inf(-1))
	for l, x := range light {
		if x < floor {
			continue
		}
		if top = append(top, lit{l, x}); len(top) >= 2*n && n > 0 {
			slices.SortFunc(top, by)
			top = top[:n]
			floor = top[n-1].x
		}
	}
	slices.SortFunc(top, by)
	out := make([]uint32, 0, min(n, len(top)))
	for _, t := range top[:min(n, len(top))] {
		out = append(out, t.l)
	}
	return out
}
