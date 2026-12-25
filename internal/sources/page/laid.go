package page

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The most a table may ask of the reader. A cell that spans a hundred
// columns stands over all there are, and one longer than cellMost is a page
// laid out in a table, which is read as text.
const (
	spanMost = 40
	cellMost = 200
)

// laid is the text parse gives of doc, but in lines: each paragraph,
// heading, entry of a list and row of a table one of its own. In Linked.Text
// all of them run together, so of ETHBEAT's table of activity research read
// "188.53+41.4% 603.98 on 21 Aug 2026 847.46 M+5.23% 1.00 3 Base Chain",
// RISE's numbers beside Base's name, issue 600.
// An entry and a row start with their marks, see store.Linked.Laid.
//
// Which number belongs to which name is only taken from how the page is
// built, never from what stands next to what: a row whose cells do not match
// the heads is read as text. desc is the page's description, which comes
// first, as in Linked.Text.
func laid(doc []byte, desc string) string {
	root, err := xhtml.Parse(bytes.NewReader(doc))
	if err != nil {
		return ""
	}
	var body *xhtml.Node
	var articles, mains []*xhtml.Node
	for n := range root.Descendants() {
		switch {
		case n.Type != xhtml.ElementNode:
		case n.DataAtom == atom.Body && body == nil:
			body = n
		case n.DataAtom == atom.Article && !within(n, atom.Article):
			articles = append(articles, n)
		case n.DataAtom == atom.Main && !within(n, atom.Main):
			mains = append(mains, n)
		}
	}
	read := func(parts []*xhtml.Node) []string {
		w := layout{}
		for _, n := range parts {
			w.element(n)
			w.end()
		}
		return w.lines
	}
	var lines []string
	for _, part := range [][]*xhtml.Node{articles, mains} {
		if lines = read(part); letters(lines) >= enough {
			break
		}
		lines = nil
	}
	if lines == nil && body != nil {
		lines = read([]*xhtml.Node{body})
	}
	if desc != "" && !strings.HasPrefix(strings.Join(lines, " "), strings.TrimSuffix(desc, "…")) {
		lines = slices.Insert(lines, 0, desc)
	}
	return fitting(lines)
}

func within(n *xhtml.Node, a atom.Atom) bool {
	for p := range n.Ancestors() {
		if p.DataAtom == a {
			return true
		}
	}
	return false
}

func letters(lines []string) int {
	n := 0
	for _, l := range lines {
		n += utf8.RuneCountInString(l)
	}
	return n
}

// fitting is as many of lines as MaxText holds. A line of the page's text
// that goes over is cut, and an entry or a row is left out whole: "$338.92"
// of "$338.92m" is another number.
func fitting(lines []string) string {
	var b strings.Builder
	left := MaxText
	for _, l := range lines {
		n := utf8.RuneCountInString(l)
		if n > left {
			if unmarked(l) == l {
				b.WriteString(sources.Plain(l, left))
			}
			break
		}
		b.WriteString(l + "\n")
		left -= n + 1
	}
	return strings.TrimSpace(b.String())
}

// layout gathers the lines of a page.
type layout struct {
	lines []string
	runes int
	at    strings.Builder
	// edge says an inline element began or ended since the last text.
	edge bool
	// over are the headings that stand over what is read now, the closest
	// last, and shown the one the lines say stands over them.
	over  []head
	shown string
}

// head is a heading and the element it is the heading of, see scopeOf.
type head struct {
	text  string
	scope *xhtml.Node
}

func (w *layout) full() bool { return w.runes > MaxText }

// end ends the line being gathered. What the page itself starts with a mark
// loses it, so only what the reader laid out has one.
func (w *layout) end() {
	s := sources.Plain(w.at.String(), MaxText+1)
	w.at.Reset()
	w.edge = false
	for {
		cut := unmarked(s)
		if cut == s {
			break
		}
		s = strings.TrimSpace(cut)
	}
	w.add(s)
}

// add adds a line, but for one with no word and no number in it.
func (w *layout) add(line string) {
	if says(line) && !w.full() {
		w.lines = append(w.lines, line)
		w.runes += utf8.RuneCountInString(line) + 1
	}
}

