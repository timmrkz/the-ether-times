package research

import (
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// general are words a name may be made of that say nothing of which news
// a page is about: nearly every page research reads holds one. A story
// whose names are all general has no subject, and takes every page.
var general = func() map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(`
		ethereum eth ether bitcoin btc crypto defi web3 ai us usd eu uk l1 l2 l2s tvl dao nft nfts stablecoin stablecoins
		token tokens bridge protocol network chain layer finance foundation labs builder wallet exchange market mainnet
		january february march april may june july august september october november december
		jan feb mar apr jun jul aug sep sept oct nov dec utc
		monday tuesday wednesday thursday friday saturday sunday today day week month daily weekly monthly fully value
		the this that and for with from now new why`) {
		out[w] = true
	}
	return out
}()

// subject is what a story is about, as names a text can be looked
// through for: names are its own, see namesOf, and beside the others its
// items write often, see besideOf.
type subject struct {
	names, beside []string
}

// subjectOf is the subject of a story from its headline and its items'
// text, finding for one told from a dashboard's numbers. It is worked
// out in Go, so it costs the model nothing.
func subjectOf(headline, text string, finding bool) subject {
	own := namesOf(headline, text, finding)
	return subject{names: own, beside: besideOf(own, text)}
}

// none says the headline names nothing, so what the story is about is
// not known and any text may be about it.
func (s subject) none() bool { return len(s.names) == 0 }

// in says text names what the story is about: one of its names, or two
// of those beside them.
func (s subject) in(text string) bool {
	if slices.ContainsFunc(s.names, func(term string) bool { return mentions(text, term) }) {
		return true
	}
	beside := 0
	for _, term := range s.beside {
		if mentions(text, term) {
			beside++
		}
	}
	return beside > 1
}

// mentions says text names term, or one of what term names many of: a
// headline's "Tokenized Stocks" is one stock on a page.
func mentions(text, term string) bool {
	return names(text, term) || names(text, strings.TrimSuffix(term, "s"))
}

// namesOf is the names a story is about: those its headline holds
// that its items' text writes as a name, together where the headline
// writes them together, Tornado Cash, and each alone but for the general
// ones. A name too many only lets a page through, one missed loses a
// page, so what is in doubt is a name. nil for a headline with none.
func namesOf(headline, text string, finding bool) []string {
	named := properNames(text + "\n" + headline)
	fields := strings.Fields(headline)
	// The first word has its capital either way: it is a name when the
	// items never write it small, but a guess, so never the only one.
	guess := ""
	if i := slices.IndexFunc(fields, func(w string) bool { return bareWord(w) != "" }); i >= 0 {
		first := bareWord(fields[i])
		if r, _ := utf8.DecodeRuneInString(first); unicode.IsUpper(r) && !small(text)[strings.ToLower(first)] {
			if !named[first] {
				guess = first
			}
			named[first] = true
		}
	}
	var out, run []string
	add := func(term string) {
		// Words all general are no name together either.
		if !slices.Contains(out, term) && slices.ContainsFunc(strings.Fields(term), func(w string) bool { return !general[strings.ToLower(w)] }) {
			out = append(out, term)
		}
	}
	end := func() {
		if len(run) > 1 {
			add(strings.Join(run, " "))
		}
		for _, w := range run {
			if utf8.RuneCountInString(w) >= shortest {
				add(w)
			}
		}
		run = nil
	}
	opening := ""
	for _, w := range fields {
		bare := bareWord(w)
		if named[bare] {
			run = append(run, bare)
		} else {
			end()
			if len(out) == 0 {
				opening += " " + bare
			}
		}
		// A comma or a full stop after a name ends it.
		if !strings.HasSuffix(w, bare) {
			end()
		}
	}
	end()
	if len(out) == 1 && out[0] == guess {
		return nil
	}
	// What a finding counts, weekly transactions, is counted of every
	// chain, so it is no topic.
	if len(out) > 0 && !finding {
		out = append(out, topics(opening, text)...)
	}
	return out
}

// shortest is the letters a name has at least to stand alone, and often
// how many times the items write a name for it to stand beside the
// story's own, see besideOf.
const (
	shortest = 3
	often    = 3
)

// besideOf are the other names the items' text writes at least often
// times and never small, the coin of a story whose headline only says a
// coin lost its peg. One of them alone says little, since pages about
// other news name the same exchange or judge, so a page has to name two.
func besideOf(own []string, text string) []string {
	low := small(text)
	count := map[string]int{}
	for _, w := range strings.Fields(text) {
		count[bareWord(w)]++
	}
	var out []string
	for _, w := range slices.Sorted(maps.Keys(properNames(text))) {
		l := strings.ToLower(w)
		known := func(term string) bool { return names(term, w) }
		if count[w] < often || utf8.RuneCountInString(w) < shortest || general[l] || low[l] || slices.ContainsFunc(own, known) || slices.ContainsFunc(out, known) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// small are the words text writes in small letters.
func small(text string) map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsFuncSeq(text, notLetter) {
		if w == strings.ToLower(w) {
			out[w] = true
		}
	}
	return out
}

// topics are the pairs of plain words side by side in the opening of a
// headline, before its first name, that its items say at least twice,
// tokenized stocks: such a story is about those, whatever it names later.
func topics(opening, text string) []string {
	low := strings.ToLower(text)
	var out []string
	last := ""
	for _, w := range strings.Fields(strings.ToLower(opening)) {
		if utf8.RuneCountInString(w) < 4 || strings.ContainsFunc(w, notLetter) {
			last = ""
			continue
		}
		if pair := last + " " + w; last != "" && strings.Count(low, pair) > 1 {
			out = append(out, pair)
		}
		last = w
	}
	return out
}

func notLetter(r rune) bool { return !unicode.IsLetter(r) }

// bareWord is w without the marks around it and the 's after it.
func bareWord(w string) string {
	w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, s := range []string{"'s", "\u2019s"} {
		w = strings.TrimSuffix(w, s)
	}
	// SEC-tracked is of the SEC.
	if name, rest, ok := strings.Cut(w, "-"); ok && rest != "" && unicode.IsLower([]rune(rest)[0]) && utf8.RuneCountInString(name) > 1 && strings.ToUpper(name) == name && !strings.ContainsFunc(name, notLetter) {
		return name
	}
	return w
}

// properNames are the words text writes as a name: in capitals inside a
// sentence, or with a capital after its first letter, bopAMM. The first
// word of a sentence is none by its capital, and nor is any word of a
// line that writes most of its words so, a headline in title case or a
// post in capitals.
func properNames(text string) map[string]bool {
	out := map[string]bool{}
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		up, letters := 0, 0
		for _, w := range fields {
			if r, _ := utf8.DecodeRuneInString(bareWord(w)); unicode.IsLetter(r) {
				letters++
				if unicode.IsUpper(r) {
					up++
				}
			}
		}
		if letters > 3 && up*10 > letters*6 {
			continue
		}
		first := true
		for _, w := range fields {
			bare := bareWord(w)
			r, n := utf8.DecodeRuneInString(bare)
			switch {
			case bare == "":
			case unicode.IsDigit(r):
			case !first && unicode.IsUpper(r):
				out[bare] = true
			case strings.ContainsFunc(bare[n:], unicode.IsUpper) && strings.ContainsFunc(bare, unicode.IsLower):
				out[bare] = true
			}
			if bare != "" {
				first = strings.ContainsAny(w[len(w)-1:], ".!?:")
			}
		}
	}
	return out
}
