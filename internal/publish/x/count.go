package x

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Most is the most a post may weigh, as X counts, for every account,
// and Long for an account that pays for long posts, X Premium's, as the
// guides read on 19 December 2026 give it, since docs.x.com could not be
// read from where this was written.
const (
	Most = 280
	Long = 25_000
)

// linkWeight is what X counts a link as, whatever its length.
const linkWeight = 23

// light are the code points X counts as one, the ranges of
// twitter-text's config/v3.json, read on 18 December 2026. Every other
// code point counts as two, the three dots … among them.
var light = [][2]rune{{0, 4351}, {8192, 8205}, {8208, 8223}, {8242, 8247}}

// linkLike is a word X may take for a link: an address with a scheme, or
// a name with a dot and letters after it, ethereum.org or 例え.jp, in
// any script. It takes more
// than X does, Node.js too, which only counts such a word as longer than
// X would.
var linkLike = regexp.MustCompile(`(?i)(?:https?://)?(?:[\p{L}\p{N}](?:[\p{L}\p{N}-]*[\p{L}\p{N}])?\.)+\p{L}{2,}(?:[/?#]\S*)?`)

// Count is the weight of text as X counts it, or more, never less: a
// code point one or two by its range, and a word X may take for a link
// at least 23. X counts after putting the text in its composed form,
// which only ever takes code points away, so counting the text as it is
// never comes out under X's count.
func Count(text string) int {
	n, at := 0, 0
	for _, m := range linkLike.FindAllStringIndex(text, -1) {
		n += weigh(text[at:m[0]]) + max(linkWeight, weigh(text[m[0]:m[1]]))
		at = m[1]
	}
	return n + weigh(text[at:])
}

// weigh is the weight of text, with no link in it.
func weigh(text string) int {
	n := 0
	for _, r := range text {
		n += 2
		for _, l := range light {
			if r >= l[0] && r <= l[1] {
				n--
				break
			}
		}
	}
	return n
}

// cashtag is a ticker X makes a link of, $ETH: a $ with a letter right
// after it and no letter, digit or $ before it, so neither $12 million
// nor US$ is one. It takes more than X may, a $ after a slash or before
// a long name, which only leaves such a word without its $.
var cashtag = regexp.MustCompile(`(?:^|[^\p{L}\p{N}_$])(\$)[A-Za-z]`)

// oneCashtag is text with its first cashtag, and every later one written
// without its $, the same ticker again too: X refuses a post with more
// than one, as it answered a brief's thread on 21 December 2026.
func oneCashtag(text string) string {
	all := cashtag.FindAllStringSubmatchIndex(text, -1)
	if len(all) < 2 {
		return text
	}
	var b strings.Builder
	at := 0
	for _, m := range all[1:] {
		b.WriteString(text[at:m[2]])
		at = m[3]
	}
	return b.String() + text[at:]
}

// ellipsis ends a post that was cut.
const ellipsis = "…"

// Fit is text as one post of at most most: whole when it fits, or else
// cut at the last whole word that fits and ended in three dots, as the
// user chose on 17 December 2026, the email keeping the story whole. A
// word too long to fit alone is cut where it runs over.
func Fit(text string, most int) string {
	if Count(text) <= most {
		return text
	}
	for end := len(text); end > 0; {
		cut := strings.LastIndexFunc(text[:end], unicode.IsSpace)
		if cut <= 0 {
			break
		}
		end = cut
		head := strings.TrimRightFunc(text[:end], func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(",;:.-–—", r) })
		if head != "" && Count(head+ellipsis) <= most {
			return head + ellipsis
		}
	}
	// No whole word fits: as many letters as do.
	end := 0
	for i, r := range text {
		if Count(text[:i+utf8.RuneLen(r)]+ellipsis) > most {
			break
		}
		end = i + utf8.RuneLen(r)
	}
	return text[:end] + ellipsis
}
