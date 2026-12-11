package stories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// draftsOf is a drafting's answer of n drafts, numbered.
func draftsOf(n int, headline, blurb string) string {
	var ds []map[string]string
	for i := range n {
		ds = append(ds, map[string]string{"headline": fmt.Sprintf("%s %d", headline, i+1), "blurb": blurb})
	}
	b, _ := json.Marshal(map[string]any{"drafts": ds})
	return string(b)
}

// The stories in the brief get their drafts after the vote, four each,
// the first picked, see the spec's Draft. The brief has no opening
// line, and the model is never asked for one. A story out of the brief gets none, and a second run asks
// nothing more.
func TestTheStoriesInTheBriefAreDrafted(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""), item("b", "https://b.example/2", "Never", ""))
	m := &model{
		judge: func(string) string { return judgement("protocol", 4, false) },
		picks: func(string, []string) []string { return []string{"Picked"} },
	}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), nil)
	if err != nil || r.Drafted != 1 {
		t.Fatalf("result %+v, err %v", r, err)
	}
	b, _ := st.Brief(id)
	for _, s := range b.Stories {
		switch s.Headline {
		case "Picked":
			if len(s.Drafts) != 4 || s.Round != 0 || s.Picked != 0 {
				t.Errorf("drafts %+v, round %d, picked %d", s.Drafts, s.Round, s.Picked)
			}
			if d, ok := s.Chosen(); !ok || d.Headline != "Clients ship 1" {
				t.Errorf("chosen %+v", d)
			}
		default:
			if len(s.Drafts) != 0 {
				t.Errorf("a story out of the brief was drafted: %+v", s.Drafts)
			}
		}
	}
	if m.asked["opening"] != 0 {
		t.Errorf("the model was asked for an opening line %d times", m.asked["opening"])
	}
	asked := m.asked["draft"]
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if m.asked["draft"] != asked {
		t.Errorf("a run with nothing new drafted again: %v", m.asked)
	}
}

