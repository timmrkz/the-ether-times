package discover

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Only a question research left unfound or dead is a gap, each asked
// once, the newest story first, as many as there is room for, but one
// the user paused.
func TestAGapIsAQuestionResearchCouldNotAnswerAskedOnce(t *testing.T) {
	a := story("Blob streaming", store.Item{ID: "i1", At: now})
	share := store.Question{ID: 1, Text: "What share of blobs do rollups post?", State: store.QuestionUnfound, Own: true}
	fees := store.Question{ID: 3, Text: "How did fees move over a year?", State: store.QuestionDead, Own: true}
	a.story.Research = &store.Research{Core: "Rollups post blobs.", Questions: []store.Question{
		share,
		{ID: 2, Text: "Who built it?", State: store.QuestionAnswered, Own: true},
		fees,
		{ID: 4, Text: "Still asked", State: store.QuestionOpen, Own: true},
		{ID: 5, Text: "Set aside", State: store.QuestionAside, Own: true},
		{ID: 6, Text: "   ", State: store.QuestionDead, Own: true},
		// Settings' own questions ask for context, and Tim's note stays
		// on his Mac.
		{ID: 7, Text: "Compared to what?", State: store.QuestionDead},
		{ID: 8, Text: "Did my friend at the fund say this first?", State: store.QuestionUnfound, Note: true},
	}}
	raise := store.Question{ID: 1, Text: "When is the next raise?", State: store.QuestionUnfound, Own: true}
	b := story("Gas limit", store.Item{ID: "i2", At: now})
	b.story.Research = &store.Research{Questions: []store.Question{raise}}
	unresearched := story("Quiet", store.Item{ID: "i3", At: now})
	ks := []keptStory{a, b, unresearched}
	var keys []string
	for _, g := range gapAsk(ks, nil, nil, now, MaxGaps) {
		keys = append(keys, g.story)
		if g.way != store.SearchGap || g.made != "Blob streaming" && g.made != "Gas limit" {
			t.Errorf("%s is a %q search made from %q", g.story, g.way, g.made)
		}
	}
	if want := []string{gapKey("Blob streaming", share), gapKey("Blob streaming", fees), gapKey("Gas limit", raise)}; !slices.Equal(keys, want) {
		t.Errorf("gaps %q, want %q", keys, want)
	}
	// Research set aside and run again numbers its questions anew: a new
	// question with an old number is a new gap.
	if gapKey("Blob streaming", store.Question{ID: 1, Text: "Another question?"}) == gapKey("Blob streaming", share) {
		t.Error("two questions of one number share a key")
	}
	if got := gapAsk(ks, nil, nil, now, 1); len(got) != 1 {
		t.Errorf("%d gaps with room for one", len(got))
	}
	looked := map[string]time.Time{originKey(gapKey("Blob streaming", share)): now}
	paused := map[string]bool{gapKey("Blob streaming", fees): true}
	if got := gapAsk(ks, looked, paused, now, MaxGaps); len(got) != 1 || got[0].story != gapKey("Gas limit", raise) {
		t.Errorf("after one asked and one paused %v, want the gas limit's alone", got)
	}
}

