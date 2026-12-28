package stories

import (
	"context"
	"errors"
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
	s, of := theft()
	items := []store.Item{of["a"]}
	const taken = "Facehawk used malicious coding assignments."
	for name, c := range map[string]struct {
		text, note, who, course string
		linked                  []store.Linked
		facts                   []store.Fact
		want                    bool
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
		"the note says it":                   {text: taken, note: "They sent malicious coding assignments."},
		"a page the note links to says it":   {text: taken, linked: []store.Linked{{URL: "https://news.example/linked", Text: "They sent malicious coding assignments."}}},
		"a page that names it says it":       {text: taken, facts: []store.Fact{{ID: 4, Quote: "Its malicious coding assignments fooled five.", Page: "https://news.example/both"}}},
		"who moved its number says it":       {text: taken, who: "The assignments were malicious, of coding."},
		"how its number moved says it":       {text: taken, course: "The assignments were malicious, of coding."},
	} {
		if got := LentOf(items, &store.Research{Who: c.who, Course: c.course, Facts: slices.Concat(s.Research.Facts, c.facts)}, c.note, c.linked).In(c.text); got != c.want {
			t.Errorf("%s: lent is %v, want %v", name, got, c.want)
		}
	}
	if LentOf(items, nil, "", nil).In(taken) || LentOf(items, &store.Research{Facts: []store.Fact{{ID: 1, Quote: "It used malicious coding assignments."}}}, "", nil).In(taken) {
		t.Error("a story with no fact known to come from a page on another has nothing to doubt")
	}
}

// A sentence that gives one group what a page tells of another goes before the
// model is asked, which is sure of it, and whatever it answers or fails to. No
// mending puts one back. A draft with nothing else goes whole while another is
// left, and the last one stays and is told in the line of research.
func TestASentenceLentFromAPageOnAnotherGoes(t *testing.T) {
	t.Parallel()
	const right, taken, called = "Facehawk robbed 1,400 people.", "Facehawk used malicious coding assignments.", "Facehawk called victims."
	s, items := theft()
	unanswered := errors.New("the model is gone")
	for name, c := range map[string]struct {
		drafts, want []store.Draft
		checks       []map[string]ruling
		instead      map[string]string
		fails        error
		lent         int
		stays        []string
	}{
		"beside a right one":        {drafts: []store.Draft{{Blurb: taken + " " + right}}, want: []store.Draft{{Blurb: right, Mended: taken}}, lent: 1},
		"the model does not answer": {drafts: []store.Draft{{Blurb: right + " " + taken}}, want: []store.Draft{{Blurb: right, Mended: taken}}, fails: unanswered, lent: 1},
		"a mending makes one":       {drafts: []store.Draft{{Blurb: right + " " + called}}, checks: []map[string]ruling{{"called": unsaid}, nil}, instead: map[string]string{"called": taken}, want: []store.Draft{{Blurb: right, Mended: called}}},
		"all of one draft":          {drafts: []store.Draft{{Blurb: taken}, {Blurb: right}}, want: []store.Draft{{Blurb: right}}, lent: 1},
		"the headline of one":       {drafts: []store.Draft{{Headline: "Facehawk used malicious coding assignments", Blurb: right}, {Headline: "Facehawk robs", Blurb: right}}, want: []store.Draft{{Headline: "Facehawk robs", Blurb: right}}, lent: 1},
		"all of the only draft":     {drafts: []store.Draft{{Blurb: taken}}, want: []store.Draft{{Blurb: taken}}, lent: 1, stays: []string{taken}},
		"nothing lent":              {drafts: []store.Draft{{Blurb: right}, {}}, want: []store.Draft{{Blurb: right}, {}}},
	} {
		if c.checks == nil {
			c.checks = []map[string]ruling{nil}
		}
		m, r := &checker{checks: c.checks, instead: c.instead}, &Result{}
		ask := m.ask
		if c.fails != nil {
			ask = func(context.Context, Ask) (string, error) { return "", c.fails }
		}
		got := backing(t, ask).checked(t.Context(), r, c.drafts, func(drafts []store.Draft) factCheck { return BackedCheck(s, drafts, items, nil, "", nil) })
		for i := range got {
			got[i].Checked = 0
		}
		if !slices.Equal(got, c.want) || r.Lent != c.lent || !slices.Equal(r.NoSource, c.stays) {
			t.Errorf("%s: the drafts are %+v, %d lent, %q told in the log, want %+v, %d and %q", name, got, r.Lent, r.NoSource, c.want, c.lent, c.stays)
		}
	}
}

// A sentence read against a story of 60 facts, the most there are.
func BenchmarkLent(b *testing.B) {
	s, _ := theft()
	var found store.Research
	for range 20 {
		found.Facts = append(found.Facts, s.Research.Facts...)
	}
	note := strings.Repeat("The FBI ties the theft of $400 million to Facehawk, which called its victims. ", 200)
	for b.Loop() {
		l := LentOf(nil, &found, note, nil)
		for range 12 {
			l.In("Facehawk used malicious coding assignments to steal credentials.")
		}
	}
}
