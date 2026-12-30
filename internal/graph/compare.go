package graph

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"ethertimes/internal/grammar"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Relation is what one fact says of another.
type Relation int

const (
	// Unknown is two that cannot be told, the answer to nearly every pair. It is
	// never a no.
	Unknown Relation = iota
	// Same is one fact told twice.
	Same
	// NextStep is the later one telling another act of the very same thing: a vote
	// that was open and has passed.
	NextStep
	// Fills is a fact that has the part a question asks for.
	Fills
	// Against is two that cannot both be right.
	Against
	// Other is two about other things.
	Other
)

func (r Relation) String() string {
	return [...]string{"unknown", "same", "next step", "fills", "against", "other"}[r]
}

// Says is what two facts say of each other and what it was read from, so who
// weighs it can: the names both have, whether both tell one act, and the days their
// numbers share, as a share of the days of both.
type Says struct {
	Is    Relation
	Nodes []string
	Act   bool
	Days  float64
	// Fit is how much of what a question says the fact has, from 0 to 1: a third
	// each for its names, in its own words or its page's title, its act and a part of the kind it asks for. All of it is
	// Fills. It is 0 between two facts.
	Fit float64
}

// Compare is what b says of a, part by part. b is the later one where the order
// matters, else they are turned round.
func Compare(a, b Fact) Says {
	if a.Asks == nil && a.Day.After(b.Day) && !b.Day.IsZero() {
		a, b = b, a
	}
	out := Says{Nodes: common(a.Nodes, b.Nodes)}
	x, y := core(a), core(b)
	out.Act = x.act.Word != "" && root(x.act.Word) == root(y.act.Word)
	numbers := stories.AgreeUnknown
	for _, m := range a.Numbers {
		for _, n := range b.Numbers {
			if m.Of == n.Of && m.What == n.What {
				out.Days = max(out.Days, shared(m, n))
			}
			if is := stories.Agree(m, n); is == stories.AgreeNot || numbers == stories.AgreeUnknown {
				numbers = is
			}
		}
	}
	switch {
	case a.Asks != nil:
		if out.Fit = fit(a, b); out.Fit == 1 {
			out.Is = Fills
		}
	case numbers == stories.AgreeNot:
		out.Is = Against
	case numbers == stories.AgreeSame:
		out.Is = Same
	case len(a.Nodes) > 0 && len(b.Nodes) > 0 && len(out.Nodes) == 0:
		out.Is = Other
	case !x.sure || !y.sure || !x.alike(y) || !sharesName(x, out.Nodes) || !x.telling(y, out.Nodes):
	case !sameAmounts(a.Words, b.Words):
	case out.Act && x.act.Not != y.act.Not:
		// Denied today and told yesterday may both have been right.
		if a.Day.Equal(b.Day) {
			out.Is = Against
		}
	// A headline tells what is done as now: "Aave pauses", "Aave paused".
	case out.Act && (x.act.Time == y.act.Time || settled(x.act.Time) && settled(y.act.Time)):
		out.Is = Same
	case b.Day.After(a.Day) && settled(y.act.Time) && (out.Act && !settled(x.act.Time) || !out.Act):
		out.Is = NextStep
	}
	return out
}

// CompareAll is what a story's own news says of facts known before. A story holds
// several facts: it is Same only where every one of them was told, and a next step
// where one was, or goes on from one, and another is new.
func CompareAll(news, known []Fact) Relation {
	same, on, other := 0, 0, 0
	for _, n := range news {
		is := Unknown
		for _, k := range known {
			switch r := Compare(k, n).Is; {
			case r == Same:
				is = Same
			case r == NextStep && is != Same:
				is = NextStep
			case r == Other && is == Unknown:
				is = Other
			}
		}
		switch is {
		case Same:
			same++
		case NextStep:
			on++
		case Other:
			other++
		}
	}
	switch {
	case len(news) == 0 || len(known) == 0:
		return Unknown
	case same == len(news):
		return Same
	case on > 0:
		return NextStep
	case other == len(news):
		return Other
	}
	// Some of it was told, and of the rest nobody can say.
	return Unknown
}

