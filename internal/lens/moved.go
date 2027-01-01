package lens

import (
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

// Moved is the move of a number, as its dashboard has it.
type Moved struct {
	// Name is what the number is called, "Weekly fees of Vaultco", and Whose the one it is of.
	Name, Whose string
	// From and To are where it went from and to as the dashboard writes them, and Took how long that took, "a week".
	From, To, Took string
	// Times is how many times what it was it is now.
	Times float64
	// Days is how much of the move each day made, the most 1, and Began the first day that made much of it.
	Days  map[string]float64
	Began time.Time
	// Text is the dashboard's own text of it, as the memory calls it.
	Text string
	// Board says a text is a dashboard's, which tells numbers and no news.
	Board func(of string) bool

	// of is Whose in small letters, a word each.
	of []string
}

// money says the number is an amount of money.
func (m *Moved) money() bool { return strings.Contains(m.To, "$") }

const dayForm = "2006-01-02"

// on is how much of the move is on that day. News of it is told the day after too, and what made it is at times told
// the day before.
func (m *Moved) on(at time.Time) float64 {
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

// spelledIn is the words of the line l, in small letters.
func (w *Web) spelledIn(l uint32) []string {
	var out []string
	for _, p := range w.lines[l].Places {
		out = append(out, w.space.Spelled(p.Word()))
	}
	return out
}

// run says of stands in words, one behind the other.
func run(words, of []string) bool {
	for i := 0; i+len(of) <= len(words); i++ {
		if slices.Equal(words[i:i+len(of)], of) {
			return true
		}
	}
	return false
}

// around is the lens of a move: the words that stand with whose it is in its days and not in others, and by, how much
// light each line has then, none for one that speaks of something else or of other days.
func (w *Web) around(m *Moved, until time.Time) (lens Lens, by map[uint32]float32) {
	by, lens = map[uint32]float32{}, Lens{}
	own := map[uint32]bool{}
	for _, word := range m.of {
		if u, ok := w.find(word); ok {
			lens[uint32(u)], own[uint32(u)] = 1, true
		}
	}
	lit, dark := map[uint32]float64{}, map[uint32]float64{}
	nl, nd := 0.0, 0.0
	for _, p := range w.pages {
		if m.Board(w.lines[p.first].Of) {
			continue
		}
		titled := run(w.spelledIn(p.first), m.of)
		type count struct{ lit, dark float64 }
		had, all := map[uint32]count{}, count{}
		for l := p.first; l < p.end; l++ {
			words := w.spelledIn(l)
			names := run(words, m.of)
			if !names && !titled || w.lines[l].worn {
				continue
			}
			at := dayIn(words, until)
			x := m.on(at)
			if at.IsZero() {
				x = m.on(w.lines[l].Day)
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
		}
	}
	shown := most(score, ofDays)
	for _, u := range shown {
		lens[u] = float32(score[u] / score[shown[0]])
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
	return lens, by
}

// half is what a line keeps that only its page's title says whose it speaks of.
const half = .5

// ofDays is how many words of its days a story is seen through.
const ofDays = 60

// monthly says word is a month, "dec" or "december".
func monthly(word string) bool {
	if len(word) < 3 {
		return false
	}
	m, ok := monthOf[word[:3]]
	return ok && strings.HasPrefix(strings.ToLower(m.String()), word)
}

// near is how much a day has to do with how the move began: what made it comes before it or with it, never long after.
func (m *Moved) near(at time.Time) float64 {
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
