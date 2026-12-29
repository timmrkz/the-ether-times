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
	for _, c := range w.space.next(w.judged(), nil) {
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

// The page an earlier story was told from, read by research on a later one, links
// the two with no word of the user's, and what goes on from the later one is
// then found to go on from the earlier one, which Today does not see.
func TestTheDailyWorkLinksStoriesByItself(t *testing.T) {
	vote, paid := told{id: "vote", words: "lender asks holders bridge vote"}, told{id: "paid", words: "users of Acme bridge closes repaid"}
	end := told{id: "end", words: "holders of Acme bridge vote closes", read: []string{"vote", "other1"}}
	w := newWorld(t)
	w.day(vote)
	w.day(end)
	w.day(paid)
	w.place()
	if g := w.guess("vote/paid"); g.Taught != Yes || g.Own != Yes || g.Today != No || g.By != "end" || !slices.Equal(g.Through, []string{"end", "paid", "vote"}) {
		t.Errorf("the link of the first two does not reach the third: %+v", g)
	}
	p := w.shows()
	if !p.Read || p.Own != 1 || p.New != 1 || p.Yours != 0 || p.Lines != 1 || p.Stories != 2 {
		t.Errorf("it knows %+v, want one storyline of two stories, and no link to a story that only shares a page", p)
	}
	if p.Next == nil || p.Next.Key != "vote/end" || p.Next.Earlier.Headline != vote.words || p.Next.Later.Headline != end.words {
		t.Errorf("asked first is %+v, want the two the link changed something of", p.Next)
	}
	// A No of the user's stands over a link of the app's.
	w.today("vote", "end", store.SaidApart)
	if p := w.shows(); p.Lines != 0 {
		t.Errorf("two the user kept apart are linked still: %+v", p)
	}
}

// A Yes has the app find what goes on from any story of a storyline.
func TestAYesChangesTheNextGuess(t *testing.T) {
	w := newWorld(t)
	w.day(told{id: "vote", words: "lender Acme asks holders vote"})
	w.day(told{id: "end", words: "bridge holders vote closes early"})
	w.day(told{id: "paid", words: "lender Acme asks users repaid"})
	w.place()
	if err := w.say("vote/end", Yes); err != nil {
		t.Fatal(err)
	}
	if g := w.guess("end/paid"); g.Taught != Yes || g.Own != No || g.Today != No || g.By != "vote" {
		t.Errorf("a story that goes on from the first chapter: %+v", g)
	}
	if _, ok := w.asked("vote/paid"); ok {
		t.Error("a storyline is asked of twice, by its last chapter and by its first")
	}
	if err := w.say("end/paid", Yes); err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); p.Last == nil || p.Last.App != Yes || p.Last.By != "lender Acme asks holders vote" || p.Yours != 2 || p.Score.Won != 1 {
		t.Errorf("answered it is %+v, %+v", p, p.Last)
	}
	// What the user says of the two on Today stands over the answer, which then
	// says nothing of how the app does.
	w.today("end", "paid", store.SaidApart)
	if p := w.shows(); p.Score.Said != 1 || p.Last == nil || p.Last.Key != "vote/end" {
		t.Errorf("after another word on Today it is %+v", p)
	}
}

// A No keeps out what lies closer to the story kept out than to the storyline,
// whichever of the two came first.
func TestANoKeepsOutWhatIsLikeIt(t *testing.T) {
	fork, wallet := "clients of Zeta fork test date", "phone app of Zeta fork"
	for _, c := range []struct{ first, second, next, asked, keptOut string }{
		{fork, wallet, "phone of Zeta fork test", "first/next", "second"},
		{wallet, fork, "phone of Zeta fork test", "second/next", "first"},
		{fork, wallet, "date of Zeta fork test", "first/next", ""},
	} {
		w := newWorld(t)
		w.day(told{id: "first", words: c.first})
		w.day(told{id: "second", words: c.second})
		w.day(told{id: "next", words: c.next})
		w.place()
		if g := w.guess(c.asked); g.Taught != Yes || g.Today != Yes {
			t.Fatalf("%s before the No: %+v", c.asked, g)
		}
		if err := w.say("first/second", No); err != nil {
			t.Fatal(err)
		}
		if _, ok := w.asked("first/second"); ok {
			t.Error("two the user kept apart are asked of again")
		}
		want := No
		if c.keptOut == "" {
			want = Yes
		}
		if g := w.guess(c.asked); g.Taught != want || g.Own != Yes || g.Today != Yes || g.KeptOut != c.keptOut {
			t.Errorf("%s after the No: %+v, want %d kept out by %q", c.asked, g, want, c.keptOut)
		}
	}
}

