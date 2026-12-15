package stories

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A story research found facts for is drafted and checked from its
// research file, not from its items: the file holds what they say and
// the pages behind them.
func TestAResearchedStoryIsDraftedFromItsFile(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{"a": {ID: "a", URL: "https://news.example/1", Kind: "article", Text: "A retelling of the fork."}}
	s := store.Story{ID: "s", Items: []string{"a"}}
	day := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	if a := DraftAsk(s, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil); !strings.Contains(a.User, "A retelling of the fork.") {
		t.Fatalf("a story with no research is not drafted from its items: %q", a.User)
	}
	s.Research = &store.Research{Core: "The fork is set", Facts: []store.Fact{{ID: 1, Says: "The fork lands on 26 January", Page: "https://github.com/ethereum/pm/issues/1", Kind: "repository"}}}
	for _, a := range []Ask{
		DraftAsk(s, "Brief.", "Style.", "", Angles[:2], 40, day, items, nil, "", nil),
		BackedAsk(s, nil, items, nil, "", nil),
	} {
		if !strings.Contains(a.User, "- The fork lands on 26 January (repository, https://github.com/ethereum/pm/issues/1)") || strings.Contains(a.User, "A retelling") {
			t.Errorf("asked %q, want the research file in place of the items", a.User)
		}
	}
}
