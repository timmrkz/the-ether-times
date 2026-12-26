package discover

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// left is the finder of started, the research on its story sy0 that left
// two questions open, and what a run of it seeks. The model picks the
// first question asked unless m.gap says else.
func left(t *testing.T, e *exaStandIn, m *modelStandIn, budget string) (*Finder, *store.Store, Seeking) {
	t.Helper()
	f, st, _ := started(t, e, budget)
	f.Model = func() stories.Model { return m.ask }
	res := store.Research{Core: "Rollups post blobs.", Questions: []store.Question{
		{ID: 1, Text: "Compared to what?", State: store.QuestionOpen},
		{ID: 2, Text: "Who runs the relays?", State: store.QuestionUnfound, Own: true},
		{ID: 3, Text: "How did blob fees move over a year?", State: store.QuestionDead, Own: true},
	}}
	briefs, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(briefs[0], func(b *store.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == "sy0" {
				b.Stories[i].Research = &res
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return f, st, Seeking{Story: store.Story{ID: "sy0", Headline: "Blob streaming"}, News: now.Add(-24 * time.Hour), Found: res,
		Open: res.Questions[1:], Fresh: func(string) bool { return true }}
}

// brought is what the searches for open questions did this week, as the
// cards of Searches count them.
func brought(st *store.Store) (out store.OpenWeek) {
	st.Read(func(d *store.Data) { out = d.OpenByWeek(now)[store.OpenWeeks-1] })
	return out
}

// The first question somebody can have written the answer to is searched for
// in the words the model gives it, from a year before the news to now. Research
// is given the pages closest to it, each of a site of its own and none
// it read, Searches lists the search with its question, and what it cost
// is counted.
func TestAnOpenQuestionIsSearchedFor(t *testing.T) {
	t.Parallel()
	const words = "Ethereum blob fees by day over a year"
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{gap: `{"questions":[{"who":"","kind":"guess"},{"who":"Blobscan","kind":"dashboard"}],"first":2,"words":"` + words + `"}`}
	f, st, s := left(t, e, m, "10")
	if err := st.Update(func(d *store.Data) error {
		d.Excluded = store.Exclusions{Added: []string{"mirror.xyz"}, Removed: []string{"farcaster.xyz"}}
		before := now.AddDate(0, 0, -3)
		d.Asked(store.Search{Key: "gap sy1 before", Way: store.SearchGap, Opening: "How fees moved"}, before)
		d.Looked = map[string]time.Time{store.LookedKey("gap sy1 before"): before}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	at := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	e.answers[words] = []sources.Origin{
		{Link: "https://old.example.org/fees", At: at(300), Rank: 3},
		{Link: "https://fees.example.org/a", At: at(200), Rank: 1},
		{Link: "https://fees.example.org/b", At: at(100), Rank: 2},
		{Link: "https://read.example.org/fees", At: at(50), Rank: 0},
		{Link: "https://last.example.org/fees", At: at(40), Rank: 4},
	}
	s.Fresh = func(link string) bool { return link != "https://read.example.org/fees" }
	got, err := f.Seek(context.Background(), m.ask, s)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"https://fees.example.org/a", "https://old.example.org/fees", "https://last.example.org/fees"}; got.Question != 3 || !slices.Equal(got.Links, want) || got.Spent != 7_000 || got.Kept || got.Key != gapKey("sy0", s.Open[1]) {
		t.Errorf("sought %+v, want question 3 with %q", got, want)
	}
	if len(e.asked) != 1 || !e.windows[0][0].Equal(s.News.Add(-gapBefore)) || !e.windows[0][1].Equal(now) {
		t.Errorf("Exa was asked %q in %v, want once from a year before the news to now", e.asked, e.windows)
	}
	// A news site may answer, a social one and one the user added may not.
	for site, want := range map[string]bool{"x.com": true, "mirror.xyz": true, "farcaster.xyz": false, "coindesk.com": false} {
		if slices.Contains(e.left, site) != want {
			t.Errorf("%s is left out: %v, want %v", site, !want, want)
		}
	}
	listed, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(listed.Rows, func(r Row) bool { return r.Way == store.SearchGap })
	if slices.ContainsFunc(listed.Rows, func(r Row) bool { return r.Key == "gap sy1 before" }) {
		t.Errorf("Searches lists %+v, want no question Find sources asked for sources", listed.Rows)
	}
	if i < 0 || listed.Rows[i].Words != "How did blob fees move over a year?" || listed.Rows[i].From != "Blob streaming" || !listed.Rows[i].Data || !listed.Rows[i].Asked.Equal(now) {
		t.Errorf("Searches lists %+v, want the question of its story, a number over time", listed.Rows)
	}
	if got := brought(st); got.Searched != 1 || got.Micros != 7_000 {
		t.Errorf("counted %+v, want one search and what it cost", got)
	}
	st.Read(func(d *store.Data) {
		// The store keeps no copy of the story's words.
		if g := d.Search(gapKey("sy0", s.Open[1])); g == nil || g.Words != "" || g.From != "" {
			t.Errorf("the store keeps %+v, want it without the question and the headline", g)
		}
	})
}

// The open questions are asked about at once, in the order they are wanted:
// what the user's note asks, then why the story happened, then the others.
// The first of them somebody can have written the answer to is looked up,
// and what was picked is kept from Place to Seek, while it is open.
func TestTheFirstQuestionWithAnAnswerIsLookedUp(t *testing.T) {
	t.Parallel()
	open := []store.Question{
		{ID: 4, Text: "What does streaming mean for stakers?", State: store.QuestionOpen, Note: true},
		{ID: 9, Text: "Why did this happen, and why now?", Reason: true, State: store.QuestionOpen},
		{ID: 2, Text: "Who runs the relays?", State: store.QuestionUnfound, Own: true},
	}
	const eip, guess = `{"who":"","kind":"EIP"}`, `{"who":"","kind":"guess"}`
	for kinds, want := range map[string]int{eip + "," + eip + "," + eip: 4, guess + "," + eip + "," + eip: 9, guess + "," + guess + "," + eip: 2, guess + "," + guess + "," + guess: 0} {
		asked := 0
		s := Seeking{Story: store.Story{ID: "sy0", Headline: "Blob streaming"}, Open: open, Picked: new(Picked)}
		pick := func() int {
			t.Helper()
			p, err := s.pick(context.Background(), func(_ context.Context, a stories.Ask) (string, error) {
				asked++
				if !strings.Contains(a.User, "1. What does streaming mean for stakers?\n2. Why did this") {
					t.Errorf("asked of %q, want every open question in its order", a.User)
				}
				return `{"questions":[` + kinds + `],"first":1,"words":"relays"}`, nil
			}, now)
			if err != nil {
				t.Fatal(err)
			}
			return p.first()
		}
		if q := pick(); q != want {
			t.Errorf("with the kinds %s picked %d, want %d", kinds, q, want)
		}
		if q := pick(); q != want || asked != 1 {
			t.Errorf("with the kinds %s picked %d after %d asks, want the same kept", kinds, q, asked)
		}
		// Once it is answered, those left are asked about again.
		s.Open = slices.DeleteFunc(slices.Clone(open), func(q store.Question) bool { return q.ID == want })
		_, err := s.pick(context.Background(), func(context.Context, stories.Ask) (string, error) {
			asked++
			return "", errors.New("the model is gone")
		}, now)
		if (err != nil) != (want != 0) {
			t.Errorf("with the kinds %s and the question answered %v, want it asked about again only where there was one", kinds, err)
		}
	}
}

// A story is searched for once, and again only when its question was
// answered. Pages paid for and not read, as by a run stopped before its
// turn, are given again for nothing.
func TestAStoryIsSearchedForAgainOnlyOnceAnswered(t *testing.T) {
	t.Parallel()
	const page = "https://relays.example.org/who"
	e := &exaStandIn{answers: map[string][]sources.Origin{gapOpening: {{Link: page, At: now}}}}
	m := &modelStandIn{}
	f, _, s := left(t, e, m, "10")
	seek := func() Sought {
		t.Helper()
		got, err := f.Seek(context.Background(), m.ask, s)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := seek(); got.Question != 2 || got.Kept {
		t.Fatalf("the first search gave %+v", got)
	}
	if got := seek(); got.Question != 2 || !slices.Equal(got.Links, []string{page}) || !got.Kept || got.Spent != 0 || got.Key != gapKey("sy0", s.Open[0]) {
		t.Errorf("with its page not read yet %+v, want the page again, unpaid", got)
	}
	s.Fresh = func(link string) bool { return link != page }
	if got := seek(); got.Held != HeldAsked || got.Question != 0 {
		t.Errorf("with its page read and no answer %+v, want it held", got)
	}
	// Research set aside and run again knows nothing of the question.
	aside := s
	aside.Found = store.Research{}
	if got, err := f.Seek(context.Background(), m.ask, aside); err != nil || got.Held != HeldAsked {
		t.Errorf("after its research was set aside %+v, %v, want it held", got, err)
	}
	if len(e.asked) != 1 {
		t.Fatalf("Exa was asked %d times, want once", len(e.asked))
	}
	s.Found.Questions = slices.Clone(s.Found.Questions)
	s.Found.Questions[1].State = store.QuestionAnswered
	s.Open = s.Open[1:]
	if got := seek(); got.Question != 3 || got.Kept || len(e.asked) != 2 {
		t.Errorf("once answered %+v after %d searches, want the next question searched for", got, len(e.asked))
	}
	// Another story is its own.
	s.Story.ID = "sy"
	if got := seek(); got.Held != "" || len(e.asked) != 3 {
		t.Errorf("another story is held as %q", got.Held)
	}
}

// Nothing is paid where nothing may be: no question a page answers, the
// day's share gone, no model. The money is looked at before the model is
// asked, and a search Exa was never paid for is no search of the story.
func TestAnOpenQuestionIsHeldBeforeItCosts(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}, fails: map[string]error{gapOpening: errors.New("exa is down")}}
	m := &modelStandIn{}
	f, st, s := left(t, e, m, "10")
	if got, err := f.Seek(context.Background(), m.ask, s); err == nil || len(got.Links) != 0 {
		t.Errorf("a search that failed gave %+v, %v", got, err)
	}
	counted := brought(st)
	st.Read(func(d *store.Data) {
		if g := d.Search(gapKey("sy0", s.Open[0])); counted.Searched != 0 || g == nil || g.Failed == "" {
			t.Errorf("counted %+v and kept %+v, want no search counted and why it failed kept", counted, g)
		}
	})
	delete(e.fails, gapOpening)
	m.gap = `{"questions":[{"who":"","kind":"guess"},{"who":"","kind":"guess"}],"first":0,"words":""}`
	if got, err := f.Seek(context.Background(), m.ask, s); err != nil || got.Held != HeldNone {
		t.Errorf("with no question a page answers %+v, %v", got, err)
	}
	if got, err := f.Seek(context.Background(), nil, s); err != nil || got.Question != 0 {
		t.Errorf("with no model %+v, %v", got, err)
	}
	asked, before := len(e.asked), len(m.asked)
	keys := f.Keys
	f.Keys = keyring{}
	if got, err := f.Seek(context.Background(), m.ask, s); err != nil || got.Held != HeldKey {
		t.Errorf("with no key for Exa %+v, %v", got, err)
	}
	f.Keys = keys
	// A story of the user's own is written from their note, which stays on
	// their Mac: the model would write Exa's words from it.
	own := s
	own.Story.ID = store.OwnPrefix + "1"
	if got, err := f.Seek(context.Background(), m.ask, own); err != nil || got.Held != HeldOwn {
		t.Errorf("for a story of the user's own %+v, %v", got, err)
	}
	if err := st.Update(func(d *store.Data) error {
		for i := range 40 {
			d.OpenAsked(store.Search{Key: fmt.Sprintf("gap other%d q", i), Answered: true}, 7_000, now)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Seek(context.Background(), m.ask, s); err != nil || got.Held != store.OpenShareSpent {
		t.Errorf("with today's share spent %+v, %v", got, err)
	}
	if len(e.asked) != asked || len(m.asked) != before {
		t.Errorf("Exa was asked %d times and the model %d, want neither", len(e.asked)-asked, len(m.asked)-before)
	}
}

// Once Exa's month is spent, by whatever search, the model is not asked
// and Searches gains no row that failed.
func TestAnOpenQuestionIsHeldOnceTheMonthIsSpent(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{}
	f, st, s := left(t, e, m, "10")
	if err := st.Update(func(d *store.Data) error {
		d.Spent[store.PaidExa] = store.Spend{Month: store.MonthOf(now), Micros: 10*store.Micros - 5_000}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Seek(context.Background(), m.ask, s); err != nil || got.Held != store.OpenMonthSpent || len(m.asked) != 0 {
		t.Errorf("sought %+v, %v after %d asks of the model, want it held before the model", got, err, len(m.asked))
	}
	st.Read(func(d *store.Data) {
		if g := d.Search(gapKey("sy0", s.Open[0])); g != nil {
			t.Errorf("Searches lists %+v, which was never asked", g)
		}
	})
}

// Stop ends a search at once, also while another story's search waits
// for Exa, and leaves nothing on Searches.
func TestAStoppedSearchWaitsForNoOther(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{}
	f, st, s := left(t, e, m, "10")
	atExa, answer := make(chan struct{}), make(chan struct{})
	e.paid = func(string) { close(atExa); <-answer }
	var first sync.WaitGroup
	first.Go(func() {
		if _, err := f.Seek(context.Background(), m.ask, s); err != nil {
			t.Error(err)
		}
	})
	<-atExa
	stopped, stop := context.WithCancel(context.Background())
	other := s
	other.Story.ID = "sy1"
	other.Asks = stop
	if got, err := f.Seek(stopped, m.ask, other); !errors.Is(err, context.Canceled) || got.Question != 0 {
		t.Errorf("stopped as it asked %+v, %v", got, err)
	}
	close(answer)
	first.Wait()
	counted := brought(st)
	st.Read(func(d *store.Data) {
		if g := d.Search(gapKey("sy1", s.Open[0])); g != nil || counted.Searched != 1 {
			t.Errorf("the search stopped is kept as %+v beside %+v, want nothing of it", g, counted)
		}
	})
}

// A search counts one answer and one draft that told it, on the day it
// was searched, however often its story is researched again.
func TestAnAnswerCountsOnce(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{}
	f, st, s := left(t, e, m, "10")
	got, err := f.Seek(context.Background(), m.ask, s)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{got.Key, got.Key, "gap sy9 of no search"} {
		if err := errors.Join(f.Answered(key), f.Told(key)); err != nil {
			t.Fatal(err)
		}
	}
	if got := brought(st); got.Searched != 1 || got.Answered != 1 || got.Drafted != 1 || got.Micros != 7_000 {
		t.Errorf("counted %+v, want one search, answered and told", got)
	}
}

// The user moves to a build of the app older than the numbers and back.
// It writes every search again without what it cost and brought, and
// Searches says the same as before: the story's own file still holds the
// answer, the page it stands on and the draft that tells it.
func TestAnOlderBuildInBetweenLosesNoAnswer(t *testing.T) {
	t.Parallel()
	const page = "https://www.relays.example.org/who/?utm_source=x"
	for name, c := range map[string]struct {
		state, page, blurb string
		want               store.OpenWeek
	}{
		"answered and told":          {store.QuestionAnswered, "https://relays.example.org/who", "Relays are run by Flashbots and Titan.", store.OpenWeek{Searched: 1, Answered: 1, Drafted: 1}},
		"answered, told by no draft": {store.QuestionAnswered, "https://relays.example.org/who", "Blobs stream now.", store.OpenWeek{Searched: 1, Answered: 1}},
		"answered by another page":   {store.QuestionAnswered, "https://other.example.org/who", "Relays are run by Flashbots and Titan.", store.OpenWeek{Searched: 1}},
		"not answered":               {store.QuestionDead, "https://relays.example.org/who", "Relays are run by Flashbots and Titan.", store.OpenWeek{Searched: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// Research searches its questions since the 24th.
			at := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)
			st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return at })
			if err != nil {
				t.Fatal(err)
			}
			brief, err := st.NewBrief(at, at.Add(-24*time.Hour))
			if err != nil {
				t.Fatal(err)
			}
			q := store.Question{ID: 2, Text: "Who runs the relays?", State: c.state, Own: true, Answer: []int{4}}
			if err := errors.Join(st.UpdateBrief(brief.ID, func(b *store.Brief) error {
				b.Items = []store.Item{{ID: "i0", URL: "https://a.example.org/blobs", Title: "Blobs stream", At: at}}
				b.Stories = []store.Story{{ID: "sy0", Items: []string{"i0"}, Headline: "Blob streaming", State: store.StateBrief,
					Drafts: []store.Draft{{Headline: "Blob streaming", Blurb: c.blurb, Round: 2}},
					Research: &store.Research{Questions: []store.Question{q}, Facts: []store.Fact{
						{ID: 3, Quote: "Rollups post blobs.", Page: "https://a.example.org/blobs"},
						{ID: 4, Quote: "Flashbots and Titan operate the relays.", Page: c.page}}}}}
				b.Order = []string{"sy0"}
				return nil
			}), st.Update(func(d *store.Data) error {
				// As the older build writes it: no cost, no answer.
				d.OpenAsked(store.Search{Key: gapKey("sy0", q), Links: []string{page}}, 0, at)
				return nil
			})); err != nil {
				t.Fatal(err)
			}
			f := &Finder{Store: st, Kinds: collect.Readers(nil)}
			listed, err := f.Searches()
			if err != nil {
				t.Fatal(err)
			}
			var got store.OpenWeek
			st.Read(func(d *store.Data) { got = d.OpenByWeek(at)[store.OpenWeeks-1] })
			if got.Searched != c.want.Searched || got.Answered != c.want.Answered || got.Drafted != c.want.Drafted || got.Micros != 7_000 {
				t.Errorf("the cards count %+v, want %+v at 7000", got, c.want)
			}
			i := slices.IndexFunc(listed.Rows, func(r Row) bool { return r.Way == store.SearchGap })
			if i < 0 || listed.Rows[i].Answered != (c.want.Answered == 1) || listed.Rows[i].Told != (c.want.Drafted == 1) {
				t.Errorf("Searches lists %+v, want what the cards count", listed.Rows)
			}
			// One of 26 December 2026 it called Not found had its answer
			// from an article research read itself.
			if want := c.state == store.QuestionAnswered && c.want.Answered == 0; i >= 0 && listed.Rows[i].Elsewhere != want {
				t.Errorf("the question is found elsewhere: %v, want %v", listed.Rows[i].Elsewhere, want)
			}
		})
	}
}

// Searches lists every question the cards count and no other, for all the
// weeks they show, also once the brief that holds a question's words is
// past the month Find sources reads.
func TestSearchesListsEveryQuestionTheCardsCount(t *testing.T) {
	t.Parallel()
	f, st, _ := started(t, &exaStandIn{answers: map[string][]sources.Origin{}}, "10")
	if err := st.Update(func(d *store.Data) error {
		for i, back := range []int{0, 6, 40, 55} {
			d.OpenAsked(store.Search{Key: fmt.Sprintf("gap s%d q", i), Opening: "Who runs it", Answered: i < 2}, 7_000, now.AddDate(0, 0, -back))
		}
		// Past the weeks of the cards.
		d.OpenAsked(store.Search{Key: "gap old q", Opening: "Who ran it"}, 7_000, now.AddDate(0, 0, -57))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	listed, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	var searched, answered, rows, told int
	st.Read(func(d *store.Data) {
		for _, w := range d.OpenByWeek(now) {
			searched, answered = searched+w.Searched, answered+w.Answered
		}
	})
	for _, r := range listed.Rows {
		if r.Way == store.SearchGap {
			rows++
			if r.Answered {
				told++
			}
		}
	}
	if searched != 4 || answered != 2 || rows != searched || told != answered {
		t.Errorf("the cards count %d searched and %d answered over %d rows and %d answered, want 4 and 2 in both", searched, answered, rows, told)
	}
}

// Many runs of research at once never spend more than the day's share.
func TestSearchesAtOnceKeepToTheDaysShare(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{}
	// $3 of December's $10 over the 22 days from the 10th on is 13.6
	// cents, room for 19 searches at 0.7 cents one after the other. One at
	// Exa holds a whole cent until its cost is known, so fewer fit at once.
	f, st, s := left(t, e, m, "10")
	var wg sync.WaitGroup
	for i := range 40 {
		wg.Go(func() {
			of := s
			of.Story.ID = fmt.Sprintf("many%d", i)
			if _, err := f.Seek(context.Background(), m.ask, of); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := brought(st).Searched; n != len(e.asked) || n < 13 || n > 19 {
		t.Errorf("%d searches counted and %d paid, want 13 to 19", n, len(e.asked))
	}
}

// A name of the field research left a question open on is asked for its
// homes before bigger names, by its own name, a name it starts with or
// its domain.
func TestTheFieldAsksTheMakersWithOpenQuestionsFirst(t *testing.T) {
	field := []Actor{
		{Name: "Aave", Site: "https://aave.com"},
		{Name: "Lido Liquid Staking", Site: "https://lido.fi"},
		{Name: "Sky Lending", Site: "https://sky.money"},
		{Name: "Morpho", Site: "https://morpho.org"},
	}
	var names []string
	for _, a := range gapsFirst(field, map[string]bool{"lido": true, "morpho": true}) {
		names = append(names, a.Name)
	}
	if want := []string{"Lido Liquid Staking", "Morpho", "Aave", "Sky Lending"}; !slices.Equal(names, want) {
		t.Errorf("asked in the order %q, want %q", names, want)
	}
	if !makes(field[2], map[string]bool{"sky": true}) {
		t.Error("Sky Lending at sky.money is not Sky's")
	}
	a := story("Lido", store.Item{ID: "i", At: now})
	a.story.Research = &store.Research{Maker: "The Lido team", Questions: []store.Question{{ID: 1, Text: "?", State: store.QuestionDead, Own: true}}}
	b := story("Aave", store.Item{ID: "j", At: now})
	b.story.Research = &store.Research{Maker: "Aave", Questions: []store.Question{{ID: 1, Text: "?", State: store.QuestionAnswered, Own: true}}}
	if got := gapMakers([]keptStory{a, b}); len(got) != 1 || !got["lido"] {
		t.Errorf("makers with gaps %v, want Lido alone", got)
	}
}

// The batch Find runs after a collection asks Exa at most AfterSearches
// searches, the user's own first, and its end says the app started it.
// A question research left open takes none of their places: research
// searches for that itself.
func TestTheRunAfterACollectionAsksAFewSearchesYoursFirst(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	m := &modelStandIn{verdicts: map[string]stories.Verdict{}, firstHand: true, origin: true}
	f, st, _ := left(t, e, m, "40")
	const mine = "Restaking slashing on mainnet"
	err := st.Update(func(d *store.Data) error {
		d.Searches = append(d.Searches, &store.Search{Key: "yours 1", Words: mine, Way: store.SearchYours})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The batch asks the model in the app's line, a question a turn.
	var took, gave atomic.Int32
	f.Behind = func(context.Context) (func(), error) {
		took.Add(1)
		return func() { gave.Add(1) }, nil
	}
	res, err := f.AfterCollect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if took.Load() == 0 || took.Load() != gave.Load() {
		t.Errorf("the batch took the line %d times and handed it on %d, want every question in it", took.Load(), gave.Load())
	}
	turns := took.Load()
	if len(e.asked) != AfterSearches || e.asked[0] != mine {
		t.Fatalf("Exa was asked %q, want %d searches, your search first", e.asked, AfterSearches)
	}
	if res.End == nil || !res.End.After || res.End.Searched != AfterSearches {
		t.Errorf("the run ended as %+v, want it said as after a collection with %d searches", res.End, AfterSearches)
	}
	// A press of Find sources asks the rest, up to MaxOrigins, and its
	// end is the user's.
	asked := len(e.asked)
	res, err = f.Find(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.End == nil || res.End.After {
		t.Errorf("the press ended as %+v, want it the user's", res.End)
	}
	if took.Load() != turns {
		t.Errorf("the press waited in the app's line %d times, want never", took.Load()-turns)
	}
	if slices.ContainsFunc(e.asked[asked:], func(w string) bool { return w == mine || w == gapOpening }) {
		t.Errorf("the press asked %q again", e.asked[asked:])
	}
}

// The batch after a collection spends no more than the day's share of
// the Exa month, as a collection's reads, and says that held it, while
// a press may spend the month.
func TestTheRunAfterACollectionKeepsToTheDaysShare(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	// One cent left of the month, paid earlier in it, is spread over the
	// 22 days left of December: less than one search a day.
	f, st, _ := started(t, e, "1")
	err := st.Update(func(d *store.Data) error { return d.Paid(store.PaidExa, 990_000, 0, now.Add(-5*24*time.Hour)) })
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.AfterCollect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.asked) != 0 || res.End == nil || res.End.Unasked != store.SearchToday {
		t.Fatalf("the batch asked %q and ended as %+v, want nothing asked and today's share said", e.asked, res.End)
	}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(e.asked) == 0 {
		t.Error("the press asked nothing, want it to spend the month")
	}
}

// What the note asks has a search of its own, since the one of its story
// may be spent by the time the user writes it, as on every story taken
// into the brief: it is researched by itself first. Neither gets a second
// while its question is not answered, however the note is worded again, a
// note searched for first leaves the story its own, and Searches lists what
// was asked.
func TestTheNoteHasASearchOfItsOwn(t *testing.T) {
	t.Parallel()
	pages := []string{"https://a.example.org/x", "https://b.example.org/x", "https://c.example.org/x", "https://d.example.org/x"}
	var found []sources.Origin
	for i, l := range pages {
		found = append(found, sources.Origin{Link: l, At: now, Rank: i})
	}
	e := &exaStandIn{answers: map[string][]sources.Origin{gapOpening: found}}
	m := &modelStandIn{}
	f, st, s := left(t, e, m, "10")
	seek := func() Sought {
		t.Helper()
		got, err := f.Seek(context.Background(), m.ask, s)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := seek(); got.Question != 2 || len(got.Links) != len(pages) {
		t.Fatalf("before the note %+v, want the story's own question searched for", got)
	}
	// Two were read. The two to spare, which nobody needed, hold up nothing.
	s.Fresh = func(link string) bool { return !slices.Contains(pages[:2], link) }
	noted := func(id int, text string) {
		s.Found.Questions = slices.Clone(s.Found.Questions)
		for i := range s.Found.Questions {
			if s.Found.Questions[i].Note {
				s.Found.Questions[i].State = store.QuestionAside
			}
		}
		q := store.Question{ID: id, Text: text, State: store.QuestionOpen, Note: true}
		s.Found.Questions = append(s.Found.Questions, q)
		s.Open = append([]store.Question{q}, s.Found.Questions[1:3]...)
	}
	noted(4, "What does streaming mean for stakers?")
	if got := seek(); got.Question != 4 || got.Spent == 0 {
		t.Errorf("once the note asks %+v, want its question searched for", got)
	}
	if last := e.asked[len(e.asked)-1]; last != "What does streaming mean for stakers?" {
		t.Errorf("Exa was asked %q, want the question of the note as it stands", last)
	}
	if got := seek(); got.Held != HeldAsked || len(e.asked) != 2 {
		t.Errorf("asked again %+v after %d searches, want the note held too", got, len(e.asked))
	}
	noted(5, "What do stakers get from streaming?")
	if got := seek(); got.Held != HeldAsked || len(e.asked) != 2 {
		t.Errorf("with the note worded again %+v after %d searches, want it held", got, len(e.asked))
	}
	// Once its question is answered it has one more, asked of the note
	// alone, and one no page would answer asks for nothing else.
	s.Found.Questions[slices.IndexFunc(s.Found.Questions, func(q store.Question) bool { return q.ID == 4 })].State = store.QuestionAnswered
	s.Open[0].Text = "Is this any good?"
	m.gap = `{"questions":[{"who":"","kind":"guess"}],"first":0,"words":""}`
	before := len(m.asked)
	if got := seek(); got.Held != HeldNone || len(m.asked) != before+1 {
		t.Errorf("with a note no page answers %+v after %d asks of the model, want one ask, of the note alone", got, len(m.asked)-before)
	}
	// The other way round, the note first, the story's own is still there.
	if err := st.Update(func(d *store.Data) error {
		d.Searches = slices.DeleteFunc(d.Searches, func(s *store.Search) bool { return s.Way == store.SearchGap && !s.Note })
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m.gap = ""
	noted(6, "Who pays for the blobs?")
	s.Found.Questions[slices.IndexFunc(s.Found.Questions, func(q store.Question) bool { return q.ID == 4 })].State = store.QuestionAside
	if got := seek(); got.Question != 2 || len(e.asked) != 3 {
		t.Errorf("with the note's search spent %+v after %d searches, want the story's own question searched for", got, len(e.asked))
	}
	if err := st.UpdateBrief(briefOf(t, st), func(b *store.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == "sy0" {
				b.Stories[i].Research = &s.Found
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	listed, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"What does streaming mean for stakers?"} {
		if !slices.ContainsFunc(listed.Rows, func(r Row) bool { return r.Words == want }) {
			t.Errorf("Searches lists %+v, want %q", listed.Rows, want)
		}
	}
}

// briefOf is the ID of the first brief of st.
func briefOf(t *testing.T, st *store.Store) string {
	t.Helper()
	briefs, err := st.Briefs()
	if err != nil || len(briefs) == 0 {
		t.Fatalf("briefs %q, %v", briefs, err)
	}
	return briefs[0]
}
