package stories

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

func TestTheSentenceAReaderNeedsIsPicked(t *testing.T) {
	t.Parallel()
	sentences := []string{"The vote opened in March.", "The bridge lost\nits keys."}
	for answer, want := range map[string]int{"[[0.1,0.2,0.7]]": 1, "[[0.45,0.0,0.55]]": Unsure, "[[0.9,0.1,0.0]]": -1} {
		var asked Ask
		at, sure, err := NeededOf(t.Context(), func(_ context.Context, a Ask) (string, error) { asked = a; return answer, nil }, "The bridge\nopens again", sentences)
		if err != nil || at != want || sure <= 0 {
			t.Errorf("%s picks %d, sure %v, %v, want %d", answer, at, sure, err, want)
		}
		if !strings.Contains(asked.User, "The new story: The bridge opens again\n") || !strings.Contains(asked.User, "b. The bridge lost its keys.\n") || len(asked.Choices) != 3 {
			t.Errorf("the model is asked %q of %q", asked.User, asked.Choices)
		}
	}
}

// Write and the fact check read the same sentence, as the page has it and with
// its day, and it is the first to give way.
func TestWriteIsHandedWhatWasKnownBefore(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Items: []string{"i"}, Research: &store.Research{Known: &store.Known{
		Quote: "The bridge lost its keys.", Page: "https://news.example/vote", Day: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)}}}
	items := map[string]store.Item{"i": {ID: "i", Title: "The bridge opens again"}}
	s.Research.Known.Before = "It opened in March."
	for _, asks := range []bool{true, false} {
		text, give := sourcesText(s, items, nil, asks)
		if !strings.Contains(text, knownHead+"\nnews.example on 19 December 2026: \"The bridge lost its keys.\"\n  Right before it the page says: \"It opened in March.\"\n") {
			t.Errorf("the sources read:\n%s", text)
		}
		if len(give) == 0 || !strings.Contains(give[0].text, "lost its keys") {
			t.Errorf("what gives way first is %+v", give)
		}
	}
	s.Research.Aside = true
	if text, _ := sourcesText(s, items, nil, true); strings.Contains(text, knownHead) {
		t.Error("what research found is set aside, and is handed on still")
	}
}

// A sentence of it in a draft is the story's own, not one lent from a page on
// somebody else, though another fact says the same of them.
func TestWhatWasKnownBeforeIsNotLent(t *testing.T) {
	t.Parallel()
	const said = "The bridge of Acme lost its signing keys twice."
	found := &store.Research{Facts: []store.Fact{{ID: 1, Quote: "The bridge lost its signing keys twice.", Unnamed: []string{"Acme"}}}}
	if !LentOf(nil, found, "", nil).In(said) {
		t.Fatal("a sentence lent from a page that never names Acme is not found")
	}
	found.Known = &store.Known{Quote: "The bridge lost its signing keys twice.", Page: "https://news.example/vote"}
	if LentOf(nil, found, "", nil).In(said) {
		t.Error("what was known before is taken for lent")
	}
}

func TestASentenceThatTellsTheNewsAgain(t *testing.T) {
	t.Parallel()
	news := "Acme's holders approve up to 39,639 ETH"
	for sentence, want := range map[string]bool{
		"Acme's part will total up to 39,639 ETH.":                true,
		"Acme lost 52,964 ETH and asks holders for 39,639 of it.": false,
		"Acme lost its keys in the spring.":                       false,
	} {
		if got := TellsAgain(sentence, news); got != want {
			t.Errorf("%q tells the news again: %v, want %v", sentence, got, want)
		}
	}
}
