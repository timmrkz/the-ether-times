package stories

import (
	"context"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// ondo is the story of 26 December 2026 whose email gave one agreement's day
// to two, issue 653: only the first page gives a day, to Asset Management One,
// and only the page of the last fact tells of Hanwha.
func ondo() (store.Story, map[string]store.Item) {
	items := map[string]store.Item{
		"a": {ID: "a", URL: "https://a.example/ondo", Title: "Ondo Jumps 7% as Asset Management One Explores Tokenizing ETFs", At: time.Date(2026, 12, 24, 6, 53, 0, 0, time.UTC),
			Text: "On Dec. 23, Ondo Finance Inc. announced a memorandum of understanding with Asset Management One. A court ruled on the estate of Nate Allman."},
	}
	return store.Story{ID: "s", Items: []string{"a"}, Research: &store.Research{Facts: []store.Fact{
		{ID: 1, Page: "https://ondo.example/hanwha", Quote: "Ondo Finance has signed an MOU with Hanwha Asset Management, one of South Korea's largest ETF managers."},
	}}}, items
}

// A day no page gives to the one a sentence names beside it goes out of the
// sentence, and every other day stays, since a right one taken out is a fact
// lost, and a broken sentence worse than a day too many.
func TestADayOnlyOnePageGivesIsNotGivenToAnother(t *testing.T) {
	t.Parallel()
	s, items := ondo()
	it := items["a"]
	it.Linked = []store.Linked{{URL: "https://c.example", Text: "The bank Paribu grew on December 12."}}
	s.Research.Facts = append(s.Research.Facts,
		store.Fact{ID: 2, Page: "https://d.example", Also: []string{"https://e.example"}, Quote: "The vote at Lido was on December 20."},
		store.Fact{ID: 3, Page: "https://f.example", Quote: "The team of Lido Finance and Securitize counts votes."},
		store.Fact{ID: 4, Page: "https://e.example", Quote: "The vote of Morpho counts too."},
		store.Fact{ID: 5, Page: "https://g.example", Quote: "On Wednesday the bank Garanti said so."},
		store.Fact{ID: 6, Page: "https://h.example", Quote: "It runs on Ethereum since December 17."})
	later := store.Item{ID: "l", URL: "https://l.example", Title: "The bank Akbank rose", At: time.Date(2026, 12, 18, 6, 0, 0, 0, time.UTC)}
	paged := PagedOf([]store.Item{it, later}, s.Research, "The exchange Kraken joins on January 5.", []store.Linked{{URL: "https://b.example", Text: "The lender Aave votes on 2026-12-30."}})
	for _, c := range []struct{ text, want string }{
		{"Ondo Finance Inc. signed MOUs with Asset Management One and Hanwha Asset Management on December 23 to explore tokenizing ETFs. It is early.",
			"Ondo Finance Inc. signed MOUs with Asset Management One and Hanwha Asset Management to explore tokenizing ETFs. It is early."},
		{"On December 23, 2026, Ondo signed with Hanwha.", "Ondo signed with Hanwha."},
		{"On December 23 Ondo signed with Hanwha.", "Ondo signed with Hanwha."},
		{"Ondo signed with Hanwha, on 23 December 2026, for its ETFs.", "Ondo signed with Hanwha for its ETFs."},
		// The page that names Asset Management One gives the day.
		{"Ondo Finance signed with Asset Management One on December 23.", ""},
		// Its item is of the 24th, and tells what is new that day, or the day
		// before.
		{"Ondo rose on December 24.", ""},
		{"The bank Akbank rose on December 17.", ""},
		// Each sentence stands by itself.
		{"Ondo signed on December 23. Hanwha is one of the largest.", ""},
		// The pages an item or a note links to, the note, and every page a fact
		// stands on give days too, and take them from who is not on them.
		{"The bank Paribu grew on December 12.", ""},
		{"The bank Hanwha grew on December 12.", "The bank Hanwha grew."},
		{"The lender Aave votes on December 30.", ""},
		{"The lender Hanwha votes on December 30.", "The lender Hanwha votes."},
		{"The exchange Kraken joins on January 5.", ""},
		{"The exchange Hanwha joins on January 5.", "The exchange Hanwha joins."},
		{"The people of Morpho voted on December 20.", ""},
		{"The people of Securitize voted on December 20.", "The people of Securitize voted."},
		// Its first word names it, and a page that says Wednesday may mean
		// that day.
		{"The people of Lido Finance voted on December 20.", ""},
		{"The bank Garanti signed on December 23.", ""},
		// A name no page tells of, and a day none gives, are for the model's
		// check, which reads what they were made from.
		{"Binance signed on December 23.", ""},
		{"Hanwha signed on December 1.", ""},
		// A sentence that would not read, or say something else, without it.
		{"Hanwha trades on December 23 and 24.", ""},
		{"Hanwha met on December 20, 21 and 22.", ""},
		{"Hanwha trades on December 23 to January 5.", ""},
		{"Hanwha signed on December 20 and shares rose.", "Hanwha signed and shares rose."},
		{"Hanwha sells on December 20 and buys on December 23.", ""},
		{"A vote at Hanwha closes on December 20.", ""},
		{"Hanwha paid based on December 20 prices.", ""},
		{"Hanwha voted on December 20's plan.", ""},
		// What nearly every page names says nothing by it.
		{"Ondo reaches Ethereum on December 23.", ""},
		// The space a text has is its own where nothing goes.
		{"Ondo signed on December 23.\nIt is early.", ""},
	} {
		if c.want == "" {
			c.want = c.text
		}
		if got := paged.Undated(c.text); got != c.want {
			t.Errorf("%q\nis   %q\nwant %q", c.text, got, c.want)
		}
	}
}

// The day old news happened is said by every draft, as the user asked on 25
// December 2026, so it stays though the page that gives it names nobody. Set
// aside, research says nothing of it.
func TestTheDayOfOldNewsStays(t *testing.T) {
	t.Parallel()
	const told = "An attacker took $26 million from Truebit Protocol on January 8."
	it := store.Item{ID: "a", URL: "https://a.example", Title: "The hack of Truebit Protocol"}
	found := &store.Research{Facts: []store.Fact{{ID: 1, Page: "https://b.example", Quote: "On January 8, an attacker drained the bridge."}}}
	if got := PagedOf([]store.Item{it}, found, "", nil).Undated(told); got != "An attacker took $26 million from Truebit Protocol." {
		t.Fatalf("with no day kept for it %q, so the fixture does not show the case", got)
	}
	found.Happened = &store.Happened{On: time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC)}
	if got := PagedOf([]store.Item{it}, found, "", nil).Undated(told); got != told {
		t.Errorf("%q, want the day kept", got)
	}
}

