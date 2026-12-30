package store

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Given is one small fact the app was given whole, so nobody has to read it out of
// words: whose it is, what is said of it, and what that is, "Ink" has "Kraken" as who
// runs it and "$1.28 million" as its fees, with the days it is so. A sentence only
// holds these side by side, and whoever writes the next one can join them another
// way: "In the 30 days before: $1.28 million, 11th" was BlackRock BUIDL's and was told
// as Invesco USTB's, report of 29 December 2026. So what the app reads itself, off a
// dashboard or a list, keeps its parts beside the words made of them, on the item, see
// Item.Given, and on every fact taken from it, see Fact.Given.
//
// It is the same small fact the grammar finds in a page's sentence, see
// grammar.Known, only that its places are certain.
//
// Every part is what the app was given or worked out. One it is not sure of is
// left empty, and no guess of a model goes in here.
type Given struct {
	// Of is whose it is, as the dashboard names it, "Invesco USTB", and What what is
	// said of it, "fees paid on Ethereum in RWA" or "what it is".
	Of   string `json:"of,omitempty"`
	What string `json:"what,omitempty"`
	// Is is what that is, a name, a thing or an amount, as the words beside it write it.
	Is string `json:"is"`
	// To is the last day it is about, and Days how many days up to that one it
	// adds up, 0 for what was so that day and for the mean of a week,
	// which is told of a day rightly. To is zero where nobody told the day.
	To   time.Time `json:"to,omitzero"`
	Days int       `json:"days,omitempty"`
	// As is how it was worked out where it is no reading of those days, "the mean of
	// 7 days" or "a usual day of the four weeks before", empty for a reading. Two of
	// one thing are never held against each other where it differs.
	As string `json:"as,omitempty"`
}

// When is the days it is of, in words: "in the 30 days to 28 December
// 2026", or "on 28 December 2026".
func (n Given) When() string {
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

// GivenIn is those of given that text writes.
func GivenIn(text string, given []Given) []Given {
	var out []Given
	for _, n := range given {
		if n.in(text) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// in says text writes what it is, and not as a part of something longer: $1.28
// million is not in "$11.28 million", 21.3 not in "21.35", nor Base in "Coinbase".
func (n Given) in(text string) bool {
	digit := func(r rune) bool { return '0' <= r && r <= '9' }
	// Two that make one word side by side.
	joined := func(a, b rune) bool {
		return digit(a) && digit(b) || unicode.IsLetter(a) && unicode.IsLetter(b)
	}
	for rest, before := text, ' '; n.Is != ""; {
		i := strings.Index(rest, n.Is)
		if i < 0 {
			return false
		}
		if i > 0 {
			before, _ = utf8.DecodeLastRuneInString(rest[:i])
		}
		after := rest[i+len(n.Is):]
		next, size := utf8.DecodeRuneInString(after)
		first, _ := utf8.DecodeRuneInString(n.Is)
		last, _ := utf8.DecodeLastRuneInString(n.Is)
		point := digit(last) && (next == '.' || next == ',') && len(after) > size && digit(rune(after[size]))
		if !joined(last, next) && !point && !joined(before, first) && (!digit(first) || before != '.' && before != ',') {
			return true
		}
		before, rest = last, after
	}
	return false
}
