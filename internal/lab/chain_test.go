package lab

import (
	"context"
	"testing"
	"time"

	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
)

// A story is drafted from its research without what the chain says and with it,
// one of a fund from who bought into it, and one the chain says nothing of in
// no way.
func TestAStoryIsDraftedWithAndWithoutTheChain(t *testing.T) {
	t.Parallel()
	const said, who = "The address received 2.62 million DAI.", "Grove made about 47 % of the rise."
	for name, c := range map[string]struct {
		kind, said, how string
		came, tells     string
		read            []string
	}{
		"a post":  {"post", said, "read", Told, said + "\n(read)", []string{"|", said + "|"}},
		"a fund":  {"finding", who, "read", Told, who + "\n(read)", []string{"|", "|" + who}},
		"nothing": {"post", "", "read", Whole, "read", nil},
	} {
		var read []string
		l := &Lab{
			Behind: func(_ context.Context, it store.Item) data.Behind { return data.Behind{Who: c.said, Senders: c.how} },
			OnChain: func(_ context.Context, items []store.Item, note string) (string, string) {
				if len(items) != 1 || items[0].ID != "i" || note != "Who?" {
					t.Errorf("%s: the chain was asked of %+v with %q", name, items, note)
				}
				return c.said, c.how
			},
			Draft: func(_ context.Context, _ string, s store.Story, _ time.Time) ([]store.Draft, error) {
				read = append(read, s.Research.OnChain+"|"+s.Research.Who)
				return []store.Draft{{Headline: "Moved"}}, nil
			}}
		o, err := tryChain(t.Context(), l, Asked{Story: store.Story{Items: []string{"i"}, Note: "Who?", Research: &store.Research{OnChain: "old", Who: "old"}}, Items: []store.Item{{ID: "i", Kind: c.kind}, {ID: "other"}}})
		if err != nil || o.Came != c.came || o.Said != c.tells || len(o.Ways) != len(c.read) || len(read) != len(c.read) {
			t.Fatalf("%s: came to %+v from %q, %v", name, o, read, err)
		}
		for i, want := range c.read {
			if read[i] != want || len(o.Ways[i].Drafts) != 1 {
				t.Errorf("%s: %s was drafted from %q, want %q", name, o.Ways[i].Name, read[i], want)
			}
		}
	}
}
