package page

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"strings"
	"testing"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// made is a PDF of the parts given, numbered from 1, the first its
// catalog, with more in its trailer.
func made(trailer string, parts ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	at := make([]int, len(parts))
	for i, p := range parts {
		at[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, p)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(parts)+1)
	for _, n := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R %s >>\nstartxref\n%d\n%%%%EOF\n", len(parts)+1, trailer, x)
	return b.Bytes()
}

// stream is a part that holds data, with more in its dictionary.
func stream(more, data string) string {
	return fmt.Sprintf("<< /Length %d %s >>\nstream\n%s\nendstream", len(data), more, data)
}

// packed is s as FlateDecode packs it.
func packed(s string) string {
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	_, _ = z.Write([]byte(s))
	_ = z.Close()
	return b.String()
}

// onePage are the parts of a PDF of one page that draws content, with
// more in the page's resources, and rest after them, from part 6 on.
func onePage(resources, content string, rest ...string) []string {
	return append([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F 5 0 R >> " + resources + " >> >>",
		content,
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
	}, rest...)
}

// draws is the content that draws s.
func draws(s string) string { return "BT /F 12 Tf 72 720 Td (" + s + ") Tj ET" }

// What a filing says reaches research as its own words: every line, a
// table's cells in their order, the second page, the letters an English
// text has beyond ASCII and the ones a font draws as one.
func TestAFilingIsRead(t *testing.T) {
	t.Parallel()
	l, err := readPDF(fixture(t, "filing.pdf"), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"December 6, 2026 Re: Amendments Regarding USDC as Margin",
		"effective January 4, 2027. The official filing sets a haircut of 2 % and a limit of $50 million for each clearing member.",
		"Asset Haircut Limit USDC 2 % $50,000,000",
		"The Exchange certifies that the amendments comply",
		"“IFUS” or “Exchange”", "naïve façade", "office, efficient.",
	} {
		if !strings.Contains(l.Text, want) {
			t.Errorf("the filing's text has no %q:\n%s", want, l.Text)
		}
	}
}

// A PDF's title is read however the file writes it, and one with none
// still gives its text.
func TestAPDFsTitleIsRead(t *testing.T) {
	t.Parallel()
	for info, want := range map[string]string{
		"/Info << /Title (Rule 4.05 caf\\351) >>":       "Rule 4.05 café",
		"/Info << /Title <FEFF00520075006C00652013> >>": "Rule–",
		"/Info << /Title 7 >>":                          "",
		"":                                              "",
	} {
		l, err := readPDF(made(info, onePage("", stream("", draws("The filing says so")))...), nil)
		if err != nil || l.Title != want || l.Text != "The filing says so" {
			t.Errorf("%s gave %+v, %v, want the title %q", info, l, err, want)
		}
	}
}

// The model is given a long report from its start to MaxText and no further, and
// all of it is kept, every page. Once research has all it looks through, that is
// handed on, so a report too long to end in time is not lost.
func TestALongPDFIsCutAsAPageIs(t *testing.T) {
	t.Parallel()
	line := draws(strings.Repeat("words and ", 40))
	l, err := readPDF(made("", onePage("", stream("", strings.Repeat(line+" ", 200)))...), nil)
	if n := len([]rune(l.Text)); err != nil || n > MaxText || n < MaxText-10 || !strings.HasSuffix(l.Text, "…") {
		t.Errorf("a long PDF gives %d runes, %v", n, err)
	}
	words := strings.Repeat("words and ", 40)
	if got := strings.Count(l.Uncut, strings.TrimSpace(words)); got != 200 {
		t.Errorf("%d of its 200 lines are kept", got)
	}
	starts := 0
	again, err := readPDF(made("", onePage("", stream("", strings.Repeat(line+" ", 200)))...), func(start store.Linked) {
		starts++
		if start.Whole != l.Whole || start.Text != l.Text {
			t.Error("its start is not what research looks through")
		}
	})
	if err != nil || starts != 1 || again.Uncut != l.Uncut {
		t.Errorf("its start was given %d times, %v", starts, err)
	}
}

