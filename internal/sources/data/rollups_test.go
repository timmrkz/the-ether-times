package data

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// growthepie's rollups by the data they posted are read from its answer
// recorded on 23 December 2026, cut the way the map keeps it: the seven
// it lists, never the rest as one, in GB as its own page counts them.
// Base posted 98,977 blobs' worth in the 7 days to 22 December, 12.1 GB,
// where Blobscan counts 103,768 blobs. Each rollup has the name it has on
// Blobscan's board, by which a move both show is one story, issue 388.
func TestGrowthepieBacksBlobscansRollups(t *testing.T) {
	t.Parallel()
	cut, err := growthepieConsumersCut(fixture(t, growthepieConsumers))
	if err != nil {
		t.Fatal(err)
	}
	got, err := growthepieBoards(cut)
	if err != nil || len(got) != 1 {
		t.Fatalf("%d boards, %v", len(got), err)
	}
	b := got[0]
	_, now, _, _ := b.standings()
	want := []string{"Base", "Robinhood Chain", "OP Mainnet", "X Layer", "Arbitrum", "Ink", "Worldchain"}
	if names := namesOf(now); !slices.Equal(names, want) {
		t.Errorf("the board is %q, want %q", names, want)
	}
	if week := amount(now[0].Week, b.Unit); week != "12.1 GB" {
		t.Errorf("Base posted %s in the week, want 12.1 GB", week)
	}
	if !strings.HasSuffix(b.Note, "here to the end of 22 December 2026.") {
		t.Errorf("the note says %q", b.Note)
	}
	blobs, err := blobscanBoards(fixture(t, blobscanRollups))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range want {
		if !slices.Contains(namesOf(blobs[0].Rows), name) {
			t.Errorf("Blobscan's board names no %s", name)
		}
	}
}

func namesOf(rows []row) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.Name)
	}
	return out
}

// consumerDays is a chain of growthepie's answer that posted each of
// bytes, the day last first, its columns in an order of their own.
func consumerDays(name string, last time.Time, bytes []float64) string {
	days := make([]string, len(bytes))
	for i, b := range bytes {
		days[i] = fmt.Sprintf(`[%d,%q,%g]`, last.AddDate(0, 0, -i).UnixMilli(), name, b)
	}
	return `{"daily":{"types":["unix","name","data_posted"],"values":[` + strings.Join(days, ",") + `]}}`
}

func consumersDoc(chains map[string]string) []byte {
	parts := make([]string, 0, len(chains))
	for key, c := range chains {
		parts = append(parts, fmt.Sprintf(`%q:%s`, key, c))
	}
	return []byte(`{"data":{"da_layers":{"da_ethereum_blobs":{"90d":{"da_consumers":{` + strings.Join(parts, ",") + `}}}}}}`)
}

