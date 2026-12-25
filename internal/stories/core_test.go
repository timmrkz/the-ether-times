package stories

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// The amounts a text states are its numbers that count as facts, as the
// sources and the drafts write them, and never the numbers of a name, a
// day of the month or a year.
// The interface reads the same cases, see frontend/src/lib/amounts.ts.
func TestAmountsAreTheNumbersThatCountAsFacts(t *testing.T) {
	t.Parallel()
	var cases struct {
		Texts []struct {
			Text    string
			Amounts []struct {
				Value   float64
				Percent bool
			}
		}
		Pairs []struct {
			A, B string
			Same bool
		}
	}
	if err := json.Unmarshal(amountCases, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases.Texts) == 0 || len(cases.Pairs) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range cases.Texts {
		var want []amount
		for _, a := range c.Amounts {
			want = append(want, amount{a.Value, a.Percent})
		}
		if got := amounts(c.Text); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("amounts(%q) = %v, want %v", c.Text, got, want)
		}
	}
	for _, c := range cases.Pairs {
		if got := holds(amounts(c.A), amounts(c.B)[0]); got != c.Same {
			t.Errorf("%q and %q are one amount: %v, want %v", c.A, c.B, got, c.Same)
		}
	}
}

//go:embed testdata/amounts.json
var amountCases []byte

// A core is held to the sources: a number they do not state is named
// back to the model, and a data story's core tells its finding's change
// with what it compares with. A core without numbers, or none at all,
// misses nothing.
func TestACoreIsHeldToTheSources(t *testing.T) {
	t.Parallel()
	from := "Aztec's daily transactions hit a record 32,820 on 18 December, up 47 % in a week."
	news := coreRule(from, nil)
	for _, c := range []struct {
		core []string
		miss bool
	}{
		{nil, false},
		{[]string{"Aztec's transactions hit a record of 32,820 a day"}, false},
		{[]string{"Aztec's mainnet is live"}, false},
		{[]string{"Aztec hit 40,000 transactions a day"}, true},
		{[]string{"A record of 32,820 a day", "up 60 % in a week"}, true},
	} {
		if got := news(c.core); (got != "") != c.miss {
			t.Errorf("core %q misses %q, want a miss %v", c.core, got, c.miss)
		}
	}
	if got := news([]string{"Aztec hit 40,000 transactions a day"}); !strings.Contains(got, "40000") || !strings.Contains(got, "Name a core the sources state") {
		t.Errorf("the miss does not name the number or ask again: %q", got)
	}
	// A record states no per cent, so its core needs none, as
	// Finding.text in internal/sources/data writes it.
	record := "Daily transactions on Aztec at a record 32,820. Daily transactions on Aztec were 32,820 on 18 December 2026. Its record: 32,820."
	if got := coreRule(record, []string{record})([]string{"Aztec's daily transactions hit a record 32,820"}); got != "" {
		t.Errorf("a record's core misses %q", got)
	}
	finding := "Value secured by Unichain up 24 % in a week. Value secured by Unichain was $122 million on 13 December 2026. A week before: $98.4 million, +24 %."
	data := coreRule(finding, []string{finding})
	for _, c := range []struct {
		core []string
		miss bool
	}{
		{[]string{"Value secured by Unichain rose 24 % in a week to $122 million"}, false},
		{[]string{"Value secured rose 24 %", "from $98.4 million a week before"}, false},
		{[]string{"Value secured by Unichain rose 24 % in a week"}, true},
		{[]string{"Unichain holds $122 million"}, true},
	} {
		if got := data(c.core); (got != "") != c.miss {
			t.Errorf("data core %q misses %q, want a miss %v", c.core, got, c.miss)
		}
	}
}

// coreDraft is a draft that tells the amounts of tell, its other words
// its own, see distinctWords.
func coreDraft(headline, mark, tell string) string {
	return fmt.Sprintf(`{"headline":%q,"blurb":%q}`, headline, distinctWords(mark, 34)+" "+tell)
}

