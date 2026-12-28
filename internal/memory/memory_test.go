package memory

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

var noon = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

// world is a memory over briefs, one a day from noon on.
type world struct {
	*Memory
	t    testing.TB
	days int
}

// newWorld has a first brief of stories that share no word with any other, so
// there is a middle to see the others from.
func newWorld(t testing.TB) *world {
	t.Helper()
	w := &world{t: t}
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return noon.Add(time.Duration(w.days) * 24 * time.Hour) })
	if err != nil {
		t.Fatal(err)
	}
	w.Memory = &Memory{Store: st}
	var others []told
	for i := range 2 * middle {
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

func (w *world) place() {
	w.t.Helper()
	if err := w.Place(w.t.Context(), points); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) shows() Picture {
	w.t.Helper()
	p, err := w.Shows()
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

// today is a press on Today that says something of two stories.
func (w *world) today(a, b string, said store.Said) {
	w.t.Helper()
	if err := w.Store.Update(func(d *store.Data) error { d.Judge(a, b, said); return nil }); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) say(key string, said int) error {
	return w.Say(key, said, func(c Case) error {
		w.today(c.Earlier.Story, c.Later.Story, map[int]store.Said{Yes: store.SaidOne, No: store.SaidApart}[said])
		return nil
	})
}

// asked is the case key as it would be asked now, and whether it is.
func (w *world) asked(key string) (Case, bool) {
	for _, c := range w.space.next(w.judged()) {
		if c.Key() == key {
			return c, true
		}
	}
	return Case{}, false
}

func (w *world) guess(key string) Guess {
	w.t.Helper()
	c, ok := w.asked(key)
	if !ok {
		w.t.Fatalf("%s is not asked", key)
	}
	return c.Guess
}

// A lender's vote, the end of its bridge and what became of the money: the last
// shares most of its words with the second and few with the first.
var (
	vote = told{id: "vote", words: "lender asks holders bridge vote"}
	end  = told{id: "end", words: "asks holders bridge vote closes"}
	paid = told{id: "paid", words: "bridge vote closes users repaid"}
)

// Research that reads the page an earlier story was told from links the two
// with no word of the user's, and the story after them is then found by either.
func TestTheDailyWorkLinksStoriesByItself(t *testing.T) {
	w := newWorld(t)
	w.day(vote)
	w.day(end)
	w.day(paid)
	w.place()
	if g := w.guess("vote/paid"); g.Taught != No || g.Alone != No {
		t.Errorf("with no link the last is taken for a chapter of the first: %+v", g)
	}

	w = newWorld(t)
	w.day(vote)
	w.day(told{id: end.id, words: end.words, read: []string{"vote", "other1"}})
	w.day(paid)
	w.place()
	if g := w.guess("vote/paid"); g.Taught != Yes || g.Own != Yes || g.Alone != No || g.By != "end" {
		t.Errorf("the link of the first two does not reach the third: %+v", g)
	}
	p := w.shows()
	if p.Own != 1 || p.Yours != 0 || p.Lines != 1 || p.Stories != 2 {
		t.Errorf("it knows %+v, want one storyline of two stories, and no link to a story that only shares a page", p)
	}
	if p.Next == nil || p.Next.Key != "vote/paid" || p.Next.Earlier.Headline != vote.words || p.Next.Later.Headline != paid.words {
		t.Errorf("asked first is %+v, want the two the link changed something of", p.Next)
	}
	// A No of the user's stands over a link of the app's.
	w.today("vote", "end", store.SaidApart)
	if p := w.shows(); p.Lines != 0 {
		t.Errorf("two the user kept apart are linked still: %+v", p)
	}
}

// What the user says of two stories changes what the app says of the next one,
// a Yes by where it finds a storyline and a No by what it keeps out of it.
func TestAYesAndANoChangeTheNextGuess(t *testing.T) {
	w := newWorld(t)
	w.day(vote, told{id: "fork", words: "clients fork test date"})
	w.day(end, told{id: "wallet", words: "fork test phone app"})
	w.day(paid, told{id: "phone", words: "fork test phone"})
	w.place()
	if err := w.say("vote/end", Yes); err != nil {
		t.Fatal(err)
	}
	if g := w.guess("end/paid"); g.Taught != Yes || g.Own != Yes || g.Alone != Yes {
		t.Errorf("a story close to the last chapter: %+v", g)
	}
	if _, ok := w.asked("vote/paid"); ok {
		t.Error("a storyline is asked of twice, by its last chapter and by its first")
	}
	if g := w.guess("fork/phone"); g.Taught != Yes || g.Alone != Yes {
		t.Fatalf("before the No: %+v", g)
	}
	if err := w.say("fork/wallet", No); err != nil {
		t.Fatal(err)
	}
	if g := w.guess("fork/phone"); g.Taught != No || g.Own != Yes || g.Alone != Yes || g.KeptOut != "wallet" {
		t.Errorf("a story like the one kept out is let in: %+v", g)
	}
	if _, ok := w.asked("fork/wallet"); ok {
		t.Error("two the user kept apart are asked of again")
	}
	if err := w.say("fork/phone", No); err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); p.Last == nil || p.Last.App != No || p.Last.KeptOut != "fork test phone app" || p.Last.By != "" {
		t.Errorf("the page says of the last answer %+v", p.Last)
	}
}

// Only stories of two days are asked of, by the newest telling, and none
// before there are enough to say what is close.
func TestWhatIsAsked(t *testing.T) {
	w := newWorld(t)
	w.day(vote, told{id: "twin", words: vote.words + " twin"})
	w.day(told{id: "vote", words: vote.words + " again"})
	w.place()
	if _, ok := w.asked("vote/twin"); ok {
		t.Error("the older telling of a story that waited is asked of")
	}
	c, ok := w.asked("twin/vote")
	if !ok || w.space.shown(c.Later).Headline != vote.words+" again" {
		t.Errorf("asked of %+v, %v", c, ok)
	}
	w.day(told{id: "one", words: "token sale opens"}, told{id: "two", words: "token sale opens today"})
	w.place()
	if _, ok := w.asked("one/two"); ok {
		t.Error("two stories of one day are asked of")
	}

	few := &Memory{Store: newWorld(t).Store}
	if p, err := few.Shows(); err != nil || p.Next != nil {
		t.Errorf("before any story was placed it asks %+v, %v", p.Next, err)
	}
	if sp := spaceOf([]store.Told{{Story: "a"}}, [][]float32{{1}}, nil); len(sp.next(nil)) != 0 {
		t.Error("a single story is asked of")
	}
	if err := few.Place(t.Context(), func(context.Context, []string) ([][]float32, error) { return nil, nil }); err == nil {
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

// An answer is kept, taken back and given again, which then teaches and proves
// nothing, since the user knew the app's guess.
func TestAnAnswerIsKeptAndTakenBack(t *testing.T) {
	w := newWorld(t)
	w.day(vote)
	w.day(end)
	w.place()
	for _, c := range []struct {
		said, counted int
		next          bool
	}{{Yes, 1, false}, {0, 0, true}, {No, 0, false}} {
		if err := w.say("vote/end", c.said); err != nil {
			t.Fatal(err)
		}
		p := w.shows()
		if p.Score.Said != c.counted || (p.Next != nil) != c.next || (p.Last == nil) != (c.said == 0) {
			t.Errorf("said %d: %+v", c.said, p)
		}
		if p.Last != nil && (p.Last.Key != "vote/end" || p.Last.You != c.said || p.Last.App != Yes) {
			t.Errorf("said %d, and the page says %+v", c.said, p.Last)
		}
	}
	if err := w.say("vote/end", No+1); err == nil {
		t.Error("an answer that is none was kept")
	}
	if err := w.say("vote/gone", Yes); !errors.Is(err, ErrGone) {
		t.Errorf("an answer to two nobody asked of: %v", err)
	}
	refused := errors.New("the disk is full")
	if err := w.Say("vote/end", Yes, func(Case) error { return refused }); !errors.Is(err, refused) || w.shows().Last.You != No {
		t.Errorf("an answer that could not be kept: %v", err)
	}
	if err := w.Store.KeepMemory([]byte(`{"answered":[{"earlier"`)); err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); p.Last != nil || p.Score.Said != 0 {
		t.Errorf("a damaged file shows %+v", p)
	}
}

// Nothing is said of what the answers prove before enough of them, and then it
// goes by the ones only one of the two ways had right.
func TestWhatTheAnswersProve(t *testing.T) {
	t.Parallel()
	many := func(n, taught, alone int) (out []Case) {
		for range n {
			out = append(out, Case{Guess: Guess{Taught: taught, Own: alone, Alone: alone}, Said: Yes})
		}
		return out
	}
	for _, c := range []struct {
		won, lost int
		want      string
	}{{19, 0, ""}, {17, 3, Better}, {16, 4, ""}, {3, 17, Worse}, {35, 15, Better}, {34, 16, ""}, {64, 36, Better}, {63, 37, Same}, {50, 50, Same}} {
		s := score(slices.Concat(many(c.won, Yes, No), many(c.lost, No, Yes), many(9, Yes, Yes), many(9, No, No)))
		if s.Verdict != c.want || s.Won != c.won || s.Differ != c.won+c.lost || s.Said != c.won+c.lost+18 {
			t.Errorf("%d won and %d lost: %+v, want %q", c.won, c.lost, s, c.want)
		}
	}
	s := score([]Case{
		{Guess: Guess{Taught: Yes, Own: Yes, Alone: No}, Said: Yes},
		{Guess: Guess{Taught: No, Own: Yes, Alone: Yes}, Said: No},
		{Guess: Guess{Taught: Yes, Own: No, Alone: No}, Said: No},
		{Guess: Guess{Taught: Yes, Own: Yes, Alone: Yes}, Said: Yes, Seen: true},
	})
	if s.Yes != 1 || s.Taught != (Did{2, 1, 1}) || s.Own != (Did{2, 1, 1}) || s.Alone != (Did{1, 0, 1}) {
		t.Errorf("it counts %+v", s)
	}
}

// The page opened again, answers and presses on Today at the same moment lose
// nothing.
func TestAnswersWhileItIsPlaced(t *testing.T) {
	w := newWorld(t)
	w.day(vote, told{id: "fork", words: "clients fork test"})
	w.day(end, told{id: "date", words: "clients fork date"})
	w.place()
	var all sync.WaitGroup
	for range 3 {
		all.Go(func() { w.place() })
		all.Go(func() { w.shows() })
	}
	for _, key := range []string{"vote/end", "fork/date"} {
		all.Go(func() {
			if err := w.say(key, Yes); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if p := w.shows(); p.Score.Said != 2 || p.Yours != 2 || p.Lines != 2 {
		t.Errorf("after them it is %+v", p)
	}
}

// BenchmarkMemory is what an answer costs with as many stories as are ever
// compared, a tenth of them linked and as many kept apart, and what placing
// them does once the embedding model has given their points.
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
	b.Run("place", func(b *testing.B) {
		for b.Loop() {
			spaceOf(of, pts, nil)
		}
	})
	sp := spaceOf(of, pts, nil)
	b.Run("answer", func(b *testing.B) {
		for b.Loop() {
			if len(sp.next(judged)) == 0 {
				b.Fatal("nothing to ask")
			}
		}
	})
}
