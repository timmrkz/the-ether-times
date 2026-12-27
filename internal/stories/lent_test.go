package stories

import (
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// theft is a story on one group of hackers whose research read a page on
// another, which never names the first.
func theft() (store.Story, map[string]store.Item) {
	never := []string{"Facehawk"}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: "FBI ties a theft to Facehawk", Research: &store.Research{Facts: []store.Fact{
		{ID: 1, Quote: "Facehawk robbed 1,400 people.", Page: "https://news.example/theft"},
		{ID: 2, Quote: "The operation used malicious coding assignments to steal credentials.", Page: "https://news.example/other", Unnamed: never},
		{ID: 3, Quote: "It ran from July behind a front company.", Page: "https://news.example/other", Unnamed: never},
	}}}, map[string]store.Item{"a": {ID: "a", Kind: "article", Title: "FBI ties a theft to Facehawk", Text: "The FBI ties the theft of $400 million to Facehawk, which called its victims."}}
}

// A sentence is found out only when it names the one its fact's page never
// does, and has that fact's words from nowhere else.
func TestLent(t *testing.T) {
	t.Parallel()
	s, _ := theft()
	const own = "The FBI ties the theft of $400 million to Facehawk, which called its victims."
	const taken = "Facehawk used malicious coding assignments."
	for name, c := range map[string]struct {
		text, own string
		facts     []store.Fact
		want      bool
	}{
		"given to the wrong one":             {text: taken, want: true},
		"in other forms of its words":        {text: "Facehawk took a credential with a maliciously written assignment.", want: true},
		"given to nobody":                    {text: "The operation used malicious coding assignments."},
		"given to another":                   {text: "Ravenjob used malicious coding assignments."},
		"another whose name begins the same": {text: "Facehawks used malicious coding assignments."},
		"a word that is no name":             {text: "A facehawk used malicious coding assignments."},
		"what its own page says":             {text: "Facehawk robbed 1,400 people."},
		"two words of it":                    {text: "Facehawk used malicious assignments."},
		"three words of two facts":           {text: "Facehawk ran malicious assignments behind a company."},
		"the note says it":                   {text: taken, own: "They sent malicious coding assignments."},
		"a page that names it says it":       {text: taken, facts: []store.Fact{{ID: 4, Quote: "Its malicious coding assignments fooled five.", Page: "https://news.example/both"}}},
	} {
		if got := LentOf(own+"\n"+c.own, slices.Concat(s.Research.Facts, c.facts)).In(c.text); got != c.want {
			t.Errorf("%s: lent is %v, want %v", name, got, c.want)
		}
	}
	if LentOf(own, []store.Fact{{ID: 1, Quote: "It used malicious coding assignments.", Page: "https://news.example/old"}}).In(taken) {
		t.Error("a fact kept before whom its page never names was is no reason to doubt")
	}
}

// The model is sure of a sentence that gives one group what a page tells of
// another, and mends nothing in it. It goes all the same, and so does one the
// mending makes. A headline, and the last sentence of a blurb, stay and are
// told in the research log.
func TestASentenceLentFromAPageOnAnotherGoes(t *testing.T) {
	t.Parallel()
	const right, taken = "Facehawk robbed 1,400 people.", "Facehawk used malicious coding assignments."
	s, items := theft()
	for name, c := range map[string]struct {
		blurb, head, want string
		checks            []map[string]ruling
		instead           map[string]string
		lent              int
		stays             []string
	}{
		"the model gives it back":         {blurb: right + " " + taken, instead: map[string]string{"coding": taken}, want: right, lent: 1},
		"the mending is right":            {blurb: right + " " + taken, instead: map[string]string{"coding": "Facehawk called its victims."}, want: right + " Facehawk called its victims.", lent: 1},
		"the mending in doubt":            {blurb: right + " " + taken, checks: []map[string]ruling{nil, {"called": {unsaid: 0.6}}}, instead: map[string]string{"coding": "Facehawk called its victims."}, want: right + " Facehawk called its victims.", lent: 1, stays: []string{"Facehawk called its victims."}},
		"a mending that takes it from it": {blurb: right + " Facehawk called victims.", checks: []map[string]ruling{{"called": unsaid}, nil}, instead: map[string]string{"called": taken}, want: right},
		"the only sentence":               {blurb: taken, want: taken, lent: 1, stays: []string{taken}},
		"a headline":                      {blurb: right, head: "Facehawk used malicious coding assignments", instead: map[string]string{"coding": "Facehawk used malicious coding assignments"}, want: right, lent: 1, stays: []string{"Facehawk used malicious coding assignments"}},
	} {
		if c.checks == nil {
			c.checks = []map[string]ruling{nil}
		}
		m, r := &checker{checks: c.checks, instead: c.instead}, &Result{}
		drafts := []store.Draft{{Headline: c.head, Blurb: c.blurb}}
		got := backing(t, m.ask).checked(t.Context(), r, drafts, func(drafts []store.Draft) factCheck { return BackedCheck(s, drafts, items, nil, "", nil) })
		if got[0].Blurb != c.want || got[0].Headline != c.head || r.Lent != c.lent || !slices.Equal(r.NoSource, c.stays) || got[0].Unstated != "" {
			t.Errorf("%s: the draft is %+v, %d lent, %q told in the log, want %q, %d and %q", name, got[0], r.Lent, r.NoSource, c.want, c.lent, c.stays)
		}
	}
}

// What the user's note says is no longer another's.
func TestTheNoteMakesItTheStorysOwn(t *testing.T) {
	t.Parallel()
	s, items := theft()
	drafts := []store.Draft{{Blurb: "Facehawk used malicious coding assignments."}}
	for note, want := range map[string]bool{"": true, "It was " + strings.ToLower(drafts[0].Blurb): false} {
		if got := BackedCheck(s, drafts, items, nil, note, nil).lent.In(drafts[0].Blurb); got != want {
			t.Errorf("with the note %q lent is %v, want %v", note, got, want)
		}
	}
}

// A sentence read against a story of 60 facts, the most there are.
func BenchmarkLent(b *testing.B) {
	s, _ := theft()
	var facts []store.Fact
	for range 20 {
		facts = append(facts, s.Research.Facts...)
	}
	own := strings.Repeat("The FBI ties the theft of $400 million to Facehawk, which called its victims. ", 200)
	for b.Loop() {
		l := LentOf(own, facts)
		for range 12 {
			l.In("Facehawk used malicious coding assignments to steal credentials.")
		}
	}
}