// A rollup that passes the leader is told on growthepie's board as on
// Blobscan's, about the row of the same name, with which rollups the
// board lists and the day its days end. The rest as one, larger than
// any, is no rollup and never leads, and one whose days end before the
// newest is left off, so its missing days are never told as its fall.
func TestARollupThatLeadsIsToldByGrowthepieToo(t *testing.T) {
	t.Parallel()
	last := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	days := func(now, before float64) []float64 {
		out := make([]float64, 60)
		for i := range out {
			out[i] = now
			if i >= 30 {
				out[i] = before
			}
		}
		return out
	}
	chains := map[string]string{
		"base":      consumerDays("Base", last, days(2e9, 1e9)),
		"robinhood": consumerDays("Robinhood Chain", last, days(1.5e9, 1.5e9)),
		"others":    consumerDays("Others", last, days(9e9, 9e9)),
		"soneium":   consumerDays("Soneium", last.AddDate(0, 0, -5), days(3e9, 3e9)),
	}
	for _, name := range []string{"Ink", "Arbitrum", "OP Mainnet", "Worldchain", "X Layer"} {
		chains[strings.ToLower(name)] = consumerDays(name, last, days(1.4e9, 1.4e9))
	}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	place := store.Place{Kind: "da_consumers", Subject: blobscanLayer}
	got, mv, err := growthepie.visit(func(string) ([]byte, error) { return consumersDoc(chains), nil }, place, now, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || mv != nil {
		t.Fatalf("told %+v, bringing %+v", got, mv)
	}
	it := got[0].item
	if it.Title != "Base passes Robinhood Chain to lead data posted to Ethereum in blobs" || got[0].about != "Base" {
		t.Errorf("told %q about %q", it.Title, got[0].about)
	}
	for _, says := range []string{"Base: 55.9 GB in the last 30 days, 1st of 7 rollups", "posted the most data in blobs over the last 90 days", "to the end of 22 December 2026"} {
		if !strings.Contains(it.Text, says) {
			t.Errorf("%q does not say %q", it.Text, says)
		}
	}
}

// A rollup's jump is told on growthepie's board as on Blobscan's: seven
// days far over its usual week, from 5,000 blobs' worth on, and none for
// one that posts too little to be news.
func TestARollupsJumpIsToldByGrowthepieToo(t *testing.T) {
	t.Parallel()
	last := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	jumps := func(week float64) []string {
		chains := map[string]string{}
		for i, name := range []string{"Base", "Robinhood Chain", "Ink", "Arbitrum"} {
			days := make([]float64, 60)
			for d := range days {
				days[d] = float64(4-i) * 1e9
				if name == "Ink" {
					days[d] = week / 7 / 10
					if d < 7 {
						days[d] = week / 7
					}
				}
			}
			chains[strings.ToLower(name)] = consumerDays(name, last, days)
		}
		now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
		got, _, err := growthepie.visit(func(string) ([]byte, error) { return consumersDoc(chains), nil }, store.Place{Kind: "da_consumers", Subject: blobscanLayer}, now, now)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, g := range got {
			out = append(out, g.item.Title)
		}
		return out
	}
	least := float64(5_000 * 128 << 10)
	const jump = "Ink jumps to 0.61 GB in a week in data posted to Ethereum in blobs"
	if got := jumps(least); !slices.Contains(got, jump) {
		t.Errorf("a jump to 5,000 blobs' worth told %q, want %q", got, jump)
	}
	if got := jumps(least * 0.99); slices.ContainsFunc(got, func(title string) bool { return strings.Contains(title, "jumps") }) {
		t.Errorf("a jump to less told %q", got)
	}
}

// Every walk of growthepie reads its rollups, and asks for their answer
// of 2 MB once a day, whatever the number of Collects, since it changes
// once a day.
func TestGrowthepiesRollupsAreReadOnEveryWalkAndAskedForOnceADay(t *testing.T) {
	t.Parallel()
	a := serve(t)
	r := a.reader(1)
	at := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return at }
	var m *store.Map
	for i, want := range []int{1, 1, 2} {
		res, err := read(t, r, growthepie.Address, m, i)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(visitedBy(res), "da_consumers/"+blobscanLayer) {
			t.Errorf("walk %d did not read the rollups: %q", i, visitedBy(res))
		}
		asked := 0
		for _, address := range a.asked {
			if address == growthepieConsumers {
				asked++
			}
		}
		if asked != want {
			t.Errorf("asked for the rollups %d times after walk %d, want %d", asked, i, want)
		}
		m = res.Map
		at = at.Add(keptFor / 2)
	}
	if kept := len(m.Kept[growthepieConsumers].Body); kept == 0 || kept >= len(fixture(t, growthepieConsumers)) {
		t.Errorf("the map keeps %d bytes of the answer", kept)
	}
}

// An answer of another shape is refused with its reason, never read as a
// board of nothing.
func TestGrowthepiesRollupsRefuseWhatTheyCannotRead(t *testing.T) {
	t.Parallel()
	for name, chain := range map[string]string{
		"a column missing":     `{"daily":{"types":["name","unix"],"values":[["Base",1797897600000]]}}`,
		"a day cut short":      `{"daily":{"types":["name","data_posted","unix"],"values":[["Base",1]]}}`,
		"a word for a number":  `{"daily":{"types":["name","data_posted","unix"],"values":[["Base","much",1797897600000]]}}`,
		"a number for a name":  `{"daily":{"types":["name","data_posted","unix"],"values":[[7,1,1797897600000]]}}`,
		"less than nothing":    `{"daily":{"types":["name","data_posted","unix"],"values":[["Base",-1,1797897600000]]}}`,
		"a time past any day":  `{"daily":{"types":["name","data_posted","unix"],"values":[["Base",1,1e300]]}}`,
		"no days of any chain": `{"daily":{"types":["name","data_posted","unix"],"values":[]}}`,
	} {
		doc := consumersDoc(map[string]string{"base": chain})
		if !json.Valid(doc) {
			t.Fatalf("%s: the test's own answer is broken", name)
		}
		if got, err := growthepieBoards(doc); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}
