package grammar

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// listMark is the number some questions carry in front, "3." or "R10.", and
// factMark the app's own "(fact 23)", neither part of the question.
var (
	listMark = regexp.MustCompile(`^\s*(?:R?\d+[.)]|R\d+:?)\s+`)
	factMark = regexp.MustCompile(`(?i)\s*\((?:see )?facts? [\d, and&-]+\)`)
	plain    = map[rune]string{'’': "'", '‘': "'", '“': `"`, '”': `"`, '\u00a0': " ", '—': " — ", '–': " – ", '*': ""}
	enders   = []string{"n't", "'s", "'re", "'ve", "'ll", "'d", "'m"}
)

// word is one word of a text. Spaced says a space stands before it, and from and
// to are the bytes of the text it stands at.
type word struct {
	text     string
	spaced   bool
	from, to int
}

// words cuts a text into words the way the treebank the parser learned on
// does: marks, signs of money and hyphens stand alone, 's too.
func words(s string) []word { return whole(pieces(s, plainly)) }

// pieces is s as its words, each mark still one of its own, once plain made it plain.
func pieces(s string, plain func(string) (string, []int)) []word {
	line, at := plain(s)
	var out []word
	joined := false
	for i := 0; ; {
		gap := strings.IndexFunc(line[i:], func(r rune) bool { return !unicode.IsSpace(r) })
		if gap < 0 {
			return out
		}
		i += gap
		joined = joined && gap == 0
		n := strings.IndexFunc(line[i:], unicode.IsSpace)
		if n < 0 {
			n = len(line) - i
		}
		// What stood on both sides of a mark taken out is no one word.
		full := n
		for j := i + 1; j < i+full; j++ {
			if _, wide := utf8.DecodeRuneInString(s[at[j-1]:]); at[j] > at[j-1]+wide {
				n = j - i
				break
			}
		}
		for k, x := range cut(nil, line[i:i+n]) {
			last := at[i+len(x)-1]
			_, wide := utf8.DecodeRuneInString(s[last:])
			out = append(out, word{x, k == 0 && !joined, at[i], last + wide})
			i += len(x)
		}
		joined = n < full
	}
}

// whole puts marks back to the words they are part of: the stop of "Dec. 26" and of
// "Inc. said", since a number or a small letter starts no sentence, and the sign of a
// token, "$ETH", which is no money.
func whole(w []word) []word {
	out := w[:0]
	for i, x := range w {
		last := len(out) - 1
		letter := strings.ContainsFunc(x.text[:1], unicode.IsLetter)
		if last >= 0 && letter && !x.spaced && out[last].text == "$" && out[last].to == x.from {
			x.from, x.spaced = out[last].from, out[last].spaced
			out[last] = x
			continue
		}
		if x.text == "." && last >= 0 && !x.spaced && out[last].to == x.from && len(out[last].text) < 7 && i+1 < len(w) && w[i+1].spaced &&
			strings.ContainsFunc(out[last].text[:1], unicode.IsLetter) && strings.ContainsFunc(w[i+1].text[:1], func(r rune) bool { return unicode.IsDigit(r) || unicode.IsLower(r) }) {
			out[last].to = x.to
			if is(out[last].text, "no") && unicode.IsDigit(rune(w[i+1].text[0])) {
				out[last].text += "." // "Law No. 42" denies nothing
			}
			continue
		}
		out = append(out, x)
	}
	return out
}

// plainly is s with one form of each mark and without what is no part of it, see
// listMark, and the byte of s each of its own comes from.
func plainly(s string) (line string, at []int) {
	line, at = evenly(s)
	for _, mark := range []*regexp.Regexp{listMark, factMark} {
		for _, m := range slices.Backward(mark.FindAllStringIndex(line, -1)) {
			from, to := m[0], m[1]
			line, at = line[:from]+line[to:], slices.Delete(at, from, to)
		}
	}
	return line, at
}

// evenly is s with one form of each mark, with nothing taken out of it but the stars that make
// a word bold.
func evenly(s string) (line string, at []int) {
	var b strings.Builder
	for i, r := range s {
		x, ok := plain[r]
		if !ok {
			x = string(r)
		}
		b.WriteString(x)
		for range len(x) {
			at = append(at, i)
		}
	}
	return b.String(), at
}

