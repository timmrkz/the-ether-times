package stories

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A blurb that runs in the sentences of another with a word or two
// changed is a copy, and one that tells the same news in its own
// sentences is not, however many names and numbers they share.
func TestACopyIsTheSameSentencesReworded(t *testing.T) {
	t.Parallel()
	before := "Bridge fees on the aggregator rose to 543 thousand dollars. The aggregator moves tokens across chains without direct swaps. The weekly total is up 124 percent from last week."
	for _, c := range []struct {
		name, blurb string
		copy        bool
	}{
		{"word for word", before, true},
		{"marks and case changed", strings.ToUpper(strings.ReplaceAll(before, ".", ",")), true},
		{"a word or two changed", "Bridge revenue on the aggregator rose to 543 thousand dollars. The aggregator routes tokens across chains without direct swaps. The weekly total is up 124 percent from last week.", true},
		{"the same news in its own words", "Users paid the aggregator 543 thousand dollars in a week to move tokens between chains, 124 percent more than the week before, because traders spread out after the new chain launched.", false},
	} {
		if got := copied(store.Draft{Blurb: c.blurb}, []store.Draft{{Blurb: before}}); got != c.copy {
			t.Errorf("%s: copied %v, want %v, %d %% alike", c.name, got, c.copy, alike(c.blurb, before))
		}
	}
}

// Draft never gives back a story's drafts as new ones: a draft in the
// words of one the story has, or of one the round has, is left out, the
// model is asked again and told why, and the run counts the copies.
// Asked for new drafts, the model gave back three cards of four word for
// word, report of 14 December 2026, 14:10.
func TestARedraftLeavesOutCopiesOfTheDraftsBefore(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	var asks []string
	m := &model{
		judge: func(string) string { return judgement("protocol", 4, false) },
		picks: func(string, []string) []string { return []string{"Picked"} },
		drafts: func(a Ask) string {
			asks = append(asks, a.User)
			if !strings.Contains(a.User, "Tim asks for new drafts") {
				return draftsOf(4, "Fork date set", aBlurb)
			}
			if len(asks) == 2 {
				// Two of the drafts before, one reworded, one copy of
				// the other in this answer, and one of its own.
				reworded := strings.Replace(told(aBlurb, "Fork date set2"), "client", "node", 1)
				return `{"drafts":[{"headline":"Fork date set 1","blurb":"` + told(aBlurb, "Fork date set1") + `"},` +
					`{"headline":"Fork date again","blurb":"` + reworded + `"},` +
					`{"headline":"New one","blurb":"` + told(aBlurb, "New") + `"},` +
					`{"headline":"New one again","blurb":"` + told(aBlurb, "New") + ` "}]}`
			}
			return draftsOf(3, "Fresh", aBlurb)
		},
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	round, _, r, err := e.Redraft(context.Background(), id, b.Stories[0].ID, "lead with the date")
	if err != nil || round != 1 {
		t.Fatalf("round %d, err %v", round, err)
	}
	b, _ = st.Brief(id)
	var got []string
	for _, d := range b.Stories[0].Drafts {
		if d.Round == 1 {
			got = append(got, d.Headline)
		}
	}
	if strings.Join(got, "|") != "New one|Fresh 1|Fresh 2|Fresh 3" {
		t.Errorf("the redraft's round is %v, want the new draft and three fresh ones, no copy", got)
	}
	if len(asks) != 3 || !strings.Contains(asks[2], "repeated the sentences of earlier ones were left out") {
		t.Errorf("%d asks, the last does not say copies were left out:\n%s", len(asks), asks[len(asks)-1])
	}
	if r.Copies != 3 || r.DraftAsks != 2 {
		t.Errorf("the redraft says %d copies in %d asks, want 3 in 2", r.Copies, r.DraftAsks)
	}
}

// A model that writes nothing but copies still gives a story as many
// cards as Settings asks, as Tim chose on 12 December 2026: the places
// nothing else fills take the copies least like the drafts before, and
// never two cards in the same words.
func TestARoundOfCopiesTakesTheLeastAlike(t *testing.T) {
	t.Parallel()
	before := []store.Draft{{Headline: "Before", Blurb: told(aBlurb, "Before")}}
	// Three quarters of the words of a blurb of the story before, and a
	// quarter its own.
	some := func(how string) string {
		w, own := strings.Fields(before[0].Blurb), strings.Fields(told(aBlurb, how))
		return strings.Join(append(w[:3*len(w)/4:3*len(w)/4], own[3*len(own)/4:]...), " ")
	}
	most := func(how string) string {
		w, own := strings.Fields(before[0].Blurb), strings.Fields(told(aBlurb, how))
		return strings.Join(append(w[:len(w)-6:len(w)-6], own[len(own)-6:]...), " ")
	}
	answer := `{"drafts":[{"headline":"Most","blurb":"` + most("m") + `"},{"headline":"Some","blurb":"` + some("h") + `"},` +
		`{"headline":"Same","blurb":"` + before[0].Blurb + `"},{"headline":"Some again","blurb":"` + some("h") + ` "}]}`
	if alike(some("h"), before[0].Blurb) < copyShare {
		t.Fatalf("three quarters is not a copy, %d %% alike", alike(some("h"), before[0].Blurb))
	}
	e := &Editor{Model: func(context.Context, Ask) (string, error) { return answer, nil }}
	r := &Result{}
	drafts, err := e.round(context.Background(), settings{words: 40}, 3, r, before, func([]Angle) Ask { return Ask{} })
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range drafts {
		got = append(got, d.Headline)
	}
	if strings.Join(got, "|") != "Some|Most|Same" || r.Copies != 8 || r.DraftAsks != 2 {
		t.Errorf("the round is %v after %d asks and %d copies, want the copies least alike first, none twice, and no ask after a second of only copies", got, r.DraftAsks, r.Copies)
	}
}

// A blurb off its words that copies a draft before never stands in for
// a missing draft, however near its words: the one in words of its own
// does.
func TestANearBlurbThatCopiesNeverStandsIn(t *testing.T) {
	t.Parallel()
	before := []store.Draft{{Headline: "Before", Blurb: told(aBlurb, "Before")}}
	near := strings.Join(strings.Fields(before[0].Blurb)[:35], " ")
	own := told(blurbOf(33), "Own")
	answer := `{"drafts":[{"headline":"Fresh","blurb":"` + told(aBlurb, "Fresh") + `"},{"headline":"Near copy","blurb":"` + near + `"},` +
		`{"headline":"Own words","blurb":"` + own + `"}]}`
	e := &Editor{Model: func(context.Context, Ask) (string, error) { return answer, nil }}
	drafts, err := e.round(context.Background(), settings{words: 40}, 2, &Result{}, before, func([]Angle) Ask { return Ask{} })
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 2 || drafts[0].Headline != "Fresh" || drafts[1].Headline != "Own words" {
		t.Errorf("the round is %+v, want the fresh draft and the near one in its own words", drafts)
	}
}
