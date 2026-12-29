package memory

import (
	"cmp"
	"slices"
	"time"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// farthest is how close two stories have to lie to be asked of.
const farthest = 0.30

// space is where the stories told lie, the newest first.
type space struct {
	told []store.Told
	at   map[string]int
	// close is how close each two lie, nil for too few to say.
	close [][]float64
	// ties is every two of different briefs that go on from one another by the
	// rule nothing taught, research.GoesOn, the later one first, from the oldest on
	// and the closest of a story first.
	ties [][2]int
	// read is every two the app links by itself, the later one first: research
	// on it read a page the earlier one was told from, and they lie as close as
	// a storyline does. Either alone is wrong too often.
	read [][2]int
	// took is every two the language model linked, the later one first, and
	// apart every two it said do not go on from one another, see Reading.
	took  [][2]int
	apart map[[2]int]bool
	// said is what the user said of every two, see Memory.said.
	said []store.Connected
}

// spaceOf places told at points, pages being what each was told from and what
// was read for it.
func spaceOf(told []store.Told, points [][]float32, pages map[string]pages) *space {
	s := &space{told: told, at: map[string]int{}}
	names := make([][]string, len(told))
	for i, t := range told {
		s.at[t.Story], names[i] = i, research.NamesOf(t.Headline, t.Blurb)
	}
	if len(told) < research.ContinuesLeast {
		return s
	}
	lie := stories.FromTheMiddle(points)
	s.close = make([][]float64, len(told))
	for i := range told {
		s.close[i] = make([]float64, len(told))
	}
	for i := range told {
		for j := i + 1; j < len(told); j++ {
			c := lie(i, j)
			s.close[i][j], s.close[j][i] = c, c
			if told[i].Brief == told[j].Brief {
				continue
			}
			if research.GoesOn(c, names[i], names[j]) {
				s.ties = append(s.ties, [2]int{i, j})
			}
			if c >= research.ContinuesFrom && pages[told[i].Story].reads(pages[told[j].Story]) {
				s.read = append(s.read, [2]int{i, j})
			}
		}
	}
	slices.SortFunc(s.ties, func(a, b [2]int) int {
		return cmp.Or(cmp.Compare(b[0], a[0]), cmp.Compare(s.close[b[0]][b[1]], s.close[a[0]][a[1]]))
	})
	return s
}

// pages is the pages a story was told from, its items', and those read for it,
// by the names stories.PageKey gives them.
type pages struct{ from, read []string }

func (p pages) reads(earlier pages) bool {
	return slices.ContainsFunc(earlier.from, func(k string) bool { return slices.Contains(p.read, k) })
}

// pagesOf is the pages of each story of b. A chart, a list and a change to code
// are no page of one story's news, and a page read counts once it gave a fact.
func pagesOf(b store.Brief) map[string]pages {
	items := map[string]store.Item{}
	for _, it := range b.Items {
		items[it.ID] = it
	}
	out := map[string]pages{}
	for _, s := range b.Stories {
		var p pages
		add := func(to *[]string, link string) {
			if k := stories.PageKey(link); k != "" {
				*to = append(*to, k)
			}
		}
		for _, id := range s.Items {
			it := items[id]
			if it.Kind == "finding" || it.Kind == "event" || it.Code {
				continue
			}
			add(&p.from, it.URL)
			for _, l := range append([]string{it.URL}, it.Links...) {
				add(&p.read, l)
			}
		}
		if found := s.Found(); found != nil {
			for _, r := range found.Trail {
				if r.Facts > 0 {
					add(&p.read, r.Link)
				}
			}
		}
		out[s.ID] = p
	}
	return out
}

// lines is the storylines of a space, by which one each story is in, a story
// alone being one of its own, and every two the user kept apart.
type lines struct {
	*space
	in  []int
	of  [][]int
	cut [][2]int
}

// linked is the storylines that links make of the stories told: those the user
// made, and the app's, where the user kept nothing apart.
func (s *space) linked() *lines {
	l := &lines{space: s, in: make([]int, len(s.told)), of: make([][]int, len(s.told))}
	for i := range s.told {
		l.in[i], l.of[i] = i, []int{i}
	}
	var one [][2]int
	for _, c := range s.said {
		a, ok := s.at[c.A]
		b, ok2 := s.at[c.B]
		switch {
		case !ok || !ok2:
		case c.Apart:
			l.cut = append(l.cut, [2]int{a, b}, [2]int{b, a})
		default:
			one = append(one, [2]int{a, b})
		}
	}
	for _, p := range slices.Concat(one, s.read, s.took) {
		if !l.kept(p[0], p[1]) {
			l.join(p[0], p[1])
		}
	}
	return l
}

// goOn puts into the storylines of l the stories that go on from one of theirs by
// research.GoesOn, but where one lies closer to a story the user kept out, or
// where the model read the two and said no. It is what the app guesses, and
// never a link.
//
// Which storyline a story is nearest to is said here and nowhere else. A way
// that moves the points, as was tried beside this one, takes its place here.
func (l *lines) goOn() *lines {
	for _, t := range l.ties {
		if !l.apart[t] && !l.kept(t[0], t[1]) && l.nearer(t[0], t[1]) < 0 && l.nearer(t[1], t[0]) < 0 {
			l.join(t[0], t[1])
		}
	}
	return l
}

// kept says the user kept a story of the one apart from a story of the other.
func (l *lines) kept(a, b int) bool {
	return slices.ContainsFunc(l.cut, func(p [2]int) bool { return l.in[p[0]] == l.in[a] && l.in[p[1]] == l.in[b] })
}

// nearer is the closest story kept out of the storyline of at that the story x
// lies closer to than to at, -1 for none.
func (l *lines) nearer(at, x int) int {
	out, close := -1, l.close[x][at]
	for _, p := range l.cut {
		if c := l.close[x][p[1]]; l.in[p[0]] == l.in[at] && c > close {
			out, close = p[1], c
		}
	}
	return out
}

func (l *lines) join(a, b int) {
	to, from := l.in[a], l.in[b]
	if to == from {
		return
	}
	for _, x := range l.of[from] {
		l.in[x] = to
	}
	l.of[to], l.of[from] = slices.Concat(l.of[to], l.of[from]), nil
}

// Reading is what the language model made of a story: of the earlier ones it
// was shown, Of, the one the story goes on from, On, "" for none. None is a no to
// each, which the app goes by where Today's rule would join them.
type Reading struct {
	Story string   `json:"story"`
	Of    []string `json:"of"`
	On    string   `json:"on,omitempty"`
}

// take has the space go by what the model read.
func (s *space) take(read []Reading) {
	s.took, s.apart = nil, map[[2]int]bool{}
	for _, r := range read {
		later, ok := s.at[r.Story]
		if !ok {
			continue
		}
		for _, id := range r.Of {
			earlier, ok := s.at[id]
			switch {
			case !ok || s.told[earlier].Brief >= s.told[later].Brief:
			case id == r.On:
				s.took = append(s.took, [2]int{later, earlier})
			case r.On == "":
				s.apart[[2]int{later, earlier}] = true
			}
		}
	}
}

// beside is the earlier stories the model picks from for the story i: the
// closest of the briefs before its own.
func (s *space) beside(i int) []int {
	if s.close == nil {
		return nil
	}
	var out []int
	for j := i + 1; j < len(s.told); j++ {
		if s.told[j].Brief < s.told[i].Brief && s.close[i][j] >= farthest {
			out = append(out, j)
		}
	}
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(s.close[i][b], s.close[i][a]) })
	return out[:min(stories.ChaptersMost, len(out))]
}

func chapterOf(t store.Told) stories.Chapter {
	// A brief is named by its day, and the second of a day by that and a number.
	day, _ := time.Parse(time.DateOnly, t.Brief[:min(len(time.DateOnly), len(t.Brief))]) //nolint:errcheck // one with no day says 1 January.
	return stories.Chapter{Day: day, Headline: t.Headline, Blurb: t.Blurb}
}
