package review

import (
	_ "embed"
	"encoding/json"
	"testing"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
)

//go:embed testdata/typed.json
var typedCases []byte

// The window counts the seconds of words as they are typed and names a
// story of the user's own by its note as it is typed, before Go is asked,
// in lib/brief.ts and lib/today.ts. The two read the same cases, so a row
// never says one thing under the hand and another once it is left.
func TestWordsTypedReadAsTheWindowReadsThem(t *testing.T) {
	t.Parallel()
	var cases struct {
		Seconds []struct {
			Headline, Blurb string
			Seconds         int
		}
		Lines []struct{ Note, Line string }
	}
	if err := json.Unmarshal(typedCases, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Seconds) == 0 || len(cases.Lines) == 0 {
		t.Fatal("the shared cases are empty")
	}
	for _, c := range cases.Seconds {
		if got := thebrief.Seconds(store.Draft{Headline: c.Headline, Blurb: c.Blurb}); got != c.Seconds {
			t.Errorf("%q and %q take %d s to read, want %d", c.Headline, c.Blurb, got, c.Seconds)
		}
	}
	for _, c := range cases.Lines {
		if got := firstLine(c.Note); got != c.Line {
			t.Errorf("the note %q names its story %q, want %q", c.Note, got, c.Line)
		}
	}
}