// under says what stands over the next entry or row, where the last heading
// among the lines is not it.
func (w *layout) under() {
	text := ""
	if len(w.over) > 0 {
		text = w.over[len(w.over)-1].text
	}
	if text == w.shown || w.full() {
		return
	}
	w.shown = text
	w.lines = append(w.lines, strings.TrimSpace(store.HeadMark+text))
	w.runes += utf8.RuneCountInString(text) + 3
}

// entry adds an entry of a list, or a number with its name.
func (w *layout) entry(text string) {
	w.under()
	w.add(store.EntryMark + text)
}

// headed adds the heading n is.
func (w *layout) headed(n *xhtml.Node, text string) {
	w.heads(n, text)
	w.under()
}

// heads has text, what n says, stand over what comes after it.
func (w *layout) heads(n *xhtml.Node, text string) {
	scope := scopeOf(n)
	if last := len(w.over) - 1; last >= 0 && w.over[last].scope == scope {
		w.over = w.over[:last]
	}
	w.over = append(w.over, head{text, scope})
}

// scopeOf is what n is the heading of: the closest element around it that
// says more than n does. A heading in a card stands over that card, and not
// over the table under the card.
func scopeOf(n *xhtml.Node) *xhtml.Node {
	for p := n.Parent; p != nil; n, p = p, p.Parent {
		for c := range p.ChildNodes() {
			if c != n && saysMore(c) {
				return p
			}
		}
	}
	return nil
}

func saysMore(n *xhtml.Node) bool {
	if n.Type == xhtml.TextNode {
		return says(n.Data)
	}
	if n.Type != xhtml.ElementNode || hidden(n) {
		return false
	}
	for c := range n.ChildNodes() {
		if saysMore(c) {
			return true
		}
	}
	return false
}

