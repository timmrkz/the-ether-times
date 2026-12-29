package memory

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// knower answers which story one goes on from as reader does, and picks the
// sentence that holds needs, or none.
type knower struct {
	reader
	needs string
	read  []string
}

func (k *knower) model(ctx context.Context, a stories.Ask) (string, error) {
	if a.Name != "what was known before" {
		return k.reader.model(ctx, a)
	}
	_, list, _ := strings.Cut(a.User, "The sentences:\n")
	k.read = strings.Split(list, "\n")[:len(a.Choices)-1]
	odds := make([]float64, len(a.Choices))
	at := 0
	for i, s := range k.read {
		if k.needs != "" && strings.Contains(s, k.needs) {
			at = i + 1
		}
	}
	odds[at] = 1
	out, err := json.Marshal([][]float64{odds})
	return string(out), err
}

func (w *world) before(k *knower, brief string, now told) Before {
	w.t.Helper()
	out, err := w.Before(w.t.Context(), points, k.model, store.Told{Brief: brief, Story: now.id, Headline: now.words}, func() time.Time { return noon })
	if err != nil {
		w.t.Fatal(err)
	}
	return out
}

// facts keeps what research found for the story id of brief.
func (w *world) facts(brief, id string, facts ...store.Fact) {
	w.t.Helper()
	if err := w.Store.UpdateBrief(brief, func(b *store.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].ID == id {
				b.Stories[i].Research.Facts = facts
			}
		}
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
}

func ids(of []store.Told) string {
	var out []string
	for _, t := range of {
		out = append(out, t.Story)
	}
	return strings.Join(out, " ")
}

// A story researched is linked to the one it goes on from with nobody pressing
// anything, is told what its reader needs of it in the words of its page, and is
// asked of once.
func TestAStoryIsHandedWhatWasKnownBefore(t *testing.T) {
	w := newWorld(t)
	vote, end := told{id: "vote", words: "lender Acme asks holders vote"}, told{id: "end", words: "holders of Acme bridge vote closes early"}
	first := w.day(vote)
	second := w.day(end)
	w.facts(first, "vote",
		store.Fact{ID: 1, Quote: "The vote was opened after the bridge lost its keys.", Page: pageOf("vote")},
		store.Fact{ID: 2, Quote: "Another team, which the page never names, lost money too.", Page: pageOf("vote"), Unnamed: []string{"Acme"}},
		store.Fact{ID: 3, Quote: "Too short.", Page: pageOf("vote")},
		store.Fact{ID: 4, Quote: "Holders vote on the bridge until the first of March.", Page: pageOf("vote")},
		store.Fact{ID: 5, Quote: "The team had to outbid the attacker twice first.", Page: pageOf("zeta")},
		store.Fact{ID: 6, Quote: "Nobody kept the page this one was read on.", Page: pageOf("gone")},
		store.Fact{ID: 7, Quote: "Here Acme is named by the words themselves.", Page: pageOf("gone")},
	)
	published := noon.Add(-time.Hour)
	if err := w.Store.AddPages(first, "vote", []store.ResearchPage{{Link: pageOf("vote"), Text: "Holders of Acme vote.", Day: published}, {Link: pageOf("zeta"), Text: "Zeta votes."}}); err != nil {
		t.Fatal(err)
	}
	// The new story's own page says the last of them already. Research read the
	// earlier story itself too, which its drafts are never given.
	if err := w.Store.AddPages(second, "end", []store.ResearchPage{
		{Link: pageOf("end"), Text: "Holders vote on the bridge until the first of March. It closed."},
		{Link: "brief:" + first + "/vote", Text: "The vote was opened after the bridge lost its keys."},
	}); err != nil {
		t.Fatal(err)
	}
	k := &knower{reader: reader{on: map[string]string{end.words: vote.words}}, needs: "lost its keys"}
	got := w.before(k, second, end)
	want := store.Known{Brief: first, Story: "vote", Fact: 1, Quote: "The vote was opened after the bridge lost its keys.", Page: pageOf("vote"), Day: published}
	if !got.Asked || ids(got.From) != "vote" || ids(got.Line) != "vote" || got.Known == nil || *got.Known != want {
		t.Fatalf("what came before is %+v, known %+v, want %+v", got, got.Known, want)
	}
	if len(k.read) != 2 {
		t.Errorf("the model picked from %q, want the two sentences that stand alone and are new", k.read)
	}
	k.asked, k.needs = nil, ""
	if got := w.before(k, second, end); got.Asked || len(k.asked) != 0 || ids(got.From) != "vote" || got.Known != nil {
		t.Errorf("the second time it is %+v, and it was asked of %q", got, k.asked)
	}
	// Taken out by the user, it is of its storyline no more.
	w.today("vote", "end", store.SaidApart)
	if apart, err := w.Apart("end", "vote"); err != nil || !apart {
		t.Errorf("the two are apart %v, %v", apart, err)
	}
	if got := w.before(k, second, end); len(got.Line) != 0 {
		t.Errorf("the user took it out, and it goes on from %s still", ids(got.Line))
	}
}

