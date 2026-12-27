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
// lost.
func TestADayOnlyOnePageGivesIsNotGivenToAnother(t *testing.T) {
	t.Parallel()
	s, items := ondo()
	paged := PagedOf([]store.Item{items["a"]}, s.Research.Facts, "Kraken joins on January 5.", []store.Linked{{URL: "https://b.example", Text: "Aave votes on 2026-12-30."}})
	for _, c := range []struct{ text, want string }{
		{"Ondo Finance Inc. signed MOUs with Asset Management One and Hanwha Asset Management on December 23 to explore tokenizing ETFs. It is early.",
			"Ondo Finance Inc. signed MOUs with Asset Management One and Hanwha Asset Management to explore tokenizing ETFs. It is early."},
		{"On December 23, 2026, Ondo signed with Hanwha.", "Ondo signed with Hanwha."},
		{"Ondo signed with Hanwha, on 23 December 2026, for its ETFs.", "Ondo signed with Hanwha for its ETFs."},
		// The page that names Asset Management One gives the day.
		{"Ondo Finance signed with Asset Management One on December 23.", "Ondo Finance signed with Asset Management One on December 23."},
		// Its item is of the 24th, and tells what is new that day.
		{"Ondo rose on December 24.", "Ondo rose on December 24."},
		// Each sentence stands by itself.
		{"Ondo signed on December 23. Hanwha is one of the largest.", "Ondo signed on December 23. Hanwha is one of the largest."},
		// A page a note links to and the note give days too.
		{"Aave votes on December 30.", "Aave votes on December 30."},
		{"Kraken joins on January 5.", "Kraken joins on January 5."},
		{"Next Aave votes on December 23.", "Next Aave votes."},
		// A name no page tells of, and a day none gives, are for the model's
		// check, which reads what they were made from.
		{"Binance signed on December 23.", "Binance signed on December 23."},
		{"Hanwha signed on December 1.", "Hanwha signed on December 1."},
		// A span would not read without its first day.
		{"Hanwha trades on December 23 and 24.", "Hanwha trades on December 23 and 24."},
		// What every page may leave out says nothing by it.
		{"Ondo's ETFs reach Ethereum on December 23.", "Ondo's ETFs reach Ethereum on December 23."},
		// The space a text has is its own where nothing goes.
		{"Ondo signed on December 23.\nIt is early.", "Ondo signed on December 23.\nIt is early."},
	} {
		if got := paged.Undated(c.text); got != c.want {
			t.Errorf("%q\nis  %q\nwant %q", c.text, got, c.want)
		}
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
	var facts []store.Fact
	for range 60 {
		facts = append(facts, s.Research.Facts...)
	}
	drafts := make([]store.Draft, 4)
	for i := range drafts {
		drafts[i].Blurb = "Ondo signed MOUs with Asset Management One and Hanwha on December 23. It is early. The estate is in court. More will follow."
	}
	for b.Loop() {
		PagedOf([]store.Item{items["a"]}, facts, "", nil).undated(drafts)
	}
}
