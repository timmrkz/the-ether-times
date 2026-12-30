package data

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	"ethertimes/internal/store"
)

// Told is what research reads of the series of the finding it, worked out here and
// never by the model, as every number of a data story is: where the
// number stands on its last day, how far it moved over a week, a month
// and a year, its highest and lowest of the year, and when it last stood
// where it stands. Research notes its facts from these sentences, word
// for word, as from any page. Empty for a series too short to say
// anything of. A number that adds up a week is said to be of the 7 days to its
// day, as the finding's own is, see Finding.text, and its numbers come apart too.
func Told(it store.Item) (string, []store.Number) {
	if it.Series == nil {
		return "", nil
	}
	name, s := it.Author, *it.Series
	last := len(s.Values) - 1
	if last < week {
		return "", nil
	}
	v := s.Values[last]
	on := func(i int) string { return s.Day(i).Format("2 January 2006") }
	own := parts{it.Numbers}
	days, whose := own.days(), cmp.Or(it.About, own.whose())
	var p parts
	// stood is the number of the day i as it is written, and when its days.
	stood := func(i int) string { return p.of(whose, name).on(amount(s.Values[i], s.Unit), s.Day(i), days) }
	when := func(i int) string { return store.Number{To: s.Day(i), Days: days}.When() }
	var w strings.Builder
	fmt.Fprintf(&w, "%s, %s stood at %s.\n", upper(when(last)), name, stood(last))
	for _, back := range []struct {
		days int
		name string
	}{{week, "a week"}, {30, "30 days"}, {year, "a year"}} {
		if last < back.days {
			continue
		}
		then := s.Values[last-back.days]
		if then == 0 {
			continue
		}
		change := (v - then) / math.Abs(then)
		if math.Abs(change) < 0.005 {
			fmt.Fprintf(&w, "That is about where it stood %s before, %s, at %s.\n", back.name, when(last-back.days), stood(last-back.days))
			continue
		}
		way := "higher"
		if change < 0 {
			way = "lower"
		}
		fmt.Fprintf(&w, "That is %.0f %% %s than %s before, %s, when it stood at %s.\n",
			math.Abs(change)*100, way, back.name, when(last-back.days), stood(last-back.days))
	}
	from := max(0, last-year)
	hi, lo := from, from
	for i := from; i <= last; i++ {
		if s.Values[i] > s.Values[hi] {
			hi = i
		}
		if s.Values[i] < s.Values[lo] {
			lo = i
		}
	}
	span := "Over the year to " + on(last)
	if last-from < year {
		span = "Since " + on(from)
	}
	fmt.Fprintf(&w, "%s, its highest was %s, %s, and its lowest %s, %s.\n",
		span, stood(hi), when(hi), stood(lo), when(lo))
	// When it last stood this low, or this high: the newest day before the
	// last week on the other side of v, by how it moved over the week.
	fell := v < s.Values[last-week]
	for i := last - week; i >= 0; i-- {
		if (fell && s.Values[i] <= v) || (!fell && s.Values[i] >= v) {
			fmt.Fprintf(&w, "It last stood this %s %s.\n", map[bool]string{true: "low", false: "high"}[fell], when(i))
			return w.String(), p.numbers
		}
	}
	fmt.Fprintf(&w, "It has not stood this %s since %s, as far back as these numbers go.\n", map[bool]string{true: "low", false: "high"}[fell], on(0))
	return w.String(), p.numbers
}