// Words is a sentence as its words in order, with all of it there and every mark a word of its
// own: the sign of "$ETH", the stop of "Dec." and the number a list gives it, which the
// parser joins to a word or passes over. What the parser says of a word it says of the bytes
// it stands at, so that is found here too.
func Words(sentence string) []string { return plainWords(pieces(sentence, evenly)) }

func plainWords(w []word) []string {
	out := make([]string, len(w))
	for i, x := range w {
		out[i] = x.text
	}
	return out
}

func cut(out []string, w string) []string {
	if at := strings.Index(w, "http"); at > 0 && strings.Contains(w[at:], "://") {
		return append(cut(out, w[:at]), w[at:]) // "on 2 May.https://"
	}
	if strings.Contains(w, "://") {
		return append(out, w)
	}
	for w != "" {
		r, n := utf8.DecodeRuneInString(w)
		more := len(w) > n
		digit := more && w[n] >= '0' && w[n] <= '9'
		if unicode.IsLetter(r) || unicode.IsDigit(r) || (more && (r == '@' || r == '#')) || (digit && strings.ContainsRune(".~+-", r)) {
			break
		}
		out = append(out, w[:n])
		w = w[n:]
	}
	var tail []string
	for w != "" {
		r, n := utf8.DecodeLastRuneInString(w)
		if unicode.IsLetter(r) || unicode.IsDigit(r) || (r == '.' && strings.Count(w, ".") > 1 && len(w) < 7 && w[0] >= 'A') || (r == '+' && len(w) > 1 && unicode.IsDigit(rune(w[len(w)-2]))) {
			break
		}
		tail = append(tail, w[len(w)-n:])
		w = w[:len(w)-n]
	}
	if w != "" {
		out = middle(out, w)
	}
	for i := len(tail) - 1; i >= 0; i-- {
		out = append(out, tail[i])
	}
	return out
}

// middle cuts a word without marks around it: 1.5M, 24/7 and EIP-7702 stay
// whole, other hyphens and slashes stand alone.
func middle(out []string, w string) []string {
	l := strings.ToLower(w)
	for _, e := range enders {
		if strings.HasSuffix(l, e) && len(w) > len(e) && len(l) == len(w) {
			return append(middle(out, w[:len(w)-len(e)]), w[len(w)-len(e):])
		}
	}
	if l == "cannot" {
		return append(out, w[:3], w[3:])
	}
	if name(w) {
		return append(out, w)
	}
	from := 0
	digit := func(b byte) bool { return b >= '0' && b <= '9' }
	for i := 1; i < len(w)-1; i++ {
		if (w[i] == '-' || w[i] == '/') && i > from && (!digit(w[i-1]) || !digit(w[i+1])) {
			out = append(out, w[from:i], w[i:i+1])
			from = i + 1
		}
	}
	return append(out, w[from:])
}

// name says a word with a hyphen is one name, like EIP-7702 or ERC-20.
func name(w string) bool {
	i := strings.IndexByte(w, '-')
	return i > 0 && w[:i] == strings.ToUpper(w[:i]) && strings.IndexFunc(w[i:], unicode.IsDigit) >= 0 && unicode.IsLetter(rune(w[0]))
}

// stem is a word without its end, so "closed" and "closes" are one.
func stem(w string) string {
	w = strings.ToLower(w)
	for _, end := range []string{"ies", "ied", "ing", "ed", "es", "s", "ion", "e", "y"} {
		if len(w) > len(end)+2 && strings.HasSuffix(w, end) {
			return strings.TrimSuffix(w, end)
		}
	}
	return w
}

// year says a word can be one of ours, 1900 to 2099.
func year(w string) bool {
	return len(w) == 4 && (w[:2] == "19" || w[:2] == "20") && strings.Trim(w, "0123456789") == ""
}

// when says a word tells a day or a time.
func when(w string) bool {
	switch strings.ToLower(w) {
	case "january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december",
		"jan", "feb", "mar", "apr", "jun", "jul", "aug", "sep", "sept", "oct", "nov", "dec",
		"monday", "tuesday", "wednesday", "thursday", "friday", "saturday", "sunday", "today", "yesterday", "tomorrow",
		"day", "week", "month", "quarter", "year", "decade", "century":
		return true
	}
	return year(w)
}