// The draft that went out loses the day before the fact check looks, which
// had let it through, and a mending does not bring it back. The words it was
// written in stay with it, and the other draft stays as it is.
func TestADraftLosesADayItGaveToAnother(t *testing.T) {
	t.Parallel()
	const (
		dated  = "Ondo signed MOUs with Asset Management One and Hanwha on December 23."
		bare   = "Ondo signed MOUs with Asset Management One and Hanwha."
		mended = "Ondo has MOUs with Asset Management One and Hanwha."
	)
	s, items := ondo()
	right := store.Draft{Headline: "Ondo signs", Blurb: "Ondo signed with Asset Management One on December 23."}
	for name, c := range map[string]struct {
		check   map[string]ruling
		instead map[string]string
		blurb   string
		was     string
	}{
		"nothing else is wrong":     {blurb: bare, was: dated},
		"a mending has no such day": {check: map[string]ruling{"MOUs": doubt}, instead: map[string]string{"MOUs": "Ondo has MOUs with Asset Management One and Hanwha on December 23."}, blurb: mended, was: dated + "\n" + bare},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := &checker{checks: []map[string]ruling{c.check, nil}, instead: c.instead}
			var r Result
			got := backing(t, m.ask).checked(context.Background(), &r, []store.Draft{{Headline: "Two deals", Blurb: dated}, right}, func(drafts []store.Draft) factCheck {
				return BackedCheck(s, drafts, items, nil, "", nil)
			})
			if got[0].Blurb != c.blurb || got[0].Mended != c.was || r.Undated != 1 {
				t.Errorf("%d days taken out, the draft is %+v, want 1, %q and %q kept", r.Undated, got[0], c.blurb, c.was)
			}
			if got[1].Blurb != right.Blurb || got[1].Mended != "" {
				t.Errorf("the draft whose day is right is %+v", got[1])
			}
		})
	}
}

// The days of a story's drafts are asked of its pages each time they are
// written, over a full research file.
func BenchmarkUndated(b *testing.B) {
	s, items := ondo()
	for range 6 {
		s.Research.Facts = append(s.Research.Facts, s.Research.Facts...)
	}
	drafts := make([]store.Draft, 4)
	for i := range drafts {
		drafts[i].Blurb = "Ondo signed MOUs with Asset Management One and Hanwha on December 23. It is early. The estate is in court. More will follow."
	}
	for b.Loop() {
		PagedOf([]store.Item{items["a"]}, s.Research, "", nil).undated(drafts)
	}
}

// The day the app worked out for who moved a number stays beside that name,
// though a page of the web tells of the same app and gives no day.
func TestTheDayOfWhoMovedANumberStays(t *testing.T) {
	t.Parallel()
	finding := store.Item{ID: "f", Kind: "finding", URL: "https://dash.example/rfq", Title: "RFQ volume at its highest", Text: "The volume of RFQ on Ethereum rose."}
	other := store.Item{ID: "o", URL: "https://news.example/rfq", Title: "The volume rose on December 22"}
	facts := []store.Fact{{ID: 1, Page: "https://web.example", Quote: "The exchange PancakeSwap has a new version."}}
	const text = "The exchange PancakeSwap handled $1.66 million on December 22."
	for name, c := range map[string]struct {
		found store.Research
		want  string
	}{
		"who moved it says so":  {store.Research{Facts: facts, Who: "The app PancakeSwap X made $1.66 million of it on 22 December 2026."}, text},
		"how it moved says so":  {store.Research{Facts: facts, Course: "The app PancakeSwap X made $1.66 million of it on 22 December 2026."}, text},
		"nothing of it says so": {store.Research{Facts: facts}, "The exchange PancakeSwap handled $1.66 million."},
	} {
		if got := PagedOf([]store.Item{finding, other}, &c.found, "", nil).Undated(text); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