// Every draft of a round is asked to carry the core, and a draft that
// leaves a number of it out is kept and counted, never asked for again:
// a fact missing is better than a fact wrong, and asking again took
// longer without drafting better, as Tim said on 20 December 2026.
// Aztec's record was in one draft of twelve on 18 December 2026.
func TestADraftThatMissesTheCoreIsKeptAndNeverAskedAgain(t *testing.T) {
	t.Parallel()
	core := `"core":["Aztec's transactions hit a record 32,820 a day","up 47 % in a week"]`
	first := `{"aim":"Tell the record.",` + core + `,"drafts":[` +
		coreDraft("Aztec sets a record", "a", "It hit 32,820 a day, up 47 % in a week.") + `,` +
		coreDraft("Aztec grows", "b", "It grew 47 % in a week.") + `,` +
		coreDraft("Aztec busy", "c", "Its record is 32.8k a day, 47 % more than a week before.") + `]}`
	var asks []Ask
	e := &Editor{Model: func(_ context.Context, a Ask) (string, error) {
		asks = append(asks, a)
		return first, nil
	}}
	s := store.Story{ID: "s", Items: []string{"i"}}
	items := map[string]store.Item{"i": {ID: "i", URL: "https://aztec.example/stats", Kind: "post", Text: "Aztec's daily transactions hit a record 32,820 on 18 December, up 47 % in a week."}}
	day := time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC)
	r := &Result{}
	drafts, err := e.round(context.Background(), settings{words: 40}, 3, r, nil, func(angles []Angle) Ask {
		return DraftAsk(s, "Brief.", "Style.", "", angles, 40, day, items, nil, "", nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range drafts {
		got = append(got, d.Headline)
	}
	if strings.Join(got, "|") != "Aztec sets a record|Aztec grows|Aztec busy" || r.Thin != 1 || r.CoreMisses != 0 || len(asks) != 1 {
		t.Errorf("the round is %v after %d asks, %d thin, %d core misses, want all three kept in one ask and the one without the record counted", got, len(asks), r.Thin, r.CoreMisses)
	}
}

// A core with a number the sources do not state is named back to the
// model when the round asks again for places still empty, and no draft
// is held to it. A draft that misses the core is counted, and left out
// here only because the round is full.
func TestACoreTheSourcesDoNotStateIsAskedAgain(t *testing.T) {
	t.Parallel()
	first := `{"aim":"Tell it.","core":["Aztec hit 40,000 transactions a day"],"drafts":[` +
		coreDraft("Aztec sets a record", "a", "It hit a record.") + `]}`
	again := `{"aim":"Tell it.","core":["Aztec hit a record 32,820 a day"],"drafts":[` +
		coreDraft("Aztec busy", "b", "A record 32,820 a day.") + `,` + coreDraft("Aztec quiet", "c", "Nothing new.") + `]}`
	var asks []Ask
	e := &Editor{Model: func(_ context.Context, a Ask) (string, error) {
		asks = append(asks, a)
		if len(asks) == 1 {
			return first, nil
		}
		return again, nil
	}}
	s := store.Story{ID: "s", Items: []string{"i"}}
	items := map[string]store.Item{"i": {ID: "i", URL: "https://aztec.example/stats", Kind: "post", Text: "Aztec's daily transactions hit a record 32,820 on 18 December."}}
	r := &Result{}
	drafts, err := e.round(context.Background(), settings{words: 40}, 2, r, nil, func(angles []Angle) Ask {
		return DraftAsk(s, "Brief.", "Style.", "", angles, 40, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC), items, nil, "", nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 2 || drafts[0].Headline != "Aztec sets a record" || drafts[1].Headline != "Aztec busy" || r.CoreMisses != 1 || r.Thin != 1 {
		t.Errorf("the round is %+v, %d core misses, %d thin, want the first draft kept and the one without the core counted", drafts, r.CoreMisses, r.Thin)
	}
	if len(asks) != 2 || !strings.Contains(asks[1].User, "The core you named misses: the sources state none of 40000") {
		t.Errorf("the ask again does not say what the core missed:\n%s", asks[len(asks)-1].User)
	}
}

// What a core is held to is the story's sources and Tim's note, never
// his blurbs of other stories, whose numbers are not this story's.
func TestACoreIsNotHeldToTimsBlurbs(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Items: []string{"i"}, Note: "Say it beat the 30,000 of Scroll."}
	items := map[string]store.Item{"i": {ID: "i", URL: "https://aztec.example/stats", Kind: "post", Text: "Aztec hit a record 32,820 transactions."}}
	blurbs := "Headlines and blurbs as Tim published them:\n- Lido: Lido holds 9,000,000 ETH.\n"
	a := DraftAsk(s, "Brief.", "Style.", blurbs, Angles[:2], 40, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC), items, nil, "", nil)
	if a.core == nil {
		t.Fatal("a drafting has no core rule")
	}
	if miss := a.core([]string{"Aztec beat Scroll's 30,000 with 32,820"}); miss != "" {
		t.Errorf("a core of the items and the note misses %q", miss)
	}
	if miss := a.core([]string{"Lido holds 9 million ETH"}); miss == "" {
		t.Error("a core of Tim's blurbs of another story misses nothing")
	}
}

// The core reads from a model's answer, untrusted text, so its numbers
// are read by code that never panics.
func FuzzAmounts(f *testing.F) {
	for _, seed := range []string{"$1.63 million", "32,820", "+24 %", "EIP-8483", "1,000,000,000,000,000,000 trillion", "9.9.9.9", "-", "$", "1e309", ",,,"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		got := amounts(text)
		_ = coreRule(text, []string{text})(strings.Split(text, "\n"))
		_ = unstatedRule(text)(store.Draft{Headline: text, Blurb: text})
		_ = carries(store.Draft{Blurb: text}, got)
		_ = coreSaid(strings.Split(text, "\n"))
	})
}

// BenchmarkCoreOfARound is what Go adds to a round of eight drafts of
// the largest sources: the core held to them, and each draft checked
// for the core's numbers and written with the house's words.
func BenchmarkCoreOfARound(b *testing.B) {
	from := strings.Repeat("Aztec's daily transactions hit a record 32,820 on 18 December, up 47 % in a week, from $1.63 million. ", 450)
	core := []string{"Aztec's transactions hit a record 32,820 a day", "up 47 % in a week"}
	d := store.Draft{Headline: "Aztec sets a record", Blurb: distinctWords("w", 30) + " It hit 32,820 a day, up 47 % in a week, on-chain."}
	house := parseHouseWords(store.DefaultHouseWords)
	for b.Loop() {
		_ = coreRule(from, []string{from[:400]})(core)
		need := coreAmountsOf(core)
		for range 8 {
			_ = carries(d, need)
			_ = house.apply(d.Blurb)
		}
	}
}

// A draft that tells a number no source states is kept, and the number
// is marked on it as it writes it, so Tim takes the rest and leaves the
// number, as he asked on 20 December 2026. A number the sources state in
// other words, 32.8k for 32,820, is no mark, and a copy is still a copy.
func TestADraftOfAMadeUpNumberIsKeptWithTheNumberMarked(t *testing.T) {
	t.Parallel()
	own := distinctWords("b", 34) + " A record 32.8k a day."
	answer := `{"aim":"Tell it.","core":["Aztec hit 40,000 transactions a day"],"drafts":[` +
		coreDraft("Aztec hits 40,000", "a", "It hit 40,000 a day, worth $1.2 billion.") + `,` +
		fmt.Sprintf(`{"headline":"Aztec busy","blurb":%q}`, own) + `,` +
		fmt.Sprintf(`{"headline":"Aztec busy again","blurb":%q}`, own) + `]}`
	asks := 0
	e := &Editor{Model: func(context.Context, Ask) (string, error) {
		asks++
		return answer, nil
	}}
	s := store.Story{ID: "s", Items: []string{"i"}}
	items := map[string]store.Item{"i": {ID: "i", URL: "https://aztec.example/stats", Kind: "post", Text: "Aztec's daily transactions hit a record 32,820 on 18 December."}}
	r := &Result{}
	drafts, err := e.round(context.Background(), settings{words: 40}, 2, r, nil, func(angles []Angle) Ask {
		return DraftAsk(s, "Brief.", "Style.", "", angles, 40, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC), items, nil, "", nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 2 || drafts[0].Headline != "Aztec hits 40,000" || drafts[1].Headline != "Aztec busy" || asks != 1 {
		t.Fatalf("the round is %+v after %d asks, want the draft of the made-up number kept beside the other, in one ask", drafts, asks)
	}
	if drafts[0].Unstated != "40,000\n$1.2 billion" || drafts[1].Unstated != "" || r.Made != 1 || r.CoreMisses != 1 || r.Copies != 1 {
		t.Errorf("marks %q and %q, %d made, %d core misses, %d copies, want 40,000 and $1.2 billion marked once each on the first alone", drafts[0].Unstated, drafts[1].Unstated, r.Made, r.CoreMisses, r.Copies)
	}
}

// An answer counts as told once one sentence of a draft says what only
// the answer brought: a number of it, or two of its words. One word is
// chance, and what the headline or another fact said already is no
// answer reaching the draft.
func TestAnAnswerReachesADraftBySomethingOnlyItSays(t *testing.T) {
	for _, c := range []struct {
		name, fact, headline, blurb string
		want                        bool
	}{
		{"a number", "Aave V3: $74.1 million in the last 30 days", "Aave earns more", "Its revenue in 30 days reached 74.1 million dollars.", true},
		{"two words", "Metis said its current assessment is that user assets are safe", "Metis pauses", "Nothing moves. Metis claims user assets are safe.", true},
		{"in the headline", "Metis said its current assessment is that user assets are safe", "Metis calls user assets safe", "Nothing moves.", true},
		{"one word", "The commissioner leaves with a majority", "The agency has a new chair", "Two seats stay empty as he leaves.", false},
		{"two words of two sentences", "The commissioner leaves with a majority", "New chair", "He leaves. It has no majority.", false},
		{"what was known", "Aave V3 earned more: 30 % of lending", "Aave leads", "Aave V3 earned more in December, 30 % of lending.", false},
		{"nothing of it", "The bridge holds $5 million", "Aave earns more", "Aave V3 earned more.", false},
	} {
		answer := store.Fact{ID: 3, Quote: c.fact}
		s := store.Story{Headline: "Aave revenue rises", Research: &store.Research{
			// The file's core holds the answer too, once it is found.
			Core:  c.fact,
			Facts: []store.Fact{{ID: 1, Quote: "Aave V3 earned more in December."}, {ID: 2, Quote: "Aave leads lending with 30 %."}, answer},
		}, Drafts: []store.Draft{{Headline: "Another draft", Blurb: "Of something else.", Round: 2}, {Headline: c.headline, Blurb: c.blurb, Round: 2}}}
		if got := Reached(s, 2, []store.Fact{answer}); got != c.want {
			t.Errorf("%s: told %v, want %v", c.name, got, c.want)
		}
		// Only the drafts written after the answer was found can tell it.
		if Reached(s, 3, []store.Fact{answer}) || Reached(s, 2, nil) {
			t.Errorf("%s: told by a draft of another round, or with no answer", c.name)
		}
	}
}

// A number said shorter than the source has it is no other number, and one
// of as many digits is, a year too, or one further off than the 3 % every
// comparison here allows. The first of each pair is what the user typed.
func TestANumberSaidShorterIsTheSame(t *testing.T) {
	t.Parallel()
	const now = "They received 136,705 ETH in repayments."
	for _, c := range []struct {
		was, now string
		want     bool
	}{
		{"They received 137k ETH in repayments.", now, true},
		{"They received 136k ETH in repayments.", now, true},
		{"They received 137,000 ETH in repayments", now, true},
		{now, now, true},
		{"They received 138k ETH in repayments.", now, false},
		{"They received 136,706 ETH in repayments.", now, false},
		{"They received 137k percent of ETH in repayments", now, false},
		{"Genesis received 137k ETH in repayments.", now, false},
		{"They received ETH in repayments.", now, false},
		{"It lands in 2027.", "It lands in 2026.", false},
		{"It rose 1.6 %.", "It rose 16.2 %.", false},
		{"It rose 1.6 million.", "It rose $1.63 million.", true},
		{"It holds $3.5 trillion.", "It holds $3.5T.", true},
		{"The cap is £40 billion.", "The cap is £35 billion.", false},
		{"They hold $30 billion.", "They hold $38 billion.", false},
		{"It fell 45 %.", "It fell 4.5 %.", false},
		{"It costs 15 cents.", "It costs 1.5 cents.", false},
		{"It lists 12 tokens.", "It lists 7 tokens.", false},
		{"It is set.", "It is set.", true},
	} {
		if got := restated(c.was, c.now); got != c.want {
			t.Errorf("%q for %q: %v, want %v", c.was, c.now, got, c.want)
		}
	}
}

// Counts is what answers how much: a small number counts, and one that is a
// date or part of a name says how much of nothing.
func TestCountsReadsANumberOfSomething(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"Full history now fits on an ordinary server instead of a storage array": false,
		"We also made Nethermind faster under real traffic.":                     false,
		"That's why @0xProject is moving its Ethereum traffic to us.":            false,
		"EIP-8483 ships with v6 on L2 by 14:45.":                                 false,
		"It started on 22 September 2026, and ends on January 7, 2027.":          false,
		"Released 2026-09-01 at 9:30.":                                           false,
		"A full archive takes ~2.1 TB.":                                          true,
		"It takes 2.1TB on disk.":                                                true,
		"Blocks run 1.8x faster.":                                                true,
		"It now needs two servers.":                                              true,
		"The hacker took 8,535 ETH.":                                             true,
		"It is up 5 % since 2025.":                                               true,
		"Nethermind 2.0.0 is faster under real traffic.":                         false,
		"Geth 1.16 is out.":                                                      false,
		"Zero-knowledge proofs make Nethermind faster.":                          false,
		"Nethermind is audited by a third party.":                                false,
		"It is a Layer 2 network, in Phase 2, with EIP 7702.":                    false,
		"Sent to 0xd8dA6BF26964aF9D7eEd9e03E53415D37aA96045.":                    false,
		"It starts at 3 PM UTC. Released on 22/09/2026.":                         false,
		"In 2025 transactions rose, and in March 2026 too.":                      false,
		"It now runs on 12 markets.":                                             true,
		"1,200 decentralized nodes run it.":                                      true,
		"It needs 3 separate servers.":                                           true,
		"Supply decreased 4,200 ETH.":                                            true,
		"Load times decreased 1.8x.":                                             true,
		"Nethermind needs 2.3 TB.":                                               true,
		"In March 2,000 nodes ran it.":                                           true,
		"A validator may hold up to 2048 ETH.":                                   true,
		"It handles 2000 transactions per second.":                               true,
		"It is twenty times faster.":                                             true,
		"Throughput rose tenfold.":                                               true,
		"Throughput tripled.":                                                    true,
		"Fifteen servers are needed.":                                            true,
		"Gas fell to 1gwei.":                                                     true,
		"A third of all validators run it.":                                      true,
	} {
		if got := Counts(text); got != want {
			t.Errorf("%q counts %v, want %v", text, got, want)
		}
	}
}