// event is who does what to whom in a sentence, by the thing its main act hangs on,
// and beside those what else hangs on the act, by its small word: "on", "for".
type event struct {
	doer, object string
	beside       map[string]string
	act          grammar.Act
	sure         bool
}

func core(f Fact) event {
	e := event{sure: true, beside: map[string]string{}}
	for _, t := range f.Things {
		if t.Part != grammar.Doer && t.Part != grammar.Object || t.Act.Word == "" || e.act.Word != "" && t.Act != e.act {
			continue
		}
		to := &e.doer
		if t.Part == grammar.Object {
			to = &e.object
		}
		if *to != "" {
			continue // the first of a list says which it is
		}
		*to, e.act = whole(f, t, 0), t.Act
		e.sure = e.sure && !t.Unsure
	}
	for _, t := range f.Things {
		if t.Act == e.act && t.Part != grammar.Doer && t.Part != grammar.Object && e.beside[t.Part] == "" {
			e.beside[t.Part] = whole(f, t, 0)
		}
	}
	e.sure = e.sure && e.act.Word != "" && (e.doer != "" || e.object != "")
	return e
}

// alike says that two events are about the same things. "The vote is open" and "the
// vote has passed" have the vote in two places, so one thing alone counts wherever it
// stands. What hangs beside the act may be left out by one, never be another.
func (e event) alike(o event) bool {
	for part, thing := range e.beside {
		if other := o.beside[part]; other != "" && other != thing {
			return false
		}
	}
	if (e.doer == "" || e.object == "") && (o.doer == "" || o.object == "") {
		return e.doer+e.object == o.doer+o.object
	}
	return e.doer == o.doer && e.object == o.object
}

// telling says that what the two events have in common tells one event from another:
// who and what, or something that happens, like a vote or an exploit. Ethereum by
// itself does much, and "the SEC said" is said of everything, so a name alone needs
// something more that both say of it.
func (e event) telling(o event, nodes []string) bool {
	if e.doer != "" && e.object != "" {
		return true
	}
	for part, thing := range e.beside {
		if o.beside[part] == thing {
			return true
		}
	}
	thing := " " + e.doer + e.object + " "
	for _, n := range nodes {
		thing = strings.ReplaceAll(thing, " "+rooted(n)+" ", " ")
	}
	return strings.ContainsFunc(thing, unicode.IsLetter)
}

// whole is the thing t with those that hang on it: the vote on Aave's fee switch,
// which is another than the vote on its budget.
func whole(f Fact, t grammar.Thing, deep int) string {
	out := phrase(t)
	if deep == mostDeep {
		return out
	}
	for _, o := range f.Things {
		if o.From() > t.From() && o.Act.Word == t.Words[t.Head].Text {
			out += " / " + whole(f, o, deep+1)
		} else if o.Part == "of" && o.From() < t.From() && o.Act.Word == t.Words[t.Head].Text {
			out += " / " + phrase(o)
		}
	}
	return out
}

// mostDeep is how far a thing is followed into those that hang on it.
const mostDeep = 3

// phrase is a thing as it is compared: small, every word without its ending.
func phrase(t grammar.Thing) string {
	var out []string
	for _, w := range t.Words {
		out = append(out, root(key(w.Text)))
	}
	return strings.Join(out, " ")
}

// sharesName says that who or what the event is about has a name both facts share, so
// two funds that both launched are not one.
func sharesName(e event, nodes []string) bool {
	return slices.ContainsFunc(nodes, func(n string) bool {
		n = " " + rooted(n) + " "
		return strings.Contains(" "+e.doer+" ", n) || strings.Contains(" "+e.object+" ", n)
	})
}

// rooted is a name as phrase writes it.
func rooted(name string) string {
	words := strings.Fields(name)
	for i, w := range words {
		words[i] = root(w)
	}
	return strings.Join(words, " ")
}

