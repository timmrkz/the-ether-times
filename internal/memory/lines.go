package memory

import (
	"cmp"
	"slices"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

const (
	// line is how close a story has to lie to a storyline to go on from it, as
	// research has it for two stories, see continuesFrom there.
	line = 0.50
	// wallTakes is what a wall takes off that: this share of how close the story
	// lies to the one kept out. Of 60 later chapters of storylines marked by
	// hand, the links alone found 29 and let 27 others in, and with this 22 and
	// 8. A stronger wall kept more of the right ones out.
	wallTakes = 0.25
	// farthest is how close two storylines have to lie to be asked of.
	farthest = 0.30
	// middle is how many stories make a middle to see them from: that of a few
	// is about what those few are about.
	middle = 16
)

// space is where the stories told lie, the newest first.
type space struct {
	told []store.Told
	at   map[string]int
	// close is how close each two lie, nil for too few to say.
	close [][]float64
	// read is every two the app links by itself, by their places: research on
	// the later one read a page the earlier one was told from, and they lie as
	// close as a storyline does. Either alone is wrong too often.
	read [][2]int
}

// spaceOf places told at points, pages being what each was told from and what
// was read for it.
func spaceOf(told []store.Told, points [][]float32, pages map[string]pages) *space {
	s := &space{told: told, at: map[string]int{}}
	for i, t := range told {
		s.at[t.Story] = i
	}
	if len(told) < middle {
		return s
	}
	between := stories.FromTheMiddle(points)
	s.close = make([][]float64, len(told))
	for i := range told {
		s.close[i] = make([]float64, len(told))
		for j := range i {
			s.close[i][j] = between(i, j)
			s.close[j][i] = s.close[i][j]
			if told[j].Brief != told[i].Brief && s.close[i][j] >= line && pages[told[j].Story].reads(pages[told[i].Story]) {
				s.read = append(s.read, [2]int{i, j})
			}
		}
	}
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

// wall is how close a story lies to the closest of those kept out, of.
type wall struct {
	close float64
	of    int
}

// lines is storylines in a space: the one each story is in, a story linked to
// none being one of its own, those kept apart, and how close each story lies to
// what was kept out of a storyline that has walls.
type lines struct {
	*space
	in    []int
	of    [][]int
	apart map[[2]int]bool
	walls map[int][]wall
}

// lines is the storylines that the links and walls of judged make, and own the
// links of the app too, where no wall stands between.
func (s *space) lines(judged []store.Connected, own bool) lines {
	l := lines{space: s, in: make([]int, len(s.told)), of: make([][]int, len(s.told)), apart: map[[2]int]bool{}, walls: map[int][]wall{}}
	for i := range s.told {
		l.in[i], l.of[i] = i, []int{i}
	}
	var out [][2]int
	for _, c := range judged {
		a, ok := s.at[c.A]
		b, ok2 := s.at[c.B]
		switch {
		case !ok || !ok2:
		case c.Apart:
			out = append(out, [2]int{a, b})
		default:
			l.join(a, b)
		}
	}
	if own {
		for _, r := range s.read {
			if !slices.ContainsFunc(out, func(p [2]int) bool {
				a, b := l.in[p[0]], l.in[p[1]]
				return a == l.in[r[0]] && b == l.in[r[1]] || a == l.in[r[1]] && b == l.in[r[0]]
			}) {
				l.join(r[0], r[1])
			}
		}
	}
	if s.close == nil {
		return l
	}
	for _, p := range out {
		l.wall(p[0], p[1])
		l.wall(p[1], p[0])
	}
	return l
}

func (l lines) join(a, b int) {
	to, from := l.in[a], l.in[b]
	if to == from {
		return
	}
	for _, x := range l.of[from] {
		l.in[x] = to
	}
	l.of[to], l.of[from] = slices.Concat(l.of[to], l.of[from]), nil
}

// wall keeps the story out from the storyline of the story at, and holds every
// other story back by how close it lies to out.
func (l lines) wall(at, out int) {
	from := l.in[at]
	l.apart[[2]int{from, l.in[out]}] = true
	if l.walls[from] == nil {
		l.walls[from] = make([]wall, len(l.told))
	}
	for x := range l.told {
		if c := l.close[x][out]; c > l.walls[from][x].close {
			l.walls[from][x] = wall{c, out}
		}
	}
}

// known is how many storylines have more than one story, and of how many.
func (l lines) known() (many, told int) {
	for _, of := range l.of {
		if len(of) > 1 {
			many, told = many+1, told+len(of)
		}
	}
	return many, told
}

// goes is whether the later story goes on from the earlier one's storyline, by
// how close, and what led there: the closest story of it and the closest wall.
type goes struct {
	on   bool
	by   float64
	door float64
	at   int
	wall wall
}

func (l lines) goes(earlier, later int) goes {
	from, to := l.in[earlier], l.in[later]
	g := goes{door: -1}
	mine := l.of[to]
	if from == to {
		mine = []int{later}
	}
	for _, x := range l.of[from] {
		for _, y := range mine {
			if c := l.close[x][y]; x != y && c > g.door {
				g.door, g.at = c, x
			}
		}
	}
	if from == to {
		g.on, g.by = true, g.door
		return g
	}
	// A story of the one that runs into what was kept out of the other.
	for _, p := range [][2]int{{from, to}, {to, from}} {
		if walls := l.walls[p[0]]; walls != nil {
			for _, y := range l.of[p[1]] {
				if walls[y].close > g.wall.close {
					g.wall = walls[y]
				}
			}
		}
	}
	g.by = g.door - wallTakes*g.wall.close
	g.on = g.by >= line
	return g
}

func says(yes bool) int {
	if yes {
		return Yes
	}
	return No
}

// next is every two storylines of the user's to ask them of, by the newest
// story of the two and the newest one before it in the other, which is how a
// reader would meet them. Those come first where the links and walls say another
// thing than the two stories alone, since only they tell whether the app learns,
// and then the closest.
func (s *space) next(judged []store.Connected) []Case {
	if s.close == nil {
		return nil
	}
	his, own, all := s.lines(judged, false), s.lines(nil, true), s.lines(judged, true)
	type ranked struct {
		Case
		by float64
	}
	var out []*ranked
	for to, mine := range his.of {
		for from, theirs := range his.of {
			if to == from || len(mine) == 0 || len(theirs) == 0 || his.apart[[2]int{to, from}] {
				continue
			}
			later, earlier := slices.Min(mine), -1
			if slices.Min(theirs) < later {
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
			g := all.goes(earlier, later)
			if g.door < farthest {
				continue
			}
			c := Case{Earlier: s.story(earlier), Later: s.story(later), Guess: Guess{
				Taught: says(g.on), Own: says(own.goes(earlier, later).on), Alone: says(s.close[earlier][later] >= line),
				Close: s.close[earlier][later], Door: g.door, By: s.told[g.at].Story, Wall: g.wall.close,
			}}
			if g.wall.close > 0 {
				c.KeptOut = s.told[g.wall.of].Story
			}
			out = append(out, &ranked{c, g.by})
		}
	}
	last := func(r *ranked) int {
		if r.Taught != r.Alone {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b *ranked) int { return cmp.Or(cmp.Compare(last(a), last(b)), cmp.Compare(b.by, a.by)) })
	cases := make([]Case, len(out))
	for i, r := range out {
		cases[i] = r.Case
	}
	return cases
}
