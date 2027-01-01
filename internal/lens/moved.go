package lens

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/bubbles"
)

// A number a dashboard shows has no article, so nobody wrote the words its lens is made of. What it has is days: how
// much of the move each of them made. Those days are the light. It falls on every line that speaks of whose number it
// is, and the words that stand with it in those days and hardly ever in others are the lens of the story.

// Moved is the move of a number: whose it is, in small letters, and how much of it each day made, the most 1.
type Moved struct {
	// Money says the number is an amount of money.
	Money bool
	Of    []string
	// Also is what else it goes by, as a token does by the letters it trades under. Who gives the number says them.
	Also [][]string
	Days map[string]float64
	// Began is the first day that made much of it.
	Began time.Time
}

// named says words name whose number moved, by any of its names.
func (m Moved) named(words []string) bool {
	return run(words, m.Of) || slices.ContainsFunc(m.Also, func(of []string) bool { return run(words, of) })
}

// holds says the word is one of any of its names.
func (m Moved) holds(word string) bool {
	return slices.Contains(m.Of, word) || slices.ContainsFunc(m.Also, func(of []string) bool { return slices.Contains(of, word) })
}

// onPage is m as a page may speak of it. One other name can be somebody else's too, as UNI is a network's token and an
// exchange's. Two names of it on one page are hardly ever, so only such a page is read by all of them.
func (m Moved) onPage(w *Web, p page) Moved {
	if len(m.Also) == 0 {
		return m
	}
	had := map[int]bool{}
	for l := p.first; l < p.end; l++ {
		words := w.spelledIn(l)
		for i, of := range append([][]string{m.Of}, m.Also...) {
			had[i] = had[i] || run(words, of)
		}
	}
	n := 0
	for _, has := range had {
		if has {
			n++
		}
	}
	if n < 2 {
		m.Also = nil
	}
	return m
}

const dayForm = "2006-01-02"

// On is how much of the move is on that day. News of it is told the day after too, and what made it is at times told
// the day before.
func (m Moved) On(at time.Time) float64 {
	if at.IsZero() {
		return 0
	}
	return max(m.Days[at.Format(dayForm)], dayBeside*m.Days[at.AddDate(0, 0, -1).Format(dayForm)], dayBeside*m.Days[at.AddDate(0, 0, 1).Format(dayForm)])
}

const dayBeside = .7

// monthOf are the months by how a day is written.
var monthOf = map[string]time.Month{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}

// dayIn is the last day words tell, "26 December" or "Dec. 26", in the year before until.
func dayIn(words []string, until time.Time) time.Time {
	var out time.Time
	for i, w := range words {
		if len(w) < 3 || w == "may" {
			continue
		}
		m, ok := monthOf[w[:3]]
		if !ok || !strings.HasPrefix(strings.ToLower(m.String()), w) && w != "sept" {
			continue
		}
		if i+1 < len(words) { // "July 2026" alone is a month, and no day of this one
			if y := yearIn(words[i+1 : i+2]); y > 0 && (i == 0 || len(words[i-1]) > 2 || words[i-1] == "in") {
				if at := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC); at.After(out) {
					out = at
				}
				continue
			}
		}
		for _, j := range []int{i - 1, i + 1, i + 2} {
			if j < 0 || j >= len(words) || j == i+2 && words[i+1] != "." {
				continue
			}
			n := 0
			for _, r := range words[j] {
				if r < '0' || r > '9' {
					n = 99
					break
				}
				n = 10*n + int(r-'0')
			}
			if n < 1 || n > 31 {
				continue
			}
			at := time.Date(until.Year(), m, n, 0, 0, 0, 0, time.UTC)
			if y := yearIn(words[j+1 : min(len(words), j+4)]); j > i && y > 0 || j < i && yearIn(words[i+1:min(len(words), i+3)]) > 0 {
				if j < i {
					y = yearIn(words[i+1 : min(len(words), i+3)])
				}
				at = time.Date(y, m, n, 0, 0, 0, 0, time.UTC)
			} else if at.After(until) {
				at = at.AddDate(-1, 0, 0)
			}
			if at.After(out) {
				out = at
			}
			break
		}
	}
	return out
}

// yearIn is the year said in words, 0 with none.
func yearIn(words []string) int {
	for _, w := range words {
		if y, err := strconv.Atoi(w); err == nil && y > 1990 && y < 2100 && len(w) == 4 {
			return y
		}
	}
	return 0
}

func (w *Web) spelledIn(l uint32) []string {
	var out []string
	for _, p := range w.lines[l].Places {
		out = append(out, w.space.Spelled(p.Word()))
	}
	return out
}