// A dashboard lists many, so that it names both stories says of no number whose
// it is: only a sentence that names the new one itself is handed on.
func TestADashboardsNumberIsHandedOnlyToWhomItNames(t *testing.T) {
	w := newWorld(t)
	vote, end := told{id: "vote", words: "lender Acme asks holders vote"}, told{id: "end", words: "holders of Acme bridge vote closes early"}
	first := w.day(vote)
	second := w.day(end)
	const board = "https://defillama.com/fees/chain/ethereum"
	w.facts(first, "vote",
		store.Fact{ID: 1, Quote: "In the 30 days before: $1.28 million, 11th.", Page: board},
		store.Fact{ID: 2, Quote: "Fees paid on Ethereum: Acme took $1.39 million in November.", Page: board},
	)
	if err := w.Store.AddPages(first, "vote", []store.ResearchPage{{Link: board, Text: "Zeta $3.25 million. Acme $1.73 million."}}); err != nil {
		t.Fatal(err)
	}
	k := &knower{reader: reader{on: map[string]string{end.words: vote.words}}, needs: "$1.28 million"}
	if got := w.before(k, second, end); got.Known != nil || len(k.read) != 1 || !strings.Contains(k.read[0], "Acme took $1.39 million") {
		t.Errorf("the model picked from %q and %+v is handed on, want the one that names Acme to pick from", k.read, got.Known)
	}
}

// The links there are find a story further away: the third day of a storyline is
// near its second alone, and is handed what was found on the first.
func TestALinkMakesTheNextStoryEasierToPlace(t *testing.T) {
	w := newWorld(t)
	vote, end := told{id: "vote", words: "lender Acme asks holders vote"}, told{id: "end", words: "holders of Acme bridge vote closes early"}
	third := told{id: "third", words: "users of Acme bridge closes early for good"}
	first := w.day(vote)
	second := w.day(end)
	last := w.day(third)
	w.facts(first, "vote", store.Fact{ID: 1, Quote: "The vote was opened after the bridge lost its keys.", Page: pageOf("vote")})
	if err := w.Store.AddPages(first, "vote", []store.ResearchPage{{Link: pageOf("vote"), Text: "Holders of Acme vote on the bridge."}}); err != nil {
		t.Fatal(err)
	}
	k := &knower{reader: reader{on: map[string]string{end.words: vote.words, third.words: end.words}}, needs: "lost its keys"}
	w.before(k, second, end)
	got := w.before(k, last, third)
	if ids(got.From) != "end" || ids(got.Line) != "end vote" || got.Known == nil || got.Known.Story != "vote" {
		t.Errorf("it goes on from %q in the line %q and is handed %+v", ids(got.From), ids(got.Line), got.Known)
	}
	// With nobody asked the links say the same.
	from, err := w.From(t.Context(), points, store.Told{Brief: last, Story: "third", Headline: third.words})
	if err != nil || ids(from) != "end" {
		t.Errorf("by the links alone it goes on from %q, %v", ids(from), err)
	}
}

// What a story is handed is held to what the model answers: none, an answer that
// does not fit and a model that is gone hand nothing on.
func TestNothingIsHandedOnWithoutAnAnswer(t *testing.T) {
	vote, end := told{id: "vote", words: "lender Acme asks holders vote"}, told{id: "end", words: "holders of Acme bridge vote closes early"}
	w := newWorld(t)
	w.day(vote)
	second := w.day(end)
	if got := w.before(&knower{}, second, end); !got.Asked || len(got.From) != 0 || got.Known != nil {
		t.Errorf("a story that goes on from none is %+v", got)
	}
	w = newWorld(t)
	w.day(vote)
	second = w.day(end)
	if got := w.before(&knower{reader: reader{unfit: end.words}}, second, end); got.Asked || len(got.From) != 0 {
		t.Errorf("after an answer that does not fit it is %+v", got)
	}
	gone := errors.New("the model is gone")
	k := &knower{reader: reader{fails: gone}}
	if _, err := w.Before(t.Context(), points, k.model, store.Told{Brief: second, Story: "end", Headline: end.words}, func() time.Time { return noon }); !errors.Is(err, gone) {
		t.Errorf("a model that is gone says %v", err)
	}
	if got, err := w.Before(t.Context(), nil, k.model, store.Told{Brief: second, Story: "end", Headline: end.words}, nil); err != nil || got.Asked {
		t.Errorf("without an embedding model it is %+v, %v", got, err)
	}
}
