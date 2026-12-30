package sources

import (
	"bytes"
	"html"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/text/unicode/norm"
)

// MaxText is the most of an item's text that is kept, in runes. A blurb
// is a sentence or two, and the model reads 70 tokens a story, so a whole
// article is never needed, and keeping less of what people wrote is
// kinder to them.
const MaxText = 2000

// MaxTitle is the most of an item's title that is kept, in runes.
const MaxTitle = 300

// Plain is a piece of plain text, a post or a cast, as one line of words:
// its entities read, every run of space made one space, invalid UTF-8 and
// control characters dropped, bold letters made plain, see unstyled, and
// cut to most runes. A < in it is a <, never the start of a tag.
//
// What it gives is text, not markup: it is escaped wherever it becomes
// HTML, by Svelte on a screen and by the brief's template in an email.
func Plain(s string, most int) string {
	var w words
	w.most = most
	w.put(html.UnescapeString(s))
	return w.text()
}

// PlainHTML is the text of a piece of HTML, an article or a forum post,
// as Plain gives it. Tags, comments and what is inside a script or a
// style are left out, and a tag that starts a block, a paragraph or a
// line break, parts the words on either side. It is read by a tokenizer
// made for HTML, which knows quoted attributes, comments and a < that
// starts no tag, and it stops reading once it has more than most runes.
//
// What it gives is text, not markup, see Plain.
func PlainHTML(s string, most int) string {
	var w words
	w.most = most
	z := xhtml.NewTokenizer(strings.NewReader(s))
	skip := false
	for !w.full() {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			// The end of the text, or a document broken past reading,
			// which keeps what was read before it.
			return w.text()
		case xhtml.TextToken:
			if !skip {
				w.put(string(z.Text()))
			}
		case xhtml.StartTagToken, xhtml.EndTagToken, xhtml.SelfClosingTagToken:
			name, _ := z.TagName()
			a := atom.Lookup(name)
			if a == atom.Script || a == atom.Style {
				skip = tt == xhtml.StartTagToken
			}
			if !Inline(a) {
				w.part()
			}
		}
	}
	return w.text()
}

// Inline says a sits inside a word or a sentence, so taking it out must
// not part the words around it: Fu<b>sa</b>ka is Fusaka. Every reader
// of HTML parts words by it.
func Inline(a atom.Atom) bool { return inline[a] }

var inline = map[atom.Atom]bool{
	atom.A: true, atom.Abbr: true, atom.B: true, atom.Cite: true, atom.Code: true,
	atom.Em: true, atom.I: true, atom.Kbd: true, atom.Mark: true, atom.Q: true,
	atom.S: true, atom.Small: true, atom.Span: true, atom.Strong: true,
	atom.Sub: true, atom.Sup: true, atom.Time: true, atom.U: true,
}

// words gathers text as one line, and stops taking it once it has more
// than most runes, so a long document costs no more than a short one past
// that point.
type words struct {
	out   strings.Builder
	runes int
	most  int
	space bool
}

func (w *words) full() bool { return w.runes > w.most }

// part puts a space before the next word, if there is one.
func (w *words) part() { w.space = w.runes > 0 }

func (w *words) put(text string) {
	// The two bytes each of them starts with are found far quicker.
	styled := strings.Contains(text, "\xf0\x9d") && strings.ContainsFunc(text, forFormulas)
	for _, r := range text {
		if w.full() {
			return
		}
		if styled {
			r = unstyled(r)
		}
		if r == utf8.RuneError || unicode.IsControl(r) && !unicode.IsSpace(r) {
			continue
		}
		if unicode.IsSpace(r) {
			w.part()
			continue
		}
		if w.space {
			w.out.WriteByte(' ')
			w.runes++
			w.space = false
		}
		w.out.WriteRune(r)
		w.runes++
	}
}

// forFormulas says that r is one of the letters and digits Unicode has for
// formulas, bold, italic and more. X has no bold, so people write posts
// with them, "𝟲𝟴", and no rule, search or model reads those as 68.
func forFormulas(r rune) bool { return r >= 0x1D400 && r <= 0x1D7FF }

// lettersBefore are the letters of those alphabets that Unicode had
// already and left where they were, the h of "𝑤ℎ𝑦". Alone each is a sign
// of its own, so they are only read as letters among the others.
const lettersBefore = "ℎℬℰℱℋℐℒℳℛℯℊℴℭℌℑℜℨℂℍℕℙℚℝℤ"

// unstyled is r of a text with such letters as the plain one it shows.
func unstyled(r rune) rune {
	if !forFormulas(r) && !strings.ContainsRune(lettersBefore, r) {
		return r
	}
	plain, _ := utf8.DecodeRuneInString(norm.NFKC.String(string(r)))
	return plain
}

// text is what was gathered, cut to most runes with an ellipsis where it
// was cut. Nothing is given for most under 1.
func (w *words) text() string {
	s := w.out.String()
	if w.most < 1 {
		return ""
	}
	if w.runes <= w.most {
		return s
	}
	runes := []rune(s)
	return strings.TrimRightFunc(string(runes[:w.most-1]), unicode.IsSpace) + "…"
}

// What Markdown marks, as PlainMarkdown leaves it out.
var (
	mdImage = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	mdLink  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdRef   = regexp.MustCompile(`^\[[^\]]+\]:\s`)
	mdLead  = regexp.MustCompile(`^(?:#{1,6}\s+|>\s*|[-*+]\s+(?:\[[ xX]\]\s+)?|[0-9]{1,3}[.)]\s+)+`)
	mdMarks = strings.NewReplacer("**", "", "__", "", "`", "", "|", " ")
)

// PlainMarkdown is the text of a piece of Markdown, a README or an EIP,
// as Plain gives it: its words without the marks around them. Images
// and the badges made of them, code blocks, link definitions and rules
// are left out, a link keeps its words, and the HTML a README often
// starts with is read as PlainHTML reads it. It stops reading once it
// has far more than most runes.
//
// What it gives is text, not markup, see Plain.
func PlainMarkdown(s string, most int) string {
	var b strings.Builder
	fence := ""
	for line := range strings.Lines(s) {
		if b.Len() > most*16 {
			break
		}
		t := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = t[:3]
			continue
		}
		if mdRef.MatchString(t) {
			continue
		}
		t = mdImage.ReplaceAllString(t, "")
		t = mdLink.ReplaceAllString(t, "$1")
		t = mdMarks.Replace(mdLead.ReplaceAllString(t, ""))
		if strings.Trim(t, "-=*_: ") == "" {
			continue
		}
		b.WriteString(t)
		b.WriteByte('\n')
	}
	return PlainHTML(b.String(), most)
}

// TitleOf is the title an HTML page gives itself in its head, as plain
// text of at most most runes, "" for none.
func TitleOf(page []byte, most int) string {
	z := xhtml.NewTokenizer(bytes.NewReader(page))
	for {
		switch z.Next() {
		case xhtml.ErrorToken:
			return ""
		case xhtml.StartTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "body":
				return ""
			case "title":
				if z.Next() != xhtml.TextToken {
					return ""
				}
				return Plain(string(z.Text()), most)
			}
		}
	}
}
