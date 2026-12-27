package github

import (
	"embed"
	"errors"
	"testing"
)

// Answers of GitHub's REST API in its shapes, written by hand, since the
// API is not reachable from where the tests are written.
//
//go:embed testdata
var testdata embed.FS

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := testdata.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A page on GitHub is no source, whichever it is, its feed of releases
// too, and any other text is another kind's to know. The user chose on 27
// December 2026 to have Collect stop reading GitHub.
func TestNothingOnGitHubIsASource(t *testing.T) {
	for _, link := range []string{
		"https://github.com/ethereum/go-ethereum", "https://www.github.com/ethereum/pm/issues", "https://github.com/ethereum",
		"https://github.com/ethereum/go-ethereum/releases.atom", "https://github.com",
	} {
		if got, err := Recognise(link); got != "" || !errors.Is(err, ErrNoSource) {
			t.Errorf("%s gave %q, %v, want it refused", link, got, err)
		}
	}
	for _, other := range []string{"https://geth.ethereum.org/feed.xml", "https://eips.ethereum.org/EIPS/eip-7702", "geth", ""} {
		if got, err := Recognise(other); got != "" || err != nil {
			t.Errorf("%q gave %q, %v, want it left to the other kinds", other, got, err)
		}
	}
}
