package store

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// CashtagsAPost is how many cashtags X takes in one post: it refused the
// last post of the brief of 21 December 2026 for a second one, "Posts are
// limited to a maximum of one cashtag". A story is one post there, its
// headline and its blurb.
const CashtagsAPost = 1

// Cashtags is where every cashtag of text stands, $ETH, which X makes a
// link of: a $ with a letter right after it, and the letters and digits
// that follow, after no letter, digit, _ or $, so neither $12 million nor
// US$ is one. It takes more than X may, a long name or a $ after a slash,
// since one too many said here costs a look and one missed costs a post
// refused. The same one again counts again. lib/tags.ts reads the same,
// held to it by testdata/tag-tokens.json.
func Cashtags(text string) [][2]int {
	var out [][2]int
	for i := 0; i < len(text); {
		at := strings.IndexByte(text[i:], '$')
		if at < 0 {
			break
		}
		i += at
		if n := CashtagAt(text, i); n > 0 {
			out = append(out, [2]int{i, i + n})
			i += n
		} else {
			i++
		}
	}
	return out
}

// CashtagAt is the length of the cashtag that starts at i in text, 0 for
// none.
func CashtagAt(text string, i int) int {
	if text[i] != '$' || i+1 >= len(text) || !letter(text[i+1]) {
		return 0
	}
	if r, size := utf8.DecodeLastRuneInString(text[:i]); size > 0 && (unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '$') {
		return 0
	}
	end := i + 2
	for end < len(text) && (letter(text[end]) || '0' <= text[end] && text[end] <= '9') {
		end++
	}
	return end - i
}

// Marked is text, a rewording of his, with the $ and the @ of his
// cashtags and tags put back: each he has that text has not is put where
// its name first stands in text, the ticker, the handle, or the name of
// the tag of ts. One whose name text no longer holds is left out, since
// nothing says where it goes. A draft tags one account, its first, see
// Tags.First, so only that one is put back.
func Marked(his, text string, ts Tags) string {
	for _, had := range Cashtags(his) {
		c := his[had[0]:had[1]]
		if slices.ContainsFunc(Cashtags(text), func(has [2]int) bool { return strings.EqualFold(text[has[0]:has[1]], c) }) {
			continue
		}
		if at := wordAt(text, c[1:]); at >= 0 {
			text = text[:at] + c + text[at+len(c)-1:]
		}
	}
	first, ok := ts.First(his)
	if _, has := ts.First(text); !ok || has {
		return text
	}
	token := his[first.Start:first.End]
	// By its name first: a handle may be an everyday word, like base.
	names := []string{token[1:]}
	if t, ok := ts.tagOf(token[1:]); ok {
		names = []string{t.Name, token[1:]}
	}
	for _, name := range names {
		if at := wordAt(text, name); at >= 0 {
			return text[:at] + token + text[at+len(name):]
		}
	}
	return text
}

// wordAt is where word first stands in text as a word of its own, in
// its own case, with no $ or @ before it and no slash, which is an
// address, -1 for nowhere.
func wordAt(text, word string) int {
	for from := 0; word != ""; {
		i := strings.Index(text[from:], word)
		if i < 0 {
			break
		}
		at := from + i
		before, _ := utf8.DecodeLastRuneInString(text[:at])
		after, _ := utf8.DecodeRuneInString(text[at+len(word):])
		if !partOfWord(before) && before != '$' && before != '@' && before != '/' && !partOfWord(after) {
			return at
		}
		from = at + len(word)
	}
	return -1
}

func partOfWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' }

func letter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }
