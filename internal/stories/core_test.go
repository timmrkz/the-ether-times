package stories

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// The amounts a text states are its numbers that count as facts, as the
// sources and the drafts write them, and never the numbers of a name, a
// day of the month or a year.
func TestAmountsAreTheNumbersThatCountAsFacts(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text string
		want []amount
	}{
		{"Aztec hit a record 32,820 transactions", []amount{{value: 32820}}},
		{"Value secured was $122 million, a week before $98.4 million, +24 %.", []amount{{value: 122e6}, {value: 98.4e6}, {value: 24, percent: true}}},
		{"fees rose 318 percent to $1.2bn", []amount{{value: 318, percent: true}, {value: 1.2e9}}},
		{"5k validators left the queue", []amount{{value: 5000}}},
		{"$3 for each swap", []amount{{value: 3}}},
		{"EIP-8483 ships in v6 on an L2 with 0x02 keys", nil},
		{"On 13 December 2026, 7 teams met", nil},
		{"#211 and fact_12 and 1.5.2", nil},
		{"2,000 validators left at 14:45", []amount{{value: 2000}}},
	} {
		got := amounts(c.text)
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("amounts(%q) = %v, want %v", c.text, got, c.want)
		}
	}
	for _, c := range []struct{ a, b string }{
		{"32,820", "32.8k"},
		{"$1.63 million", "1.6 million"},
		{"125 %", "125 percent"},
		{"234,567", "234k"},
	} {
		if !holds(amounts(c.a), amounts(c.b)[0]) {
			t.Errorf("%q and %q are not one amount", c.a, c.b)
		}
	}
	if holds(amounts("125 people"), amounts("125 %")[0]) || holds(amounts("32,820"), amounts("36,000")[0]) {
		t.Error("a count holds a per cent, or two amounts 10 % apart are one")
	}
}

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
		if got, _ := news(c.core); (got != "") != c.miss {
			t.Errorf("core %q misses %q, want a miss %v", c.core, got, c.miss)
		}
	}
	if got, made := news([]string{"Aztec hit 40,000 transactions a day"}); len(made) != 1 || made[0].value != 40000 || !strings.Contains(got, "40000") || !strings.Contains(got, "Name a core the sources state") {
		t.Errorf("the miss does not name the number or ask again: %q", got)
	}
	// A record states no per cent, so its core needs none, as
	// Finding.text in internal/sources/data writes it.
	record := "Daily transactions on Aztec at a record 32,820. Daily transactions on Aztec were 32,820 on 18 December 2026. Its record: 32,820."
	if got, _ := coreRule(record, []string{record})([]string{"Aztec's daily transactions hit a record 32,820"}); got != "" {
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
		if got, _ := data(c.core); (got != "") != c.miss {
			t.Errorf("data core %q misses %q, want a miss %v", c.core, got, c.miss)
		}
	}
}

// coreDraft is a draft that tells the amounts of tell, its other words
// its own, see distinctWords.
func coreDraft(headline, mark, tell string) string {
	return fmt.Sprintf(`{"headline":%q,"blurb":%q}`, headline, distinctWords(mark, 34)+" "+tell)
}

// Every draft of a round carries the core: a draft that leaves a number
// of it out is asked for again, with the core named, and stands in only
// for a place nothing else fills. Aztec's record was in one draft of
// twelve on 18 December 2026, and Tim edited another.
func TestEveryDraftCarriesTheCore(t *testing.T) {
	t.Parallel()
	core := `"core":["Aztec's transactions hit a record 32,820 a day","up 47 % in a week"]`
	first := `{"aim":"Tell the record.",` + core + `,"drafts":[` +
		coreDraft("Aztec sets a record", "a", "It hit 32,820 a day, up 47 % in a week.") + `,` +
		coreDraft("Aztec grows", "b", "It grew 47 % in a week.") + `,` +
		coreDraft("Aztec busy", "c", "Its record is 32.8k a day, 47 % more than a week before.") + `]}`
	again := `{"aim":"Carry the core.",` + core + `,"drafts":[` + coreDraft("Aztec doubles down", "d", "A record 32,820 a day came after a rise of 47 % in a week.") + `]}`
	var asks []Ask
	e := &Editor{Model: func(_ context.Context, a Ask) (string, error) {
		asks = append(asks, a)
		if len(asks) == 1 {
			return first, nil
		}
		return again, nil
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
	if strings.Join(got, "|") != "Aztec sets a record|Aztec busy|Aztec doubles down" || r.Thin != 1 || r.CoreMisses != 0 || len(asks) != 2 {
		t.Errorf("the round is %v after %d asks, %d thin, %d core misses, want the draft without the record asked for again", got, len(asks), r.Thin, r.CoreMisses)
	}
	if !strings.Contains(asks[1].User, "The core, which every draft carries") || !strings.Contains(asks[1].User, "- up 47 % in a week") || !strings.Contains(asks[1].User, "were not kept") {
		t.Errorf("the ask again does not name the core and the drafts left out:\n%s", asks[1].User)
	}
}

// A core with a number the sources do not state is named back to the
// model, and no draft is held to it: the drafts are kept, and the ask
// again says what the core missed.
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
		t.Errorf("the round is %+v, %d core misses, %d thin, want the first draft kept and the one without the core left out", drafts, r.CoreMisses, r.Thin)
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
	if miss, _ := a.core([]string{"Aztec beat Scroll's 30,000 with 32,820"}); miss != "" {
		t.Errorf("a core of the items and the note misses %q", miss)
	}
	if miss, _ := a.core([]string{"Lido holds 9 million ETH"}); miss == "" {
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
		_, _ = coreRule(text, []string{text})(strings.Split(text, "\n"))
		_ = tells(store.Draft{Blurb: text}, got)
		_ = carries(store.Draft{Blurb: text}, got)
		_ = coreSaid(strings.Split(text, "\n"), true)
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
		_, _ = coreRule(from, []string{from[:400]})(core)
		need := coreAmountsOf(core)
		for range 8 {
			_ = carries(d, need)
			_ = house.apply(d.Blurb)
		}
	}
}

// A draft that tells a number the core made up, one no source states, is
// asked for again, and when the asks run out it stands in for a place
// nothing else fills, since it is a take of its own. A copy of a draft
// of the round counts as a copy, never as held back for the core, so it
// never stands in.
func TestADraftOfAMadeUpNumberStandsInOnlyForAnEmptyPlace(t *testing.T) {
	t.Parallel()
	own := distinctWords("b", 34) + " A record 32,820 a day."
	answer := `{"aim":"Tell it.","core":["Aztec hit 40,000 transactions a day"],"drafts":[` +
		coreDraft("Aztec hits 40,000", "a", "It hit 40,000 a day.") + `,` +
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
	drafts, err := e.round(context.Background(), settings{words: 40}, 3, r, nil, func(angles []Angle) Ask {
		return DraftAsk(s, "Brief.", "Style.", "", angles, 40, time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC), items, nil, "", nil)
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range drafts {
		got = append(got, d.Headline)
	}
	if strings.Join(got, "|") != "Aztec busy|Aztec hits 40,000" || r.Thin != asks || r.Copies != asks || r.CoreMisses != asks || asks < 2 {
		t.Errorf("the round is %v after %d asks, %d thin, %d copies, %d core misses, want the draft of the made-up number asked again and standing in, and the copy never", got, asks, r.Thin, r.Copies, r.CoreMisses)
	}
}
