package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

var noon = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

// world is a memory over briefs, one a day from noon on.
type world struct {
	Information Information
	*Memory
	t     testing.TB
	files afero.Fs
	days  int
}

// newWorld has a first brief of stories that share no word with any other, so
// there is a middle to see the others from.
func newWorld(t testing.TB) *world {
	t.Helper()
	w := &world{t: t, files: afero.NewMemMapFs()}
	st, err := store.Open(w.files, "/app", func() time.Time { return noon.Add(time.Duration(w.days) * 24 * time.Hour) })
	if err != nil {
		t.Fatal(err)
	}
	w.Memory = &Memory{Store: st}
	var others []told
	for i := range 32 {
		others = append(others, told{id: fmt.Sprintf("other%d", i), words: fmt.Sprintf("p%d q%d r%d", i, i, i)})
	}
	w.day(others...)
	return w
}

// told is a story in the words of its headline, from its own page, and the
// pages research read for it.
type told struct {
	id, words string
	read      []string
}

func pageOf(id string) string { return "https://news.example/" + id }

// day tells stories in a brief of the next day.
func (w *world) day(of ...told) string {
	w.t.Helper()
	w.days++
	at := noon.Add(time.Duration(w.days) * 24 * time.Hour)
	b, err := w.Store.NewBrief(at, at.Add(-24*time.Hour))
	if err != nil {
		w.t.Fatal(err)
	}
	if err := w.Store.UpdateBrief(b.ID, func(b *store.Brief) error {
		for _, s := range of {
			research := &store.Research{}
			for _, id := range s.read {
				research.Trail = append(research.Trail, store.Read{Link: pageOf(id), Facts: 1})
			}
			b.Items = append(b.Items, store.Item{ID: "i" + s.id, URL: pageOf(s.id)})
			b.Stories = append(b.Stories, store.Story{ID: s.id, Items: []string{"i" + s.id}, State: store.StateBrief, Research: research, Drafts: []store.Draft{{Headline: s.words}}})
			b.Order = append(b.Order, s.id)
		}
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
	return b.ID
}

// points has a place for every word, so texts are as close as the words they
// share.
func points(_ context.Context, texts []string) ([][]float32, error) {
	place := map[string]int{}
	var words [][]string
	for _, text := range texts {
		of := strings.Fields(strings.TrimPrefix(text, stories.SameEvent("")))
		for _, w := range of {
			if _, ok := place[w]; !ok {
				place[w] = len(place)
			}
		}
		words = append(words, of)
	}
	out := make([][]float32, len(texts))
	for i, of := range words {
		out[i] = make([]float32, len(place))
		for _, w := range of {
			out[i][place[w]] = float32(1 / math.Sqrt(float64(len(of))))
		}
	}
	return out, nil
}

// today is a press on Today that says something of two stories.
func (w *world) today(a, b string, said store.Said) {
	w.t.Helper()
	if err := w.Store.Update(func(d *store.Data) error { d.Say(a, b, said); return nil }); err != nil {
		w.t.Fatal(err)
	}
}

// linker is a language model that has read which story goes on from which, by
// their headlines, and what it was asked of.
type linker struct {
	on    map[string]string
	asked []string
	fails error
	// unfit is the story it gives no answer that fits for.
	unfit string
}

func (r *linker) model(_ context.Context, a stories.Ask) (string, error) {
	_, new, _ := strings.Cut(a.User, "\nThe new story, ")
	_, new, _ = strings.Cut(new, ": ")
	new, _, _ = strings.Cut(new, ". ")
	if r.asked = append(r.asked, new); r.fails != nil {
		return "", r.fails
	}
	if new == r.unfit {
		return "null", nil
	}
	odds := make([]float64, len(a.Choices))
	at := 0
	for i, line := range strings.Split(a.User, "\n")[1:len(a.Choices)] {
		if on := r.on[new]; on != "" && strings.Contains(line, ": "+on+". ") {
			at = i + 1
		}
	}
	odds[at] = 1
	out, err := json.Marshal([][]float64{odds})
	return string(out), err
}

// from is what the last story told, of the newest brief, goes on from by the links
// there are, and all of its storyline, nobody being asked.
func (w *world) from(now told, brief string) (from, line string) {
	w.t.Helper()
	sp, _, err := w.around(w.t.Context(), points, store.Told{Brief: brief, Story: now.id, Headline: now.words})
	if err != nil {
		w.t.Fatal(err)
	}
	a, b := sp.line()
	return ids(a), ids(b)
}

// The page an earlier story was told from, read by research on a later one, links
// the two with nobody asked, and what goes on from the later one is then found to
// go on from the earlier one, which lies too far from it to be tied.
func TestTheDailyWorkLinksStoriesByItself(t *testing.T) {
	vote, paid := told{id: "vote", words: "lender asks holders bridge vote"}, told{id: "paid", words: "users of Acme bridge closes repaid"}
	end := told{id: "end", words: "holders of Acme bridge vote closes", read: []string{"vote", "other1"}}
	w := newWorld(t)
	w.day(vote)
	w.day(end)
	last := w.day(paid)
	if from, line := w.from(paid, last); from != "end" || line != "end vote" {
		t.Errorf("it goes on from %q, in the line %q, want the last chapter and both", from, line)
	}
	// What the user kept apart stands over a link of the app's.
	w.today("vote", "end", store.SaidApart)
	if _, line := w.from(paid, last); line != "end" {
		t.Errorf("with the first two apart its line is %q", line)
	}
}

// What the user kept out of a storyline keeps out what lies closer to it than to
// the storyline.
func TestAStoryTakenOutKeepsOutWhatIsLikeIt(t *testing.T) {
	first, second := told{id: "first", words: "clients of Zeta fork test date"}, told{id: "second", words: "phone app of Zeta fork"}
	for words, want := range map[string]string{"phone of Zeta fork test": "second", "date of Zeta fork test": "first"} {
		w := newWorld(t)
		w.day(first)
		w.day(second)
		next := told{id: "next", words: words}
		last := w.day(next)
		if _, line := w.from(next, last); line != "second first" {
			t.Fatalf("%q is in the line %q before anything was said", words, line)
		}
		w.today("first", "second", store.SaidApart)
		if _, line := w.from(next, last); line != want {
			t.Errorf("%q is in the line %q, want the closer one, %q", words, line, want)
		}
	}
}

// A story is compared with what was told before its own day, and with no more
// than the newest.
func TestOnlyWhatWasToldBeforeIsCompared(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var of []told
	for i := range newest {
		of = append(of, told{id: fmt.Sprint("new", i), words: "w"})
	}
	w.day(of...)
	now := told{id: "now", words: "w now"}
	brief := w.day(now, told{id: "twin", words: "w now"})
	w.day(told{id: "later", words: "w now"})
	sp, _, err := w.around(t.Context(), points, store.Told{Brief: brief, Story: "now", Headline: now.words})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"other0", "twin", "later"} {
		if _, ok := sp.at[id]; ok {
			t.Errorf("it is compared with %s", id)
		}
	}
	if _, ok := sp.at["new0"]; !ok || len(sp.told) != newest+1 {
		t.Errorf("%d are compared, want itself and the newest %d", len(sp.told), newest)
	}
}

// The links the Laboratory made before links were choices count on, and a file
// of them that is damaged is passed over.
func TestTheLinksOfTheLaboratoryCount(t *testing.T) {
	vote, end := told{id: "vote", words: "lender Acme asks holders vote"}, told{id: "end", words: "bridge holders vote closes early"}
	for body, want := range map[string]string{
		`{"answered":[{"earlier":1}],"read":[{"story":"end","of":["other1","vote"],"on":"vote"}]}`: "vote",
		`{"read":[{"story":"end"`: "",
	} {
		w := newWorld(t)
		w.day(vote)
		last := w.day(end)
		if err := afero.WriteFile(w.files, "/app/"+store.MemoryName, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if from, _ := w.from(end, last); from != want {
			t.Errorf("with the file %s it goes on from %q, want %q", body, from, want)
		}
	}
}

// Stories nothing gave a point to are an error, not a story alone.
func TestStoriesWithNoPoints(t *testing.T) {
	w := newWorld(t)
	last := w.day(told{id: "vote", words: "lender asks"})
	if _, err := w.From(t.Context(), func(context.Context, []string) ([][]float32, error) { return nil, nil }, store.Told{Brief: last, Story: "vote", Headline: "lender asks"}); err == nil {
		t.Error("stories with no points were placed")
	}
}

// Pages that many stories share say nothing of one: a chart's, and one that
// was opened and told nothing.
func TestWhichPagesLink(t *testing.T) {
	t.Parallel()
	b := store.Brief{
		Items: []store.Item{{ID: "a", URL: pageOf("a"), Links: []string{pageOf("b")}}, {ID: "chart", Kind: "finding", URL: pageOf("chart")}, {ID: "code", Code: true, URL: pageOf("code")}},
		Stories: []store.Story{{ID: "s", Items: []string{"a", "chart", "code", "gone"}, Research: &store.Research{Trail: []store.Read{
			{Link: pageOf("read"), Facts: 2}, {Link: pageOf("empty")}, {Link: "brief:2026-12-20/x", Facts: 1},
		}}}},
	}
	got := pagesOf(b)["s"]
	key := func(ids ...string) (out []string) {
		for _, id := range ids {
			out = append(out, stories.PageKey(pageOf(id)))
		}
		return out
	}
	if !slices.Equal(got.from, key("a")) || !slices.Equal(got.read, key("a", "b", "read")) {
		t.Errorf("told from %q and read %q", got.from, got.read)
	}
}

// BenchmarkMemory is what placing a story costs with as many as are ever compared,
// a tenth of them linked and as many kept apart, once the embedding model has
// given their points.
func BenchmarkMemory(b *testing.B) {
	var of []store.Told
	pts := make([][]float32, newest)
	var judged []store.Connected
	for i := range newest {
		of = append(of, store.Told{Story: fmt.Sprint(i), Brief: fmt.Sprintf("%04d", (newest-i)/12), Headline: "h"})
		pts[i] = make([]float32, 1024)
		for j := range pts[i] {
			// Forty themes, each story a little off its own.
			pts[i][j] = float32(math.Sin(float64(i%40*31+j)) + .7*math.Sin(float64(i*i+7*j)))
		}
		if i%10 == 0 && i+40 < newest {
			judged = append(judged, store.Connected{A: fmt.Sprint(i), B: fmt.Sprint(i + 40), Apart: i%20 == 0})
		}
	}
	for b.Loop() {
		sp := spaceOf(of, pts, nil)
		sp.said = judged
		sp.linked().goOn()
	}
}
