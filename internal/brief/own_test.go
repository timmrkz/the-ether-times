package brief

import (
	"slices"
	"testing"

	"ethertimes/internal/store"
)

// A story Tim added himself goes out linking the pages of his note, in
// his order, the first the one its headline links to, each credited as
// an item is: a post by its author, a page by its site. A link that is
// no web page never goes out.
func TestAStoryOfYourOwnLinksItsNote(t *testing.T) {
	t.Parallel()
	s := &store.Story{ID: "own-1",
		Note: "Why 0x02: https://x.com/donnoh_/status/1, then http://www.eips.ethereum.org/EIPS/eip-7251 and ftp://files.example/a"}
	var got []string
	for _, l := range Links(&store.Brief{}, s, nil, nil) {
		got = append(got, l.Name+" "+l.URL)
	}
	want := []string{"@donnoh_ https://x.com/donnoh_/status/1", "eips.ethereum.org https://www.eips.ethereum.org/EIPS/eip-7251"}
	if !slices.Equal(got, want) {
		t.Errorf("links\n%q\nwant\n%q", got, want)
	}
}