// settled says that an act is so, not only planned or thought of.
func settled(t grammar.Time) bool { return t == grammar.Done || t == grammar.Now }

// sameAmounts says that neither text has an amount the other does not.
func sameAmounts(a, b string) bool { return stories.Stated(a, b) && stories.Stated(b, a) }

// fit is Says.Fit of the fact b for the question a. A question that names nobody has
// that third of no fact, and one that only asks what is or has something no act: a
// fact about anything says that much.
func fit(a, b Fact) float64 {
	p, parts := a.Asks, 0.0
	if len(a.Nodes) > 0 {
		parts += float64(len(common(a.Nodes, slices.Concat(b.Nodes, b.Of)))) / float64(len(a.Nodes))
	}
	acts := func(t grammar.Thing) bool { return root(t.Act.Word) == root(p.Verb) }
	act := p.Verb != "" && !empty[strings.ToLower(p.Verb)] && slices.ContainsFunc(b.Things, acts)
	if act {
		parts++
	}
	if len(p.Unsure) == 0 && holds(a, b, func(t grammar.Thing) bool { return !act || acts(t) }) {
		parts++
	}
	return parts / 3
}

// empty are the words that tell no act by themselves.
var empty = map[string]bool{"be": true, "is": true, "are": true, "was": true, "were": true, "been": true, "being": true, "have": true, "has": true, "had": true, "do": true, "does": true, "did": true}

// holds says that b has a part of the kind a asks for, one a does not name itself.
// counts says of a thing that it hangs on the act asked about.
func holds(a, b Fact, counts func(grammar.Thing) bool) bool {
	asked := " " + key(a.Words) + " "
	other := func(part string) bool {
		return slices.ContainsFunc(b.Things, func(t grammar.Thing) bool {
			return t.Part == part && counts(t) && !t.Unsure && !strings.Contains(asked, " "+phraseOf(t)+" ")
		})
	}
	switch p := a.Asks; p.Kind {
	case "how much":
		return stories.Counts(b.Words)
	case "when":
		return len(stories.Days(b.Words)) > 0
	case "who", "what", "which", "whom":
		if p.Doer == "" {
			return other(grammar.Doer)
		}
		return other(grammar.Object)
	}
	return false // where, why and how are not read off the parts yet
}

func phraseOf(t grammar.Thing) string {
	var out []string
	for _, w := range t.Words {
		out = append(out, key(w.Text))
	}
	return strings.Join(out, " ")
}

// shared is the days two numbers have in common, as a share of the days of both.
func shared(a, b store.Number) float64 {
	if a.To.IsZero() || b.To.IsZero() {
		return 0
	}
	span := func(n store.Number) (from, to time.Time) {
		to = n.To.Truncate(24 * time.Hour)
		return to.AddDate(0, 0, 1-max(1, n.Days)), to
	}
	af, at := span(a)
	bf, bt := span(b)
	days := func(from, to time.Time) float64 { return max(0, to.Sub(from).Hours()/24+1) }
	later, sooner := af, at
	if bf.After(later) {
		later = bf
	}
	if bt.Before(sooner) {
		sooner = bt
	}
	both := days(later, sooner)
	return both / (days(af, at) + days(bf, bt) - both)
}

func common(a, b []string) []string {
	var out []string
	for _, n := range a {
		if slices.Contains(b, n) {
			out = append(out, n)
		}
	}
	return out
}

// root is a word without the ending its time or number gives it: passes, passed and
// passing are pass. It is for holding two words against each other, never for show.
func root(w string) string {
	w = strings.ToLower(w)
	for _, end := range []string{"ing", "ed", "es", "s", "e"} {
		if short, ok := strings.CutSuffix(w, end); ok && len(short) >= 3 && !strings.HasSuffix(w, "ss") {
			if n := len(short); end != "s" && short[n-1] == short[n-2] && !strings.ContainsRune("sl", rune(short[n-1])) {
				short = short[:n-1]
			}
			return strings.TrimSuffix(short, "e")
		}
	}
	return w
}
