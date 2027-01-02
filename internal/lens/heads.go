package lens

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/grammar"
)

// openers are words a sentence opens with and a name hardly ever has in its middle.
var openers = map[string]bool{"The": true, "A": true, "An": true, "This": true, "These": true, "In": true, "On": true, "It": true, "Its": true, "As": true, "For": true, "At": true, "But": true, "While": true, "When": true, "If": true}

// heads is the headings that stand before the first sentence under them on many pages, "The short version", learned
// from how lines open: they end small, what follows is always large, and the start of a sentence at times.
func heads(texts []string) map[string]bool {
	type next struct{ all, large, opens int }
	counts := map[string]*next{}
	for _, text := range texts {
		words := strings.Fields(text)
		for n := 1; n <= 4 && n < len(words); n++ {
			id := strings.Join(words[:n], " ")
			c := counts[id]
			if c == nil {
				c = &next{}
				counts[id] = c
			}
			c.all++
			if large(words[n]) {
				c.large++
			}
			if openers[words[n]] {
				c.opens++
			}
		}
	}
	out := map[string]bool{}
	for id, c := range counts {
		last := id[strings.LastIndexByte(id, ' ')+1:]
		if c.all >= 4 && c.opens > 0 && 20*c.large >= 19*c.all && !ends(id) && !large(last) {
			out[id] = true
		}
	}
	return out
}

// large says a word opens with a capital or a number.
func large(word string) bool {
	r, _ := utf8.DecodeRuneInString(strings.TrimLeft(word, "$€£\"“‘'(~"))
	return unicode.IsUpper(r) || unicode.IsDigit(r)
}

// ends says text ends in a mark.
func ends(text string) bool {
	r, _ := utf8.DecodeLastRuneInString(text)
	return unicode.IsPunct(r) && r != '%'
}

// headless is text without a heading that stands before its sentence with no mark between them, as a page that was
// read as one run of words has it.
func headless(text string, known map[string]bool) string {
	words := strings.Fields(text)
	cut := 0
	for n := min(4, len(words)-3); n > 0; n-- {
		if known[strings.Join(words[:n], " ")] {
			cut = n
			break
		}
	}
	// "ARBITRUM FREEZES FUNDS The council" shouts first.
	loud := cut
	for loud < len(words) && strings.ToUpper(words[loud]) == words[loud] {
		loud++
	}
	if loud-cut >= 4 && loud < len(words)-3 && large(words[loud]) {
		cut = loud
	}
	for i := cut + 1; i < len(words)-3 && i < cut+6; i++ {
		// "Arbitrum deficit: A separate shortfall" has its heading before the colon, and "He said: The" has none.
		if strings.HasSuffix(words[i-1], ":") && large(words[i]) && !strings.Contains(" said: says: wrote: ", " "+words[i-1]+" ") {
			cut = i
			break
		}
	}
	for i := min(cut+14, len(words)-3); i > cut+1; i-- {
		if openers[words[i]] && !large(words[i+1]) && !ends(words[i-1]) {
			cut = i
			break
		}
	}
	return strings.Join(words[cut:], " ")
}

// pastColon is what stands behind the colon of a line, where that is a whole sentence and what stands before it only says what
// it is about, "Road to Porto, day 8: Zenbank swapped its keys". Before a name alone it stays as it is, "Zenbank: they
// must go" is what Zenbank says.
func pastColon(text string) string {
	about, rest, ok := strings.Cut(text, ": ")
	if rest = strings.TrimSpace(rest); !ok || len(strings.Fields(about)) < 3 || len(strings.Fields(rest)) < 4 || strings.ContainsAny(about, "\"“”") || strings.Contains(rest, ": ") {
		return text
	}
	whole := func(words []grammar.Hung) bool {
		at := slices.IndexFunc(words, func(w grammar.Hung) bool { return w.On < 0 })
		return at >= 0 && (words[at].Kind == "VERB" || words[at].Kind == "AUX") && slices.ContainsFunc(words, func(w grammar.Hung) bool { return w.On == at && strings.HasPrefix(w.As, "nsubj") })
	}
	if whole(grammar.Hang(about)) || !whole(grammar.Hang(rest)) {
		return text
	}
	return rest
}