// A run asks Exa first for the page that would answer what research
// could not, in a window from a year before the story to now, and
// suggests what it finds with the question as why. A question the model
// reads as one no page would answer is noted, never paid for, and
// Searches says why. Neither is asked again.
func TestAQuestionResearchCouldNotAnswerIsSearchedFor(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, blog := started(t, e, "40")
	m := &modelStandIn{verdicts: map[string]stories.Verdict{}, firstHand: true, origin: true, noPage: "guess"}
	f.Model = func() stories.Model { return m.ask }
	const share, guess = "What share of blobs do rollups post?", "Will anyone guess the price?"
	shareQ := store.Question{ID: 1, Text: share, State: store.QuestionUnfound, Own: true}
	guessQ := store.Question{ID: 2, Text: guess, State: store.QuestionDead, Own: true}
	briefs, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(briefs[0], func(b *store.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == "sy0" {
				b.Stories[i].Research = &store.Research{Questions: []store.Question{shareQ, guessQ}}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	e.answers[share] = []sources.Origin{{Link: blog + "/posts/started-here", At: now.Add(-40 * 24 * time.Hour)}}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(e.asked) == 0 || e.asked[0] != share || slices.Contains(e.asked, guess) {
		t.Fatalf("Exa was asked %q, want the gap first and never the guess", e.asked)
	}
	first := now.Add(-24 * time.Hour)
	if w := e.windows[0]; !w[0].Equal(first.Add(-gapBefore)) || !w[1].Equal(now) {
		t.Errorf("the gap's window %v, want a year before the story to now", w)
	}
	s, ok := suggested(st)["feed "+strings.ToLower(blog)+"/feed.xml"]
	if !ok || s.By != ByExa || !strings.HasPrefix(s.Why, "Answers “"+share+"”, which research on “Blob streaming” could not") {
		t.Errorf("the gap's find is %+v, want it suggested with the question", s)
	}
	st.Read(func(d *store.Data) {
		for _, q := range []store.Question{shareQ, guessQ} {
			if _, ok := d.Looked[originKey(gapKey("sy0", q))]; !ok {
				t.Errorf("gap %d was not noted as asked", q.ID)
			}
		}
		if g := d.Search(gapKey("sy0", guessQ)); g != nil {
			t.Errorf("Searches keeps the guess as %+v, want no row: nothing was searched", g)
		}
		// The store keeps no copy of the story's words, Searches reads
		// them from the brief.
		if g := d.Search(gapKey("sy0", shareQ)); g == nil || g.Way != store.SearchGap || g.Words != "" || g.From != "" {
			t.Errorf("the store keeps the gap's search as %+v, want it without the question and the headline", g)
		}
	})
	listed, err := f.Searches()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(listed.Rows, func(r Row) bool {
		return r.Key == gapKey("sy0", shareQ) && r.From == "Blob streaming" && r.Way == store.SearchGap
	}) {
		t.Errorf("Searches lists %+v, want the gap with its story's headline", listed.Rows)
	}
	asked := len(e.asked)
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(e.asked[asked:], share) {
		t.Errorf("the second run asked %q again", share)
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
// searches, the questions research could not answer first and the
// user's own searches after them, and its end says the app started it.
func TestTheRunAfterACollectionAsksAFewSearchesGapsFirst(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := started(t, e, "40")
	m := &modelStandIn{verdicts: map[string]stories.Verdict{}, firstHand: true, origin: true}
	f.Model = func() stories.Model { return m.ask }
	const share = "What share of blobs do rollups post?"
	shareQ := store.Question{ID: 1, Text: share, State: store.QuestionUnfound, Own: true}
	briefs, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(briefs[0], func(b *store.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == "sy0" {
				b.Stories[i].Research = &store.Research{Questions: []store.Question{shareQ}}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	const mine = "Restaking slashing on mainnet"
	err = st.Update(func(d *store.Data) error {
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
	if len(e.asked) != AfterSearches || e.asked[0] != share || e.asked[1] != mine {
		t.Fatalf("Exa was asked %q, want %d searches, the gap first and your search next", e.asked, AfterSearches)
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
	if slices.ContainsFunc(e.asked[asked:], func(w string) bool { return w == share || w == mine }) {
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

// What a gap's search found comes back to research: the pages closest to
// the question, each of a site of its own, are leads for it, whatever
// their age, and none for a question answered since or a story research
// was set aside on. A question that asks for a number over time is
// listed on Searches as data wanted, in its own words, until research
// answers it.
func TestWhatAGapsSearchFoundGoesBackToResearch(t *testing.T) {
	t.Parallel()
	e := &exaStandIn{answers: map[string][]sources.Origin{}}
	f, st, _ := started(t, e, "40")
	m := &modelStandIn{verdicts: map[string]stories.Verdict{}, firstHand: true, origin: true, chart: "over a year"}
	f.Model = func() stories.Model { return m.ask }
	who := store.Question{ID: 1, Text: "Who runs the relays?", State: store.QuestionUnfound, Own: true}
	fees := store.Question{ID: 2, Text: "How did blob fees move over a year?", State: store.QuestionDead, Own: true}
	asks := func(qs ...store.Question) {
		t.Helper()
		briefs, err := st.Briefs()
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(briefs[0], func(b *store.Brief) error {
			for i := range b.Stories {
				if b.Stories[i].ID == "sy0" {
					b.Stories[i].Research = &store.Research{Questions: qs}
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	asks(who, fees)
	at := func(days int) time.Time { return now.AddDate(0, 0, -days) }
	e.answers[who.Text] = []sources.Origin{
		{Link: "https://old.example.org/relays", At: at(300), Rank: 3},
		{Link: "https://relays.example.org/a", At: at(200), Rank: 1},
		{Link: "https://relays.example.org/b", At: at(100), Rank: 2},
		{Link: "https://best.example.org/relays", At: at(50), Rank: 0},
		{Link: "https://last.example.org/relays", At: at(40), Rank: 4},
	}
	e.answers["This chart shows the number of every day."] = []sources.Origin{{Link: "https://charts.example.org/fees", At: at(5)}}
	if _, err := f.Find(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	leads := func(qs ...store.Question) []string {
		var out []string
		st.Read(func(d *store.Data) {
			for _, l := range Leads(d, store.Story{ID: "sy0", Research: &store.Research{Questions: qs}}) {
				out = append(out, fmt.Sprint(l.For, " ", l.Link))
			}
		})
		return out
	}
	want := []string{"[1] https://best.example.org/relays", "[1] https://relays.example.org/a", "[1] https://old.example.org/relays", "[2] https://charts.example.org/fees"}
	if got := leads(who, fees); !slices.Equal(got, want) {
		t.Errorf("research is given %q, want %q", got, want)
	}
	answered := who
	answered.State = store.QuestionAnswered
	if got := leads(answered, fees); !slices.Equal(got, want[3:]) {
		t.Errorf("research is given %q with the first answered, want the other's alone", got)
	}
	st.Read(func(d *store.Data) {
		if got := Leads(d, store.Story{ID: "sy0", Research: &store.Research{Questions: []store.Question{who}, Aside: true}}); got != nil {
			t.Errorf("research set aside is given %+v", got)
		}
	})
	rows := func() map[string]Row {
		t.Helper()
		listed, err := f.Searches()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]Row{}
		for _, r := range listed.Rows {
			out[r.Key] = r
		}
		return out
	}
	got := rows()
	if r := got[gapKey("sy0", fees)]; !r.Data || r.Words != fees.Text || r.From != "Blob streaming" {
		t.Errorf("the number over time is listed as %+v, want the data wanted, in the question's words", r)
	}
	if r := got[gapKey("sy0", who)]; r.Data {
		t.Errorf("a question a page answers is listed as data wanted: %+v", r)
	}
	// Opened again by a run that ended before it was answered, it is still
	// wanted, and its page is still a lead.
	fees.State = store.QuestionOpen
	asks(who, fees)
	if r := rows()[gapKey("sy0", fees)]; !r.Data {
		t.Errorf("left open, it is listed as %+v, want its data wanted still", r)
	}
	if got := leads(fees); !slices.Equal(got, want[3:]) {
		t.Errorf("research is given %q for the question left open, want its page", got)
	}
	// Answered since, it keeps its story, and its data is wanted no more.
	fees.State = store.QuestionAnswered
	asks(who, fees)
	if r := rows()[gapKey("sy0", fees)]; r.Data || r.From != "Blob streaming" {
		t.Errorf("answered since, it is listed as %+v, want no data wanted of its story", r)
	}
}
