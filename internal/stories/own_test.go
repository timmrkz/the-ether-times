package stories

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A story Tim added himself is no editor's to judge or draft: a run
// leaves it as he left it, and only his Write drafts it, from his note
// and the pages it links to, with no other story's items.
func TestAStoryOfYourOwnIsDraftedOnlyFromItsNote(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	note := "donnoh on why stakers move to 0x02 https://x.example/post"
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: "own-1", Items: []string{}, State: store.StateBrief, Note: note})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var asked []string
	m := &model{
		judge: func(user string) string {
			if strings.Contains(user, "0x02") {
				t.Error("the judge was asked about a story of Tim's own")
			}
			return judgement("protocol", 4)
		},
		drafts: func(a Ask) string {
			asked = append(asked, a.User)
			return draftsOf(4, "Stakes compound", aBlurb)
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := runTaking(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if m.asked["judge"] != 1 || len(asked) != 1 || strings.Contains(asked[0], "0x02") {
		t.Fatalf("a run judged %d stories and drafted %d, want the collected one alone", m.asked["judge"], len(asked))
	}
	b, _ := st.Brief(id)
	var s store.Story
	for _, x := range b.Stories {
		if x.ID == "own-1" {
			s = x
		}
	}
	if s.Judged != "" || len(s.Drafts) != 0 || s.State != store.StateBrief {
		t.Fatalf("Tim's own story after a run %+v, want it as he left it", s)
	}

	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: "own-2", Items: []string{}, State: store.StateBrief})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := e.Redraft(context.Background(), id, "own-2", "  "); err != ErrNothingYet {
		t.Errorf("Write with an empty note: %v, want %v", err, ErrNothingYet)
	}
	e.Pages = func(_ context.Context, link string) (store.Linked, error) {
		return store.Linked{URL: link, Title: "The post", Text: "Compounding pays."}, nil
	}
	if _, _, _, err := e.Redraft(context.Background(), id, "own-1", note); err != nil {
		t.Fatal(err)
	}
	got := asked[len(asked)-1]
	for _, want := range []string{"Tim asks for new drafts: " + note, "1. https://x.example/post: The post. Compounding pays."} {
		if !strings.Contains(got, want) {
			t.Errorf("the ask has no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Picked") {
		t.Errorf("the ask reads another story's items:\n%s", got)
	}
}

// Research on a story of Tim's own drafts it with nothing asked, from
// his note and what research found, as Tim found on 17 December 2026,
// when such a story was researched and got no drafts.
func TestAStoryOfYourOwnIsDraftedFromItsResearch(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	note := "Why stakers move to 0x02 https://x.example/post"
	res := &store.Research{Facts: []store.Fact{{ID: 1, Says: "Compounding pays 4 % more a year", Quote: "pays 4 % more", Page: "https://x.example/post", Kind: "post"}}}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: "own-1", Items: []string{}, State: store.StateBrief, Note: note, Research: res})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPages(id, "own-1", []store.ResearchPage{keptPage("https://x.example/post", "Compounding", "Compounding pays 4 % more a year.")}); err != nil {
		t.Fatal(err)
	}
	var asked []string
	m := &model{drafts: func(a Ask) string {
		asked = append(asked, a.User)
		return draftsOf(4, "Stakes compound", aBlurb)
	}}
	e := &Editor{Store: st, Model: m.ask}
	if _, _, _, err := e.Redraft(context.Background(), id, "own-1", ""); err != nil {
		t.Fatalf("research's drafts of a story of Tim's own: %v", err)
	}
	if len(asked) == 0 {
		t.Fatal("the model was asked for no drafts")
	}
	for _, want := range []string{note, "Compounding pays 4 % more a year"} {
		if !strings.Contains(asked[0], want) {
			t.Errorf("the ask has no %q:\n%s", want, asked[0])
		}
	}
	b, _ := st.Brief(id)
	for _, s := range b.Stories {
		if s.ID == "own-1" && len(s.Drafts) == 0 {
			t.Error("the story of Tim's own has no drafts")
		}
	}
}

// A story of Tim's own is no verdict on what the app found: the judge
// does not read it as one of his decisions, with the story itself as his
// reason.
func TestAStoryOfYourOwnIsNoVerdict(t *testing.T) {
	t.Parallel()
	b := store.Brief{Link: "https://paragraph.com/p", Order: []string{"a", "own-1"},
		Stories: []store.Story{{ID: "a", State: store.StateAccept, Headline: "A"},
			{ID: "own-1", State: store.StateAccept, Note: "A post I pasted whole"}}}
	if got := Decisions([]store.Brief{b}, nil); strings.Contains(got, "pasted") || !strings.Contains(got, "accepted: A") {
		t.Errorf("decisions %q, want the collected story alone", got)
	}
}

