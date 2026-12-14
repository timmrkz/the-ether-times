package stories

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// What an item's links lead to is read by the judge and the
// simulations, a page a kind read before a card its source sent, see
// docs/decisions/2026-12-11-what-a-link-leads-to.md.
func TestTheModelReadsWhatAnItemsLinksLeadTo(t *testing.T) {
	it := store.Item{ID: "p", URL: "https://x.com/a/status/1", Kind: "post", Author: "@a", Text: "wow https://t.co/x",
		Links: []string{"https://example.org/card", "https://github.com/a/b", "https://example.org/none"},
		Linked: []store.Linked{
			{URL: "https://example.org/card", Title: "A card", Text: "the card's words"},
			{URL: "https://github.com/a/b", Title: "a/b: a wallet", Text: strings.Repeat("readme ", 200), Followed: true},
			{URL: "https://example.org/none", Text: "words without a title"},
		}}
	items := map[string]store.Item{"p": it}
	s := store.Story{ID: "s", Headline: "wow", Items: []string{"p"}}
	text := storyText(s, items, nil, judged)
	want := "1. x.com, a post by @a: wow https://t.co/x The page it links to: a/b: a wallet. readme readme"
	if !strings.HasPrefix(text, want) || !strings.HasSuffix(text, "… It links to: A card\n") {
		t.Errorf("the judge reads\n%q\nwant the followed page first, its text cut, then the card's title", text)
	}
	if strings.Contains(text, "the card's words") || strings.Contains(text, "words without a title") {
		t.Errorf("the judge reads a second page's text, or a page without a title:\n%s", text)
	}

	// A second item of the story with the same link names the page and
	// does not read it again.
	again := it
	again.ID, again.Text = "q", "same here"
	items["q"] = again
	s.Items = []string{"p", "q"}
	if text := storyText(s, items, nil, judged); strings.Count(text, "The page it links to") != 1 || !strings.Contains(text, "same here It links to: a/b: a wallet It links to: A card\n") {
		t.Errorf("a page two items link to is read\n%s", text)
	}
	s.Items = []string{"p"}

	ask := SimulationAsk([]store.Story{s}, Lens{Name: TimLens}, "brief", "", 1, 3, time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), items, 1, 0.7)
	if !strings.Contains(ask.User, "1. wow [, 0] wow https://t.co/x (links to: a/b: a wallet)\n") {
		t.Errorf("a simulation reads\n%s", ask.User)
	}
}
