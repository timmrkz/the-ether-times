package discover

import (
	"context"
	"slices"
	"strings"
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
	a.story.Research = &store.Research{Core: "Rollups post blobs.", Questions: []store.Question{
		{ID: 1, Text: "What share of blobs do rollups post?", State: store.QuestionUnfound},
		{ID: 2, Text: "Who built it?", State: store.QuestionAnswered},
		{ID: 3, Text: "How did fees move over a year?", State: store.QuestionDead},
		{ID: 4, Text: "Still asked", State: store.QuestionOpen},
		{ID: 5, Text: "Set aside", State: store.QuestionAside},
		{ID: 6, Text: "   ", State: store.QuestionDead},
	}}
	b := story("Gas limit", store.Item{ID: "i2", At: now})
	b.story.Research = &store.Research{Questions: []store.Question{{ID: 1, Text: "When is the next raise?", State: store.QuestionUnfound}}}
	unresearched := story("Quiet", store.Item{ID: "i3", At: now})
	ks := []keptStory{a, b, unresearched}
	var keys []string
	for _, g := range gapAsk(ks, nil, nil, now, MaxGaps) {
		keys = append(keys, g.story)
		if g.way != store.SearchGap || g.made != "Blob streaming" && g.made != "Gas limit" {
			t.Errorf("%s is a %q search made from %q", g.story, g.way, g.made)
		}
	}
	if want := []string{gapKey("Blob streaming", 1), gapKey("Blob streaming", 3), gapKey("Gas limit", 1)}; !slices.Equal(keys, want) {
		t.Errorf("gaps %q, want %q", keys, want)
	}
	if got := gapAsk(ks, nil, nil, now, 1); len(got) != 1 {
		t.Errorf("%d gaps with room for one", len(got))
	}
	looked := map[string]time.Time{originKey(gapKey("Blob streaming", 1)): now}
	paused := map[string]bool{gapKey("Blob streaming", 3): true}
	if got := gapAsk(ks, looked, paused, now, MaxGaps); len(got) != 1 || got[0].story != gapKey("Gas limit", 1) {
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
	briefs, err := st.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	err = st.UpdateBrief(briefs[0], func(b *store.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == "sy0" {
				b.Stories[i].Research = &store.Research{Questions: []store.Question{
					{ID: 1, Text: share, State: store.QuestionUnfound},
					{ID: 2, Text: guess, State: store.QuestionDead},
				}}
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
		for _, q := range []int{1, 2} {
			if _, ok := d.Looked[originKey(gapKey("sy0", q))]; !ok {
				t.Errorf("gap %d was not noted as asked", q)
			}
		}
		if g := d.Search(gapKey("sy0", 2)); g == nil || g.Failed != NoPageFails || g.Way != store.SearchGap {
			t.Errorf("Searches keeps the guess as %+v, want it said no page would answer it", g)
		}
	})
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
	a.story.Research = &store.Research{Maker: "The Lido team", Questions: []store.Question{{ID: 1, Text: "?", State: store.QuestionDead}}}
	b := story("Aave", store.Item{ID: "j", At: now})
	b.story.Research = &store.Research{Maker: "Aave", Questions: []store.Question{{ID: 1, Text: "?", State: store.QuestionAnswered}}}
	if got := gapMakers([]keptStory{a, b}); len(got) != 1 || !got["lido"] {
		t.Errorf("makers with gaps %v, want Lido alone", got)
	}
}
