package grammar

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Alike is what two places say of each other, whatever fills them: a name, a thing, an
// amount or a day. Same is how likely both are one, and Other how likely they are two,
// each from 0 to 1. What is left of 1 can't be told, and that is never a no: "the
// exchange" beside Kraken, or dollars beside ether.
type Alike struct {
	Same, Other float64
	// Wider is 1 where the first tells less of it than the second, "December" beside
	// "13 December", "6 million" beside "6,109,405", Hylo beside Hylo Protocol, -1 where
	// the second tells less, and 0 where neither does.
	Wider int
	// Told is how likely the second says all that the first does. "USDC" is told by
	// "604,095 USDC", and "604,095 USDC" isn't by "USDC", though both may be one: how
	// much is news. So is whose and which: of "Tron Inc. shares" the word "shares" tells
	// as much as it weighs beside the others. Of "Hylo Protocol" the word "Hylo" tells
	// nearly all, where the caller knows that "protocol" is said of many.
	Told float64
}

// Rare is how much a word tells one thing from another, more for one that few texts
// have. The caller knows the texts. Nil counts each alike.
type Rare func(word string) float64

func (r Rare) of(word string) float64 {
	if r == nil {
		return 1
	}
	return r(word)
}

// SamePlace is what a and b say of each other. It is the one way two places of facts
// are held against each other, those of a question too. It says nothing of who does
// what to whom, which is the parts', and of the act, which is SameAct's.
func SamePlace(a, b Place, rare Rare) Alike {
	if a.Back || b.Back {
		return Alike{}
	}
	x, y := a.said(), b.said()
	out := x.alike(y, rare)
	out.Told = out.Same
	if out.Wider < 0 {
		if x.day != nil || x.much.ok {
			out.Told *= 1 - mostly
		}
		if len(x.words) > 0 && len(y.words) > 0 {
			both, all, _ := rare.shared(x.words, y.words)
			out.Told = min(out.Told, both/all)
		}
	}
	return out
}

// alike is SamePlace of two places read, but for what is told.
func (x saidIn) alike(y saidIn, rare Rare) Alike {
	switch {
	case x.day != nil && y.day != nil:
		return x.day.alike(y.day)
	case x.day != nil || y.day != nil:
		return Alike{Other: surely}
	case x.much.ok && y.much.ok:
		return x.much.alike(y.much)
	case x.much.ok && len(x.words) == 0 || y.much.ok && len(y.words) == 0:
		return Alike{}
	}
	out := sameWords(x.words, y.words, rare)
	// Of two of one thing one says how much. They may be one, "the USDC" it lost.
	if x.much.ok != y.much.ok && out.Same > 0 {
		out.Same, out.Wider = out.Same*mostly, 1
		if x.much.ok {
			out.Wider = -1
		}
	}
	return out
}

// How sure two places are one or two, where the words leave little to doubt and where
// they leave some.
const (
	surely = 0.95
	mostly = 0.8
	maybe  = 0.5
)

// saidIn is what fills a place, read.
type saidIn struct {
	words []Word
	much  measure
	day   date
}

func (p Place) said() saidIn {
	out := saidIn{much: measured(p)}
	if p.When {
		out.day = dated(slices.Concat(p.Amount, p.Words))
		return out
	}
	for _, w := range p.Words {
		if spelledAs(w.Text) != "" && !is(strings.ToLower(w.Text), "the", "a", "an", "of", "and", "its", "their") {
			out.words = append(out.words, w)
		}
	}
	return out
}

