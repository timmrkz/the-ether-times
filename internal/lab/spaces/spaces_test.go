package spaces

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/afero"
)

//go:embed testdata/teach.txt
var teach []byte

//go:embed testdata/judge.txt
var held []byte

// tiny is enough learning to see every part work.
var tiny = Plan{Sizes: Sizes{Known: 500, Guessed: 100}, Steps: 3000, More: 1500, Judged: 60, Tuned: 30}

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

// No learner is shown a word that is covered, and no text that was taught is
// judged.
func TestTheGymKeepsWhatItCovers(t *testing.T) {
	t.Parallel()
	c := Read(teach, append(slices.Clone(teach), held...))
	if only := Read(teach, held); len(c.Judge) != len(only.Judge) || len(only.Judge) == 0 {
		t.Errorf("%d texts are judged with the taught ones beside them, and %d without", len(c.Judge), len(only.Judge))
	}
	g := NewGym(c, c.Train, tiny.Sizes)
	r := rand.New(rand.NewPCG(1, 1))
	for i := range 3000 {
		gap := g.Gap(r, i%exercises)
		if gap.At < gap.Lo || gap.At > gap.Hi || g.target[gap.Truth] != gap.Text[gap.At] {
			t.Fatalf("the gap %+v does not cover its word", gap)
		}
		seen := map[uint32]bool{}
		for at, id := range gap.Text {
			if !gap.covered(at) {
				seen[uint32(id)] = true
			}
		}
		b := tiny.Sizes.words(gap)
		for _, f := range b[Information] {
			if !seen[f] {
				t.Fatalf("%q is shown and stands only under the cover", c.Word[f])
			}
		}
		for _, f := range b[Behavior] {
			if w := (f - tiny.Sizes.behavior()) % uint32(tiny.Sizes.Known+2); int(w) < tiny.Sizes.Known && !seen[w] {
				t.Fatalf("%q is shown at a place and stands only under the cover", c.Word[w])
			}
		}
	}
}

// A trial says the same of the same text every time, names each learner in
// both orders, and ends at once when it is stopped.
func TestATrialSaysWhatCameOfIt(t *testing.T) {
	t.Parallel()
	trial := Trial{Variants: []Variant{placed, network, rules, without(Causation)}}
	said, err := trial.Run(t.Context(), teach, held, tiny, 8, Shelf{})
	if err != nil {
		t.Fatal(err)
	}
	again, err := trial.Run(t.Context(), teach, held, tiny, 1, Shelf{})
	if err != nil || again != said {
		t.Errorf("a second time it says, with %v:\n%s\nand not\n%s", err, again, said)
	}
	for _, v := range trial.Variants {
		for _, order := range []string{"1", "2"} {
			if !strings.Contains(said, v.Name+", order "+order+": a word ") {
				t.Errorf("nothing is said of %s in order %s:\n%s", v.Name, order, said)
			}
		}
	}
	if !strings.Contains(said, "Without causation against Tsetlin, three pools: ") {
		t.Errorf("the rules without a space are not held against those with all:\n%s", said)
	}
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := trial.Run(ctx, teach, held, tiny, 8, Shelf{}); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped, it gave %v", err)
	}
}

// More is said only of what holds in both orders of chance.
func TestMoreHoldsInBothOrders(t *testing.T) {
	t.Parallel()
	all, none := slices.Repeat([]bool{true}, 20), make([]bool, 20)
	of := func(a, b []bool) (out [len(seeds)]Trained) {
		for size := range exercises {
			out[0].Right[size], out[1].Right[size] = a, b
		}
		return out
	}
	for _, c := range []struct {
		name string
		a, b [len(seeds)]Trained
		want string
	}{
		{"both", of(all, all), of(none, none), "a word more"},
		{"both the other way", of(none, none), of(all, all), "a word fewer"},
		{"one only", of(all, none), of(none, none), "a word no different"},
		{"one each way", of(all, none), of(none, all), "a word no different"},
	} {
		if got := against(c.a, c.b, "b"); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// Every Tsetlin Machine a trial holds against another starts with as many
// clauses, so a space taken out or one pool for all three is not also a
// smaller machine.
func TestEveryMachineHasAsManyClauses(t *testing.T) {
	t.Parallel()
	sizes := Sizes{Known: 50, Guessed: 10}
	for _, trial := range Trials {
		for _, v := range trial.Variants {
			if v.Kind != KindRules {
				continue
			}
			n := 0
			for _, p := range NewRules(sizes, make([]int32, sizes.Guessed), v.Pools, 1).machine.Pools {
				n += p.Clauses()
			}
			if n != Setting.Clauses {
				t.Errorf("%s has %d clauses, not %d", v.Name, n, Setting.Clauses)
			}
		}
	}
}
