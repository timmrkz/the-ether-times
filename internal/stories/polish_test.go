package stories

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// mineTaken is Tim's own wording after he dragged a sentence of another
// draft into the one he picked: two sentences of one, one of another,
// with numbers of both.
var mineTaken = store.Draft{
	Headline: "Rattle checks 570k signatures",
	Blurb:    "The Rattle tool has verified 570k leanSPHINCS signatures. It synced a devnet of 37,045 blocks. The Ethereum Foundation supports a mainnet release in Q1 2027.",
}

// polishing is a story drafted once, with Tim's own wording typed into
// its third draft and picked, the way a sentence dragged in leaves it.
func polishing(t *testing.T) (*Editor, *store.Store, string, string) {
	t.Helper()
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	m := &model{judge: func(string) string { return judgement("protocol", 4) }}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := runTaking(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	story := b.Stories[0].ID
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		// The drafts his wording came from: two sentences of the third,
		// the last of the first.
		s := &b.Stories[0]
		s.Drafts = []store.Draft{
			{Headline: "Foundation backs Rattle", Blurb: "Rattle is a tool that checks post-quantum signatures. The Ethereum Foundation supports a mainnet release in Q1 2027."},
			{Headline: "Rattle grows", Blurb: "The Rattle tool keeps growing, its makers say."},
			{Headline: "Rattle checks 570k signatures", Blurb: "The Rattle tool has verified 570k leanSPHINCS signatures. It synced a devnet of 37,045 blocks."},
		}
		two, mine := 2, mineTaken
		s.HandEdit, s.EditOf, s.Mine, s.Picked, s.Round = &mine, &two, true, 2, 0
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return e, st, id, story
}

// polisher answers a polish with each of answers in turn, the last
// again once they run out, and a look of the fact check at a polish with
// checks the same way, every sentence right when there are none, and its
// mending from instead. It keeps each ask.
type polisher struct {
	mu       sync.Mutex
	answers  []string
	checks   []map[string]ruling
	instead  map[string]string
	polishes []Ask
	checked  []Ask
}

func (p *polisher) ask(ctx context.Context, a Ask) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if mends(a) {
		return put(a, p.instead), nil
	}
	if ofNumbers(a) {
		if len(p.checks) == 0 {
			return ruled(a, nil), nil
		}
		return ruled(a, p.checks[min(len(p.checked)+1, len(p.checks))-1]), nil
	}
	if looks(a) {
		p.checked = append(p.checked, a)
		if len(p.checks) == 0 {
			return ruled(a, nil), nil
		}
		return ruled(a, p.checks[min(len(p.checked), len(p.checks))-1]), nil
	}
	p.polishes = append(p.polishes, a)
	return p.answers[min(len(p.polishes), len(p.answers))-1], nil
}

func polished(blurb string) string { return fmt.Sprintf(`{"blurb":%q}`, blurb) }

// kept keeps every number of mineTaken, in another order.
var keptAll = polished("The Ethereum Foundation supports a mainnet release in Q1 2027. Its Rattle tool has verified 570k leanSPHINCS signatures and synced a devnet of 37,045 blocks.")

// Write on Tim's own wording polishes it, and only it, as he asked on 20
// December 2026: one ask of his headline and blurb that thinks first,
// then a check of the polish against his words alone. It is for his
// card, by the draft it stands on and the words it had, and the story
// stays as it is until review.Polished: no draft is written, issue 417.
func TestDraftPolishesYourOwnWording(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	p := &polisher{answers: []string{keptAll}}
	e.Model = p.ask
	was, _ := st.Brief(id)
	got, took, err := e.Polish(context.Background(), id, story)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.polishes) != 1 || len(p.checked) != 1 || took.DraftAsks != 1 || took.FactChecks != 2 {
		t.Fatalf("%d polishes and %d checks asked, %+v, want one of each, the check read twice", len(p.polishes), len(p.checked), took)
	}
	ask := p.polishes[0]
	if !strings.Contains(ask.User, "Tim's blurb:\n"+mineTaken.Blurb) || !strings.Contains(ask.User, "Tim's headline: "+mineTaken.Headline) || ask.Think != polishThink {
		t.Errorf("the polish did not read his wording, thinking first:\n%s", ask.User)
	}
	if strings.Contains(ask.User, "Picked") {
		t.Errorf("the polish read the story's items, not his wording alone:\n%s", ask.User)
	}
	if !strings.Contains(p.checked[0].User, "Tim's blurb: "+mineTaken.Headline) || !strings.Contains(p.checked[0].System, "his blurb, which is its one source") {
		t.Errorf("the check did not read the polish against his words:\n%s", p.checked[0].User)
	}
	if got.At != 2 || got.His == nil || *got.His != mineTaken || !strings.HasPrefix(got.Draft.Blurb, "The Ethereum Foundation supports") {
		t.Errorf("the polish is %+v, want the model's words for his card on the third draft", got)
	}
	if strings.Contains(ask.Schema, "headline") || got.Draft.Headline != mineTaken.Headline {
		t.Errorf("the headline is %q, asked for with %s, want his kept and none asked for", got.Draft.Headline, ask.Schema)
	}
	if got.Draft.From != (store.Words{Headline: mineTaken.Headline, Blurb: mineTaken.Blurb}) {
		t.Errorf("the polish says it is from %+v, want his words before", got.Draft.From)
	}
	if now, _ := st.Brief(id); !reflect.DeepEqual(now.Stories, was.Stories) {
		t.Errorf("the polish changed the story before it was put on its card:\n%+v\nwas\n%+v", now.Stories, was.Stories)
	}
}