func run(words, of []string) bool {
	for i := 0; i+len(of) <= len(words); i++ {
		if slices.Equal(words[i:i+len(of)], of) {
			return true
		}
	}
	return false
}

// Shown is a word of the lens, for a picture: how bright it is, and on how many pages of the days, and of others, it stands.
type Shown struct {
	Word      string
	Light     float64
	Lit, Dark float64
}

// Around is the lens of a move: the words that stand with whose it is in its days and not in others, and by, how much
// light each line has then, none for one that speaks of something else or of other days. board says a text is a
// dashboard's own.
func (w *Web) Around(move Moved, until time.Time, board func(of string) bool) (lens Lens, by map[uint32]float32, shown []Shown) {
	by, lens = map[uint32]float32{}, Lens{}
	own := map[uint32]bool{}
	for _, word := range slices.Concat(append([][]string{move.Of}, move.Also...)...) {
		if u, ok := w.find(word); ok {
			lens[uint32(u)], own[uint32(u)] = 1, true
		}
	}
	lit, dark := map[uint32]float64{}, map[uint32]float64{}
	nl, nd := 0.0, 0.0
	for _, p := range w.pages {
		if board(w.lines[p.first].Of) {
			continue
		}
		m := move.onPage(w, p)
		titled := m.named(w.spelledIn(p.first))
		type count struct{ lit, dark float64 }
		had, all := map[uint32]count{}, count{}
		for l := p.first; l < p.end; l++ {
			words := w.spelledIn(l)
			names := m.named(words)
			if !names && !titled || w.lines[l].worn {
				continue
			}
			at := dayIn(words, until)
			x := m.On(at)
			if at.IsZero() {
				x = m.On(w.lines[l].Day)
			}
			if !names {
				x *= half
			}
			all.lit, all.dark = all.lit+x, all.dark+1-x
			for _, u := range w.lines[l].words {
				c := had[u]
				c.lit, c.dark = c.lit+x, c.dark+1-x
				had[u] = c
			}
			if x > 0 {
				by[l] = float32(x)
			}
		}
		// A page that says a word again and again is still one voice, though it means it.
		nl, nd = nl+math.Sqrt(all.lit), nd+math.Sqrt(all.dark)
		for u, c := range had {
			lit[u] += math.Sqrt(c.lit)
			dark[u] += math.Sqrt(c.dark)
		}
	}
	score := map[uint32]float64{}
	for u, x := range lit {
		word := w.space.Spelled(bubbles.Word(u))
		if w.says[u] == 0 || w.small[u] || own[u] || monthly(word) || digit(strings.TrimLeft(word, "$+-")) {
			continue
		}
		// What chance would give is what all pages have of the word.
		base := math.Exp(-math.Sqrt(float64(w.says[u])))
		p, q := (x+base)/(nl+1), (dark[u]+3*base)/(nd+3)
		if s := x * math.Log(p/q); s > 0 {
			score[u] = s
			shown = append(shown, Shown{word, s, x, dark[u]})
		}
	}
	slices.SortFunc(shown, func(a, b Shown) int { return cmp.Or(cmp.Compare(b.Light, a.Light), cmp.Compare(a.Word, b.Word)) })
	shown = shown[:min(len(shown), ofDays)]
	for i := range shown {
		u, _ := w.find(shown[i].Word)
		lens[uint32(u)] = float32(shown[i].Light / shown[0].Light)
	}
	for l, x := range by {
		sum := 0.0
		for _, u := range w.lines[l].words {
			sum += score[u]
		}
		if sum == 0 {
			delete(by, l)
			continue
		}
		by[l] = x * float32(sum/math.Sqrt(float64(len(w.lines[l].Places)+5)))
	}
	return lens, by, shown
}

// half is what a line keeps that only its page's title says whose it speaks of.
const half = .5

// ofDays is how many words of its days a story is seen through.
const ofDays = 60

func monthly(word string) bool {
	if len(word) < 3 {
		return false
	}
	m, ok := monthOf[word[:3]]
	return ok && strings.HasPrefix(strings.ToLower(m.String()), word)
}

// Near is how much a day has to do with how the move began: what made it comes before it or with it, never long after.
func (m Moved) Near(at time.Time) float64 {
	if at.IsZero() || m.Began.IsZero() {
		return 0
	}
	switch n := int(math.Round(at.Truncate(24*time.Hour).Sub(m.Began).Hours() / 24)); {
	case n < -2:
		return 0
	case n <= 1:
		return 1
	default:
		return math.Pow(dayBeside, float64(n-1))
	}
}