// spelledAs is a word as it is held against another: its letters and digits alone, small
// and without accents.
func spelledAs(w string) string {
	var out strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(w)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// sameWords holds the words of two things against each other.
func sameWords(a, b []Word, rare Rare) Alike {
	if len(a) == 0 || len(b) == 0 {
		return Alike{}
	}
	join := func(ws []Word) string {
		var s strings.Builder
		for _, w := range ws {
			s.WriteString(spelledAs(w.Text))
		}
		return s.String()
	}
	switch x, y := join(a), join(b); {
	case x == y || stem(x) == stem(y):
		return Alike{Same: 1}
	case initials(a, b) || initials(b, a):
		return Alike{Same: surely}
	}
	bothA, allA, nameA := rare.shared(a, b)
	bothB, allB, nameB := rare.shared(b, a)
	shareA, shareB := bothA/allA, bothB/allB
	switch {
	case bothA == 0 && nameA >= maybe && nameB >= maybe:
		return Alike{Other: mostly} // it may still be another name of it
	case bothA == 0:
		return Alike{Other: maybe}
	case shareA == 1:
		return Alike{Same: maybe + shareB/2*surely, Other: (1 - shareB) / 4, Wider: 1}
	case shareB == 1:
		return Alike{Same: maybe + shareA/2*surely, Other: (1 - shareA) / 4, Wider: -1}
	}
	// Each has what the other lacks, the vote on the fee and the vote on the budget. That
	// is likelier two than one, however much they share.
	share := min(shareA, shareB)
	return Alike{Same: share * share / 2, Other: max(maybe, (1-share)*mostly)}
}

// shared is how much the words that other has too weigh, of all that ws weigh, a name's
// more than a plain one, and how likely the likeliest name in ws is one.
func (r Rare) shared(ws, other []Word) (both, all, name float64) {
	for _, w := range ws {
		x := spelledAs(w.Text)
		weight := r.of(x) * (1 + w.Name)
		all += weight
		name = max(name, w.Name)
		if slices.ContainsFunc(other, func(o Word) bool {
			y := spelledAs(o.Text)
			return x == y || stem(x) == stem(y)
		}) {
			both += weight
		}
	}
	return both, all, name
}

// initials says that a is b by the first letters of its words, "SEC".
func initials(a, b []Word) bool {
	if len(a) != 1 || len(b) < 2 {
		return false
	}
	short, first := spelledAs(a[0].Text), ""
	for _, w := range b {
		for _, r := range spelledAs(w.Text) {
			first += string(r)
			break
		}
	}
	return len(short) >= 2 && short == first
}

// measure is an amount read: how much, whether it is a share, and what it counts, the
// sign of its money or the word for the thing, empty where nothing says.
type measure struct {
	much      float64
	digits    int // how many it is told with, 3 of "6.11 million"
	share, ok bool
	of        string
}

// Money is what an amount is counted in where that is money, and what says a share.
var (
	moneys    = map[string]string{"$": "$", "us$": "$", "usd": "$", "dollar": "$", "dollars": "$", "€": "€", "eur": "€", "euro": "€", "euros": "€", "£": "£", "gbp": "£", "pound": "£", "pounds": "£", "¥": "¥", "yen": "¥", "jpy": "¥", "won": "₩", "₩": "₩", "krw": "₩", "yuan": "yuan"}
	shares    = []string{"%", "percent", "percentage", "pct"}
	magnitude = map[string]float64{"k": 1e3, "thousand": 1e3, "m": 1e6, "mn": 1e6, "mln": 1e6, "million": 1e6, "b": 1e9, "bn": 1e9, "bln": 1e9, "billion": 1e9, "t": 1e12, "tn": 1e12, "trn": 1e12, "trillion": 1e12, "hundred": 100, "dozen": 12}
	counts    = map[string]float64{"zero": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "half": 0.5}
)

// measured reads the amount of p.
func measured(p Place) measure {
	var out measure
	for _, w := range p.Amount {
		t := strings.ToLower(w.Text)
		if m := moneys[t]; m != "" {
			out.of = m
			continue
		}
		if slices.Contains(shares, t) {
			out.share = true
			continue
		}
		if by := magnitude[t]; by != 0 {
			if !out.ok {
				out.much, out.ok, out.digits = 1, true, 1
			}
			out.much *= by
			continue
		}
		if n, ok := counts[t]; ok && !out.ok {
			out.much, out.ok, out.digits = n, true, len(strconv.FormatFloat(n, 'f', -1, 64))
			continue
		}
		n, digits, ok := number(t)
		if ok && !out.ok {
			out.much, out.digits, out.ok = n, digits, true
		}
	}
	if out.of == "" && len(p.Words) > 0 {
		head := strings.ToLower(p.Words[min(p.Head, len(p.Words)-1)].Text)
		if out.of = moneys[head]; out.of == "" {
			out.of = stem(head)
		}
	}
	return out
}

// number reads "6,109,405", "899.35m" and "91-fold".
func number(t string) (value float64, digits int, ok bool) {
	t = strings.TrimSuffix(strings.TrimPrefix(t, "$"), "-fold")
	i := strings.LastIndexFunc(t, unicode.IsDigit) + 1
	if i == 0 {
		return 0, 0, false
	}
	by := 1.0
	if t[i:] != "" {
		if by = magnitude[t[i:]]; by == 0 {
			return 0, 0, false
		}
	}
	plain := strings.ReplaceAll(t[:i], ",", "")
	v, err := strconv.ParseFloat(plain, 64)
	if err != nil {
		return 0, 0, false
	}
	return v * by, len(strings.Trim(strings.Replace(plain, ".", "", 1), "0")), true
}

func (m measure) alike(o measure) Alike {
	if m.share != o.share || m.of != "" && o.of != "" && m.of != o.of {
		return Alike{Other: maybe} // 4,000 ETH may well be $12 million
	}
	wider := 0
	if m.digits < o.digits {
		wider = 1
	} else if m.digits > o.digits {
		wider = -1
	}
	big := max(math.Abs(m.much), math.Abs(o.much))
	switch off := math.Abs(m.much - o.much); {
	case off == 0:
		return Alike{Same: 1}
	// One told with n digits is right to half of its last.
	case off/big <= 0.55*math.Pow(10, float64(1-max(1, min(m.digits, o.digits)))) && off/big <= 0.05:
		return Alike{Same: surely, Wider: wider}
	case off/big <= 0.03:
		return Alike{Same: maybe, Wider: wider}
	}
	return Alike{Other: surely}
}

// date is what a time names, by its fields. Two that share none can't be told apart.
type date map[string]int

// The fields of a time.
const (
	aYear, aMonth, aDay, aWeekday, aPart = "year", "month", "day", "weekday", "part of the year"
)

var (
	months   = []string{"jan", "feb", "mar", "apr", "may", "jun", "jul", "aug", "sep", "oct", "nov", "dec"}
	weekdays = []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
)

func dated(words []Word) date {
	out := date{}
	for _, w := range words {
		t := strings.ToLower(strings.Trim(w.Text, ".,"))
		n, err := strconv.Atoi(strings.TrimRight(t, "sthndr"))
		switch {
		case year(t):
			out[aYear], _ = strconv.Atoi(t)
		case err == nil && n >= 1 && n <= 31:
			out[aDay] = n
		case len(t) == 2 && (t[0] == 'q' || t[0] == 'h') && t[1] >= '1' && t[1] <= '4':
			out[aPart] = int(t[0])*10 + int(t[1])
		case len(t) >= 3 && when(t):
			if i := slices.Index(months, t[:3]); i >= 0 && t != "month" && t != "decade" {
				out[aMonth] = i + 1
			} else if i := slices.Index(weekdays, t[:3]); i >= 0 {
				out[aWeekday] = i + 1
			}
		}
	}
	return out
}

func (d date) alike(o date) Alike {
	shared, more, less := 0, 0, 0
	for k, v := range d {
		if w, ok := o[k]; !ok {
			more++
		} else if shared++; v != w {
			return Alike{Other: surely}
		}
	}
	less = len(o) - shared
	switch {
	case shared == 0:
		return Alike{}
	case more == 0 && less == 0:
		return Alike{Same: 1}
	case more == 0:
		return Alike{Same: mostly, Wider: 1}
	case less == 0:
		return Alike{Same: mostly, Wider: -1}
	}
	return Alike{Same: maybe}
}
