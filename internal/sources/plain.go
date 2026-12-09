package sources

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxText is the most of an item's text that is kept, in runes. A blurb
// is a sentence or two, and the model reads 70 tokens a story, so a whole
// article is never needed, and keeping less of what people wrote is
// kinder to them.
const MaxText = 2000

// MaxTitle is the most of an item's title that is kept, in runes.
const MaxTitle = 300

// Plain is the text of a piece of HTML, or of plain text, as one line of
// words: tags taken out, with what is inside a script or a style, the
// entities read, every run of space made one space, invalid UTF-8
// dropped, and cut to most runes. It never gives markup back, so what a
// source wrote can never become a tag on a page of the app.
func Plain(s string, most int) string {
	var out strings.Builder
	space := false
	put := func(text string) {
		for _, r := range html.UnescapeString(text) {
			if r == utf8.RuneError || unicode.IsControl(r) && !unicode.IsSpace(r) {
				continue
			}
			if unicode.IsSpace(r) {
				space = out.Len() > 0
				continue
			}
			if space {
				out.WriteByte(' ')
				space = false
			}
			out.WriteRune(r)
		}
	}
	for s != "" {
		open := strings.IndexByte(s, '<')
		if open < 0 {
			put(s)
			break
		}
		put(s[:open])
		s = s[open:]
		end := strings.IndexByte(s, '>')
		if end < 0 {
			// A tag that never closes is not text either.
			break
		}
		tag := strings.ToLower(s[1:end])
		s = s[end+1:]
		// A tag parts words, as a line break or a paragraph does.
		space = out.Len() > 0
		for _, skip := range []string{"script", "style"} {
			if strings.HasPrefix(tag, skip) && (len(tag) == len(skip) || !isNameByte(tag[len(skip)])) {
				if close := strings.Index(strings.ToLower(s), "</"+skip); close >= 0 {
					s = s[close:]
				} else {
					s = ""
				}
			}
		}
	}
	return cut(out.String(), most)
}

func isNameByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-'
}

// cut gives s up to most runes, with an ellipsis where it was cut.
func cut(s string, most int) string {
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	runes := []rune(s)
	return strings.TrimRightFunc(string(runes[:most-1]), unicode.IsSpace) + "…"
}
