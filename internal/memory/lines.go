package memory

import (
	"cmp"
	"slices"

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
	// ties is every two of different briefs that go on from one another as
	// Today has it, research.GoesOn, the later one first, from the oldest on
	// and the closest of a story first.
	ties [][2]int
	// read is every two the app links by itself, the later one first: research
	// on it read a page the earlier one was told from, and they lie as close as
	// a storyline does. Either alone is wrong too often.
	read [][2]int
	// took is every two the language model linked, the later one first, and
	// apart every two it said do not go on from one another, see grow.go.
	took  [][2]int
	apart map[[2]int]bool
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

func (s *space) story(i int) Story { return Story{Brief: s.told[i].Brief, Story: s.told[i].Story} }

func (s *space) shown(of Story) Shown {
	t := s.told[s.at[of.Story]]
	return Shown{Story: of, Headline: t.Headline, Blurb: t.Blurb}
}

// headline is that of the story id, "" for one not placed any more.
func (s *space) headline(id string) string {
	if i, ok := s.at[id]; ok {
		return s.told[i].Headline
	}
	return ""
}

// lines is the storylines of a space, by which one each story is in, a story
// alone being one of its own, and every two the user kept apart.
type lines struct {
	*space
	in  []int
	of  [][]int
	cut [][2]int
	// own says the app's own links count, and what the model kept apart too.
	own bool
}

// linked is the storylines that links make of the stories told up to the brief
// until, "" for all: those the user made, judged, and with own the app's, where
// the user kept nothing apart.
func (s *space) linked(until string, judged []store.Connected, own bool) *lines {
	l := &lines{space: s, own: own, in: make([]int, len(s.told)), of: make([][]int, len(s.told))}
	for i := range s.told {
		l.in[i], l.of[i] = i, []int{i}
	}
	var one [][2]int
	for _, c := range judged {
		a, ok := s.at[c.A]
		b, ok2 := s.at[c.B]
		switch {
		case !ok || !ok2 || !s.by(until, a) || !s.by(until, b):
		case c.Apart:
			l.cut = append(l.cut, [2]int{a, b}, [2]int{b, a})
		default:
			one = append(one, [2]int{a, b})
		}
	}
	if own {
		one = slices.Concat(one, s.read, s.took)
	}
	for _, p := range one {
		if s.by(until, p[0]) && !l.kept(p[0], p[1]) {
			l.join(p[0], p[1])
		}
	}
	return l
}

// by says the story i was told by the brief until, "" for any.
func (s *space) by(until string, i int) bool { return until == "" || s.told[i].Brief <= until }

// goOn puts into the storylines of l the stories that go on from one of theirs,
// as Today does it, but where one lies closer to a story the user kept out, or
// where the model read the two and said no. It is what the app guesses, and
// never a link.
//
// Which storyline a story is nearest to is said here and nowhere else. A way
// that moves the points, as was tried beside this one, takes its place here.
func (l *lines) goOn(until string) *lines {
	for _, t := range l.ties {
		if l.by(until, t[0]) && !(l.own && l.apart[t]) && !l.kept(t[0], t[1]) && l.nearer(t[0], t[1]) < 0 && l.nearer(t[1], t[0]) < 0 {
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

// one says the two are of one storyline.
func (l *lines) one(a, b int) bool { return l.in[a] == l.in[b] }

// known is how many storylines have more than one story, and of how many.
func (l *lines) known() (many, told int) {
	for _, of := range l.of {
		if len(of) > 1 {
			many, told = many+1, told+len(of)
		}
	}
	return many, told
}

func says(yes bool) int {
	if yes {
		return Yes
	}
	return No
}

// guess is what the app says of the two, from what it could know the day the
// later one was told: taught, own and today as Guess has them.
func (s *space) guess(earlier, later int, taught, own, today *lines) Guess {
	g := Guess{
		Taught: says(taught.one(earlier, later)), Own: says(own.one(earlier, later)), Today: says(today.one(earlier, later)),
		Close: s.close[earlier][later],
	}
	if g.Taught == g.Today {
		return g
	}
	through := slices.Clone(taught.of[taught.in[later]])
	if g.Taught == Yes {
		by := -1
		for _, x := range through {
			if x != later && (by < 0 || s.close[later][x] > s.close[later][by]) {
				by = x
			}
		}
		if by != earlier {
			g.By = s.told[by].Story
		}
	} else {
		through = append(through, taught.of[taught.in[earlier]]...)
		out := -1
		for _, p := range [][2]int{{earlier, later}, {later, earlier}} {
			for _, a := range taught.cut {
				if c := s.close[p[1]][a[1]]; taught.one(a[0], p[0]) && (out < 0 || c > s.close[p[1]][out]) {
					out = a[1]
				}
			}
		}
		if out >= 0 {
			g.KeptOut = s.told[out].Story
			through = append(through, out)
		}
	}
	for _, x := range through {
		g.Through = append(g.Through, s.told[x].Story)
	}
	slices.Sort(g.Through)
	g.Through = slices.Compact(g.Through)
	return g
}

// next is every two storylines of the user's to ask them of, by the newest
// story of the two and the newest one before it in the other, which is how a
// reader would meet them. Those come first that decide whether the app learns,
// see deciding, and then the closest.
func (s *space) next(judged []store.Connected, answered []Case) []Case {
	if s.close == nil {
		return nil
	}
	type ways struct{ taught, own, today *lines }
	days := map[string]ways{}
	on := func(until string) ways {
		w, ok := days[until]
		if !ok {
			w = ways{s.linked(until, judged, true).goOn(until), s.linked(until, nil, true).goOn(until), s.linked(until, nil, false).goOn(until)}
			days[until] = w
		}
		return w
	}
	var out []*Case
	his := s.linked("", judged, false)
	for to, mine := range his.of {
		for from, theirs := range his.of {
			if to == from || len(mine) == 0 || len(theirs) == 0 {
				continue
			}
			later, earlier := slices.Min(mine), -1
			if slices.Min(theirs) < later || his.kept(later, theirs[0]) {
				continue
			}
			for _, x := range theirs {
				if s.told[x].Brief < s.told[later].Brief && (earlier < 0 || x < earlier) {
					earlier = x
				}
			}
			if earlier < 0 {
				continue
			}
			w := on(s.told[later].Brief)
			if s.close[earlier][later] < farthest && !w.taught.one(earlier, later) && !w.today.one(earlier, later) {
				continue
			}
			out = append(out, &Case{Earlier: s.story(earlier), Later: s.story(later), Guess: s.guess(earlier, later, w.taught, w.own, w.today)})
		}
	}
	decides := deciding(answered)
	rank := func(c *Case) int {
		if decides(*c) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b *Case) int { return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.Close, a.Close)) })
	cases := make([]Case, len(out))
	for i, c := range out {
		cases[i] = *c
	}
	return cases
}