// Every PDF the app does not read says why, in the user's words.
func TestAPDFTheAppDoesNotReadSaysWhy(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		doc  []byte
		want error
	}{
		"a scan":       {made("", onePage("", stream("", "0 0 595 842 re f"))...), errScan},
		"a locked one": {fixture(t, "locked.pdf"), errLocked},
		"cut short":    {fixture(t, "filing.pdf")[:9000], errBroken},
		"no pages":     {made("", "<< /Type /Catalog >>"), errScan},
	} {
		if l, err := readPDF(c.doc, nil); !errors.Is(err, c.want) {
			t.Errorf("%s gave %+v, %v, want %v", name, l, err, c.want)
		}
	}
}

// A PDF that only keeps a person from printing it opens with no
// password, as it does in Preview, and is read.
func TestAPDFLockedAgainstPrintingIsRead(t *testing.T) {
	t.Parallel()
	if l, err := readPDF(fixture(t, "noprint.pdf"), nil); err != nil || !strings.Contains(l.Text, "a limit of $50 million") {
		t.Errorf("gave %+v, %v", l, err)
	}
}

// Forms that call each other ten deep are not followed, the parts of a
// page are read as one, and of a long file only the first pages.
func TestWhatOfAPDFIsRead(t *testing.T) {
	t.Parallel()
	calls := strings.Repeat("/X Do ", 10)
	forms := onePage("/XObject << /X 6 0 R >>", stream("", draws("The filing")+" "+calls))
	for i := range 12 {
		forms = append(forms, stream(fmt.Sprintf("/Type /XObject /Subtype /Form /Resources << /XObject << /X %d 0 R >> >>", 7+i), calls))
	}
	if l, err := readPDF(made("", forms...), nil); err != nil || l.Text != "The filing" {
		t.Errorf("forms in forms gave %+v, %v", l, err)
	}
	parts := onePage("", stream("", "BT /F 12 Tf 72 720 Td (The filing) Tj ET"), stream("", "BT 72 700 Td (says so) Tj ET"))
	parts[2] = strings.Replace(parts[2], "/Contents 4 0 R", "/Contents [4 0 R 6 0 R]", 1)
	if l, err := readPDF(made("", parts...), nil); err != nil || l.Text != "The filing says so" {
		t.Errorf("a page in two parts gave %+v, %v", l, err)
	}
	for blank, want := range map[int]error{maxPDFPages - 1: nil, maxPDFPages: errScan} {
		long := onePage("", stream("", draws("The filing")), "<< /Type /Page /Parent 2 0 R >>")
		long[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s 3 0 R] /Count %d >>", strings.Repeat("6 0 R ", blank), blank+1)
		if l, err := readPDF(made("", long...), nil); !errors.Is(err, want) {
			t.Errorf("text after %d pages of pictures gave %+v, %v, want %v", blank, l, err, want)
		}
	}
}

// What a font says its own letters mean comes before the encoding it
// names them by, one by one, in ranges and in lists, for letters of one
// byte and of two, and a letter it says nothing of is read as encoded.
func TestAFontsOwnLettersAreRead(t *testing.T) {
	t.Parallel()
	program := func(maps string) string {
		return stream("", "/CIDInit /ProcSet findresource begin 12 dict begin begincmap 1 begincodespacerange <00> <FF> endcodespacerange "+maps+" endcmap end end")
	}
	for name, c := range map[string]struct{ font, maps, draw, want string }{
		"named anew": {
			"<< /Type /Font /Subtype /Type1 /BaseFont /ABC+Own /Encoding << /Differences [1 /g1 /g2 /g3] >> /ToUnicode 6 0 R >>",
			"3 beginbfchar <01> <0054> <02> <0068> <03> <0065> endbfchar", "<010203> Tj", "The",
		},
		"in a range, a list and a joined letter": {
			"<< /Type /Font /Subtype /Type0 /BaseFont /ABC+Own /Encoding /Identity-H /DescendantFonts [<< /DW 500 /W [1 [500] 2 9 500] >>] /ToUnicode 6 0 R >>",
			"2 beginbfrange <0001> <0003> <0061> <0004> <0005> [<00660069> <D83DDE00>] endbfrange", "<00010002000300040005> Tj", "abcfi😀",
		},
		"one left out": {
			"<< /Type /Font /Subtype /TrueType /BaseFont /ABC+Own /Encoding /WinAnsiEncoding /ToUnicode 6 0 R >>",
			"1 beginbfchar <41> <0042> endbfchar", "(Aye) Tj", "Bye",
		},
	} {
		parts := onePage("", stream("", "BT /F 12 Tf 72 720 Td "+c.draw+" ET"), program(c.maps))
		parts[4] = c.font
		if l, err := readPDF(made("", parts...), nil); err != nil || l.Text != c.want {
			t.Errorf("%s gave %q, %v, want %q", name, l.Text, err, c.want)
		}
	}
}

