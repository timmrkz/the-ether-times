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

	"ethertimes/engine/runes"
)

// MaxText is the most of an item's text that stands in its brief, in runes,
// for grouping, the judge and the drafts to read: brief.json is read and written
// whole at every act, and the model reads 70 tokens a story. All of it is kept
// beside the brief, see MaxUncut.
const MaxText = 2000

// MaxUncut is the most of a text that is kept as its source gave it, in runes, in
// store.TextsFile. It cuts nothing a source gives: an answer over MaxAnswer bytes
// is refused whole, and no text has more letters than its answer has bytes. Only
// a PDF, or a search with several texts in one answer, could reach it, at some
// 1,500 pages.
const MaxUncut = MaxAnswer

// MaxTitle is the most of an item's title that is kept, in runes.
const MaxTitle = 300

// Plain is a piece of plain text, a post or a cast, as one line of words:
// its entities read, every run of space made one space, invalid UTF-8 and
// control characters dropped, bold letters made plain, see runes.Styled, and
// cut to most runes. A < in it is a <, never the start of a tag.
//
// What it gives is text, not markup: it is escaped wherever it becomes
// HTML, by Svelte on a screen and by the brief's template in an email.
func Plain(s string, most int) string {
	w := words{most: most}
	w.put(html.UnescapeString(s))
	return w.text()
}

// Lines is the text of an item, a post or a cast, as Plain gives it, but in
// the lines it was written in: a heading, an entry of a list and a paragraph end
// where their writer ended them. Empty lines are left out. On one line a heading
// ran into the sentence after it, and the small facts made of the two were
// false, issue 784. What reads it on one line asks store.Item.Flat.
func Lines(s string, most int) string {
	w := words{most: most, lines: true}
	for l := range strings.Lines(html.UnescapeString(s)) {
		if w.full() {
			break
		}
		w.put(l)
		w.end()
	}
	return w.text()
}

// Raw is raw, the HTML or the Markdown text was made of, or nothing where it is
// those words already.
func Raw(raw, text string) string {
	raw = strings.TrimSpace(raw)
	if raw == text {
		return ""
	}
	return raw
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
	w := words{most: most}
	w.html(s)
	return w.text()
}

// LinesHTML is the text of a piece of HTML as PlainHTML gives it, but in the
// lines a page shows it in, see Lines: a paragraph, a heading, an entry of a
// list and a row of a table end one. Where only the HTML itself goes to a new
// line there is a space, in a piece of code too.
func LinesHTML(s string, most int) string {
	w := words{most: most, lines: true}
	w.html(s)
	return w.text()
}

func (w *words) html(s string) {
	z := xhtml.NewTokenizer(strings.NewReader(s))
	skip := false
	for !w.full() {
		tt := z.Next()
		switch tt {
		case xhtml.ErrorToken:
			// The end of the text, or a document broken past reading,
			// which keeps what was read before it.
			return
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
			switch {
			case EndsLine(a):
				w.end()
			case !Inline(a):
				w.part()
			}
		}
	}
}

// EndsLine says a page shows a on a line of its own. What parts words and is no
// such element, a picture, a button or a cell of a table, can stand in the middle
// of a sentence.
func EndsLine(a atom.Atom) bool { return endsLine[a] }

var endsLine = map[atom.Atom]bool{
	atom.Address: true, atom.Article: true, atom.Aside: true, atom.Blockquote: true,
	atom.Br: true, atom.Caption: true, atom.Dd: true, atom.Details: true, atom.Div: true,
	atom.Dl: true, atom.Dt: true, atom.Figcaption: true, atom.Figure: true,
	atom.Footer: true, atom.Form: true, atom.H1: true, atom.H2: true, atom.H3: true,
	atom.H4: true, atom.H5: true, atom.H6: true, atom.Header: true, atom.Hr: true,
	atom.Li: true, atom.Main: true, atom.Nav: true, atom.Ol: true, atom.P: true,
	atom.Pre: true, atom.Section: true, atom.Summary: true, atom.Table: true,
	atom.Tr: true, atom.Ul: true,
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

// words gathers text as one line, or with lines in the lines it has, and stops
// taking it once it has more than most runes, so a long document costs no more
// than a short one past that point. Both ways give the same words: the end of a
// line stands where the one line has a space.
type words struct {
	out   strings.Builder
	runes int
	most  int
	lines bool
	// gap is what stands before the next word, a space or the end of a line,
	// 0 for nothing.
	gap byte
}

func (w *words) full() bool { return w.runes > w.most }

// part puts a space before the next word, if there is one.
func (w *words) part() {
	if w.runes > 0 && w.gap == 0 {
		w.gap = ' '
	}
}

// end puts the next word on a line of its own where the lines are kept, and
// else a space before it.
func (w *words) end() {
	w.part()
	if w.lines && w.gap != 0 {
		w.gap = '\n'
	}
}

func (w *words) put(text string) {
	styled := runes.Styled(text)
	for _, r := range text {
		if w.full() {
			return
		}
		if styled {
			r = runes.Unstyle(r)
		}
		if r == utf8.RuneError || unicode.IsControl(r) && !unicode.IsSpace(r) {
			continue
		}
		if unicode.IsSpace(r) {
			w.part()
			continue
		}
		if w.gap != 0 {
			w.out.WriteByte(w.gap)
			w.runes++
			w.gap = 0
		}
		w.out.WriteRune(r)
		w.runes++
	}
}

// text is what was gathered, see Cut.
func (w *words) text() string { return Cut(w.out.String(), w.most) }

// Cut is text that is plain already, as Lines and the others here give it, cut to
// most runes with an ellipsis where it was cut. Nothing is given for most under 1.
// It is what they give for most themselves, so a text is read once, whole, and
// its start taken from it.
func Cut(text string, most int) string {
	if most < 1 {
		return ""
	}
	n, end := 0, 0
	for i := range text {
		if n == most-1 {
			end = i
		}
		if n++; n > most {
			return strings.TrimRightFunc(text[:end], unicode.IsSpace) + "…"
		}
	}
	return text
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
	return PlainHTML(unmarked(s, most, ""), most)
}

// LinesMarkdown is the text of a piece of Markdown as PlainMarkdown gives it, but
// in its lines, see Lines: a heading, an entry of a list and a paragraph end one. A
// paragraph written over several lines is one.
func LinesMarkdown(s string, most int) string {
	return LinesHTML(unmarked(s, most, "<br>"), most)
}

// unmarked is s without its marks, with end where one of its lines ends for a
// reader.
func unmarked(s string, most int, end string) string {
	var b strings.Builder
	fence, heading := "", false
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
			b.WriteString(end)
			continue
		}
		if heading || mdLead.MatchString(strings.TrimSpace(line)) {
			b.WriteString(end)
		}
		heading = strings.HasPrefix(strings.TrimSpace(line), "#")
		b.WriteString(t)
		b.WriteByte('\n')
	}
	return b.String()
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
