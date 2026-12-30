package store

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Number is one number taken apart: whose it is, what is counted, how much, and
// over which days. A sentence only holds these side by side, and whoever writes
// the next one can join them another way: "In the 30 days before: $1.28 million,
// 11th" was BlackRock BUIDL's and was told as Invesco USTB's, report of 29
// December 2026. So a number the app read off a dashboard itself keeps its parts
// beside the words made of them, on the item, see Item.Numbers, and on every
// fact taken from it, see Fact.Numbers. Of is a name nobody has to find in a
// sentence, and two readings of one thing meet by their parts, see
// stories.Agree.
//
// Every part is what the app was given or worked out. One it is not sure of is
// left empty, and no guess of a model goes in here.
type Number struct {
	// Of is whose it is, as the dashboard names it, "Invesco USTB", and What what
	// is counted, "fees paid on Ethereum in RWA".
	Of   string `json:"of,omitempty"`
	What string `json:"what,omitempty"`
	// Much is how much, as the words beside it write it.
	Much string `json:"much"`
	// To is the last day it is about, and Days how many days up to that one it
	// adds up, 0 for a number as it stood that day and for the mean of a week,
	// which is told of a day rightly. To is zero where nobody told the day.
	To   time.Time `json:"to,omitzero"`
	Days int       `json:"days,omitempty"`
}

// When is the days the number is of, in words: "in the 30 days to 28 December
// 2026", or "on 28 December 2026".
func (n Number) When() string {
	if n.To.IsZero() {
		if n.Days > 1 {
			return fmt.Sprintf("in the last %d days", n.Days)
		}
		return ""
	}
	day := n.To.Format("2 January 2006")
	if n.Days > 1 {
		return fmt.Sprintf("in the %d days to %s", n.Days, day)
	}
	return "on " + day
}

// Words is the whole of it in a line.
func (n Number) Words() string {
	var of []string
	for _, w := range []string{n.Of, n.What} {
		// A chart's own name says whose it is: "Weekly transactions on Ink".
		if w != "" && (w == n.What || !strings.Contains(n.What, w)) {
			of = append(of, w)
		}
	}
	return strings.TrimSpace(strings.TrimPrefix(strings.Join(of, ", ")+": ", ": ") + n.Much + " " + n.When())
}

// NumbersIn is those of numbers that text writes.
func NumbersIn(text string, numbers []Number) []Number {
	var out []Number
	for _, n := range numbers {
		if n.in(text) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// in says text writes the number, and not as a part of a longer one: $1.28
// million is not in "$11.28 million", nor 21.3 in "21.35".
func (n Number) in(text string) bool {
	digit := func(r rune) bool { return '0' <= r && r <= '9' }
	for rest, before := text, ' '; n.Much != ""; {
		i := strings.Index(rest, n.Much)
		if i < 0 {
			return false
		}
		if i > 0 {
			before, _ = utf8.DecodeLastRuneInString(rest[:i])
		}
		after := rest[i+len(n.Much):]
		next, size := utf8.DecodeRuneInString(after)
		point := (next == '.' || next == ',') && len(after) > size && digit(rune(after[size]))
		first, _ := utf8.DecodeRuneInString(n.Much)
		if !digit(next) && !point && (!digit(first) || !digit(before) && before != '.' && before != ',') {
			return true
		}
		before, _ = utf8.DecodeLastRuneInString(n.Much)
		rest = after
	}
	return false
}
