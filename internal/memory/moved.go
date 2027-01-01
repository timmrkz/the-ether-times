package memory

import (
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/lens"
	"ethertimes/internal/store"
)

// What a dashboard's finding says of its number, as internal/sources/data writes it: where it stands, and where it
// stood before.
var (
	stands = regexp.MustCompile(`(?:was|stood at) (\$?[\d.,]*\d(?: (?:million|billion|trillion))?k?)`)
	stood  = regexp.MustCompile(`(A week|30 days) before: (\$?[\d.,]*\d(?: (?:million|billion|trillion))?k?)`)
)

// began is how much of a move a number may have made and still stand where it started.
const began = .1

// movedIn is the move the story s tells where a dashboard's number is all it has, and false for any other.
func movedIn(b store.Brief, s store.Story) (m lens.Moved, ok bool) {
	for _, id := range s.Items {
		i := slices.IndexFunc(b.Items, func(it store.Item) bool { return it.ID == id })
		if i < 0 {
			continue
		}
		if b.Items[i].Kind != "finding" {
			return m, false
		}
		if !ok {
			m, ok = moveOf(b.Items[i])
		}
	}
	return m, ok
}

// moveOf is the move a finding tells, and false for one that says none that can be told.
func moveOf(it store.Item) (lens.Moved, bool) {
	now, then := stands.FindStringSubmatch(it.Text), stood.FindAllStringSubmatch(it.Text, -1)
	if it.Series == nil || it.Series.Step > 0 || it.About == "" || now == nil || len(then) == 0 {
		return lens.Moved{}, false
	}
	// The move its title tells is the one told, and that of the week where the title says none.
	was := then[0]
	if i := slices.IndexFunc(then, func(x []string) bool { return strings.Contains(it.Title, strings.ToLower(x[1])) }); i >= 0 {
		was = then[i]
	}
	days := 7
	if was[1] != "A week" {
		days = 30
	}
	v := it.Series.Values
	last := len(v) - 1
	if last < days {
		return lens.Moved{}, false
	}
	from, move := v[last-days], v[last]-v[last-days]
	if from <= 0 || v[last] <= 0 || move == 0 {
		return lens.Moved{}, false
	}
	m := lens.Moved{Name: it.Author, Whose: it.About, From: was[2], To: now[1], Took: strings.ToLower(was[1]), Times: v[last] / from, Days: map[string]float64{}, Text: it.ID}
	most := 0.0
	for i := last - days + 1; i <= last; i++ {
		most = max(most, (v[i]-v[i-1])*math.Copysign(1, move))
	}
	start := last - days
	for i := last - days; i <= last; i++ {
		if i > last-days {
			if x := (v[i] - v[i-1]) * math.Copysign(1, move); x > 0 {
				m.Days[it.Series.Day(i).Format(time.DateOnly)] = x / most
			}
		}
		if (v[i]-from)/move <= began {
			start = i
		}
	}
	m.Began = it.Series.Day(min(last, start+1))
	board := site(it.URL)
	m.Board = func(of string) bool {
		return of == it.ID || strings.HasPrefix(of, "data:") || board != "" && site(of) == board
	}
	return m, true
}

func site(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Host, "www.")
}
