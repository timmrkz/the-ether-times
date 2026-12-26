package quality

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"ethertimes/internal/store"
)

var noon = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

// sent is a brief that went out day days after the first, with the stories
// ss, each told from an item of its own.
func sent(day int, ss ...store.Story) store.Brief {
	at := noon.AddDate(0, 0, day)
	b := store.Brief{ID: at.Format("2006-01-02"), Step: store.StepSent, Window: store.Window{To: at}}
	for i, s := range ss {
		if s.ID == "" {
			s.ID = fmt.Sprintf("s%d", i)
		}
		id := fmt.Sprintf("%s/%d", b.ID, i)
		b.Items = append(b.Items, store.Item{ID: id, Source: int64(i + 1), Kind: "article", URL: fmt.Sprintf("https://site%d.example/a", i+1)})
		s.Items = append(s.Items, id)
		b.Stories = append(b.Stories, s)
		b.Order = append(b.Order, s.ID)
	}
	return b
}

// told is a story whose one draft went out as it was written.
func told(headline string) store.Story {
	return store.Story{Headline: headline, Drafts: []store.Draft{{Headline: headline, Blurb: "It works now."}}}
}

func pageOf(shown int, bs ...store.Brief) Page {
	counted := make([]Brief, len(bs))
	for i := range bs {
		counted[i] = Of(&bs[i], func(source int64) bool { return source == 9 })
	}
	return PageOf(counted, nil, shown)
}

// at is the point of the measure key for the brief at i.
func at(t *testing.T, p Page, key string, i int) Point {
	t.Helper()
	for _, m := range p.Measures {
		if m.Key == key {
			return m.Points[i]
		}
	}
	t.Fatalf("there is no measure %q", key)
	return Point{}
}

// The words a user changed are those of the blurb that went out which the
// draft closest to it does not have in that order, typed or dragged in from
// another draft alike.
func TestTheWordsTheUserChanged(t *testing.T) {
	t.Parallel()
	drafts := []store.Draft{
		{Headline: "Aave pauses rsETH", Blurb: "Aave paused rsETH after its price feed failed. No funds were lost."},
		{Headline: "A feed fails", Blurb: "The feed read $3,400 for an hour."},
	}
	hand := func(headline, blurb string) store.Story {
		return store.Story{Drafts: drafts, Mine: true, HandEdit: &store.Draft{Headline: headline, Blurb: blurb}}
	}
	for name, c := range map[string]struct {
		story store.Story
		want  Edit
	}{
		"as written":            {store.Story{Drafts: drafts}, Edit{Words: 12, Headline: true, Blurb: true}},
		"the second one":        {store.Story{Drafts: drafts, Picked: 1}, Edit{Words: 7, Headline: true, Blurb: true}},
		"two words typed":       {hand("Aave pauses rsETH", "Aave paused rsETH once its price oracle failed. No funds were lost."), Edit{Words: 12, Changed: 2, Headline: true}},
		"a sentence dragged in": {hand("Aave pauses rsETH", drafts[0].Blurb+" The feed read $3,400 for an hour."), Edit{Words: 19, Changed: 7, Headline: true}},
		"words taken out":       {hand("Aave stops", "Aave paused rsETH."), Edit{Words: 3}},
		"two sentences turned":  {hand("Aave pauses rsETH", "No funds were lost. Aave paused rsETH after its price feed failed."), Edit{Words: 12, Changed: 4, Headline: true}},
		"a comma and a capital": {hand("Aave Pauses rsETH", "Aave paused rsETH, after its price feed failed. No funds were lost!"), Edit{Words: 12, Headline: true, Blurb: true}},
		"polished and left": {store.Story{Drafts: drafts, Mine: true, HandEdit: &store.Draft{Headline: "Aave pauses rsETH", Blurb: "Its feed failed, so Aave paused rsETH.",
			From: store.Words{Headline: "Aave pauses rsETH", Blurb: drafts[0].Blurb}}}, Edit{Words: 12, Headline: true, Blurb: true}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := sent(0, c.story)
			if got := Of(&b, func(int64) bool { return false }).Stories[0].Edit; got == nil || *got != c.want {
				t.Errorf("the words changed are %+v, want %+v", got, c.want)
			}
		})
	}
}

// Nothing was changed on what the model did not write.
func TestAStoryOfTheUsersOwnIsNoEdit(t *testing.T) {
	t.Parallel()
	own := told("Our own news")
	own.ID = store.OwnPrefix + "1"
	p := pageOf(1, sent(0, own, store.Story{Headline: "Never drafted"}, told("Fork is live")))
	for _, key := range []string{Words, Headlines, Blurbs} {
		if got := at(t, p, key, 0); got.Of != 1 {
			t.Errorf("%s is counted of %d stories, want the one the model wrote", key, got.Of)
		}
	}
	if got := at(t, p, Mix, 0); got.Of != 3 {
		t.Errorf("the mix is of %d stories, want all 3", got.Of)
	}
}