// says is whether s holds a letter or a digit.
func says(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// row adds a row, a dash in each cell that says nothing.
func (w *layout) row(mark string, cells []string) {
	said := slices.Clone(cells)
	for i, c := range said {
		if c == "" {
			said[i] = "—"
		}
	}
	w.add(mark + strings.Join(said, store.CellMark))
}

// text adds a piece of text to the line. Two pieces a page draws apart by
// its styles alone, "Total Value Locked" and "$2.575b" in a span each, are
// parted where no word goes on: before a sign, and before a capital after a
// small letter or a number, or one that begins a word.
func (w *layout) text(s string) {
	if s == "" {
		return
	}
	if w.edge && w.at.Len() > 0 {
		last, _ := utf8.DecodeLastRuneInString(w.at.String())
		next, _ := utf8.DecodeRuneInString(s)
		_, n := utf8.DecodeRuneInString(s)
		after, _ := utf8.DecodeRuneInString(s[n:])
		ends := unicode.IsLetter(last) || unicode.IsDigit(last) || strings.ContainsRune("%)", last)
		if ends && (strings.ContainsRune("$€£+−", next) || unicode.IsUpper(next) && (!unicode.IsUpper(last) || unicode.IsLower(after))) {
			w.at.WriteByte(' ')
		}
	}
	w.edge = false
	w.at.WriteString(s)
}

func (w *layout) node(n *xhtml.Node) {
	if w.full() {
		return
	}
	switch n.Type {
	case xhtml.TextNode:
		w.text(n.Data)
	case xhtml.ElementNode:
		if hidden(n) {
			return
		}
		w.element(n)
	}
}

// hidden says n is no part of what the page says, see skipped.
func hidden(n *xhtml.Node) bool {
	return skipped[n.DataAtom] || slices.ContainsFunc(n.Attr, func(a xhtml.Attribute) bool { return a.Key == "hidden" })
}

func (w *layout) element(n *xhtml.Node) {
	children := func() {
		for c := range n.ChildNodes() {
			w.node(c)
		}
	}
	if n.DataAtom == atom.Table && !holdsPage(n) {
		w.end()
		w.table(n)
		return
	}
	if name, pair := pairOf(n); pair != "" && (!sources.Inline(n.DataAtom) || w.at.Len() == 0) {
		w.end()
		w.entry(pair)
		if n.DataAtom == atom.Summary {
			// What opens under a number is of that number: Fees (30d), and
			// under it the fees of each chain.
			w.heads(n, name)
		}
		return
	}
	if sources.Inline(n.DataAtom) {
		w.edge = true
		children()
		w.edge = true
		return
	}
	w.end()
	from := len(w.lines)
	children()
	w.end()
	if last := len(w.over) - 1; last >= 0 && w.over[last].scope == n {
		w.over = w.over[:last]
	}
	made := w.lines[from:]
	if len(made) == 0 || unmarked(made[0]) != made[0] {
		return
	}
	first := made[0]
	switch {
	case len(made) == 1 && isHeading(n):
		w.lines = w.lines[:from]
		w.headed(n, first)
	case len(made) == 1:
		// An entry that is one line says so, but for a name alone, as a
		// menu has, which says nothing, and for one with a row of numbers,
		// a table drawn as a list, which does not say what they are.
		if n.DataAtom == atom.Li && countAmounts(n) <= entryNumbers && (strings.ContainsFunc(first, unicode.IsDigit) || utf8.RuneCountInString(first) >= entryLeast) {
			w.lines = w.lines[:from]
			w.entry(first)
		}
	case len(made) > 2 && !strings.ContainsFunc(first, unicode.IsDigit) && utf8.RuneCountInString(first) <= nameMost && !slices.ContainsFunc(made[1:], func(l string) bool { return !strings.HasPrefix(l, store.EntryMark) }):
		// A line with nothing but entries under it is their heading, whatever
		// the page draws it with: Top tokens, over a list of them.
		made[0] = store.HeadMark + first
		w.shown = first
	}
}

// unmarked is l without the mark it starts with, see store.Linked.Laid.
func unmarked(l string) string {
	if l == strings.TrimSpace(store.HeadMark) {
		return ""
	}
	for _, m := range []string{store.HeadMark, store.EntryMark, store.ColumnsMark, store.RowMark} {
		if s, ok := strings.CutPrefix(l, m); ok {
			return s
		}
	}
	return l
}

// headings are the elements a page writes a heading in.
var headings = []atom.Atom{atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6, atom.Legend, atom.Summary}

// isHeading says n is one: an element made for it, or a paragraph in bold as
// a whole, as a newsletter writes them.
func isHeading(n *xhtml.Node) bool {
	if n.DataAtom != atom.P {
		return slices.Contains(headings, n.DataAtom)
	}
	bold := false
	for c := range n.ChildNodes() {
		switch {
		case c.DataAtom == atom.B || c.DataAtom == atom.Strong:
			bold = true
		case c.Type != xhtml.TextNode || strings.TrimSpace(c.Data) != "":
			return false
		}
	}
	return bold
}

// entryLeast is how long an entry of a list without a number is, in letters,
// to be told as one, and entryNumbers how many numbers may stand in elements
// of their own in it.
const (
	entryLeast   = 40
	entryNumbers = 2
)

// countAmounts is how many elements in n hold a number alone.
func countAmounts(n *xhtml.Node) int {
	count := 0
	for e := range n.Descendants() {
		if e.Type == xhtml.TextNode && amount.MatchString(strings.TrimSpace(e.Data)) {
			count++
		}
	}
	return count
}

// amount is a number as a page shows one by itself: "$2.575b", "−9.66%",
// "1.34 K", "82.4 ETH". "24h Volume" and "50 chains" are none.
var amount = regexp.MustCompile(`^[(<>~≈+\-−▲▼\s]*[$€£¥]?\s?\d[\d.,]*\s?(?:%|[KMBTkmbt]|bn|mn|[A-Z]{2,6})?\+?\)?$`)

// word is what a name has at least one of. "10m 30s" is none.
var word = regexp.MustCompile(`\pL{2}`)

// unit is what stands in an element of its own behind a number.
var unit = regexp.MustCompile(`^(?:%|[KMBTkmbt]|bn|mn|[A-Z]{2,6})$`)

// besides is what a page says beside a number of when it is or what it is
// measured against, "over 24h", "as of Dec 25, 2026", "#7 of 1,875 chains",
// or its sign in an element of its own.
var besides = regexp.MustCompile(`^(?:(?:over|from|vs\.?|in|past|last|as of) [\w ,.]{1,24}|#\d+ of [\d,]+[\w ]{0,30}|[▲▼+\-−])$`)

// ranked is the place a name has among others, before it.
var ranked = regexp.MustCompile(`^#\d+$`)

// place is the number of a part of a page or of a list, "2 Volume and flows",
// which counts nothing.
var place = regexp.MustCompile(`^\d{1,2}[.)]?$`)

// The most a name with its numbers may be: pieces of text, elements that
// hold them and letters of the name.
const (
	pairPieces = 6
	pairNodes  = 40
	nameMost   = 80
)

// pairOf is what n says when it is a name and its number or two and nothing
// more, "Past day UOPS 189.70 +21.4%", the number before the name too, "$1B+
// Cleared monthly", with the name, or empty for anything else. What n holds
// must be exactly that: a column of names beside one of numbers does not say
// which number is whose.
func pairOf(n *xhtml.Node) (name, pair string) {
	pieces, ok := piecesOf(n)
	if !ok || len(pieces) < 2 {
		return "", ""
	}
	all := strings.Join(pieces, " ")
	if ranked.MatchString(pieces[0]) {
		pieces = pieces[1:]
	}
	named := func(s string) bool {
		return word.MatchString(s) && !amount.MatchString(s) &&
			!besides.MatchString(s) && utf8.RuneCountInString(s) <= nameMost && !strings.ContainsAny(s[len(s)-1:], ".!?")
	}
	numbers := func(all []string) bool {
		return slices.ContainsFunc(all, amount.MatchString) && !slices.ContainsFunc(all, func(s string) bool {
			return !amount.MatchString(s) && !unit.MatchString(s) && !besides.MatchString(s)
		})
	}
	last := len(pieces) - 1
	switch {
	case named(pieces[0]) && numbers(pieces[1:]):
		return pieces[0], all
	case named(pieces[last]) && !unicode.IsLower([]rune(pieces[last])[0]) && !unit.MatchString(pieces[last]) && numbers(pieces[:last]) && !place.MatchString(pieces[0]):
		return pieces[last], all
	}
	return "", ""
}

// piecesOf is the text of n, a piece for each element that holds one, and
// whether that is all of it: at most pairPieces, and none of n's own beside
// them, as the words of a sentence stand beside a link in it.
func piecesOf(n *xhtml.Node) ([]string, bool) {
	var pieces []string
	nodes := 0
	var walk func(e *xhtml.Node) bool
	walk = func(e *xhtml.Node) bool {
		if nodes++; nodes > pairNodes || len(pieces) > pairPieces {
			return false
		}
		from := len(pieces)
		own := ""
		block := false
		for c := range e.ChildNodes() {
			switch {
			case c.Type == xhtml.TextNode:
				own += c.Data
			case c.Type != xhtml.ElementNode || hidden(c):
			case c.DataAtom == atom.Table || !walk(c):
				return false
			default:
				block = block || !sources.Inline(c.DataAtom)
			}
			if len(own) > nameMost*4 {
				return false
			}
		}
		switch {
		case sources.Plain(own, 1) == "":
			return true
		case len(pieces) == from:
			pieces = append(pieces, sources.Plain(own, nameMost+1))
			return true
		case e == n || block:
			return false
		}
		// Words around others, "#7 of 1,875 chains", are one piece.
		pieces = append(pieces[:from], sources.Plain(wordsOf(e), nameMost+1))
		return true
	}
	return pieces, walk(n) && len(pieces) <= pairPieces
}

// wordsOf is all the text in n.
func wordsOf(n *xhtml.Node) string {
	var b strings.Builder
	for c := range n.ChildNodes() {
		switch {
		case c.Type == xhtml.TextNode:
			b.WriteString(c.Data)
		case c.Type == xhtml.ElementNode && !hidden(c):
			b.WriteString(wordsOf(c))
		}
	}
	return b.String()
}

// holdsPage says table is not one: a page is laid out in it, with a table or
// long text in its cells.
func holdsPage(table *xhtml.Node) bool {
	for n := range table.Descendants() {
		if n.DataAtom == atom.Table || (n.DataAtom == atom.Td || n.DataAtom == atom.Th) && utf8.RuneCountInString(cellOf(n, false)) > cellMost {
			return true
		}
	}
	return false
}

// cellOf is the text of a cell on one line, what it says twice in a row, for
// a narrow window and a wide one, once, and without the sentence that opens
// over it under the pointer, "This project is based on OP Stack's code base."
// buttons reads the words of its buttons too: the head of a column a click
// sorts by is one.
func cellOf(cell *xhtml.Node, buttons bool) string {
	var pieces []string
	runes := 0
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		for c := range n.ChildNodes() {
			if runes > cellMost {
				return
			}
			switch {
			case c.Type == xhtml.TextNode:
				if s := sources.Plain(c.Data, cellMost+1); s != "" && (len(pieces) == 0 || pieces[len(pieces)-1] != s && !(strings.HasSuffix(s, ".") && strings.Count(s, " ") > 3)) {
					pieces = append(pieces, s)
					runes += utf8.RuneCountInString(s) + 1
				}
			case c.Type == xhtml.ElementNode && (!hidden(c) || buttons && c.DataAtom == atom.Button):
				walk(c)
			}
		}
	}
	walk(cell)
	return strings.ReplaceAll(strings.Join(pieces, " "), "|", "/")
}