// A story a brief ran is one Tim took, in the words that brief ran it
// with, also when he never pressed Done on it, and also when he rejected
// it in the next brief because it was told. The same news under another
// ID, rejected since it was told, is no example.
func TestAStoryABriefRanIsOneTimTook(t *testing.T) {
	t.Parallel()
	newer := store.Brief{Stories: []store.Story{
		{ID: "a", State: store.StateReject, Headline: "The fork, once more"},
		{ID: "b", State: store.StateReject, Headline: "The vault, once more"},
		{ID: "c", State: store.StateReject, Headline: "The fork from a third source", Again: &store.Again{Story: "a"}},
	}}
	ran := store.Brief{Step: store.StepSent, Order: []string{"a", "b"}, Stories: []store.Story{
		{ID: "a", State: store.StateAccept, Headline: "The fork has a date"},
		{ID: "b", State: store.StateBrief, Headline: "A vault opens"},
	}}
	want := "- accepted: The fork has a date\n- accepted: A vault opens\n"
	if got := Decisions([]store.Brief{newer, ran}, nil); !strings.HasSuffix(got, ":\n"+want) {
		t.Errorf("decisions %q, want them to end with %q", got, want)
	}
}

// The judge learns from the stories Tim took in before those the app did,
// which are its own picks, however much older his are, issue 609.
func TestTheJudgeLearnsFromTimsPicksBeforeTheApps(t *testing.T) {
	t.Parallel()
	brief := func(ids ...string) store.Brief {
		b := store.Brief{Step: store.StepSent, Order: ids}
		for _, id := range ids {
			b.Stories = append(b.Stories, store.Story{ID: id, State: store.StateBrief, Headline: "News of " + id})
		}
		return b
	}
	got := Decisions([]store.Brief{brief("app1", "tim1", "app2"), brief("tim2", "tim3")}, map[string]bool{"app1": true, "app2": true})
	want := "- accepted: News of tim1\n- accepted: News of tim2\n- accepted: News of tim3\n- accepted: News of app1\n- accepted: News of app2\n"
	if !strings.HasSuffix(got, ":\n"+want) {
		t.Errorf("decisions %q, want them to end with %q", got, want)
	}
}

// The stories the app took into a brief that never went out are not ones
// Tim took.
func TestAStoryOnlyTheAppTookInIsNoExample(t *testing.T) {
	t.Parallel()
	b := store.Brief{Order: []string{"a"}, Stories: []store.Story{{ID: "a", State: store.StateBrief, Headline: "Taken in"}}}
	if got := Decisions([]store.Brief{b}, nil); got != "" {
		t.Errorf("decisions %q, want none", got)
	}
}

// A story told by numbers in one brief and by a post in another, on one
// ID, is a data story in both.
func TestAStoryOfNumbersIsNoExampleInAnyBrief(t *testing.T) {
	t.Parallel()
	numbers := store.Brief{
		Items:   []store.Item{{ID: "number", Kind: "finding"}},
		Stories: []store.Story{{ID: "a", Items: []string{"number"}, Headline: "Linea up 95 %"}},
	}
	post := store.Brief{
		Items:   []store.Item{{ID: "post", Kind: "post"}},
		Stories: []store.Story{{ID: "a", Items: []string{"post"}, State: store.StateAccept, Headline: "World Chain down 25 %"}},
	}
	if got := Decisions([]store.Brief{numbers, post}, nil); got != "" {
		t.Errorf("decisions %q, want none", got)
	}
}

// The judge reads why Tim left a story out, and the newest stories he
// took without his notes on them, which say how to draft them. A story
// told by a dashboard's numbers is scored by Go, so it is no example.
func TestTheJudgeReadsWhyAStoryWasLeftOut(t *testing.T) {
	t.Parallel()
	b := store.Brief{
		Items: []store.Item{{ID: "post", Kind: "post"}, {ID: "number", Kind: "finding"}},
		Stories: []store.Story{
			{ID: "a", Items: []string{"post"}, State: store.StateAccept, Headline: "The newest"},
			{ID: "b", Items: []string{"post"}, State: store.StateAccept, Headline: "The one before", Note: "Say what the vault is"},
			{ID: "c", Items: []string{"post"}, State: store.StateReject, Headline: "Two wallets"},
			{ID: "d", Items: []string{"post"}, State: store.StateReject, Headline: "Dymension hacked", Note: "This is not Ethereum."},
			{ID: "e", Items: []string{"number"}, State: store.StateReject, Headline: "RARI up 41 %", Note: "Neither source works"},
			{ID: "f", Items: []string{"post"}, State: store.StateQueued, Headline: "Waiting"},
		},
	}
	want := "- accepted: The newest\n- accepted: The one before\n- rejected: Dymension hacked. Tim: This is not Ethereum.\n- rejected: Two wallets\n"
	if got := Decisions([]store.Brief{b}, nil); !strings.HasSuffix(got, ":\n"+want) {
		t.Errorf("decisions %q, want them to end with %q", got, want)
	}
	if got := Decisions(nil, nil); got != "" {
		t.Errorf("decisions of no brief %q, want none", got)
	}
}