// A story is new unless a story over it or one of the five briefs before
// told of somebody it names.
func TestWhoWasToldOfBefore(t *testing.T) {
	t.Parallel()
	quiet := func(day int) store.Brief { return sent(day, told("Fees fall again")) }
	p := pageOf(9,
		sent(0, told("Deposits at Aave double")),
		sent(1, told("The bridge of Metis is short"), told("Users of Metis are paid back")),
		quiet(2), quiet(3), quiet(4),
		sent(5, told("Borrowing at Aave doubles")),
		sent(6, told("Users leave Metis")),
		sent(7, told("The bridge of Metis opens")),
	)
	said := func(brief, story int) string {
		if b := p.Briefs[brief].Stories[story].Told; b != nil {
			return fmt.Sprint(b.Name, " ", time.UnixMilli(b.At).UTC().Day())
		}
		return ""
	}
	for _, c := range []struct {
		brief, story int
		want         string
	}{
		{0, 0, ""},
		{1, 0, ""},
		// The story over it in the same brief.
		{1, 1, "Metis 11"},
		{5, 0, "Aave 10"},
		{6, 0, "Metis 11"},
		// The newest of the briefs that told of it.
		{7, 0, "Metis 16"},
	} {
		if got := said(c.brief, c.story); got != c.want {
			t.Errorf("story %d of brief %d told of %q before, want %q", c.story, c.brief, got, c.want)
		}
	}
	if got := at(t, p, New, 1); got != (Point{1, 2}) {
		t.Errorf("new are %v, want 1 of 2", got)
	}
	// The sixth brief before is too long ago.
	p = pageOf(9, sent(0, told("Deposits at Aave double")), quiet(1), quiet(2), quiet(3), quiet(4), quiet(5), sent(6, told("Borrowing at Aave doubles")))
	if got := said(6, 0); got != "" {
		t.Errorf("told of %q before, want nobody", got)
	}
}

// The mix, the areas and the sources of a brief.
func TestWhatABriefIsMadeOf(t *testing.T) {
	t.Parallel()
	of := func(section string) store.Story {
		s := told("Fees fall again")
		s.Section = section
		return s
	}
	b := sent(0, of("defi"), of("defi"), of("layer2"), of(""))
	b.Items[1].Kind = "finding"
	b.Items[2].ByBookmark = true
	b.Items[3].URL = b.Items[0].URL
	p := pageOf(1, b)
	for key, want := range map[string]Point{Areas: {2, 6}, Mix: {2, 4}, Sources: {3, 4}} {
		if got := at(t, p, key, 0); got != want {
			t.Errorf("%s is %v, want %v", key, got, want)
		}
	}
	first := p.Briefs[0].Stories[0]
	if first.Kind != "news" || first.Area != "DeFi and apps" || first.From != "site1.example" {
		t.Errorf("the first story is %+v", first)
	}
}

// What the fact check did is counted of every draft it read, but the one
// carried under the user's own card once, and what is red only in the words
// that went out.
func TestWhatTheFactCheckDid(t *testing.T) {
	t.Parallel()
	was := store.Draft{Headline: "Fees fall", Blurb: "They fell by 4 %. Nobody knows why.", Checked: 3, Mended: "They fell by 40 %."}
	kept := was
	kept.Kept, kept.Round = true, 1
	s := store.Story{Round: 1, Picked: 2, Drafts: []store.Draft{was, kept,
		{Round: 1, Headline: "Fees at a low", Blurb: "They fell by 4 %. Blobs did it.", Checked: 3, Mended: "One.\nTwo.", Unstated: "Blobs did it."}}}
	unchecked := told("Before the count")
	unchecked.Drafts[0].Mended = "Something else."
	p := pageOf(1, sent(0, s, unchecked))
	if got := at(t, p, Facts, 0); got != (Point{3, 6}) {
		t.Errorf("put right are %v, want 3 of 6", got)
	}
	if got := p.Briefs[0].Stories[0].Red; got != 1 {
		t.Errorf("%d sentences went out red, want 1", got)
	}
}

// What is usual is the brief in the middle of all but the last, of those
// before the page too, and is said from three on.
func TestWhatIsUsual(t *testing.T) {
	t.Parallel()
	// n of 4 stories from the user's bookmarks.
	mixed := func(day, n int) store.Brief {
		b := sent(day, told("A"), told("B"), told("C"), told("D"))
		for i := range n {
			b.Items[i].ByBookmark = true
		}
		return b
	}
	usual := func(p Page) Point {
		return p.Measures[slices.IndexFunc(p.Measures, func(m Measure) bool { return m.Key == Mix })].Usual
	}
	p := pageOf(2, mixed(0, 3), mixed(1, 0), mixed(2, 1), mixed(3, 4))
	if got := usual(p); got != (Point{1, 4}) {
		t.Errorf("usual is %v, want 1 of 4", got)
	}
	if len(p.Briefs) != 2 || at(t, p, Mix, 1) != (Point{4, 4}) {
		t.Errorf("the page shows %d briefs, the last with %v", len(p.Briefs), at(t, p, Mix, 1))
	}
	if got := usual(pageOf(3, mixed(0, 3), mixed(1, 0), mixed(2, 1))); got != (Point{}) {
		t.Errorf("usual is %v of two briefs, want none", got)
	}
}

// Nothing of what a brief was counted from is changed, since it is kept for
// the next time.
func TestWhatIsKeptOfABriefIsNotWrittenInto(t *testing.T) {
	t.Parallel()
	bs := []store.Brief{sent(0, told("Users of Metis leave")), sent(1, told("The bridge of Metis opens"))}
	kept := []Brief{Of(&bs[0], func(int64) bool { return false }), Of(&bs[1], func(int64) bool { return false })}
	if got := PageOf(kept, nil, 2).Briefs[1].Stories[0]; got.Told == nil || got.From == "" {
		t.Fatalf("the story is %+v, want one told of before with a source", got)
	}
	if s := kept[1].Stories[0]; s.Told != nil || s.From != "" {
		t.Errorf("what was kept was written into: %+v", s)
	}
}

func TestNoBriefWentOut(t *testing.T) {
	t.Parallel()
	b := sent(0, told("A"))
	b.Step = ""
	if got := Of(&b, func(int64) bool { return false }); len(got.Stories) != 0 {
		t.Errorf("a brief that did not go out has %d stories", len(got.Stories))
	}
	if p := PageOf(nil, nil, 7); len(p.Briefs) != 0 || len(p.Measures) != len(measured) {
		t.Errorf("the page of no brief is %+v", p)
	}
}