// Whether two pieces of text are one word is told by the room between
// them, however the file places them: moved by a little, by a word's
// space, to the next line, back to the start of it, turned on its side
// or raised.
func TestPiecesOfTextAreParted(t *testing.T) {
	t.Parallel()
	for draw, want := range map[string]string{
		"BT /F 10 Tf 1 0 0 1 72 720 Tm [(hair) 20 (cut) -300 (of) -250 (2)] TJ ET":      "haircut of 2",
		"BT /F 10 Tf 72 720 Td (hair) Tj 20 0 Td (cut) Tj 18 0 Td (of) Tj ET":           "haircut of",
		"BT /F 10 Tf 12 TL 72 720 Td (one) Tj T* (two) Tj (three) ' 0 0 (four) \" ET":   "one two three four",
		"BT /F 10 Tf 72 720 Td (one) Tj 0 -12 TD (two) Tj T* (three) Tj ET":             "one two three",
		"BT /F 10 Tf 0 1 -1 0 72 720 Tm [(side) (ways)] TJ [-300 (up)] TJ ET":           "sideways up",
		"BT /F 10 Tf 72 720 Td (E=mc) Tj 3 Ts (2) Tj 0 Ts ET":                           "E=mc2",
		"q 0.5 0 0 -0.5 0 800 cm BT /F 20 Tf 1 0 0 -1 72 72 Tm (hair) Tj (cut) Tj ET Q": "haircut",
		"BT /F 10 Tf 72 720 Td (right) Tj -40 0 Td (left) Tj ET":                        "right left",
		"BT Tj Td 1 Tm /F Tf (none) Tj /F 10 Tf (some) Tj Q Q ET":                       "some",
	} {
		parts := onePage("", stream("", draw))
		parts[4] = "<< /Type /Font /Subtype /TrueType /BaseFont /Half /Encoding /WinAnsiEncoding /FirstChar 32 /Widths [" + strings.Repeat("500 ", 95) + "] >>"
		if l, err := readPDF(made("", parts...), nil); err != nil || l.Text != want {
			t.Errorf("%s\ngave %q, %v, want %q", draw, l.Text, err, want)
		}
	}
}

func FuzzPDF(f *testing.F) {
	f.Add(fixture(f, "filing.pdf"))
	f.Add(made("/Info << /Title (Rule) >>", onePage("", stream("", draws("The filing says so")))...))
	f.Add(made("", onePage("", stream("/Filter /FlateDecode", packed(draws("Packed"))))...))
	f.Add(fixture(f, "noprint.pdf"))
	f.Fuzz(func(t *testing.T, doc []byte) {
		l, err := readPDF(doc, nil)
		if (err == nil) != (l.Text != "") {
			t.Fatalf("%+v with %v", l, err)
		}
		if len([]rune(l.Title)) > sources.MaxTitle || len([]rune(l.Text)) > MaxText || strings.ContainsAny(l.Title+l.Text, "\n\r\x00") {
			t.Fatalf("not one line of the length kept: %q %q", l.Title, l.Text)
		}
	})
}
