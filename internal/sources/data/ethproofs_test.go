package data

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// Ethproofs is read from its first collection on: its two lists of teams
// by their proofs are its map, both visited, and the charts it cannot
// read are named as unread. In the week recorded, MatterLabs nearly
// tripled its proofs and passed ZisK, and Aligned proved blocks for the
// first time, which is what its findings say, each linking to the
// team's own page with the team's numbers. A team with fewer than 1,000
// proofs in a week, LambdaClass, is on no list.
func TestEthproofsTellsWhichTeamsProveTheMostBlocks(t *testing.T) {
	a := serve(t)
	res, err := read(t, a.reader(1), "https://ethproofs.org", nil, 3)
	if err != nil {
		t.Fatal(err)
	}
	var places []string
	for _, p := range res.Map.Places {
		places = append(places, p.Key())
		if !p.Visited || p.Failed != "" {
			t.Errorf("%+v", p)
		}
	}
	if want := []string{"provers-week/", "provers-month/"}; !slices.Equal(places, want) {
		t.Errorf("the map is %q, want %q", places, want)
	}
	if !slices.Contains(res.Map.Unread, "Cost of a proof") {
		t.Errorf("unread %q", res.Map.Unread)
	}
	found := map[string]store.Item{}
	for _, it := range res.Items {
		found[it.Title] = it
		if strings.Contains(it.Title, "LambdaClass") {
			t.Errorf("a team of a few hundred proofs is news: %q", it.Title)
		}
	}
	for title, want := range map[string]struct{ url, text string }{
		"MatterLabs passes ZisK to lead proofs of Ethereum blocks": {"https://ethproofs.org/teams/matter-labs",
			"MatterLabs: 144,860 in the last 7 days, 1st of 7 teams on the board. In the 7 days before: 50,202, 3rd."},
		"Aligned enters the top 10 of proofs of Ethereum blocks": {"https://ethproofs.org/teams/aligned",
			"Aligned: 99,779 in the last 7 days, 2nd of 7 teams on the board. In the 7 days before it was not on the board."},
		"Aligned enters the top 10 of proofs of Ethereum blocks over 30 days": {"https://ethproofs.org/teams/aligned",
			"Aligned: 99,782 in the last 30 days, 6th of 8 teams on the board."},
	} {
		it, ok := found[title]
		if !ok {
			t.Errorf("no finding %q in %q", title, slices.Sorted(maps.Keys(found)))
			continue
		}
		if it.URL != want.url || !strings.HasPrefix(it.Text, want.text) || it.Kind != "finding" || it.Author != "Proofs of Ethereum blocks" && it.Author != "Proofs of Ethereum blocks over 30 days" {
			t.Errorf("%q is %+v, want %s and %q", title, it, want.url, want.text)
		}
	}
}

// A team whose slug could lead anywhere but to its page on Ethproofs
// links to the page of every team instead, and an answer with a team of
// no count of proofs is no list at all.
func TestEthproofsListsOnlyWhatItCanRead(t *testing.T) {
	boards := ethproofsBoards("ethproofs:week", "proofs of Ethereum blocks", true)
	got, err := boards([]byte(`{"teams":[{"teamName":"A","teamSlug":"../../evil.example","totalProofs":5000,"previousTotalProofs":4000}]}`))
	if err != nil || len(got) != 1 || len(got[0].Rows) != 1 || got[0].Rows[0].Slug != "" {
		t.Fatalf("%+v, %v", got, err)
	}
	if _, err := boards([]byte(`{"teams":[{"teamName":"A","teamSlug":"a","totalProofs":5000}]}`)); err == nil {
		t.Error("a team with no proofs before was read")
	}
	// A week of 2,500 proofs is a team on the list: the least of a week,
	// not of 30 days.
	got, err = boards([]byte(`{"teams":[{"teamName":"A","teamSlug":"a","totalProofs":2500,"previousTotalProofs":2400},{"teamName":"B","teamSlug":"b","totalProofs":3000,"previousTotalProofs":2900}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if st, _, _, _ := got[0].standings(); len(st) != 2 {
		t.Errorf("%d teams of a few thousand proofs a week on the list, want 2", len(st))
	}
}

// A link to the front page of a dashboard the app reads names that
// dashboard, with or without www, and no other link does.
func TestADashboardIsRecognisedByItsFrontPage(t *testing.T) {
	for link, want := range map[string]string{
		"https://ethproofs.org":          "https://ethproofs.org",
		"https://ethproofs.org/":         "https://ethproofs.org",
		"https://ETHPROOFS.org/":         "https://ethproofs.org",
		"https://www.ethproofs.org":      "https://ethproofs.org",
		"https://growthepie.com":         "https://www.growthepie.com",
		"https://defillama.com/":         "https://defillama.com",
		"https://www.validatorqueue.com": "https://www.validatorqueue.com",
		"https://validatorqueue.com/":    "https://www.validatorqueue.com",
		"https://ethproofs.org/teams":    "",
		"https://ethproofs.org/?days=7":  "",
		"https://user@ethproofs.org/":    "",
		"https://ethproofs.org.evil.io/": "",
		"https://example.org/":           "",
		"ethproofs.org":                  "",
	} {
		if got, err := Recognise(link); err != nil || got != want {
			t.Errorf("%s gave %q, %v: want %q", link, got, err, want)
		}
	}
}