// The app guesses by what was told up to the later story of the two, since on the
// day it could know no more.
func TestNothingToldLaterLeadsAGuess(t *testing.T) {
	w := newWorld(t)
	w.day(told{id: "vote", words: "lender asks holders to vote"})
	w.day(told{id: "paid", words: "lender asks users to repay"})
	w.day(told{id: "late", words: "lender asks holders users to vote repay", read: []string{"vote", "paid"}})
	w.place()
	if p := w.shows(); p.Own != 2 || p.Stories != 3 {
		t.Fatalf("the last links the two before it: %+v", p)
	}
	if g := w.guess("vote/paid"); g.Taught != No || g.Own != No || g.Today != No {
		t.Errorf("a link of a later day led to %+v", g)
	}
}

// Only stories of two days are asked of, by the newest telling, and none
// before there are enough to say what is close.
func TestWhatIsAsked(t *testing.T) {
	w := newWorld(t)
	vote := "lender asks holders bridge vote"
	w.day(told{id: "vote", words: vote}, told{id: "twin", words: vote + " twin"})
	w.day(told{id: "vote", words: vote + " again"})
	w.place()
	if _, ok := w.asked("vote/twin"); ok {
		t.Error("the older telling of a story that waited is asked of")
	}
	c, ok := w.asked("twin/vote")
	if !ok || w.space.shown(c.Later).Headline != vote+" again" {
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
	if sp := spaceOf([]store.Told{{Story: "a"}}, [][]float32{{1}}, nil); len(sp.next(nil, nil)) != 0 {
		t.Error("a single story is asked of")
	}
	if err := few.Place(t.Context(), func(context.Context, []string) ([][]float32, error) { return nil, nil }); err == nil {
		t.Error("stories with no points were placed")
	}
}

// The two on the page stay there until they are answered, whatever Grow makes
// the first pair meanwhile, and an answer taken back brings its own two back.
func TestThePairStaysUntilItIsAnswered(t *testing.T) {
	pause, resume := told{id: "pause", words: "bridge operator pauses deposits"}, told{id: "resume", words: "bridge deposits resume slowly today"}
	w := newWorld(t)
	w.day(told{id: "vote", words: "lender Acme asks holders vote"}, pause)
	w.day(told{id: "fees", words: "lender Acme asks holders vote fees"}, resume)
	w.place()
	shown := func() string {
		t.Helper()
		p := w.shows()
		if p.Next == nil {
			t.Fatal("nothing is asked")
		}
		return p.Next.Key
	}
	const reading, other = "vote/fees", "pause/resume"
	if got := shown(); got != reading {
		t.Fatalf("%s is asked of first, want the closest", got)
	}
	// The model links the two Today does not and agrees with it on those being
	// read, so the others are asked of first from now on.
	if err := w.grow(&reader{on: map[string]string{resume.words: pause.words, "lender Acme asks holders vote fees": "lender Acme asks holders vote"}}, func() {}); err != nil {
		t.Fatal(err)
	}
	first := func() string { return w.space.next(w.judged(), nil)[0].Key() }
	if got := first(); got != other {
		t.Fatalf("grown, %s comes first, want %s", got, other)
	}
	if got := shown(); got != reading {
		t.Errorf("%s took the place of %s while it was read", got, reading)
	}
	w.place()
	if got := shown(); got != reading {
		t.Errorf("placed again, %s took the place of %s", got, reading)
	}
	if err := w.say(reading, Yes); err != nil {
		t.Fatal(err)
	}
	if got := shown(); got != other {
		t.Errorf("answered, %s is asked of, want %s", got, other)
	}
	if err := w.say(reading, 0); err != nil {
		t.Fatal(err)
	}
	if got := shown(); got != reading {
		t.Errorf("taken back, %s is asked of, want %s", got, reading)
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
	w.day(told{id: "vote", words: "lender Acme asks holders vote"})
	w.day(told{id: "end", words: "lender Acme asks holders bridge"})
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
	// The first shape of the file, which the Laboratory had for a day.
	if err := w.Store.KeepMemory([]byte(`{"cases":[{"task":"answer","said":1}],"from":["vote"]}`)); err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); p.Last != nil || p.Score.Said != 0 {
		t.Errorf("an older file shows %+v", p)
	}
	var heard []store.Damage
	w.Store.HearDamage(func(d store.Damage) { heard = append(heard, d) })
	if err := w.Store.KeepMemory([]byte(`{"answered":[{"earlier"`)); err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); p.Last != nil || p.Score.Said != 0 || w.shows().Last != nil {
		t.Errorf("a damaged file shows %+v", p)
	}
	if aside, err := afero.ReadFile(w.files, "/app/"+store.MemoryDamagedFile); err != nil || len(heard) != 1 || heard[0].File != store.MemoryName || !strings.Contains(string(aside), "earlier") {
		t.Errorf("the damaged file is set aside as %q, %v, and said %+v", aside, err, heard)
	}
}