// Could is a line memory could tell of what the lens lights, and how much light is on it.
type Could struct {
	Said
	Light float64
	// Who does it, and whether that is a name.
	Who   string
	Named bool
	Is    bool
	// Own says one of the lines it is from names whose number moved, and Day is the day those tell.
	Own bool
	Day time.Time
	Raw string
	// Counts is how mostly its act says how much, Plan whether it is no act of the past, Words how many it has, Tied in
	// how many lines who does it stands beside a move of whose number moved, and Ties one of them.
	Counts float64
	Plan   bool
	// Dated says a line it is from has its day written in it.
	Dated bool
	Words int
	Tied  int
	Ties  string
}

// Coulds is every line memory could tell under by.
func (w *Web) Coulds(m Moved, until time.Time, lens Lens, by map[uint32]float32, we Weights, f *Forms, written func(bubbles.Telling) string, least float64) []Could {
	w.by = by
	had := faint
	faint = least
	defer func() { w.by, faint = nil, had }()
	s := w.speaker(lens, we, f, written)
	var out []Could
	for _, h := range s.happenings() {
		act, form, x := s.shape(h, false)
		if x == 0 {
			continue
		}
		o, ok := s.ask(h, act, form)
		if !ok {
			continue
		}
		c := Could{Light: h.light, Who: strings.Join(o.does.words, " "), Named: s.named(o.does), Is: strings.Contains("|"+form+"|", "|cop|")}
		c.Line, c.Act, c.Asked, c.Open = lined(slices.Clone(o.words)), o.act, o.asked, o.open
		c.Parts = w.Parts(c.Line)
		c.Says, c.Near = s.near(o.words)
		slices.SortStableFunc(o.in, func(a, b standing) int { return cmp.Compare(s.lines[b.line].light, s.lines[a.line].light) })
		c.Counts, c.Words = f.Counts(o.act), len(strings.Fields(c.Line))
		c.Plan = strings.TrimSpace(s.lines[o.in[0].line].mood(o.in[0].at)) != ""
		if c.Named {
			key := s.lines[o.does.at[0].line].keys[o.does.at[0].at]
			on := map[string]bool{}
			for i := range s.lines {
				l := &s.lines[i]
				if !slices.Contains(l.keys, key) || !m.named(l.keys) || m.holds(key) {
					continue
				}
				for k := range l.words {
					// It moves, and who moves is whose the number is, or a thing of theirs.
					if !slices.ContainsFunc(l.kids[k], func(x int) bool { return l.amounts(x) }) {
						continue
					}
					if l.words[k].Kind != "VERB" && !strings.Contains(" root parataxis conj ", " "+l.words[k].As+" ") {
						continue
					}
					if slices.ContainsFunc(l.kids[k], func(x int) bool {
						if !strings.HasPrefix(l.words[x].As, "nsubj") {
							return false
						}
						from, to := l.reach(x)
						return m.named(l.keys[from:to+1]) && !slices.Contains(l.keys[from:to+1], key)
					}) {
						on[l.Of] = true
						if c.Ties == "" {
							c.Ties = written(l.Telling)
						}
					}
				}
			}
			c.Tied = len(on)
		}
		for _, a := range o.in {
			l := s.lines[a.line]
			c.From = append(c.From, l.Telling)
			words := w.spelledIn(l.line)
			c.Own = c.Own || m.named(words)
			if c.Day.IsZero() {
				c.Day = dayIn(words, until)
				c.Dated = !c.Day.IsZero()
			}
			if c.Raw == "" {
				c.Raw = written(l.Telling)
			}
		}
		if c.Day.IsZero() {
			for _, t := range c.From {
				if c.Day.IsZero() {
					c.Day = t.Day
				}
			}
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b Could) int { return cmp.Compare(b.Light, a.Light) })
	return out
}

// Naming is the lines that say what whose it is is, each as bright as the other.
func (w *Web) Naming(m Moved, board func(string) bool) map[uint32]float32 {
	out := map[uint32]float32{}
	for l := range w.lines {
		if at := &w.lines[l]; !at.worn && !board(at.Of) {
			words := w.spelledIn(uint32(l))
			if n := len(m.Of); len(words) > n+2 && slices.Equal(words[:n], m.Of) && words[n] == "is" && (words[n+1] == "a" || words[n+1] == "an") {
				out[uint32(l)] = 1
			}
		}
	}
	return out
}

// NearMoved is Near under by.
func (w *Web) NearMoved(lens Lens, by map[uint32]float32) []bubbles.Telling {
	w.by = by
	defer func() { w.by = nil }()
	return w.Near(lens)
}
