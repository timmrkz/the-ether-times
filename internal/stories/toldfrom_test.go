package stories

import (
	"testing"

	"ethertimes/internal/store"
)

// A draft is told from the item taken out where it speaks more of what only
// that item says than of what only the others and the note say. A word or two
// they share, or a long article's one common word, says nothing.
func TestADraftIsToldFromTheItemItSpeaksOf(t *testing.T) {
	t.Parallel()
	items := []store.Item{
		item("post", "https://x.com/alice/status/1", "", "Frame transactions could let a malicious signer drain every account"),
		item("article", "https://a.example/1", "Walletmaker asks for faster hashing", "Its engineers say small chips take seconds for a signature, which people will not wait for"),
		item("other", "https://b.example/1", "Rollup lowers its fees", "Sending costs a cent"),
	}
	s := store.Story{ID: "s", Items: []string{"post", "article"}}
	for _, c := range []struct {
		name, headline, blurb, note string
		told                        bool
	}{
		{"the item alone", "Walletmaker asks for faster hashing", "Engineers say chips take seconds.", "", true},
		{"the item, in its blurb alone", "A slow start", "Small chips take seconds for a signature, engineers say.", "", true},
		{"what is left", "Malicious signer could drain accounts", "Frame transactions carry the danger.", "", false},
		{"what is left, with a word of the item", "Malicious signer could drain accounts", "Frame transactions carry the danger, and people wait for a fix.", "", false},
		{"one word of the item", "Hashing explained", "", "", false},
		{"neither", "Staking grows", "More ether is staked than ever.", "", false},
		{"what the note says too", "Walletmaker asks for faster hashing", "", "Tell that Walletmaker asks for faster hashing", false},
	} {
		s.Note = c.note
		if got := ToldFrom(s, items[1], items)(store.Draft{Headline: c.headline, Blurb: c.blurb}); got != c.told {
			t.Errorf("%s: told from the item %v, want %v", c.name, got, c.told)
		}
	}
	// An item of the brief the story does not have backs none of its drafts.
	s.Note = ""
	if !ToldFrom(store.Story{ID: "s", Items: []string{"post", "article"}}, items[1], append(items, item("same", "https://c.example/1", "Walletmaker asks for faster hashing", "")))(store.Draft{Headline: "Walletmaker asks for faster hashing"}) {
		t.Error("an item of another story kept a draft of the item taken out")
	}
}
