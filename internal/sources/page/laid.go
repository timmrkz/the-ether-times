package page

import (
	"bytes"
	"context"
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
// the heads has a mark that says so. desc is the page's description, which comes
// first, as in Linked.Text.
// It ends early, with what it has, once ctx is over.
func laid(ctx context.Context, doc []byte, desc string) []string {
	root, err := xhtml.Parse(bytes.NewReader(doc))
	if err != nil {
		return nil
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
		w := layout{ended: func() bool { return ctx.Err() != nil }, said: map[*xhtml.Node]*saying{}, highest: map[*xhtml.Node]highest{}}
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
	return lines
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

// fitting is as many of lines as most letters hold. A line of the page's text
// that goes over is cut, and an entry or a row is left out whole: "$338.92"
// of "$338.92m" is another number.
func fitting(lines []string, most int) string {
	var b strings.Builder
	left := most
	for _, l := range lines {
		n := utf8.RuneCountInString(l)
		if n > left {
			if store.Unmarked(l) == l {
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
	// ended says the time for the page is over.
	ended func() bool
	// over are the headings that stand over what is read now, the closest
	// last, and shown those the lines say stand over them.
	over  []head
	shown []string
	// said and highest are what scopeOf and heads worked out of an element, so a
	// page of a hundred thousand headings is gone through once, not once for each.
	said    map[*xhtml.Node]*saying
	highest map[*xhtml.Node]highest
}

// saying is the first two elements in one that say something, as far as they were
// looked for, next being the one to go on from.
type saying struct {
	found []*xhtml.Node
	next  *xhtml.Node
}

// highest is the level of the highest headings in a section, and how many there
// are of it.
type highest struct{ level, count int }

// head is a heading, the element it is the heading of, see scopeOf, and how
// deep it stands among those of the same element: 2 of an h2, levelBold of
// what a page draws as one with no level.
type head struct {
	text  string
	scope *xhtml.Node
	level int
}

const (
	levelBold  = 7
	levelGroup = 8
)

func (w *layout) full() bool { return w.runes > sources.MaxUncut || w.ended() }

// end ends the line being gathered. What the page itself starts with a mark
// loses it, so only what the reader laid out has one.
func (w *layout) end() {
	s := sources.Plain(w.at.String(), sources.MaxUncut+1)
	w.at.Reset()
	w.edge = false
	for {
		cut := store.Unmarked(s)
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

// cut takes away the lines from the one at from on, which are laid out anew.
func (w *layout) cut(from int) {
	for _, l := range w.lines[from:] {
		w.runes -= utf8.RuneCountInString(l) + 1
	}
	w.lines = w.lines[:from]
}

// under says what stands over the next entry or row, all of it, where the
// headings among the lines do not: "2026 (planned)" over "Costs" makes them
// another number than "2025" does.
func (w *layout) under() {
	path := make([]string, len(w.over))
	for i, h := range w.over {
		path[i] = h.text
	}
	if w.full() || slices.Equal(path, w.shown) {
		return
	}
	from := 0
	for from < min(len(path), len(w.shown)) && path[from] == w.shown[from] {
		from++
	}
	// The heading the others stood under stands over what comes by itself.
	if from == len(path) {
		from = max(from-1, 0)
	}
	w.shown = path
	if len(path) == 0 {
		w.heading(0, "")
	}
	for i := from; i < len(path); i++ {
		w.heading(i, path[i])
	}
}

// heading adds the line of a heading with over others over it.
func (w *layout) heading(over int, text string) {
	line := strings.TrimSpace(strings.Repeat("#", over) + store.HeadMark + text)
	w.lines = append(w.lines, line)
	w.runes += utf8.RuneCountInString(line) + 1
}

// entry adds an entry of a list, or a number with its name, as mark says.
func (w *layout) entry(mark, text string) {
	w.under()
	w.add(mark + text)
}

// headed adds the heading n is.
func (w *layout) headed(n *xhtml.Node, text string) {
	w.heads(text, w.scopeOf(n), levelOf(n))
	w.under()
}

// heads has text stand over what comes after it in scope, in place of what
// stood there no higher.
func (w *layout) heads(text string, scope *xhtml.Node, level int) {
	w.ends(scope, level)
	w.over = append(w.over, head{text, scope, level})
}

// ends takes away the headings of scope of level and deeper.
func (w *layout) ends(scope *xhtml.Node, level int) {
	for last := len(w.over) - 1; last >= 0 && w.over[last].scope == scope && w.over[last].level >= level; last-- {
		w.over = w.over[:last]
	}
}

func levelOf(n *xhtml.Node) int {
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		return int(n.Data[1] - '0')
	}
	return levelBold
}

// scopeOf is what n is the heading of: the section it is the one heading of
// its level in, and else the closest element around it that says more than n
// does. A heading in a card stands over that card, and not over the table
// under the card.
func (w *layout) scopeOf(n *xhtml.Node) *xhtml.Node {
	for p := range n.Ancestors() {
		if p.DataAtom == atom.Section {
			if w.namesAll(p, n) {
				return p
			}
			break
		}
	}
	for p := n.Parent; p != nil; n, p = p, p.Parent {
		// An inline element ends no line, so it is nothing a heading can
		// stand over.
		if !sources.Inline(p.DataAtom) && w.saysBeside(p, n) {
			return p
		}
	}
	return nil
}

// saysBeside says p has something to say beside its child n.
func (w *layout) saysBeside(p, n *xhtml.Node) bool {
	s := w.said[p]
	if s == nil {
		s = &saying{next: p.FirstChild}
		w.said[p] = s
	}
	// The second is looked for only where the first is n itself.
	for s.next != nil && (len(s.found) == 0 || len(s.found) == 1 && s.found[0] == n) {
		if saysMore(s.next) {
			s.found = append(s.found, s.next)
		}
		s.next = s.next.NextSibling
	}
	return slices.ContainsFunc(s.found, func(c *xhtml.Node) bool { return c != n })
}

// namesAll says heading n names all of section: no other in it stands as high.
func (w *layout) namesAll(section, n *xhtml.Node) bool {
	h, ok := w.highest[section]
	if !ok {
		h.level = levelBold
		for e := range section.Descendants() {
			if e.Type != xhtml.ElementNode || levelOf(e) > h.level || levelOf(e) == levelBold {
				continue
			}
			if levelOf(e) < h.level {
				h = highest{level: levelOf(e)}
			}
			h.count++
		}
		w.highest[section] = h
	}
	return levelOf(n) < levelBold && levelOf(n) == h.level && h.count == 1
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
		w.entry(store.NumberMark, pair)
		if n.DataAtom == atom.Summary {
			// What opens under a number is of that number: Fees (30d), and
			// under it the fees of each chain.
			w.heads(name, w.scopeOf(n), levelBold)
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
	if name := labelOf(n); name != "" {
		w.heads(name, n, levelBold)
	}
	from := len(w.lines)
	children()
	w.end()
	w.ends(n, 0)
	made := w.lines[from:]
	if len(made) == 0 || store.Unmarked(made[0]) != made[0] {
		return
	}
	first := made[0]
	switch {
	case len(made) == 1 && isHeading(n):
		w.cut(from)
		w.headed(n, first)
	case len(made) == 1:
		// An entry that is one line says so, but for a name alone, as a
		// menu has, which says nothing, and for one with a row of numbers,
		// a table drawn as a list, which does not say what they are.
		switch {
		case n.DataAtom != atom.Li:
		case countAmounts(n) > entryNumbers:
			made[0] = store.LooseMark + first
		case strings.ContainsFunc(first, unicode.IsDigit) || utf8.RuneCountInString(first) >= entryLeast:
			w.cut(from)
			w.entry(store.EntryMark, first)
		}
	case n.DataAtom == atom.Li && countAmounts(n) <= entryNumbers:
		if s := oneOf(made); s != "" {
			w.cut(from)
			w.entry(store.EntryMark, s)
		}
	case len(made) > 2 && len(first) <= nameMost*utf8.UTFMax && !strings.ContainsFunc(first, unicode.IsDigit) && utf8.RuneCountInString(first) <= nameMost && !slices.ContainsFunc(made[1:], func(l string) bool {
		return !strings.HasPrefix(l, store.EntryMark) && !strings.HasPrefix(l, store.NumberMark)
	}):
		// A line with nothing but entries under it is their heading, whatever
		// the page draws it with: Top tokens, over a list of them.
		made[0] = strings.Repeat("#", len(w.shown)) + store.HeadMark + first
		w.shown = append(slices.Clone(w.shown), first)
	}
}

// oneOf is the short lines of one entry of a list as one, "Ronin Network,
// $624,000,000 | 03/23/2022", without its place in the list before them, or
// empty where they are no such thing. In lines of their own the sum of one
// entry stands beside the name of the next.
func oneOf(made []string) string {
	if place.MatchString(made[0]) || ranked.MatchString(made[0]) {
		made = made[1:]
	}
	// Two sums do not say which is whose.
	sums := 0
	for _, l := range made {
		if money.MatchString(l) {
			sums++
		}
	}
	s := strings.ReplaceAll(strings.Join(made, ", "), " | ", ", ")
	if sums > 1 || len(made) > pairPieces || utf8.RuneCountInString(s) > cellMost || !strings.ContainsFunc(s, unicode.IsDigit) || slices.ContainsFunc(made, func(l string) bool { return store.Unmarked(l) != l }) {
		return ""
	}
	return s
}

// labelOf is what the line right over the list n says, "Rank among chains",
// where no heading says it: its entries are of that. Empty for one that ends
// a sentence or, with a colon, says so itself.
func labelOf(n *xhtml.Node) string {
	if n.DataAtom != atom.Ol && n.DataAtom != atom.Ul {
		return ""
	}
	p := n.PrevSibling
	for p != nil && (p.Type == xhtml.CommentNode || p.Type == xhtml.TextNode && !says(p.Data)) {
		p = p.PrevSibling
	}
	if p == nil || p.Type != xhtml.ElementNode || hidden(p) || isHeading(p) || p.DataAtom == atom.Table || p.DataAtom == atom.Ol || p.DataAtom == atom.Ul {
		return ""
	}
	if name, _ := pairOf(p); name != "" {
		return name
	}
	s := sources.Plain(wordsOf(p, nameMost+1), nameMost+1)
	if !word.MatchString(s) || utf8.RuneCountInString(s) > nameMost || strings.ContainsAny(s[len(s)-1:], ".!?:") {
		return ""
	}
	return s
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

// unit is what stands in an element of its own behind a number, and ticker
// what does behind the only one, "82.4" and "ETH": a list of names beside one
// of numbers, "ETH USDC $44m $36m", has the same letters.
var (
	unit   = regexp.MustCompile(`^(?:%|[KMBTkmbt]|bn|mn)$`)
	ticker = regexp.MustCompile(`^[A-Z]{2,6}$`)
	bare   = regexp.MustCompile(`^[+\-−]?\d[\d.,]*$`)
	money  = regexp.MustCompile(`^[(<>~≈+\-−\s]*[$€£¥]`)
)

// besides is what a page says beside a number of when it is or what it is
// measured against, "over 24h", "as of Dec 25, 2026", "#7 of 1,875 chains",
// or its sign in an element of its own.
var besides = regexp.MustCompile(`^(?:(?:over|from|vs\.?|in|past|last|as of) [\w ,.]{1,24}|#\d+ of [\d,]+[\w ]{0,30}|[▲▼+\-−])$`)

// ranked is the place a name has among others, before it, and rank the one it
// is itself, "Rank among chains #2 of 168".
var (
	ranked = regexp.MustCompile(`^#\d+$`)
	rank   = regexp.MustCompile(`^#\d+ of [\d,]+`)
)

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
	// Two sums beside each other do not say which is which.
	numbers := func(all []string) bool {
		counted, sums := 0, 0
		for i, s := range all {
			switch {
			case ticker.MatchString(s):
				if i == 0 || !bare.MatchString(all[i-1]) || slices.ContainsFunc(all[i+1:], amount.MatchString) || counted != 1 {
					return false
				}
			case amount.MatchString(s):
				counted++
				if money.MatchString(s) {
					sums++
				}
			case rank.MatchString(s):
				counted++
			case !unit.MatchString(s) && !besides.MatchString(s):
				return false
			}
		}
		return counted > 0 && sums < 2
	}
	last := len(pieces) - 1
	switch {
	case named(pieces[0]) && numbers(pieces[1:]):
		return pieces[0], all
	case named(pieces[last]) && !unicode.IsLower([]rune(pieces[last])[0]) && !unit.MatchString(pieces[last]) && !(ticker.MatchString(pieces[last]) && bare.MatchString(pieces[last-1])) && numbers(pieces[:last]) && !place.MatchString(pieces[0]):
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
		pieces = append(pieces[:from], sources.Plain(wordsOf(e, nameMost+1), nameMost+1))
		return true
	}
	return pieces, walk(n) && len(pieces) <= pairPieces
}

// wordsOf is the text in n, as far as most letters of it, the spaces not counted.
func wordsOf(n *xhtml.Node, most int) string {
	var b strings.Builder
	letters := 0
	var read func(*xhtml.Node)
	read = func(n *xhtml.Node) {
		for c := range n.ChildNodes() {
			switch {
			case letters > most:
				return
			case c.Type == xhtml.TextNode:
				end := strings.IndexFunc(c.Data, func(r rune) bool {
					if !unicode.IsSpace(r) {
						letters++
					}
					return letters > most
				})
				if end < 0 {
					end = len(c.Data)
				}
				b.WriteString(c.Data[:end])
			case c.Type == xhtml.ElementNode && !hidden(c):
				read(c)
			}
		}
	}
	read(n)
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

// grouped is a year or a quarter by itself, "2026 (planned)", which stands
// over the rows of it as words do.
var grouped = regexp.MustCompile(`^(?:FY ?|Q[1-4] ?)?(?:19|20)\d\d\b(?: ?[(–-].{1,24})?$`)

// total is the name of a row that sums up others, which ones a page does not
// say where the rows stand in groups.
var total = regexp.MustCompile(`(?i)^(?:(?:grand |sub-?)?total|sum|all)\b`)

// valued says a cell of a head's row is a value, so the row is none of heads:
// a year or a plain number can name a column.
func valued(cell string) bool { return amount.MatchString(cell) && !bare.MatchString(cell) }

// bolded says all the words of a cell are in bold, as a page writes the heads
// of columns it does not mark as such.
func bolded(cell *xhtml.Node) bool {
	for n := range cell.Descendants() {
		if n.Type == xhtml.TextNode && says(n.Data) && !within(n, atom.B) && !within(n, atom.Strong) {
			return false
		}
	}
	return true
}

// table lays out the rows of a table under the names of its columns, and
// under the group they stand in, a row that says one thing over all columns.
// A row of a table with no names is told only where it is a name and its
// number: of any other nothing says what its numbers are.
func (w *layout) table(table *xhtml.Node) {
	var columns []string
	// over holds what a cell of a row above still says in this one, by
	// column.
	type held struct {
		text string
		rows int
	}
	over := map[int]held{}
	// open says the names of the columns stand over the last row, body that
	// a row came under them, and group that one says what the rows are of,
	// which is fresh until the first of them.
	open, body, group, fresh := false, false, false, false
	defer w.ends(table, 0)
	for tr := range table.Descendants() {
		if w.full() {
			return
		}
		if tr.DataAtom == atom.Caption {
			if c := cellOf(tr, false); c != "" {
				w.heads(c, table, levelBold)
				w.under()
			}
			continue
		}
		if tr.DataAtom != atom.Tr || hidden(tr) {
			continue
		}
		var cells []string
		own, named, bold := 0, true, true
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
			own++
			named = named && c.DataAtom == atom.Th
			bold = bold && bolded(c)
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
		told := slices.DeleteFunc(slices.Clone(cells), func(c string) bool { return c == "" })
		if len(told) == 0 {
			continue
		}
		if text := told[0]; !slices.ContainsFunc(told, func(c string) bool { return c != text }) && len(cells) > 1 && cells[0] != "" &&
			(own == 1 || named && columns != nil || grouped.MatchString(text)) && groups(text) {
			w.heads(text, table, levelGroup)
			group, fresh, open = true, true, false
			continue
		}
		// Heads name the rows under them, also in the middle of a table: APY
		// and TVL under Price and Change. A row with a value in it is none,
		// Total under the heads.
		if (named || bold && len(told) > 1 && !slices.ContainsFunc(told, amount.MatchString)) && (columns == nil || !slices.ContainsFunc(told, valued)) {
			if group && !fresh {
				w.ends(table, levelGroup)
				group = false
			}
			// A second row of heads stands under the first: Value, and
			// under it 7 days and 30 days.
			if columns == nil || body || len(cells) != len(columns) {
				columns = cells
				// Heads that are arrows alone name nothing.
				if !slices.ContainsFunc(cells, says) {
					columns = nil
				}
				open, body = false, false
				continue
			}
			for i, c := range cells {
				if c != columns[i] {
					columns[i] = strings.TrimSpace(columns[i] + " " + c)
				}
			}
			continue
		}
		body, fresh = true, false
		switch {
		case len(told) == 1 && (len(columns) < 2 || own == 1 && strings.ContainsAny(told[0][len(told[0])-1:], ".!?")):
			w.add(told[0])
		case columns == nil && len(told) == 2:
			w.entry(store.NumberMark, strings.Join(told, " "))
		case len(columns) < 2 || len(cells) != len(columns) || group && total.MatchString(told[0]):
			w.row(store.LooseMark, told)
		default:
			if !open {
				w.under()
				w.row(store.ColumnsMark, columns)
			}
			open = true
			w.row(store.RowMark, cells)
		}
	}
}

// groups says text can be what the rows under it are of: a name or a year,
// no sentence and no number.
func groups(text string) bool {
	return grouped.MatchString(text) || word.MatchString(text) && !amount.MatchString(text) && utf8.RuneCountInString(text) <= nameMost && !strings.ContainsAny(text[len(text)-1:], ".!?")
}
