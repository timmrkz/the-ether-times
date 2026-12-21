package stories

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The house's own words, from Settings: Tim corrected "on-chain" to
// "onchain" in draft after draft, "never split on-chain, its onchain",
// 19 December 2026, and wrote L2s where the drafts wrote layer 2s. The
// model is told the list, see houseSaid, and Go writes every draft's
// headline and blurb with it, see houseWords.apply, so no draft needs
// the correction again. Words inside quotes are a source's and stay.

// houseWord is a word as the house writes it, and the pattern of how a
// draft may write it otherwise: the word split by a hyphen or a space
// anywhere, in any case, or one of the other ways its line names, and
// an s after it for more than one.
type houseWord struct {
	word    string
	others  []string
	pattern *regexp.Regexp
	// own is the word alone split anywhere, which an s after a space
	// makes another word: on chains are not onchains.
	own *regexp.Regexp
}

// houseWords is every word of the house, in the order of its lines.
type houseWords []houseWord

// houseWordMost is the longest a word of the house, or another way of
// writing it, may be, in letters, and houseWordsMost how many lines are
// read: a list, not a page.
const (
	houseWordMost  = 40
	houseWordsMost = 100
)

// parseHouseWords reads the house words of Settings, one a line: the
// word alone, or the word and after a colon the other ways it is
// written, separated by commas. A line too long or empty is left out.
// A byte that is no letter is dropped first: read as a pattern it is
// the replacement character, which matches every broken byte of a text.
func parseHouseWords(text string) houseWords {
	text = strings.ToValidUTF8(text, "")
	var out houseWords
	for line := range strings.Lines(text) {
		if len(out) == houseWordsMost {
			break
		}
		// A list typed with bullets is read without them.
		line = strings.TrimLeft(strings.TrimSpace(line), "-*•· ")
		word, rest, _ := strings.Cut(line, ":")
		word = strings.TrimSpace(word)
		if loose(word) == "" || utf8.RuneCountInString(word) > houseWordMost {
			continue
		}
		alts := []string{loose(word)}
		var others []string
		for o := range strings.SplitSeq(rest, ",") {
			// Another way that is only a hyphen or a space would match
			// at every word's edge and write the word between them all.
			if o = strings.TrimSpace(o); loose(o) != "" && utf8.RuneCountInString(o) <= houseWordMost {
				others = append(others, o)
				alts = append(alts, loose(o))
			}
		}
		out = append(out, houseWord{word: word, others: others, pattern: regexp.MustCompile(`(?i)\b(?:` + strings.Join(alts, "|") + `)(s?)\b`),
			own: regexp.MustCompile(`(?i)^` + loose(word) + `$`)})
	}
	return out
}

// loose is the pattern of w written with a hyphen or a space, or none,
// between any two of its letters, its own hyphens and spaces too.
func loose(w string) string {
	var parts []string
	for _, r := range w {
		if r == '-' || unicode.IsSpace(r) {
			continue
		}
		parts = append(parts, regexp.QuoteMeta(string(r)))
	}
	return strings.Join(parts, `[-\s]?`)
}

// apply is s with every word of the house written its way, outside
// quotes: a capital it started with is kept, On-chain at the start of a
// sentence is Onchain, and so is an s after it. A word that goes on
// with a hyphen is another word, chain-specific, and so is one split by
// a space with an s, on chains, which are left. A before a word read
// with a vowel's sound is an, an L2.
func (h houseWords) apply(s string) string {
	if len(h) == 0 {
		return s
	}
	var b strings.Builder
	quoted := false
	start := 0
	flush := func(end int) {
		part := s[start:end]
		if !quoted {
			for _, w := range h {
				part = w.replace(part)
			}
		}
		b.WriteString(part)
		start = end
	}
	for i, r := range s {
		switch r {
		case '"', '“', '”':
			flush(i)
			quoted = r == '“' || (r == '"' && !quoted)
		}
	}
	flush(len(s))
	return b.String()
}

// replace is part with w written the house's way wherever it stands.
func (w houseWord) replace(part string) string {
	var b strings.Builder
	last := 0
	for _, m := range w.pattern.FindAllStringSubmatchIndex(part, -1) {
		found, plural := part[m[0]:m[1]], m[3] > m[2]
		if strings.HasPrefix(part[m[1]:], "-") || (plural && strings.ContainsFunc(found, unicode.IsSpace) && w.own.MatchString(part[m[0]:m[2]])) {
			continue
		}
		before := part[last:m[0]]
		if vowel(w.word) {
			before = an(before)
		}
		b.WriteString(before)
		b.WriteString(w.written(found, part[m[2]:m[3]]))
		last = m[1]
	}
	b.WriteString(part[last:])
	return b.String()
}

// written is the word as the house writes it in place of found, with
// found's capital and its s.
func (w houseWord) written(found, s string) string {
	out := w.word + strings.ToLower(s)
	first, _ := utf8.DecodeRuneInString(found)
	if unicode.IsUpper(first) {
		r, n := utf8.DecodeRuneInString(out)
		out = string(unicode.ToUpper(r)) + out[n:]
	}
	return out
}

// vowel says a word is read starting with a vowel's sound: it starts
// with a vowel, or it is letters said one by one, L2 or NFT, whose first
// is said starting with one, el or en.
func vowel(word string) bool {
	r, n := utf8.DecodeRuneInString(word)
	if strings.ContainsRune("aeiouAEIOU", r) {
		return true
	}
	next, _ := utf8.DecodeRuneInString(word[n:])
	return strings.ContainsRune("FHLMNRSX", r) && (unicode.IsDigit(next) || unicode.IsUpper(next))
}

// an is before with an a standing right before the house word made an.
func an(before string) string {
	switch {
	case before == "a " || strings.HasSuffix(before, " a "):
		return before[:len(before)-2] + "an "
	case before == "A " || strings.HasSuffix(before, " A "):
		return before[:len(before)-2] + "An "
	}
	return before
}

// houseSaid is what the house style says of the house words, so the
// model writes them so in the first place: "Write onchain, offchain,
// L2 for layer 2, layer-2". None for no words.
func houseSaid(h houseWords) string {
	if len(h) == 0 {
		return ""
	}
	var said []string
	for _, w := range h {
		s := w.word
		if len(w.others) > 0 {
			s += " for " + strings.Join(w.others, " or ")
		}
		said = append(said, s)
	}
	return "Write these words the house's way: " + strings.Join(said, ", ") + "."
}
