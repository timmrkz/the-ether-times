package memory

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// reader is a language model that has read which story goes on from which, by
// their headlines, and what it was asked of.
type reader struct {
	on    map[string]string
	asked []string
	fails error
	// unfit is the story it gives no answer that fits for.
	unfit string
}

func (r *reader) model(_ context.Context, a stories.Ask) (string, error) {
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

func (w *world) grow(r *reader, grown func()) error {
	return w.Grow(w.t.Context(), r.model, func(context.Context) (func(), error) { return func() {}, nil }, grown)
}

// What the model reads links stories Today does not, with no word of the user's.
// Each story is read once, a stop keeps what was read, and the user's word
// stands over it.
func TestItGrowsByWhatTheModelReads(t *testing.T) {
	vote, end := told{id: "vote", words: "lender Acme asks holders vote"}, told{id: "end", words: "bridge holders vote closes early"}
	fees := told{id: "fees", words: "lender Acme asks holders fees"}
	w := newWorld(t)
	w.day(vote)
	w.day(end)
	w.day(fees)
	w.place()
	if p := w.shows(); p.Left != 2 || p.All != 2 {
		t.Fatalf("before it grows %d of %d are left, want the 2 with an earlier one near them", p.Left, p.All)
	}
	if g := w.guess("vote/fees"); g.Taught != Yes || g.Today != Yes {
		t.Fatalf("before it grows the app guesses as Today does: %+v", g)
	}
	r := &reader{on: map[string]string{end.words: vote.words}}
	stop := errors.New("stopped")
	r.fails = stop
	if err := w.grow(r, func() { t.Error("a story that failed was kept") }); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	r.fails, r.asked = nil, nil
	// The second ask fails, so the first is kept.
	if err := w.grow(r, func() { r.fails = stop }); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	if p := w.shows(); p.Left != 1 || !slices.Equal(r.asked, []string{fees.words, end.words}) {
		t.Fatalf("stopped after the newest story %d are left, and it was asked of %q", p.Left, r.asked)
	}
	r.fails, r.asked = nil, nil
	if err := w.grow(r, func() {}); err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); p.Left != 0 || p.Own != 1 || p.New != 1 || p.Lines != 1 || !slices.Equal(r.asked, []string{end.words}) {
		t.Errorf("grown it is %+v, and it was asked of %q", p, r.asked)
	}
	if g := w.guess("vote/end"); g.Taught != Yes || g.Own != Yes || g.Today != No {
		t.Errorf("two the model linked: %+v", g)
	}
	w.place()
	if p := w.shows(); p.Own != 1 || p.Left != 0 {
		t.Errorf("placed again it is %+v", p)
	}
	w.today("vote", "end", store.SaidApart)
	if p := w.shows(); p.Lines != 0 {
		t.Errorf("two the user kept apart are linked still: %+v", p)
	}
}

// One story whose answer does not fit stops none of the others, and is read the
// next time, as Grow ended after four stories on 29 December 2026.
func TestAnAnswerThatDoesNotFitStopsNoOther(t *testing.T) {
	vote, end := told{id: "vote", words: "lender Acme asks holders vote"}, told{id: "end", words: "bridge holders vote closes early"}
	fees := told{id: "fees", words: "lender Acme asks holders fees"}
	w := newWorld(t)
	w.day(vote)
	w.day(end)
	w.day(fees)
	w.place()
	kept := 0
	r := &reader{on: map[string]string{end.words: vote.words}, unfit: fees.words}
	if err := w.grow(r, func() { kept++ }); err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); kept != 1 || p.Left != 1 || p.Own != 1 {
		t.Fatalf("with one that does not fit %d are kept, and it is %+v", kept, p)
	}
	r.unfit = ""
	if err := w.grow(r, func() { kept++ }); err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); kept != 2 || p.Left != 0 {
		t.Errorf("grown again %d are kept, and it is %+v", kept, p)
	}
}

// Two that Today joins and the model read as two matters are asked of among the
// first, since the answer says which of the two is right.
func TestAModelsNoStandsOverTodaysRule(t *testing.T) {
	w := newWorld(t)
	w.day(told{id: "vote", words: "lender Acme asks holders vote"})
	w.day(told{id: "fees", words: "lender Acme asks holders fees"})
	w.place()
	if err := w.grow(&reader{}, func() {}); err != nil {
		t.Fatal(err)
	}
	g := w.guess("vote/fees")
	if g.Taught != No || g.Own != No || g.Today != Yes || !slices.Equal(g.Through, []string{"fees", "vote"}) {
		t.Errorf("the app guesses %+v", g)
	}
	if err := w.say("vote/fees", No); err != nil {
		t.Fatal(err)
	}
	if s := w.shows().Score; s.Differ != 1 || s.Won != 1 {
		t.Errorf("a no of the model's that the user gives too counts %+v", s)
	}
}
