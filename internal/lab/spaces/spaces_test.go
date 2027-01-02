package spaces

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/afero"

	learn "ethertimes/internal/lab/rules"
)

//go:embed testdata/teach.txt
var teach []byte

//go:embed testdata/judge.txt
var held []byte

// A text is fetched once and read from the folder after that, whatever build
// asks. One that was damaged there is fetched again, and bytes that are not the
// ones expected are never kept.
func TestATextIsFetchedOnce(t *testing.T) {
	t.Parallel()
	asked, gives := 0, held
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		_, _ = w.Write(gives)
	}))
	defer srv.Close()
	sum := sha256.Sum256(held)
	text := Text{Name: "judge.txt", From: srv.URL, Size: int64(len(held)), Sum: hex.EncodeToString(sum[:])}
	files := afero.NewMemMapFs()
	read := func() ([]byte, error) {
		return Library{Files: files, Dir: "/caches/texts", Client: srv.Client()}.Read(t.Context(), text)
	}
	for _, step := range []struct {
		name  string
		spoil bool
		asked int
	}{{"first", false, 1}, {"again", false, 1}, {"damaged", true, 2}, {"after that", false, 2}} {
		if step.spoil {
			if err := afero.WriteFile(files, "/caches/texts/judge.txt", held[:100], 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if body, err := read(); err != nil || !slices.Equal(body, held) || asked != step.asked {
			t.Errorf("%s: %d bytes, %v, asked %d times, want %d", step.name, len(body), err, asked, step.asked)
		}
	}
	files, gives = afero.NewMemMapFs(), teach
	if _, err := read(); err == nil {
		t.Error("other bytes were taken for the text")
	}
	if there, _ := afero.Exists(files, "/caches/texts/judge.txt"); there {
		t.Error("other bytes were kept")
	}
}

// A line is split into words and marks, a number and a word with an apostrophe
// or a hyphen kept whole.
func TestALineIsSplitIntoWords(t *testing.T) {
	t.Parallel()
	var got []string
	tokens(`in total, he had about 5,400 soldiers. the battle of wilson's creek, the pro-southern guard (1861).`, func(w string) { got = append(got, w) })
	want := "in total , he had about 5,400 soldiers . the battle of wilson's creek , the pro-southern guard ( 1861 ) ."
	if strings.Join(got, " ") != want {
		t.Errorf("split into %q", got)
	}
}

// The gym covers the word it asks for, in the text it is asked for, no text
// that was taught is judged,
// and what the memory expects does not change with the words covered.
func TestTheGymKeepsWhatItCovers(t *testing.T) {
	t.Parallel()
	c := Read(teach, append(slices.Clone(teach), held...))
	if only := Read(teach, held); len(c.Judge) != len(only.Judge) || len(only.Judge) == 0 {
		t.Errorf("%d texts are judged with the taught ones beside them, and %d without", len(c.Judge), len(only.Judge))
	}
	g := NewGym(c, c.Train, Sizes{Guessed: 100})
	m := NewMemory(len(c.Word), learn.NewCounting(), learn.NewCounting(), learn.NewCounting())
	for _, text := range c.Train {
		m.Pour(text)
	}
	r := rand.New(rand.NewPCG(1, 1))
	// A gap asked in a text is of that text, the one about to be poured.
	asked := 0
	for i, text := range c.Train {
		gap, ok := g.GapIn(r, i%exercises, i)
		if !ok {
			continue
		}
		asked++
		if &gap.Text[0] != &text[0] || g.target[gap.Truth] != text[gap.At] {
			t.Fatalf("a gap asked in text %d is %+v", i, gap)
		}
	}
	if asked == 0 {
		t.Error("no text was asked about")
	}
	a, b := make([]float32, 100), make([]float32, 100)
	for i := range 300 {
		gap := g.Gap(r, i%exercises)
		if gap.At < gap.Lo || gap.At > gap.Hi || g.target[gap.Truth] != gap.Text[gap.At] {
			t.Fatalf("the gap %+v does not cover its word", gap)
		}
		other := gap
		other.Text = slices.Clone(gap.Text)
		for at := gap.Lo; at <= gap.Hi; at++ {
			other.Text[at] = 1
		}
		clear(a)
		clear(b)
		m.Expect(g, gap, a)
		m.Expect(g, other, b)
		if !slices.Equal(a, b) {
			t.Fatalf("the memory expects otherwise with other words under the cover of %+v", gap)
		}
	}
}

// More is said only of what holds in both orders of chance.
func TestMoreHoldsInBothOrders(t *testing.T) {
	t.Parallel()
	all, none := slices.Repeat([]bool{true}, 20), make([]bool, 20)
	of := func(a, b []bool) (out rights) {
		for size := range exercises {
			out[0][size], out[1][size] = a, b
		}
		return out
	}
	for _, c := range []struct {
		name string
		a, b rights
		want string
	}{
		{"both", of(all, all), of(none, none), "more"},
		{"both the other way", of(none, none), of(all, all), "fewer"},
		{"one only", of(all, none), of(none, none), ""},
		{"one each way", of(all, none), of(none, all), ""},
	} {
		if got := than(c.a, c.b, 0); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
