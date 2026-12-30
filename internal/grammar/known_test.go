package grammar

import "testing"

// alike says of every place of a whether b has one that says the same, by its part.
func alikeParts(a, b Known) map[string]Alike {
	out := map[string]Alike{}
	x, y := a.Fact(""), b.Fact("")
	for _, p := range x.Places {
		for _, q := range y.Places {
			if p.Part == q.Part {
				out[p.Part] = SamePlace(p, q, nil)
			}
		}
	}
	return out
}

func TestTwoFactsKnownWholeDifferInThePlaceThatDoes(t *testing.T) {
	t.Parallel()
	fees := Known{Of: "Alpha Fund", What: "fees on Ethereum", Is: "$1.73 million"}
	with := func(change func(*Known)) Known {
		p := fees
		change(&p)
		return p
	}
	for name, c := range map[string]struct {
		b     Known
		other string // the place that is another, "" for none
	}{
		"the same":         {fees, ""},
		"said rounded":     {with(func(p *Known) { p.Is = "$1.7 million" }), ""},
		"written out":      {with(func(p *Known) { p.Is = "$1,730,000" }), ""},
		"another amount":   {with(func(p *Known) { p.Is = "$1.28 million" }), Object},
		"another thing's":  {with(func(p *Known) { p.Of = "Omega Trust" }), "of"},
		"in ETH":           {with(func(p *Known) { p.Is = "1.73 million ETH" }), Object},
		"in percent":       {with(func(p *Known) { p.Is = "1.73%" }), Object},
		"somebody, not $":  {with(func(p *Known) { p.Is = "Kraken" }), Object},
		"another measured": {with(func(p *Known) { p.What = "value locked" }), Doer},
	} {
		for part, is := range alikeParts(fees, c.b) {
			if same := is.Same >= maybe; same == (part == c.other) {
				t.Errorf("%s: the place %q says %+v", name, part, is)
			}
		}
	}
	ink := Known{Of: "Ink", What: "who runs it", Is: "Kraken"}
	if is := alikeParts(ink, Known{Of: "Ink", What: "who runs it", Is: "Coinbase"})[Object]; is.Other < mostly {
		t.Errorf("Kraken beside Coinbase as who runs Ink says %+v", is)
	}
}

func TestAFactKnownWholeStandsInTheWordsThatTellIt(t *testing.T) {
	t.Parallel()
	in := "Alpha Fund: fees on Ethereum $1.73 million, the mean of 7 days."
	f := Known{Of: "Alpha Fund", What: "fees on Ethereum", Is: "$1.73 million", As: "the mean of 7 days"}.Fact(in)
	if len(f.Places) != 4 || f.Places[1].On != 0 {
		t.Fatalf("it has the places %+v", f.Places)
	}
	if got := f.Places[2].Much(in); got != "$1.73 million" {
		t.Errorf("its amount stands at %q", got)
	}
	if w := f.Places[1].Words; in[w[0].From:w[len(w)-1].To] != "Alpha Fund" {
		t.Errorf("whose it is stands at %+v", w)
	}
	if (Known{}).Fact(in).Places != nil {
		t.Error("nothing known gives a place")
	}
}
