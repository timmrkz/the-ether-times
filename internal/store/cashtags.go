package store

import (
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

func letter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }
