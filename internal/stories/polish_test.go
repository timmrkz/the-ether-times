package stories

import (
	"context"
	"errors"
	"fmt"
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
// again once they run out, and the check of a polish with checks the
// same way, every polish backed when there are none. It keeps each ask.
type polisher struct {
	mu       sync.Mutex
	answers  []string
	checks   []string
	polishes []Ask
	checked  []Ask
}

func (p *polisher) ask(ctx context.Context, a Ask) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if strings.Contains(a.Schema, `"unbacked"`) {
		p.checked = append(p.checked, a)
		if len(p.checks) == 0 {
			return `{"unbacked":[]}`, nil
		}
		return p.checks[min(len(p.checked), len(p.checks))-1], nil
	}
	p.polishes = append(p.polishes, a)
	return p.answers[min(len(p.polishes), len(p.answers))-1], nil
}

func polished(headline, blurb string) string {
	return fmt.Sprintf(`{"headline":%q,"blurb":%q}`, headline, blurb)
}

// kept keeps every number of mineTaken, in another order.
var keptAll = polished("Rattle checks 570k signatures", "The Ethereum Foundation supports a mainnet release in Q1 2027. Its Rattle tool has verified 570k leanSPHINCS signatures and synced a devnet of 37,045 blocks.")

// Draft on Tim's own wording polishes it, and only it, as he asked on 20
// December 2026: one ask of his headline and blurb that thinks first,
// then a check of the polish against his words alone. The round holds
// the polish and, after it, the draft under his card, so his card moves
// onto it. His wording and what is picked stay until review.Polished.
func TestDraftPolishesYourOwnWording(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	p := &polisher{answers: []string{keptAll}}
	e.Model = p.ask
	round, took, err := e.Polish(context.Background(), id, story)
	if err != nil || round != 1 {
		t.Fatalf("round %d, err %v", round, err)
	}
	if len(p.polishes) != 1 || len(p.checked) != 1 || took.DraftAsks != 1 || took.FactChecks != 1 {
		t.Fatalf("%d polishes and %d checks asked, %+v, want one of each", len(p.polishes), len(p.checked), took)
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
	b, _ := st.Brief(id)
	s := b.Stories[0]
	var got []string
	for _, d := range s.Drafts {
		if d.Round == 1 {
			got = append(got, fmt.Sprintf("%s kept=%v asked=%s", d.Headline, d.Kept, d.Asked))
		}
	}
	under := s.Drafts[2].Headline
	if want := []string{"Rattle checks 570k signatures kept=false asked=polish", under + " kept=true asked=polish"}; !slices.Equal(got, want) {
		t.Errorf("the polish's round is %q, want %q", got, want)
	}
	if s.HandEdit == nil || *s.HandEdit != mineTaken || !s.Mine || s.Picked != 2 || s.Round != 0 {
		t.Errorf("the polish changed what is shown: %+v, mine %v, picked %d, round %d", s.HandEdit, s.Mine, s.Picked, s.Round)
	}
}

// A polish that loses a number of Tim's is kept, and counted thin, never
// asked again for it, as Tim asked on 20 December 2026: asking again
// for a fact left out cost seconds and wrote no better. His card stays
// beside it.
func TestAPolishThatLosesANumberIsKept(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	lost := polished("Rattle checks signatures", "The Ethereum Foundation supports a mainnet release in Q1 2027. Its Rattle tool has verified many leanSPHINCS signatures and synced a devnet of 37,045 blocks.")
	p := &polisher{answers: []string{lost, keptAll}}
	e.Model = p.ask
	_, took, err := e.Polish(context.Background(), id, story)
	if err != nil || len(p.polishes) != 1 || took.Thin != 1 {
		t.Fatalf("err %v, %d polishes asked, %+v, want one, counted thin", err, len(p.polishes), took)
	}
	b, _ := st.Brief(id)
	if d := b.Stories[0].Drafts[len(b.Stories[0].Drafts)-2]; d.Blurb != "The Ethereum Foundation supports a mainnet release in Q1 2027. Its Rattle tool has verified many leanSPHINCS signatures and synced a devnet of 37,045 blocks." {
		t.Errorf("the polish kept is %q", d.Blurb)
	}
}

// A polish with hype his words do not have, or a long headline of its
// own, is asked again once, without thinking, as every ask again is.
func TestAPolishWithHypeIsAskedAgain(t *testing.T) {
	t.Parallel()
	e, _, id, story := polishing(t)
	hyped := polished("Rattle checks 570k signatures", "In a major step, the Rattle tool has verified 570k leanSPHINCS signatures and synced a devnet of 37,045 blocks, and a mainnet release in Q1 2027 has support.")
	p := &polisher{answers: []string{hyped, keptAll}}
	e.Model = p.ask
	if _, _, err := e.Polish(context.Background(), id, story); err != nil {
		t.Fatal(err)
	}
	if len(p.polishes) != 2 || len(p.checked) != 2 {
		t.Fatalf("%d polishes and %d checks asked, want two of each", len(p.polishes), len(p.checked))
	}
	if again := p.polishes[1]; !strings.Contains(again.User, "a word of hype") || strings.Contains(again.User, "lost these numbers") || again.Think != 0 {
		t.Errorf("the ask again did not say the hype alone, or thought:\n%s", again.User)
	}
}

// A polish the check finds saying what Tim's words do not, a cause tied
// between two of his facts in the test of 20 December 2026, is asked
// again, told the claims to leave out.
func TestAPolishThatAddsAClaimIsAskedAgain(t *testing.T) {
	t.Parallel()
	e, _, id, story := polishing(t)
	p := &polisher{answers: []string{keptAll}, checks: []string{`{"unbacked":[{"draft":1,"says":["the devnet led to the release"]}]}`, `{"unbacked":[]}`}}
	e.Model = p.ask
	if _, took, err := e.Polish(context.Background(), id, story); err != nil || took.Unbacked != 1 {
		t.Fatalf("err %v, %+v", err, took)
	}
	if len(p.polishes) != 2 || !strings.Contains(p.polishes[1].User, "- the devnet led to the release\nLeave each of them out.") {
		t.Errorf("the ask again did not name the claim: %d asks\n%s", len(p.polishes), p.polishes[len(p.polishes)-1].User)
	}
}

// A polish wrong both times is still kept, the one with fewer faults,
// never thrown away for a wrong fact, as Tim asked on 20 December 2026:
// the numbers it states that his words do not are marked on its card,
// and his card keeps the marks of the draft under it.
func TestAPolishWrongTwiceKeepsTheBetterOneMarked(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].Drafts[2].Unstated = "570k"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	made := polished("Rattle checks 570k signatures", "The Rattle tool has verified 570k leanSPHINCS signatures, up from 400k, and synced a devnet of 37,045 blocks. The Ethereum Foundation supports a mainnet release in Q1 2027.")
	worse := polished("Rattle checks 570k signatures", "In a major step, the Rattle tool has verified 570k signatures, and 37,045 blocks of a devnet led to a release in Q1 2027.")
	p := &polisher{
		answers: []string{made, worse},
		checks:  []string{`{"unbacked":[{"draft":1,"says":["up from 400k"]}]}`, `{"unbacked":[{"draft":1,"says":["the devnet led to a release"]}]}`},
	}
	e.Model = p.ask
	_, took, err := e.Polish(context.Background(), id, story)
	if err != nil || len(p.polishes) != polishAsks || took.Made != 1 {
		t.Fatalf("err %v, asked %d times, %+v, want %d asks and one draft with a number made up", err, len(p.polishes), took, polishAsks)
	}
	b, _ := st.Brief(id)
	ds := b.Stories[0].Drafts
	// 400k made up by the polish, 570k marked on the draft under his
	// card and kept by the polish.
	if got := ds[len(ds)-2]; !strings.Contains(got.Blurb, "up from 400k") || got.Unstated != "400k\n570k" {
		t.Errorf("kept %q marked %q, want the first polish with 400k and 570k marked", got.Blurb, got.Unstated)
	}
	if kept := ds[len(ds)-1]; !kept.Kept || kept.Unstated != "570k" {
		t.Errorf("his card's draft is %+v, want it kept with its marks", kept)
	}
}

// Of two polishes with as many faults, the one that lost fewer of
// Tim's numbers is kept: in the run of 20 December 2026 the one kept
// dropped his Q1 2027.
func TestOfTwoAlikeThePolishKeepingHisNumbersWins(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	lost := polished("Rattle checks signatures", "The Rattle tool has verified many leanSPHINCS signatures and synced a devnet. The Ethereum Foundation supports it.")
	p := &polisher{
		answers: []string{lost, keptAll},
		checks:  []string{`{"unbacked":[{"draft":1,"says":["the Foundation supports the tool"]}]}`, `{"unbacked":[{"draft":1,"says":["its tool"]}]}`},
	}
	e.Model = p.ask
	if _, took, err := e.Polish(context.Background(), id, story); err != nil || took.Thin != 0 {
		t.Fatalf("err %v, %+v, want the polish that kept every number", err, took)
	}
	b, _ := st.Brief(id)
	if d := b.Stories[0].Drafts[len(b.Stories[0].Drafts)-2]; !strings.Contains(d.Blurb, "570k") {
		t.Errorf("kept %q, want the polish that kept his numbers", d.Blurb)
	}
}

// Polish is behind Draft's icon on every story, as Tim asked on 21
// December 2026, so a draft of the model's picked is polished too. It
// shows Draft first, Polishes false. The round holds the polish, the
// draft polished beside it, and the draft under his card, which his card
// moves onto. The model's draft under his card, picked, is in the round
// once.
func TestADraftOfTheModelsPickedIsPolished(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		picked int
		want   []string
	}{
		{0, []string{"Rattle checks 570k signatures kept=false", "Foundation backs Rattle kept=false", "Rattle checks 570k signatures kept=true"}},
		{2, []string{"Rattle checks 570k signatures kept=false", "Rattle checks 570k signatures kept=true"}},
	} {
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
		if _, _, err := e.Polish(context.Background(), id, story); err != nil {
			t.Fatalf("picked %d: %v", c.picked, err)
		}
		if len(p.polishes) == 0 || !strings.Contains(p.polishes[0].User, draft.Blurb) || strings.Contains(p.polishes[0].User, mineTaken.Blurb) {
			t.Errorf("picked %d: the polish did not read the draft picked:\n%s", c.picked, p.polishes[0].User)
		}
		b, _ = st.Brief(id)
		var got []string
		for _, d := range b.Stories[0].Drafts {
			if d.Round == 1 {
				got = append(got, fmt.Sprintf("%s kept=%v", d.Headline, d.Kept))
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("picked %d: the polish's round is %q, want %q", c.picked, got, c.want)
		}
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

// A headline over the words a draft's may have is asked again only when
// the polish wrote it: Tim's own headline kept as it is stands.
func TestYourLongHeadlineKeptIsNoFault(t *testing.T) {
	t.Parallel()
	mine := store.Draft{Headline: "Devnet for the next fork live, as its client teams tell it", Blurb: "The devnet runs."}
	if wrong, n := polishWrong(mine, mine); wrong != "" || n != 0 {
		t.Errorf("his own headline kept is wrong: %s", wrong)
	}
	if wrong, n := polishWrong(mine, store.Draft{Headline: "The devnet for the next fork is live today, client teams say", Blurb: "The devnet runs."}); !strings.Contains(wrong, "Your headline has 12 words") || n != 1 {
		t.Errorf("a long headline of the polish is not wrong: %q", wrong)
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
	f.Add(`{"headline":"","blurb":"x"}`)
	f.Add(`{"headline":"A\nB","blurb":"The blurb,\n on two lines."} more`)
	f.Fuzz(func(t *testing.T, answer string) {
		d, err := ParsePolish(answer)
		if err != nil {
			return
		}
		if d.Headline == "" || d.Blurb == "" || d.Headline != oneLine(d.Headline) || d.Blurb != oneLine(d.Blurb) {
			t.Errorf("read %+v", d)
		}
		if len([]rune(d.Headline)) > headlineMost || len([]rune(d.Blurb)) > polishMost {
			t.Errorf("read a headline of %d or a blurb of %d letters", len([]rune(d.Headline)), len([]rune(d.Blurb)))
		}
	})
}