// A polish that loses a number of Tim's is kept, and counted thin, never
// asked again for it, as Tim asked on 20 December 2026: asking again
// for a fact left out cost seconds and wrote no better.
func TestAPolishThatLosesANumberIsKept(t *testing.T) {
	t.Parallel()
	e, _, id, story := polishing(t)
	lost := polished("The Ethereum Foundation supports a mainnet release in Q1 2027. Its Rattle tool has verified 570k leanSPHINCS signatures and synced a devnet.")
	p := &polisher{answers: []string{lost, keptAll}}
	e.Model = p.ask
	got, took, err := e.Polish(context.Background(), id, story)
	if err != nil || len(p.polishes) != 1 || took.Thin != 1 {
		t.Fatalf("err %v, %d polishes asked, %+v, want one, counted thin", err, len(p.polishes), took)
	}
	if d := got.Draft; d.Blurb != "The Ethereum Foundation supports a mainnet release in Q1 2027. Its Rattle tool has verified 570k leanSPHINCS signatures and synced a devnet." {
		t.Errorf("the polish kept is %q", d.Blurb)
	}
}

// A polish with hype his words do not have is asked again once, without
// thinking, as every ask again is.
func TestAPolishWithHypeIsAskedAgain(t *testing.T) {
	t.Parallel()
	e, _, id, story := polishing(t)
	hyped := polished("In a major step, the Rattle tool has verified 570k leanSPHINCS signatures and synced a devnet of 37,045 blocks, and a mainnet release in Q1 2027 has support.")
	p := &polisher{answers: []string{hyped, keptAll}}
	e.Model = p.ask
	if _, _, err := e.Polish(context.Background(), id, story); err != nil {
		t.Fatal(err)
	}
	if len(p.polishes) != 2 || len(p.checked) != 1 {
		t.Fatalf("%d polishes and %d checks asked, want two and a check of the one kept", len(p.polishes), len(p.checked))
	}
	if again := p.polishes[1]; !strings.Contains(again.User, "a word of hype") || strings.Contains(again.User, "lost these numbers") || again.Think != 0 {
		t.Errorf("the ask again did not say the hype alone, or thought:\n%s", again.User)
	}
}

// A sentence of a polish that says what Tim's words do not, a cause tied
// between two of his facts in the test of 20 December 2026, is put right in
// it, with no second polish. One that is still surely wrong is marked, for
// him to see.
func TestAClaimAPolishAddsIsPutRight(t *testing.T) {
	t.Parallel()
	const his = "The Ethereum Foundation supports a mainnet release in Q1 2027."
	led := polished("The Rattle tool has verified 570k leanSPHINCS signatures and synced a devnet of 37,045 blocks. This led the Foundation to a release in Q1 2027.")
	for _, c := range []struct {
		checks []map[string]ruling
		ends   string
		marks  string
	}{
		{[]map[string]ruling{{"This led": wrong}, nil}, his, ""},
		{[]map[string]ruling{{"This led": wrong}, {"supports": wrong}}, his, his},
	} {
		e, _, id, story := polishing(t)
		p := &polisher{answers: []string{led}, checks: c.checks, instead: map[string]string{"This led": his}}
		e.Model = p.ask
		got, took, err := e.Polish(context.Background(), id, story)
		if err != nil || len(p.polishes) != 1 || took.Mended != 1 {
			t.Fatalf("err %v, %d polishes asked, %+v, want one polish put right", err, len(p.polishes), took)
		}
		if d := got.Draft; !strings.HasSuffix(d.Blurb, " blocks. "+c.ends) || d.Unstated != c.marks {
			t.Errorf("the polish is %q marked %q, want it to end %q marked %q", d.Blurb, d.Unstated, c.ends, c.marks)
		}
	}
}

