package stories

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sentences is text cut into its sentences, in their order, each without
// the space around it, and none of them empty. A line's end ends one too,
// see SentenceEnds, so each stands word for word on one line of text. A
// small letter after a full stop goes on with the sentence here, since this
// reads web pages too. The drafts on screen are cut by sentences in
// lib/brief.ts, where the user's own full stop ends one all the same.
func Sentences(text string) []string {
	var out []string
	from := 0
	add := func(to int) {
		if s := strings.TrimSpace(text[from:to]); s != "" {
			out = append(out, s)
		}
		from = to
	}
	for i := range text {
		if i > from && SentenceEnds(text, i, false) {
			add(i)
		}
	}
	add(len(text))
	return out
}

// SentenceEnds says a sentence of text ends right before i, or starts
// at i: after a full stop, a question or an exclamation mark that a
// space and no small letter follow, and not after a single letter or a
// short title, U.S. or Dr., after a line's end, and after a mark that
// lists, a dot in the middle or a bullet, as a page's menu has. With
// lists, a list's number standing alone before a capital ends one too,
// see listNumber, which is only asked going back to a sentence's start:
// going on, "on 26 January" would end at 26.
func SentenceEnds(text string, i int, lists bool) bool {
	r, n := utf8.DecodeLastRuneInString(text[:i])
	switch {
	case n == 0:
		return true
	case r == '\n' || r == '·' || r == '•' || r == '|':
		return true
	case !unicode.IsSpace(r):
		return false
	}
	before := strings.TrimRightFunc(text[:i], unicode.IsSpace)
	if lists && listNumber(before) {
		next := text[i:]
		if r, _ := utf8.DecodeRuneInString(next); unicode.IsUpper(r) && !month(next) {
			return true
		}
	}
	// A quote or a bracket closed after the mark ends the sentence too:
	// it ships." The next one.
	before = strings.TrimRight(before, "\"”’')]")
	mark, _ := utf8.DecodeLastRuneInString(before)
	if mark != '.' && mark != '!' && mark != '?' {
		return false
	}
	if next, _ := utf8.DecodeRuneInString(text[i:]); unicode.IsLower(next) {
		return false
	}
	if mark == '.' {
		word := before[:len(before)-1]
		word = word[strings.LastIndexFunc(word, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' })+1:]
		letters := []rune(strings.ReplaceAll(word, ".", ""))
		if (len(letters) == 1 && unicode.IsLetter(letters[0])) || slices.Contains(titles, strings.ToLower(word)) {
			return false
		}
	}
	return true
}

// listNumber says before ends in a list's number standing alone, 2, 3.
// or 4), as a numbered list folded into one line shows it: "December 2
// Six crypto services" is item 2 of a list, not a date.
func listNumber(before string) bool {
	trimmed := strings.TrimRight(before, ".)")
	start := strings.LastIndexFunc(trimmed, func(r rune) bool { return !unicode.IsDigit(r) })
	n := len(trimmed) - start - 1
	return n >= 1 && n <= 2 && (start < 0 || unicode.IsSpace(rune(trimmed[start])))
}

// month says s starts with the name of a month, as a day's number
// stands before it: 26 January.
func month(s string) bool {
	for _, m := range []string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"} {
		if strings.HasPrefix(s, m) {
			return true
		}
	}
	return false
}

// titles are the short words a full stop follows inside a sentence, the
// months too, Dec. 26, and those news of crypto and of Congress is full of, Mt. Gox,
// Sen. Warren, H.R. 1919 and J.P. Morgan.
var titles = []string{"mr", "mrs", "ms", "dr", "st", "jr", "sr", "inc", "ltd", "co", "corp", "vs", "no", "approx", "e.g", "i.e", "etc", "u.s", "u.k",
	"mt", "sen", "rep", "gov", "pte", "h.r", "j.p",
	"jan", "feb", "mar", "apr", "jun", "jul", "aug", "sep", "sept", "oct", "nov", "dec"}
