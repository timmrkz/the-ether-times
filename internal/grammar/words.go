package grammar

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// listMark is the number some questions carry in front, "3." or "R10.", and
// factMark the app's own "(fact 23)", neither part of the question.
var (
	listMark = regexp.MustCompile(`^\s*(?:R?\d+[.)]|R\d+:?)\s+`)
	factMark = regexp.MustCompile(`(?i)\s*\((?:see )?facts? [\d, and&-]+\)`)
	plain    = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "\u00a0", " ", "—", " — ", "–", " – ")
	enders   = []string{"n't", "'s", "'re", "'ve", "'ll", "'d", "'m"}
)

// word is one word of a text. Spaced says a space stands before it.
type word struct {
	text   string
	spaced bool
}

// words cuts a text into words the way the treebank the parser learned on
// does: marks, signs of money and hyphens stand alone, 's too.
func words(s string) []word {
	s = factMark.ReplaceAllString(listMark.ReplaceAllString(plain.Replace(s), ""), "")
	var out []word
	for _, w := range strings.Fields(s) {
		for i, x := range cut(nil, w) {
			out = append(out, word{x, i == 0})
		}
	}
	return out
}

func plainWords(w []word) []string {
	out := make([]string, len(w))
	for i, x := range w {
		out[i] = x.text
	}
	return out
}

func cut(out []string, w string) []string {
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
