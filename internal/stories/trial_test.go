package stories

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A drafting tried out reads the items it is given, a page of them whole, as of
// its day, and nothing of what the story was drafted or sent with, and leaves
// the brief as it was.
func TestATrialReadsTheItemsItIsGiven(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now, item("a", "https://a.example/1", "Picked", ""))
	var asked []Ask
	n := 4
	m := &model{
		judge:  func(string) string { return judgement("protocol", 4) },
		drafts: func(a Ask) string { asked = append(asked, a); return draftsOf(n, "Fork date set", aBlurb) },
	}
	e := &Editor{Store: st, Model: m.ask}
	if _, err := runTaking(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		s := &b.Stories[0]
		s.Mine, s.HandEdit = true, &store.Draft{Headline: "My own words", Blurb: "The blurb as the user wrote it."}
		b.Step, b.Order = store.StepSent, []string{s.ID}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	was, err := st.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	s := was.Stories[0]
	s.Items = []string{"p"}
	page := store.Item{ID: "p", Kind: PageKind, URL: "https://p.example/1", Title: "The clients agreed", Text: strings.Repeat("word ", 550) + "the date is 3 March."}
	day := time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)
	asked = nil
	drafts, err := e.Trial(context.Background(), id, s, []store.Item{page}, day, nil)
	if err != nil || len(drafts) != 4 {
		t.Fatalf("%d drafts, %v, want 4", len(drafts), err)
	}
	for _, want := range []string{"Today is 9 December 2026", "p.example, a page: The clients agreed.", "the date is 3 March.", "\n1. change:", "\n4. fact:"} {
		if !strings.Contains(asked[0].User, want) {
			t.Errorf("the drafting did not read %q", want)
		}
	}
	for _, not := range []string{"as the user wrote it", "Fork date set 1", "Picked"} {
		if strings.Contains(asked[0].User, not) {
			t.Errorf("the drafting read %q", not)
		}
	}
	asked, n = nil, 1
	drafts, err = e.Trial(context.Background(), id, s, []store.Item{page}, day, Angles[1:2])
	if err != nil || len(drafts) != 1 || !strings.Contains(asked[0].User, "\n1. how:") || strings.Contains(asked[0].User, "\n2. ") {
		t.Errorf("one angle gave %d drafts, %v, asked %q", len(drafts), err, asked[0].User)
	}
	is, err := st.Brief(id)
	if err != nil || len(is.Stories[0].Drafts) != len(was.Stories[0].Drafts) || is.Stories[0].HandEdit == nil {
		t.Errorf("the drafting changed the story, %v", err)
	}
}

// A page about the story lies closer to it than one about something else, by
// the points of what the story's own items say.
func TestAPageAboutTheStoryIsClose(t *testing.T) {
	t.Parallel()
	items, s := swarm()
	got, err := Close(t.Context(), swarmed, items, s, []string{"How the storage is paid for", "A framework of agents"})
	if err != nil || len(got) != 2 || got[0] < CloseFrom || got[1] >= CloseFrom {
		t.Errorf("the pages lie %v from the story, %v", got, err)
	}
	if _, err := Close(t.Context(), swarmed, items[len(items)-2:], s, []string{"storage"}); err != ErrUnmeasured {
		t.Errorf("a brief of too few items gave %v", err)
	}
}

