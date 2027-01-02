package page

import (
	"bytes"
	"errors"
	"iter"
	"math"
	"net/url"
	"path"
	"strings"
	"unicode/utf16"

	"github.com/ledongthuc/pdf"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// maxPDF is the most of a PDF that is read, in bytes. A filing is
// mostly under 1 MiB, and a report with its charts often over the 4 MiB
// a page may have, sources.MaxAnswer.
const maxPDF = 16 << 20

// maxPDFPages is the most pages of a PDF looked at, more than a report has.
const maxPDFPages = 1000

// The PDFs that give no text, each with why, as the user reads it.
var (
	errScan   = errors.New("the PDF has no text the app can read, it may be a scan")
	errLocked = errors.New("the PDF is locked with a password")
	errBroken = errors.New("the PDF is broken")
	errHeavy  = errors.New("the PDF takes more time or memory than the app gives one")
)

// whys are those that readPDF finds.
var whys = []error{errScan, errLocked, errBroken}

// most is the most of what link leads to that r reads: more for a link
// that names a PDF than for a page.
func (r Reader) most(link string) int64 {
	if u, err := url.Parse(link); err == nil && r.PDF != nil && strings.EqualFold(path.Ext(u.Path), ".pdf") {
		return maxPDF
	}
	return sources.MaxAnswer
}

// readPDF reads what a PDF says, all of it, and the title it gives itself. start, if there
// is one, is given what it read once that is as much as research looks through, so
// a PDF that takes too long after that is not lost. What it
// costs has no bound of its own, so the app calls it only through Apart.
func readPDF(doc []byte, start func(store.Linked)) (l store.Linked, err error) {
	defer func() {
		if recover() != nil {
			l, err = store.Linked{}, errBroken
		}
	}()
	r, err := pdf.NewReader(bytes.NewReader(doc), int64(len(doc)))
	if errors.Is(err, pdf.ErrInvalidPassword) {
		return store.Linked{}, errLocked
	}
	if err != nil {
		return store.Linked{}, errBroken
	}
	var w writing
	title := r.Trailer().Key("Info").Key("Title").Text()
	for p := range pages(r) {
		if w.full() {
			break
		}
		w.page(p)
		if start != nil && w.text.Len() >= sources.MaxWhole {
			start(pdfSaid(title, w.text.String()))
			start = nil
		}
	}
	l = pdfSaid(title, w.text.String())
	if l.Text == "" {
		return store.Linked{}, errScan
	}
	return l, nil
}

// pages gives the first maxPDFPages pages of a PDF in their order. It goes
// through the tree they hang in once, where asking the PDF for a page by its
// number starts at the top each time. A tree that leads back to itself ends
// once it gave twice as many parts as that.
func pages(r *pdf.Reader) iter.Seq[pdf.Page] {
	return func(yield func(pdf.Page) bool) {
		found, looked := 0, 0
		var under func(pdf.Value) bool
		under = func(part pdf.Value) bool {
			if looked++; looked > 2*maxPDFPages {
				return false
			}
			if part.Key("Type").Name() == "Page" {
				found++
				return yield(pdf.Page{V: part}) && found < maxPDFPages
			}
			kids := part.Key("Kids")
			for i := range kids.Len() {
				if !under(kids.Index(i)) {
					return false
				}
			}
			return true
		}
		under(r.Trailer().Key("Root").Key("Pages"))
	}
}

// pdfSaid is what a PDF of that title and text says.
func pdfSaid(title, text string) store.Linked {
	all := sources.Plain(text, sources.MaxUncut)
	return store.Linked{Title: sources.Plain(title, sources.MaxTitle), Text: sources.Cut(all, MaxText), Whole: sources.Cut(all, sources.MaxWhole), Uncut: all}
}

// writing puts the text a PDF draws together as it is drawn, which is
// the order it was written in. A PDF holds no lines and often no spaces,
// only pieces of text and where each stands, so whether two pieces are
// one word is worked out from the room between them.
type writing struct {
	text strings.Builder
	// end is where the last piece ended, on the page.
	end point

	state
	saved []state
	// line is where the current line starts, and at where the next piece
	// does, both as a PDF places text.
	line, at matrix
}

// state is what a page's q keeps and its Q brings back.
type state struct {
	page                                    matrix
	font                                    *font
	size, letter, word, leading, wide, rise float64
}

type point struct{ x, y float64 }

// full says there is more text than is kept of anything.
func (w *writing) full() bool { return w.text.Len() >= sources.MaxUncut }

// errEnough ends the reading of a page before its end.
var errEnough = errors.New("enough")

// page adds what p draws. A page broken halfway keeps what it drew
// before, as a page of HTML does. What stands in a form, a drawing the
// page calls by name like a figure or a stamp, is left out: forms may
// call each other, and what a filing says stands on its pages.
func (w *writing) page(p pdf.Page) {
	defer func() { _ = recover() }()
	w.text.WriteString("\n")
	w.state, w.saved = state{page: one, wide: 1}, nil
	fonts := map[string]*font{}
	do := func(stk *pdf.Stack, op string) {
		if w.full() {
			panic(errEnough)
		}
		args := make([]pdf.Value, stk.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stk.Pop()
		}
		w.do(op, args, func(name string) *font {
			f, ok := fonts[name]
			if !ok {
				f = newFont(p.Font(name))
				fonts[name] = f
			}
			return f
		})
	}
	// Its parts are read one at a time: the parser puts them together with
	// nothing between, which makes one word of the last of a part and the
	// first of the next.
	drawn := p.V.Key("Contents")
	if drawn.Kind() != pdf.Array {
		pdf.Interpret(drawn, do)
		return
	}
	for i := range drawn.Len() {
		pdf.Interpret(drawn.Index(i), do)
	}
}

// do is one operator of a page with what stands before it, those of
// PDF 32000-1, 9.3 and 9.4, that place and show text. One with too
// little before it does nothing.
func (w *writing) do(op string, args []pdf.Value, fonts func(string) *font) {
	num := func(i int) float64 { return args[i].Float64() }
	if len(args) < needs[op] {
		return
	}
	switch op {
	case "q":
		w.saved = append(w.saved, w.state)
	case "Q":
		if n := len(w.saved); n > 0 {
			w.state, w.saved = w.saved[n-1], w.saved[:n-1]
		}
	case "cm":
		w.state.page = matrix{num(0), num(1), num(2), num(3), num(4), num(5)}.on(w.state.page)
	case "BT":
		w.line, w.at = one, one
	case "Tm":
		w.line = matrix{num(0), num(1), num(2), num(3), num(4), num(5)}
		w.at = w.line
	case "Tf":
		w.font, w.size = fonts(args[0].Name()), num(1)
	case "Tc":
		w.letter = num(0)
	case "Tw":
		w.word = num(0)
	case "Tz":
		w.wide = num(0) / 100
	case "TL":
		w.leading = num(0)
	case "Ts":
		w.rise = num(0)
	case "TD":
		w.leading = -num(1)
		w.next(num(0), num(1))
	case "Td":
		w.next(num(0), num(1))
	case "T*":
		w.next(0, -w.leading)
	case "Tj":
		w.show(args[0].RawString())
	case "'":
		w.next(0, -w.leading)
		w.show(args[0].RawString())
	case "\"":
		w.word, w.letter = num(0), num(1)
		w.next(0, -w.leading)
		w.show(args[2].RawString())
	case "TJ":
		for i := range args[0].Len() {
			if v := args[0].Index(i); v.Kind() == pdf.String {
				w.show(v.RawString())
			} else {
				w.at = matrix{1, 0, 0, 1, -v.Float64() / 1000 * w.size * w.wide, 0}.on(w.at)
			}
		}
	}
}

// needs is how many values an operator needs before it.
var needs = map[string]int{
	"cm": 6, "Tm": 6, "Tf": 2, "Tc": 1, "Tw": 1, "Tz": 1, "TL": 1, "Ts": 1,
	"TD": 2, "Td": 2, "Tj": 1, "'": 1, "\"": 3, "TJ": 1,
}

// next goes to the start of a line x and y from the start of this one.
func (w *writing) next(x, y float64) {
	w.line = matrix{1, 0, 0, 1, x, y}.on(w.line)
	w.at = w.line
}

// The room between two pieces of text that parts them, as a share of the
// text's size: a space is about 0.25 wide, letters set close or wide
// move by less than 0.15, and a raised 2 or th by less than half a line.
const (
	apart = 0.15
	lower = 0.5
)

// show adds a piece of text and goes to its end.
func (w *writing) show(raw string) {
	if w.font == nil || raw == "" {
		return
	}
	on := matrix{w.size * w.wide, 0, 0, w.size, 0, w.rise}.on(w.at).on(w.state.page)
	start := point{on[4], on[5]}
	// The way the text runs and its size, on the page.
	size, way := math.Hypot(on[2], on[3]), math.Hypot(on[0], on[1])
	dx, dy := start.x-w.end.x, start.y-w.end.y
	along, across := (dx*on[0]+dy*on[1])/way, (dx*on[1]-dy*on[0])/way
	if !(math.Abs(across) < lower*size && along < apart*size && along > -size) {
		w.text.WriteString(" ")
	}
	w.text.WriteString(w.font.decode(raw))

	letters, width := w.font.measure(raw)
	run := width*w.size + float64(letters)*w.letter
	if !w.font.wide {
		run += float64(strings.Count(raw, " ")) * w.word
	}
	w.at = matrix{1, 0, 0, 1, run * w.wide, 0}.on(w.at)
	to := w.at.on(w.state.page)
	w.end = point{to[4], to[5]}
}

// matrix is how a PDF places things: x and y become ax+cy+e and
// bx+dy+f.
type matrix [6]float64

var one = matrix{1, 0, 0, 1, 0, 0}

// on is m placed by n.
func (m matrix) on(n matrix) matrix {
	return matrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

// font is what reading needs of a font: what each letter means and how
// wide it is, as a share of the text's size.
type font struct {
	// means is what the font itself says its letters mean, its ToUnicode,
	// and enc the parser's reading of its encoding for one it says
	// nothing of. A font that holds only the letters a file uses often
	// numbers them anew, and then only means knows them.
	means map[string]string
	enc   pdf.TextEncoding
	// wide says each letter is two bytes, as in a font of a whole script.
	wide   bool
	widths map[int]float64
	other  float64
}

func newFont(p pdf.Font) *font {
	f := measured(p)
	f.means = meanings(p.V)
	return f
}

// measured is p with how wide its letters are.
func measured(p pdf.Font) *font {
	f := &font{enc: p.Encoder(), widths: map[int]float64{}, other: 0.5}
	if p.V.Key("Subtype").Name() != "Type0" {
		first := p.FirstChar()
		for i, w := range p.Widths() {
			f.widths[first+i] = w / 1000
		}
		return f
	}
	f.wide, f.other = true, 1
	of := p.V.Key("DescendantFonts").Index(0)
	if w := of.Key("DW"); !w.IsNull() {
		f.other = w.Float64() / 1000
	}
	// W is a letter and the widths from it on, or two letters and the one
	// width of all between them.
	ws := of.Key("W")
	for i := 0; i+1 < ws.Len(); {
		from, next := int(ws.Index(i).Int64()), ws.Index(i+1)
		if next.Kind() == pdf.Array {
			for j := range next.Len() {
				f.widths[from+j] = next.Index(j).Float64() / 1000
			}
			i += 2
			continue
		}
		for c := max(from, 0); c <= min(int(next.Int64()), math.MaxUint16); c++ {
			f.widths[c] = ws.Index(i+2).Float64() / 1000
		}
		i += 3
	}
	return f
}

// meanings reads a font's ToUnicode, a small program that gives letters
// and ranges of letters their text in UTF-16, PDF 32000-1, 9.10.3.
// It starts by asking for a dictionary to write its own name in, and is
// lent the font's, which nothing reads after.
func meanings(font pdf.Value) map[string]string {
	program := font.Key("ToUnicode")
	if program.Kind() != pdf.Stream {
		return nil
	}
	means := map[string]string{}
	pdf.Interpret(program, func(stk *pdf.Stack, op string) {
		per := map[string]int{"endbfchar": 2, "endbfrange": 3}[op]
		if per == 0 {
			for stk.Len() > 0 {
				stk.Pop()
			}
			if op == "findresource" || op == "begincmap" {
				stk.Push(font)
			}
			return
		}
		for stk.Len() >= per {
			to, last := stk.Pop(), stk.Pop().RawString()
			first := last
			if per == 3 {
				first = stk.Pop().RawString()
			}
			if len(first) != len(last) || len(first) == 0 || len(first) > 2 {
				continue
			}
			from := number(first)
			for c := from; c <= number(last); c++ {
				if to.Kind() == pdf.Array {
					means[letter(c, len(first))] = utf16Text(to.Index(c-from).RawString(), 0)
				} else {
					means[letter(c, len(first))] = utf16Text(to.RawString(), c-from)
				}
			}
		}
	})
	return means
}

// number is a letter's bytes as a number, and letter its bytes again.
func number(b string) int {
	n := 0
	for i := range len(b) {
		n = n<<8 | int(b[i])
	}
	return n
}

func letter(n, size int) string {
	if size == 1 {
		return string([]byte{byte(n)})
	}
	return string([]byte{byte(n >> 8), byte(n)})
}

// utf16Text is b, text in UTF-16, its last unit on by more, as a range
// goes up from its first letter's.
func utf16Text(b string, on int) string {
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	if n := len(units); n > 0 {
		units[n-1] += uint16(on)
	}
	return string(utf16.Decode(units))
}

// decode is raw as text.
func (f *font) decode(raw string) string {
	if len(f.means) == 0 {
		return f.enc.Decode(raw)
	}
	var b strings.Builder
	for i := 0; i+f.step() <= len(raw); i += f.step() {
		of := raw[i : i+f.step()]
		text, ok := f.means[of]
		if !ok && !f.wide {
			text = f.enc.Decode(of)
		}
		b.WriteString(text)
	}
	return b.String()
}

// step is how many bytes a letter is.
func (f *font) step() int {
	if f.wide {
		return 2
	}
	return 1
}

// measure is how many letters raw is and how wide they are together.
func (f *font) measure(raw string) (letters int, width float64) {
	for i := 0; i+f.step() <= len(raw); i += f.step() {
		w, ok := f.widths[number(raw[i:i+f.step()])]
		if !ok {
			w = f.other
		}
		letters, width = letters+1, width+w
	}
	return letters, width
}