// Nothing is said of what the answers prove before enough storylines decided,
// each once, and what is proven stays so.
func TestWhatTheAnswersProve(t *testing.T) {
	t.Parallel()
	// w is an answer that has what the app learned right and Today wrong, l the
	// other way round, and - one the two agree on.
	at := func(answers string, line func(int) string) (out []Case) {
		for i, a := range answers {
			c := Case{Guess: Guess{Taught: Yes, Own: No, Today: No, Through: []string{line(i), "of" + line(i)}}, Said: Yes}
			switch a {
			case 'l':
				c.Said = No
			case '-':
				c.Today, c.Through = Yes, nil
			}
			out = append(out, c)
		}
		return out
	}
	each := func(i int) string { return fmt.Sprint(i) }
	for _, c := range []struct {
		answers string
		line    func(int) string
		won, of int
		want    string
	}{
		{strings.Repeat("w-", 9), each, 9, 9, ""},
		{strings.Repeat("w-", 10), each, 10, 10, Better},
		{strings.Repeat("l", 10), each, 0, 10, Worse},
		{"l" + strings.Repeat("w", 9), each, 9, 10, ""},
		{"lll" + strings.Repeat("w", 17), each, 17, 20, Better},
		{strings.Repeat("wl", 29), each, 29, 58, ""},
		{strings.Repeat("wl", 30), each, 30, 60, Same},
		{strings.Repeat("w", 10) + strings.Repeat("l", 30), each, 10, 40, Better},
		{strings.Repeat("w", 40), func(i int) string { return fmt.Sprint(i % 4) }, 4, 4, ""},
	} {
		if s := score(at(c.answers, c.line)); s.Verdict != c.want || s.Won != c.won || s.Differ != c.of || s.Said != len(c.answers) {
			t.Errorf("%s: %+v, want %d of %d and %q", c.answers, s, c.won, c.of, c.want)
		}
	}
	s := score([]Case{
		{Guess: Guess{Taught: Yes, Own: Yes, Today: No}, Said: Yes},
		{Guess: Guess{Taught: No, Own: Yes, Today: Yes}, Said: No},
		{Guess: Guess{Taught: Yes, Own: No, Today: No}, Said: No},
		{Guess: Guess{Taught: Yes, Own: Yes, Today: Yes}, Said: Yes, Seen: true},
	})
	if s.Yes != 1 || s.Taught != (Did{2, 1, 1}) || s.Own != (Did{2, 1, 1}) || s.Today != (Did{1, 0, 1}) {
		t.Errorf("it counts %+v", s)
	}
}

// The newest stories are compared, and no more than newest.
func TestOnlyTheNewestAreCompared(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var of []told
	for i := range newest {
		of = append(of, told{id: fmt.Sprint("new", i), words: "w"})
	}
	w.day(of...)
	var texts int
	if err := w.Place(t.Context(), func(_ context.Context, all []string) ([][]float32, error) {
		texts = len(all)
		return points(t.Context(), all)
	}); err != nil || texts != newest || w.space.headline("other0") != "" || w.space.headline("new0") == "" {
		t.Errorf("%d of them were placed, %v", texts, err)
	}
}

// The page opened again, answers and presses on Today at the same moment lose
// nothing.
func TestAnswersWhileItIsPlaced(t *testing.T) {
	w := newWorld(t)
	w.day(told{id: "vote", words: "lender Acme asks holders vote"}, told{id: "fork", words: "clients of Zeta fork test"})
	w.day(told{id: "end", words: "lender Acme asks holders bridge"}, told{id: "date", words: "clients of Zeta fork date"})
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
			if len(sp.next(judged, nil)) == 0 {
				b.Fatal("nothing to ask")
			}
		}
	})
}