// Each sentence of a draft is worded by an ask that holds one sentence of the
// page to say again, and no other of those picked, so a number of one cannot
// reach the other. A sentence that added to the news is left to the draft that
// told it first.
func TestASentenceIsWrittenFromOneSentence(t *testing.T) {
	t.Parallel()
	page := store.Item{ID: "p", Kind: PageKind, Title: "Two whales", Text: "Menu\nWallet 0xBE42 bought 11 ether on Monday. It had sold them six weeks before that.\nNobody knows who the owner of it is. The second whale swapped 77 bitcoin for ether."}
	var asked []Ask
	picks := []string{`{"news":1,"more":[4,2]}`, `{"news":1,"more":[2]}`}
	e := backing(t, func(_ context.Context, a Ask) (string, error) {
		if looks(a) {
			return ruled(a, nil), nil
		}
		asked = append(asked, a)
		switch {
		case strings.Contains(a.Schema, `"news"`):
			pick := picks[0]
			picks = picks[1:]
			return pick, nil
		case strings.Contains(a.Schema, `"headline"`):
			return `{"says":"A whale bought 11 ether.","headline":"A whale buys ether"}`, nil
		}
		return `{"says":"Said again in plain words."}`, nil
	})
	s := store.Story{Headline: "A whale buys"}
	d, picked, err := e.BySentences(t.Context(), s, page, Angles[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Headline != "A whale buys ether" || d.Blurb != "A whale bought 11 ether. Said again in plain words. Said again in plain words." || d.Angle != Angles[0].Key {
		t.Errorf("the draft is %+v", d)
	}
	if strings.Contains(asked[0].User, "Menu") {
		t.Error("a word of the page's menu can be picked")
	}
	last := asked[3].User
	if !strings.Contains(last, "The sentence: The second whale swapped 77 bitcoin for ether.") || strings.Contains(last, "11 ether") || strings.Contains(last, "six weeks") {
		t.Errorf("the last sentence is worded from %q", last)
	}
	if want := []string{"Wallet 0xBE42 bought 11 ether on Monday.", "It had sold them six weeks before that.", "The second whale swapped 77 bitcoin for ether."}; !slices.Equal(picked, want) {
		t.Errorf("the draft is made of %q, want %q", picked, want)
	}
	if first := asked[1].User; strings.Contains(first, "Two whales") || strings.Contains(first, "What stands before") {
		t.Errorf("a sentence that says all it is about is worded with more beside it: %q", first)
	}
	asked = nil
	if _, _, err := e.BySentences(t.Context(), s, page, Angles[1], picked[1:]); err != nil {
		t.Fatal(err)
	}
	if u := asked[0].User; strings.Contains(u, "six weeks") || !strings.Contains(u, "1. Wallet 0xBE42") || !strings.Contains(u, "2. Nobody knows") {
		t.Errorf("the next draft can pick from %q", u)
	}
	if !strings.Contains(asked[2].User, "stands for: It had sold them") {
		t.Errorf("the sentence before is not the one that stands before it on the page: %q", asked[2].User)
	}
	for _, bad := range []string{`{"news":0,"more":[]}`, `{"news":1,"more":[5]}`, `{"news":1}{}`} {
		if got, err := parsePicked(bad, 4); err == nil {
			t.Errorf("%s was read as %v", bad, got)
		}
	}
}

// Wording a sentence again can add to it, so the draft is held to its page the
// way Write's are held to their sources, and what the page does not say is put
// right.
func TestADraftOfSentencesIsHeldToItsPage(t *testing.T) {
	t.Parallel()
	const right = "The group took $400 million."
	var checked string
	e := backing(t, func(_ context.Context, a Ask) (string, error) {
		switch {
		case looks(a):
			checked += a.User
			return ruled(a, map[string]ruling{"exchange": wrong}), nil
		case mends(a):
			return put(a, map[string]string{"exchange": right}), nil
		case strings.Contains(a.Schema, `"news"`):
			return `{"news":1,"more":[]}`, nil
		}
		return `{"says":"The group took $400 million from an exchange.","headline":"A group robs many"}`, nil
	})
	page := store.Item{ID: "p", Kind: PageKind, Title: "Thefts", Text: "The group stole over $400 million in the year."}
	d, _, err := e.BySentences(t.Context(), store.Story{Items: []string{"p"}}, page, Angles[0], nil)
	if err != nil || d.Blurb != right {
		t.Errorf("the blurb is %q, %v, want %q", d.Blurb, err, right)
	}
	if !strings.Contains(checked, page.Text) {
		t.Error("the check did not read the page")
	}
}

// Whatever the model answers, a draft is made only of sentences the page has,
// the news first and each once, and no answer is taken as words that are none.
func FuzzBySentences(f *testing.F) {
	for _, seed := range []string{`{"news":2,"more":[1,2,4]}`, `{"news":-1,"more":[]}`, `{"says":" \n ","headline":"A whale buys"}`, `{"says":"It rose."}`, "null", ""} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, answer string) {
		if picked, err := parsePicked(answer, 4); err == nil {
			had := map[int]bool{}
			for _, i := range picked {
				if i < 0 || i >= 4 || had[i] {
					t.Errorf("%q picked %v of 4", answer, picked)
				}
				had[i] = true
			}
			if len(picked) == 0 || len(picked) > pickedMost {
				t.Errorf("%q picked %d sentences", answer, len(picked))
			}
		}
		if w, err := parseReworded(answer, true); err == nil && (w.Says == "" || w.Headline == "" || strings.Contains(w.Says+w.Headline, "\n")) {
			t.Errorf("%q was taken as %+v", answer, w)
		}
	})
}
