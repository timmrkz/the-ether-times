package research

import (
	_ "embed"
	"encoding/json"
	"testing"
)

//go:embed testdata/earlier.json
var earlierCases []byte

// The link of an earlier brief's story is what the interface reads the brief
// and the story from, earlier in frontend/src/lib/research.ts, whose test
// reads the same cases.
func TestTheLinkOfAnEarlierStoryIsWhatTheInterfaceReads(t *testing.T) {
	t.Parallel()
	var cases []struct{ Brief, Story, Link string }
	if err := json.Unmarshal(earlierCases, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("the shared cases are empty")
	}
	for _, c := range cases {
		if got := (Earlier{Brief: c.Brief, Story: c.Story}).link(); got != c.Link {
			t.Errorf("the story %s of the brief %s is kept under %q, want %q", c.Story, c.Brief, got, c.Link)
		}
	}
}