// A polish with a number his words do not state is kept, never thrown away
// for a wrong fact, as Tim asked on 20 December 2026: the number is marked
// on its card, with those marked on the draft under it that it still
// states.
func TestAPolishKeepsItsMadeUpNumberMarked(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].Drafts[2].Unstated = "570k"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	made := polished("The Rattle tool has verified 570k leanSPHINCS signatures, up from 400k, and synced a devnet of 37,045 blocks. The Ethereum Foundation supports a mainnet release in Q1 2027.")
	p := &polisher{answers: []string{made}}
	e.Model = p.ask
	got, took, err := e.Polish(context.Background(), id, story)
	if err != nil || len(p.polishes) != 1 || took.Made != 1 {
		t.Fatalf("err %v, asked %d times, %+v, want one ask and one draft with a number made up", err, len(p.polishes), took)
	}
	// 400k made up by the polish, 570k marked on the draft under his
	// card and kept by the polish.
	if d := got.Draft; !strings.Contains(d.Blurb, "up from 400k") || d.Unstated != "400k\n570k" {
		t.Errorf("kept %q marked %q, want the polish with 400k and 570k marked", d.Blurb, d.Unstated)
	}
	// Polished again, 400k is in his words now and still marked.
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].HandEdit = &got.Draft
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.Model = (&polisher{answers: []string{polished("Up from 400k, the Rattle tool has verified 570k leanSPHINCS signatures.")}}).ask
	if again, _, err := e.Polish(context.Background(), id, story); err != nil || again.Draft.Unstated != "400k\n570k" {
		t.Errorf("polished again it marks %q, err %v, want 400k and 570k still", again.Draft.Unstated, err)
	}
}

// Of two polishes with hype, the one that lost fewer of
// Tim's numbers is kept: in the run of 20 December 2026 the one kept
// dropped his Q1 2027.
func TestOfTwoAlikeThePolishKeepingHisNumbersWins(t *testing.T) {
	t.Parallel()
	e, _, id, story := polishing(t)
	lost := polished("In a major step, the Rattle tool has verified many leanSPHINCS signatures and synced a devnet. The Ethereum Foundation supports it.")
	all := strings.Replace(keptAll, "synced", "in a major step synced", 1)
	p := &polisher{answers: []string{lost, all}}
	e.Model = p.ask
	got, took, err := e.Polish(context.Background(), id, story)
	if err != nil || took.Thin != 0 {
		t.Fatalf("err %v, %+v, want the polish that kept every number", err, took)
	}
	if d := got.Draft; !strings.Contains(d.Blurb, "570k") {
		t.Errorf("kept %q, want the polish that kept his numbers", d.Blurb)
	}
}

// Polish is behind Write's icon on every story, as Tim asked on 21
// December 2026, so a draft of the model's picked is polished too, for
// its own card. It shows Write first, Polishes false. His words on that
// card, there when the model's Original is picked, go with the polish.
func TestADraftOfTheModelsPickedIsPolished(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		picked int
		his    *store.Draft
	}{{0, nil}, {2, &mineTaken}} {
		e, st, id, story := polishing(t)
		if err := st.UpdateBrief(id, func(b *store.Brief) error {
			b.Stories[0].Mine, b.Stories[0].Picked = false, c.picked
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		b, _ := st.Brief(id)
		if Polishes(b.Stories[0]) {
			t.Errorf("picked %d: a draft of the model's picked shows Polish first", c.picked)
		}
		draft := b.Stories[0].Drafts[c.picked]
		p := &polisher{answers: []string{keptAll}}
		e.Model = p.ask
		got, _, err := e.Polish(context.Background(), id, story)
		if err != nil {
			t.Fatalf("picked %d: %v", c.picked, err)
		}
		if len(p.polishes) == 0 || !strings.Contains(p.polishes[0].User, draft.Blurb) || strings.Contains(p.polishes[0].User, mineTaken.Blurb) {
			t.Errorf("picked %d: the polish did not read the draft picked:\n%s", c.picked, p.polishes[0].User)
		}
		if got.At != c.picked || !reflect.DeepEqual(got.His, c.his) {
			t.Errorf("picked %d: the polish is for the card on %d with his words %+v, want %+v", c.picked, got.At, got.His, c.his)
		}
	}
}

// A polish that says what the card says already, however its lines run,
// is said to, and not put on the card as if it had changed.
func TestAPolishThatChangesNothingSaysSo(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	lines := mineTaken
	lines.Blurb = strings.Replace(lines.Blurb, ". It", ".\nIt", 1)
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].HandEdit = &lines
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.Model = (&polisher{answers: []string{polished(mineTaken.Blurb)}}).ask
	if _, _, err := e.Polish(context.Background(), id, story); !errors.Is(err, ErrPolishedAlready) {
		t.Errorf("err %v, want ErrPolishedAlready", err)
	}
}

