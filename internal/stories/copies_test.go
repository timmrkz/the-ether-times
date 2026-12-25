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

// Write never gives back a story's drafts as new ones: a draft in the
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
		judge: func(string) string { return judgement("protocol", 4) },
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
	if _, err := runTaking(context.Background(), e); err != nil {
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

// A blurb that copies a draft before never stands in for a missing
// draft, whatever its words: the one in words of its own does.
func TestABlurbThatCopiesADraftBeforeNeverStandsIn(t *testing.T) {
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

// A draft that shares a third of its phrases with another of its round
// is no take of its own: it is left out, the model is asked again with
// the phrase they share, and the round fills with a draft of its own
// words. Tim found the same phrases in all four drafts, 14 December
// 2026.
func TestADraftThatEchoesAnotherOfItsRoundIsAskedAgain(t *testing.T) {
	t.Parallel()
	first := told(aBlurb, "first")
	w := strings.Fields(first)
	// Half its words are the first draft's, from its start.
	echo := strings.Join(append(w[:len(w)/2:len(w)/2], strings.Fields(told(aBlurb, "echo"))[len(w)/2:]...), " ")
	if a := alike(echo, first); a < echoShare || a >= copyShare {
		t.Fatalf("the echo is %d %% alike, want an echo and no copy", a)
	}
	answers := []string{
		`{"drafts":[{"angle":"change","headline":"Fork date set","blurb":"` + first + `"},{"angle":"how","headline":"Devnet first","blurb":"` + echo + `"}]}`,
		`{"drafts":[{"angle":"how","headline":"How devnets work","blurb":"` + told(aBlurb, "own") + `"}]}`,
	}
	var asks []string
	e := &Editor{Model: func(_ context.Context, a Ask) (string, error) {
		asks = append(asks, a.User)
		return answers[min(len(asks), len(answers))-1], nil
	}}
	r := &Result{}
	drafts, err := e.round(context.Background(), settings{words: 40}, 2, r, nil, func([]Angle) Ask { return Ask{} })
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range drafts {
		got = append(got, d.Headline)
	}
	if strings.Join(got, "|") != "Fork date set|How devnets work" || r.Echoes != 1 || r.Copies != 0 {
		t.Errorf("the round is %v with %d echoes and %d copies, want the echo left out for a draft of its own", got, r.Echoes, r.Copies)
	}
	if want := "shared phrases with another draft were left out, like “" + strings.Join(w[:5], " "); len(asks) != 2 || !strings.Contains(asks[1], want) || strings.Contains(asks[1], "repeated the sentences") {
		t.Errorf("the ask again does not name the phrase both drafts share, %q:\n%v", want, asks)
	}
}

// The phrase two drafts share is said as the first wrote it, its marks
// kept, and nothing under three words is one.
func TestTheSharedPhraseIsTheLongestRun(t *testing.T) {
	t.Parallel()
	if got := sharedRun("The fork, set for March, moves blobs.", "Clients said the fork set for March is near."); got != "The fork, set for March," {
		t.Errorf("shared %q", got)
	}
	if got := sharedRun("The fork moves blobs.", "A fork moves fees."); got != "" {
		t.Errorf("two words shared are %q, want none", got)
	}
}

// A headline said again whole, or with words added, echoes another of
// its round, and one that shares a run but goes on its own way does
// not.
func TestAHeadlineSaidAgainEchoes(t *testing.T) {
	t.Parallel()
	round := []store.Draft{{Headline: "Fork date set", Blurb: told(aBlurb, "a")}}
	if yes, phrase := echoed(store.Draft{Headline: "Fork date set for March", Blurb: told(aBlurb, "b")}, round, false, false); !yes || phrase != "Fork date set" {
		t.Errorf("a headline with words added echoes %v, %q", yes, phrase)
	}
	if yes, _ := echoed(store.Draft{Headline: "Fork date set 2", Blurb: told(aBlurb, "c")}, []store.Draft{{Headline: "Fork date set 1", Blurb: told(aBlurb, "d")}}, false, false); yes {
		t.Error("two headlines that each go on their own way echo")
	}
}

// The drafts of a data story all say first what the thing is, in the
// same words, so those are no echo. What follows their first number is
// compared as on any story, and a story of news is compared whole.
func TestDraftsOfADataStoryShareWhatTheThingIs(t *testing.T) {
	t.Parallel()
	const is = "Goliath AMM, a proprietary market maker that fills orders from its own inventory on Ethereum, "
	round := []store.Draft{{Headline: "Goliath climbs to third", Blurb: is + "traded $519 million in 30 days, up from seventh place a month before."}}
	fresh := store.Draft{Headline: "One maker sets its own price", Blurb: is + "had $107 million the month before. Such pools quote from a formula nobody else sees."}
	again := store.Draft{Headline: "Volume jumps", Blurb: "Goliath AMM is a market maker. It traded $519 million in 30 days, up from seventh place a month before."}
	if yes, phrase := echoed(fresh, round, true, false); yes {
		t.Errorf("a draft of a data story echoes by %q, what the thing is", phrase)
	}
	if yes, _ := echoed(fresh, round, false, false); !yes {
		t.Error("the same words in a story of news are no echo")
	}
	if yes, _ := echoed(again, round, true, false); !yes {
		t.Error("a draft that tells the same change in the same words is no echo")
	}
	// Short after its first number, a draft is held to no more than the
	// whole of it is.
	short := store.Draft{Headline: "Codex falls", Blurb: "Codex is a layer 2 for exchanging currencies, run by a team in New York that serves banks, and it holds $2.64 million on 15 December."}
	other := store.Draft{Headline: "A year's low", Blurb: "The value people keep on Codex, where stablecoins of many countries trade, has halved within a week to $2.64 million on 15 December."}
	if yes, phrase := echoed(short, []store.Draft{other}, true, false); yes {
		t.Errorf("two drafts alike only in their one number echo by %q", phrase)
	}
}
