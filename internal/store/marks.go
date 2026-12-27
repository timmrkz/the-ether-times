package store

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MarkStands says mark, a number or a sentence of Draft's Unstated, stands in
// text as itself: 4 % is not in 14 % or 2.4 %, and $5 is not in $5 billion. It
// is the one rule for whether a mark is still there, in the fact check, on the
// cards and in what is counted, and the card draws by the same one, unstatedAt
// in frontend/src/lib/unstated.ts. Looked for by its letters alone, the $5 the
// model wrote as "$5$ billion" stayed red after the fact check had put $5
// billion there, which the sources state.
func MarkStands(text, mark string) bool {
	if mark == "" {
		return false
	}
	for at := 0; ; {
		i := strings.Index(text[at:], mark)
		if i < 0 {
			return false
		}
		start, end := at+i, at+i+len(mark)
		if !goesOnBefore(text[:start]) && !goesOnAfter(text[end:], mark) {
			return true
		}
		at = end
	}
}

// unitNext is a unit after a number, which makes it another number. The units
// are those of the numbers the app reads, amountPattern in internal/stories. It
// reads one after a hyphen only as a sum of money's, so the 50 of a made-up
// "50-million sale" is marked as 50 and stands there.
var unitNext = regexp.MustCompile(`(?i)^[\s\x{a0}\x{202f}]?(?:%|(?:percent|per cent|k|thousand|m|mn|mln|million|b|bn|bln|billion|t|tn|trn|trillion)\b)`)

// goesOnBefore says text, what stands before a mark, runs on into it: a letter
// or a digit at its end, or a digit and a point or a comma.
func goesOnBefore(text string) bool {
	r, n := utf8.DecodeLastRuneInString(text)
	return unicode.IsLetter(r) || unicode.IsNumber(r) || (r == '.' || r == ',') && digitAt(text, len(text)-n-1)
}

// goesOnAfter says mark runs on into text, what stands after it: as before it,
// or with the unit of the number it ends in.
func goesOnAfter(text, mark string) bool {
	r, n := utf8.DecodeRuneInString(text)
	if unicode.IsLetter(r) || unicode.IsNumber(r) || (r == '.' || r == ',') && digitAt(text, n) {
		return true
	}
	if strings.HasPrefix(mark, "$") {
		text = strings.TrimPrefix(text, "-")
	}
	return digitAt(mark, len(mark)-1) && unitNext.MatchString(text)
}

// digitAt says the byte of text at i is a digit.
func digitAt(text string, i int) bool {
	return i >= 0 && i < len(text) && '0' <= text[i] && text[i] <= '9'
}