// A hand edit survives a redraft, see the spec's Build batches: the
// redraft adds a round of its own, asked with Tim's words and the drafts
// before, and leaves Tim's own wording, the round shown and the draft
// picked as they were, which are his to change.
func TestAHandEditSurvivesARedraft(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	var asked string
	m := &model{
		judge: func(string) string { return judgement("protocol", 4, false) },
		picks: func(string, []string) []string { return []string{"Picked"} },
		drafts: func(a Ask) string {
			asked = a.User
			return draftsOf(4, "Fork date set", "Client teams agreed on the date of the fork in today's call.")
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	mine := store.Draft{Headline: "My words", Blurb: "As I typed them, kept whatever the model writes next."}
	b, _ := st.Brief(id)
	story := b.Stories[0].ID
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].HandEdit, b.Stories[0].Mine, b.Stories[0].Picked = &mine, true, 2
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	round, err := e.Redraft(context.Background(), id, story, "shorter")
	if err != nil || round != 1 {
		t.Fatalf("round %d, err %v", round, err)
	}
	if !strings.Contains(asked, "Tim asks for new drafts: shorter") || !strings.Contains(asked, "Tim's own: My words") {
		t.Errorf("the redraft did not read Tim's words and his own draft:\n%s", asked)
	}
	b, _ = st.Brief(id)
	s := b.Stories[0]
	if len(s.Drafts) != 8 || s.Drafts[4].Round != 1 || s.Drafts[4].Asked != "shorter" {
		t.Errorf("drafts %+v", s.Drafts)
	}
	if s.HandEdit == nil || *s.HandEdit != mine || !s.Mine || s.Picked != 2 || s.Round != 0 {
		t.Errorf("Tim's own changed: %+v, mine %v, picked %d, round %d", s.HandEdit, s.Mine, s.Picked, s.Round)
	}
	if d, _ := s.Chosen(); d != mine {
		t.Errorf("chosen %+v, want Tim's own", d)
	}
}

// A round has as many drafts as Settings asks: the drafts the rules left
// out are asked for again, and a repeat of one the round has is not
// taken. Draft once gave two cards of four, report of 11 December 2026.
func TestARoundHasAsManyDraftsAsAsked(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	blurb := "Client teams agreed on the date of the fork in today's call."
	calls := 0
	m := &model{
		judge: func(string) string { return judgement("protocol", 4, false) },
		picks: func(string, []string) []string { return []string{"Picked"} },
		drafts: func(a Ask) string {
			calls++
			if (calls > 1 && !strings.Contains(a.User, "written already")) || (calls == 3 && !strings.Contains(a.User, "- Clients agree: ")) {
				t.Errorf("ask %d does not name the drafts the round has: %q", calls, a.User)
			}
			if calls == 1 {
				return `{"drafts":[{"headline":"Fork date set","blurb":"` + blurb + `"},{"headline":"Major fork news","blurb":"` + blurb + `"},` +
					`{"headline":"Fork day","blurb":"` + blurb + `"},{"headline":"A huge day","blurb":"` + blurb + `"}]}`
			}
			if calls == 2 {
				return `{"drafts":[{"headline":"Fork date set","blurb":"` + blurb + `"},{"headline":"Clients agree","blurb":"` + blurb + `"}]}`
			}
			return `{"drafts":[{"headline":"Date agreed","blurb":"` + blurb + `"}]}`
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	var got []string
	for _, d := range b.Stories[0].Drafts {
		got = append(got, d.Headline)
	}
	if strings.Join(got, "|") != "Fork date set|Fork day|Clients agree|Date agreed" || calls != 3 {
		t.Fatalf("drafts %v after %d asks", got, calls)
	}
}

// A draft that breaks Tim's rules is left out, and an answer with none
// left does not fit.
func TestParseDraftsKeepsTheRules(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("word ", 31)
	for _, c := range []struct {
		name, answer string
		want         int
	}{
		{"fits", draftsOf(4, "Fork date set", "Client teams agreed on the date of the fork in today's call."), 4},
		{"a long blurb is left out", `{"drafts":[{"headline":"Fork date","blurb":"` + long + `"},{"headline":"Fork date","blurb":"The teams set the date of the fork today."}]}`, 1},
		{"a long headline is left out", `{"drafts":[{"headline":"one two three four five six seven","blurb":"The teams set the date of the fork today."}]}`, 0},
		{"hype is left out", `{"drafts":[{"headline":"Major upgrade","blurb":"A major upgrade significantly impacting consensus security."},{"headline":"Fork date","blurb":"The teams set the date of the fork, Game-Changing."},{"headline":"Fork date","blurb":"The teams set the date of the fork today."}]}`, 1},
		{"none", `{"drafts":[]}`, 0},
		{"more after it", draftsOf(1, "A", "The teams set the date of the fork today.") + "{}", 0},
		{"another field", `{"drafts":[{"headline":"Fork","blurb":"The teams set the date of the fork today.","x":1}]}`, 0},
	} {
		got, err := ParseDrafts(c.answer, 30)
		if len(got) != c.want || (c.want == 0) != (err != nil) {
			t.Errorf("%s: %d drafts, err %v, want %d", c.name, len(got), err, c.want)
		}
	}
	d, _ := ParseDrafts(`{"drafts":[{"headline":"  Fork\n date set. ","blurb":"The teams\tset the date of the fork today."}]}`, 30)
	if d[0].Headline != "Fork date set" || d[0].Blurb != "The teams set the date of the fork today." {
		t.Errorf("not on one line: %+v", d)
	}
}

// The drafting reads Tim's own blurbs: what he wrote by hand and what
// went out, never a draft of a brief that did not go out.
func TestBlurbsAreTimsOwn(t *testing.T) {
	t.Parallel()
	mine := store.Draft{Headline: "Typed", Blurb: "Written by hand."}
	open := store.Brief{Order: []string{"a", "b"}, Stories: []store.Story{
		{ID: "a", HandEdit: &mine, Mine: true},
		{ID: "b", Drafts: []store.Draft{{Headline: "Only drafted", Blurb: "Never went out."}}},
	}}
	out := store.Brief{Step: store.StepSent, Order: []string{"c"}, Stories: []store.Story{
		{ID: "c", Drafts: []store.Draft{{Headline: "Went out", Blurb: "Published."}}},
		{ID: "d", Drafts: []store.Draft{{Headline: "Left out", Blurb: "Not in it."}}},
	}}
	got := Blurbs([]store.Brief{open, out})
	for _, want := range []string{"Typed: Written by hand.", "Went out: Published."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	for _, not := range []string{"Only drafted", "Left out"} {
		if strings.Contains(got, not) {
			t.Errorf("%q is no blurb of Tim's:\n%s", not, got)
		}
	}
	if Blurbs(nil) != "" {
		t.Error("blurbs before the first")
	}
}

// No model, no redraft, and Today says why.
func TestARedraftNeedsAModel(t *testing.T) {
	t.Parallel()
	st := openStore(t, time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
	if _, err := (&Editor{Store: st}).Redraft(context.Background(), "2026-12-10", "x", ""); err != ErrNoModel {
		t.Errorf("err %v", err)
	}
}

// A redraft that comes back after the brief went out writes nothing into
// it: the model is held while the brief is sent, and its round is
// refused with store.ErrOut, as the review of 11 December 2026 found a
// drafting running at the send could write into what went out.
func TestARedraftAfterTheSendWritesNothing(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	m := &model{
		judge: func(string) string { return judgement("protocol", 4, false) },
		picks: func(string, []string) []string { return []string{"Picked"} },
	}
	if _, err := (&Editor{Store: st, Model: m.ask}).Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	story, drafts := b.Stories[0].ID, len(b.Stories[0].Drafts)
	ask, asked, release := held(m, "draft")
	done := make(chan error, 1)
	go func() {
		_, err := (&Editor{Store: st, Model: ask}).Redraft(context.Background(), id, story, "")
		done <- err
	}()
	<-asked
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Step = store.StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-done; !errors.Is(err, store.ErrOut) {
		t.Errorf("the redraft after the send answered %v, want store.ErrOut", err)
	}
	if b, _ = st.Brief(id); len(b.Stories[0].Drafts) != drafts {
		t.Errorf("the sent story went from %d drafts to %d", drafts, len(b.Stories[0].Drafts))
	}
}

func FuzzParseDrafts(f *testing.F) {
	f.Add(draftsOf(4, "Fork date set", "Client teams agreed on the date of the fork in today's call."))
	f.Add(`{"drafts":[{"headline":"\u202eA","blurb":"` + strings.Repeat("x", 300) + `"}]}`)
	f.Add(`{"drafts":null}`)
	f.Fuzz(func(t *testing.T, answer string) {
		ds, err := ParseDrafts(answer, 40)
		if err != nil {
			return
		}
		for _, d := range ds {
			if d.Headline == "" || strings.ContainsAny(d.Headline+d.Blurb, "\n\r\t") || words(d.Blurb) > 40 || words(d.Headline) > draftHeadlineWords {
				t.Errorf("a draft that breaks the rules: %+v", d)
			}
		}
	})
}