// locked is what a cell says that only a customer of the page sees.
var locked = regexp.MustCompile(`(?i)^(?:log ?in|sign ?(?:in|up)|subscribe|upgrade) to\b`)

// span is how many columns or rows a cell stands over, from 1.
func span(cell *xhtml.Node, key string) int {
	for _, a := range cell.Attr {
		if a.Key == key {
			if n, err := strconv.Atoi(strings.TrimSpace(a.Val)); err == nil {
				return min(max(n, 1), spanMost)
			}
		}
	}
	return 1
}

// table lays out the rows of a table under the names of its columns. A row of
// a table with none is told only where it is a name and its number, and
// otherwise read as text, since nothing says what its numbers are.
func (w *layout) table(table *xhtml.Node) {
	var columns []string
	// over holds what a cell of a row above still says in this one, by
	// column.
	type held struct {
		text string
		rows int
	}
	over := map[int]held{}
	open, body := false, false
	for tr := range table.Descendants() {
		if w.full() {
			return
		}
		if tr.DataAtom == atom.Caption {
			if c := cellOf(tr, false); c != "" {
				w.headed(tr, c)
			}
			continue
		}
		if tr.DataAtom != atom.Tr || hidden(tr) {
			continue
		}
		var cells []string
		named := true
		carry := func() {
			for {
				h, ok := over[len(cells)]
				if !ok {
					return
				}
				if h.rows--; h.rows == 0 {
					delete(over, len(cells))
				} else {
					over[len(cells)] = h
				}
				cells = append(cells, h.text)
			}
		}
		for c := range tr.ChildNodes() {
			if c.DataAtom != atom.Td && c.DataAtom != atom.Th || len(cells) > spanMost {
				continue
			}
			carry()
			named = named && c.DataAtom == atom.Th
			text, rows := cellOf(c, false), span(c, "rowspan")
			if text == "" && named {
				text = cellOf(c, true)
			}
			if locked.MatchString(text) {
				text = ""
			}
			for i := range span(c, "colspan") {
				// A number that stands over two columns is told once.
				if i > 0 && !named {
					text = ""
				}
				if rows > 1 {
					over[len(cells)] = held{text, rows - 1}
				}
				cells = append(cells, text)
			}
		}
		carry()
		if !slices.ContainsFunc(cells, func(c string) bool { return c != "" }) {
			continue
		}
		if named && !body {
			// A second row of heads stands under the first: Value, and
			// under it 7 days and 30 days.
			if columns == nil || len(cells) != len(columns) {
				columns = cells
				continue
			}
			for i, c := range cells {
				if c != columns[i] {
					columns[i] = strings.TrimSpace(columns[i] + " " + c)
				}
			}
			continue
		}
		body = true
		switch {
		case len(columns) > 1 && len(cells) == len(columns):
			if !open {
				w.under()
				w.row(store.ColumnsMark, columns)
			}
			open = true
			w.row(store.RowMark, cells)
		default:
			open = false
			cells = slices.DeleteFunc(cells, func(c string) bool { return c == "" })
			if line := strings.Join(cells, " "); columns == nil && len(cells) == 2 {
				w.entry(line)
			} else {
				w.add(line)
			}
		}
	}
}
