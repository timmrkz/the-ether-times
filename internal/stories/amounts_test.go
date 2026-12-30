package stories

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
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

// newsDraft is a draft that tells the amounts of tell, its other words
// its own, see distinctWords.
func newsDraft(headline, mark, tell string) string {
	return fmt.Sprintf(`{"headline":%q,"blurb":%q}`, headline, distinctWords(mark, 34)+" "+tell)
}

// A draft that
// leaves a number of it out is kept and counted, never asked for again:
// a fact missing is better than a fact wrong, and asking again took
// longer without drafting better, as Tim said on 20 December 2026.
// Aztec's record was in one draft of twelve on 18 December 2026.
func TestADraftThatMissesANumberOfTheNewsIsKeptAndNeverAskedAgain(t *testing.T) {
	t.Parallel()
	first := `{"aim":"Tell the record.","drafts":[` +
		newsDraft("Aztec sets a record", "a", "It hit 32,820 a day, up 47 % in a week.") + `,` +
		newsDraft("Aztec grows", "b", "It grew 47 % in a week.") + `,` +
		newsDraft("Aztec busy", "c", "Its record is 32.8k a day, 47 % more than a week before.") + `]}`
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
	if strings.Join(got, "|") != "Aztec sets a record|Aztec grows|Aztec busy" || r.Thin != 1 || len(asks) != 1 {
		t.Errorf("the round is %v after %d asks, %d thin, want all three kept in one ask and the one without the record counted", got, len(asks), r.Thin)
	}
}

// What the numbers of a draft are held to is the story's sources and Tim's
// note, never his blurbs of other stories, whose numbers are not this story's.
func TestADraftIsNotHeldToTimsBlurbs(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Items: []string{"i"}, Note: "Say it beat the 30,000 of Scroll."}
	items := map[string]store.Item{"i": {ID: "i", URL: "https://aztec.example/stats", Kind: "post", Text: "Aztec hit a record 32,820 transactions."}}
	blurbs := "Headlines and blurbs as Tim published them:\n- Lido: Lido holds 9,000,000 ETH.\n"
	a := DraftAsk(s, "Brief.", "Style.", blurbs, Angles[:2], 40, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC), items, nil, "", nil)
	if marked := a.unstated(store.Draft{Blurb: "Aztec beat Scroll's 30,000 with 32,820"}); marked != "" {
		t.Errorf("a draft of the items and the note has %q marked", marked)
	}
	if a.unstated(store.Draft{Blurb: "Lido holds 9 million ETH"}) == "" {
		t.Error("a number of Tim's blurbs of another story counts as stated")
	}
}

// A post that writes its numbers in bold states them as any other does, seen in a report
// of 30 December 2026, where every draft of such a post wore its right numbers in red.
func TestANumberAPostWritesInBoldIsStated(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Items: []string{"i"}}
	items := map[string]store.Item{"i": {ID: "i", URL: "https://aztec.example/stats", Kind: "post", Text: sources.Plain("Aztec cut its proofs to 𝟲𝟴 seconds and saved $𝟮𝟬𝟬 𝗺𝗶𝗹𝗹𝗶𝗼𝗻.", sources.MaxText)}}
	a := DraftAsk(s, "Brief.", "Style.", "", Angles[:2], 40, time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC), items, nil, "", nil)
	if marked := a.unstated(store.Draft{Blurb: "Proofs take 68 seconds, which saves $200 million"}); marked != "" {
		t.Errorf("the draft has %q marked, which the post states", marked)
	}
	if a.unstated(store.Draft{Blurb: "Proofs take 90 seconds"}) == "" {
		t.Error("a number the post doesn't state is not marked")
	}
	// The same post pasted into a note, which keeps what was typed.
	own := DraftAsk(store.Story{ID: "own", Note: "Proofs now take 𝟲𝟴 seconds."}, "Brief.", "Style.", "", Angles[:2], 40, time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC), nil, nil, "", nil)
	if marked := own.unstated(store.Draft{Blurb: "Proofs take 68 seconds"}); marked != "" {
		t.Errorf("the draft has %q marked, which the note states", marked)
	}
}

// The numbers of a draft are a model's answer, untrusted text, so they
// are read by code that never panics.
func FuzzAmounts(f *testing.F) {
	for _, seed := range []string{"$1.63 million", "32,820", "+24 %", "EIP-8483", "1,000,000,000,000,000,000 trillion", "9.9.9.9", "-", "$", "1e309", ",,,"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		got := amounts(text)
		_ = unstatedRule(text)(store.Draft{Headline: text, Blurb: text})
		_ = carries(store.Draft{Blurb: text}, got)
		_ = amountsOf(text)
	})
}

// BenchmarkNumbersOfARound is what Go adds to a round of eight drafts of
// the largest sources: each draft held to them, checked
// for the news' numbers and written with the house's words.
func BenchmarkNumbersOfARound(b *testing.B) {
	from := strings.Repeat("Aztec's daily transactions hit a record 32,820 on 18 December, up 47 % in a week, from $1.63 million. ", 450)
	const news = "Aztec's transactions hit a record 32,820 a day, up 47 % in a week"
	d := store.Draft{Headline: "Aztec sets a record", Blurb: distinctWords("w", 30) + " It hit 32,820 a day, up 47 % in a week, on-chain."}
	house := parseHouseWords(store.DefaultHouseWords)
	for b.Loop() {
		mark, need := unstatedRule(from), amountsOf(news)
		for range 8 {
			_, _ = mark(d), carries(d, need)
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
	answer := `{"aim":"Tell it.","drafts":[` +
		newsDraft("Aztec hits 40,000", "a", "It hit 40,000 a day, worth $1.2 billion.") + `,` +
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
	if drafts[0].Unstated != "40,000\n$1.2 billion" || drafts[1].Unstated != "" || r.Made != 1 || r.Copies != 1 {
		t.Errorf("marks %q and %q, %d made, %d copies, want 40,000 and $1.2 billion marked once each on the first alone", drafts[0].Unstated, drafts[1].Unstated, r.Made, r.Copies)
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