// A story with no drafts has no card to polish.
func TestAStoryWithNoDraftsHasNothingToPolish(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		s := &b.Stories[0]
		s.Drafts, s.HandEdit, s.EditOf, s.Mine, s.Picked = nil, nil, nil, false, 0
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.Model = (&polisher{answers: []string{keptAll}}).ask
	if _, _, err := e.Polish(context.Background(), id, story); !errors.Is(err, ErrNothingToPolish) {
		t.Errorf("err %v, want ErrNothingToPolish", err)
	}
}

// Polish leaves the headline alone, as Tim asked on 22 December 2026,
// when it had changed his and he pasted his own back: his own words stay
// as he typed them, however long, and so does the headline of a draft of
// the model's.
func TestAPolishKeepsTheHeadlineWordForWord(t *testing.T) {
	t.Parallel()
	const his = "Devnet for the next fork live,  as its client teams tell it, in a major step"
	for _, mine := range []bool{true, false} {
		e, st, id, story := polishing(t)
		if err := st.UpdateBrief(id, func(b *store.Brief) error {
			s := &b.Stories[0]
			s.Mine, s.HandEdit.Headline, s.Drafts[2].Headline = mine, his, his
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		p := &polisher{answers: []string{keptAll}}
		e.Model = p.ask
		got, _, err := e.Polish(context.Background(), id, story)
		if err != nil || len(p.polishes) != 1 {
			t.Fatalf("his own %v: err %v, asked %d times, want once", mine, err, len(p.polishes))
		}
		if got.Draft.Headline != his || !strings.HasPrefix(got.Draft.Blurb, "The Ethereum Foundation supports") {
			t.Errorf("his own %v: the polish is %q over %q, want the headline as it was over the new blurb", mine, got.Draft.Headline, got.Draft.Blurb)
		}
	}
}

// A polish keeps a cashtag and a tag of his, which it wrote as plain
// names on 23 December 2026: the model is told so, and one it left out
// still gets its mark back where its name stands.
func TestAPolishKeepsHisCashtagsAndTags(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	if err := st.Update(func(d *store.Data) error {
		d.Tags = append(d.Tags, &store.Tag{ID: 1, Name: "Securitize", X: "Securitize"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].HandEdit.Blurb = "@Securitize takes $USDC for its funds. The funds hold 570k notes."
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	p := &polisher{answers: []string{polished("Funds of Securitize, which hold 570k notes, now take USDC.")}}
	e.Model = p.ask
	got, _, err := e.Polish(context.Background(), id, story)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Funds of @Securitize, which hold 570k notes, now take $USDC."; got.Draft.Blurb != want {
		t.Errorf("the polish is %q, want %q", got.Draft.Blurb, want)
	}
	if !strings.Contains(p.polishes[0].System, "write it with its mark once") {
		t.Error("the model is not told to keep the marks")
	}
}

// The numbers of Tim's that a polish lost are each said once, in his
// order, however they are written.
func TestLostFigures(t *testing.T) {
	t.Parallel()
	mine := store.Draft{Headline: "Aave loses $1.5B", Blurb: "Its rate fell from 50 % to 12.26 % on 3 December, and 37,045 blocks, 50 % of them, synced."}
	for _, c := range []struct {
		blurb string
		want  []string
	}{
		{"Aave lost $1.5B. Its rate fell from 50 % to 12.26 % on 3 December, and 37,045 blocks synced.", nil},
		{"Aave lost money. Its rate fell to 12.26 % in December, and 37045 blocks synced.", []string{"1.5", "50", "3", "37,045"}},
	} {
		if got := lostFigures(mine, store.Draft{Headline: "Aave", Blurb: c.blurb}); !slices.Equal(got, c.want) {
			t.Errorf("%q lost %q, want %q", c.blurb, got, c.want)
		}
	}
}

func FuzzParsePolish(f *testing.F) {
	f.Add(keptAll)
	f.Add(`{"blurb":" "}`)
	f.Add(`{"headline":"A headline","blurb":"A blurb."}`)
	f.Add(`{"blurb":"The blurb,\n on two lines."} more`)
	f.Fuzz(func(t *testing.T, answer string) {
		blurb, err := ParsePolish(answer)
		if err != nil {
			return
		}
		if blurb == "" || blurb != oneLine(blurb) || len([]rune(blurb)) > polishMost {
			t.Errorf("read %q", blurb)
		}
	})
}
