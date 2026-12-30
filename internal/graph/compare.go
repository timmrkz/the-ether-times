package graph

import (
	"slices"
	"strings"
	"time"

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
	// Things is how much of what both events name is the same, who does it, what it is
	// done to and what stands beside the act, from 0 to 1, and Amounts whether the
	// amounts of both agree, unknown where one states none.
	Things  float64
	Amounts stories.Agreement
	Days    float64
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
	out := Says{Nodes: both(a, b)}
	x, y := core(a), core(b)
	out.Act = x.act.Word != "" && root(x.act.Word) == root(y.act.Word)
	out.Things = x.share(y)
	if stories.Counts(a.Words) && stories.Counts(b.Words) {
		if out.Amounts = stories.AgreeNot; stories.SameAmounts(a.Words, b.Words) {
			out.Amounts = stories.AgreeSame
		}
	}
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
	case !stories.SameAmounts(a.Words, b.Words):
	case out.Act && x.act.Not != y.act.Not:
		// Denied today and told yesterday may both have been right.
		if a.Day.Equal(b.Day) {
			out.Is = Against
		}
	// A headline tells what is done as now: "Aave pauses", "Aave paused".
	case out.Act && (x.act.Time == y.act.Time || settled(x.act.Time) && settled(y.act.Time)):
		out.Is = Same
	// What was to come or only asked is so now, or another act on what was so before.
	case b.Day.After(a.Day) && settled(y.act.Time) && out.Act != settled(x.act.Time):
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

// event is who does what to whom in a sentence, by the thing its act hangs on, and
// beside those what else hangs on the act, by its small word: "on", "for".
type event struct {
	doer, object thing
	beside       map[string]string
	act          grammar.Act
	sure         bool
}

// thing is what an event is about: its words with those that hang on it, see whole,
// as they are compared, and one by one.
type thing struct {
	words string
	said  spelled
}

// holds says that one of names is in t, and more that t has a word that is in none.
func (t thing) holds(names []string) (one, more bool) {
	for i := 0; i < len(t.said.words); {
		_, n := t.said.name(i, func(name string) bool { return slices.Contains(names, name) })
		one, more = one || n > 0, more || n == 0
		i += max(1, n)
	}
	return one, more
}

// core is the event a sentence tells. "Lido says that Launchnodes is exiting" tells
// that it exits, so what is said, wanted or planned comes before the saying of it,
// and stands with its own time. Whoever says it does it where nobody else is named.
func core(f Fact) event {
	var acts []grammar.Act
	for _, t := range f.Things {
		if (t.Part == grammar.Doer || t.Part == grammar.Object) && t.Act.Word != "" && !slices.Contains(acts, t.Act) {
			acts = append(acts, t.Act)
		}
	}
	if len(acts) == 0 {
		return event{}
	}
	e := eventOf(f, acts[0])
	for _, told := range acts[1:] {
		if told.Under == e.act.Word {
			by := e.doer
			if e = eventOf(f, told); e.doer.words == "" {
				e.doer = by
			}
		}
	}
	return e
}

// eventOf is the event of act in f.
func eventOf(f Fact, act grammar.Act) event {
	e := event{act: act, sure: true, beside: map[string]string{}}
	for _, t := range f.Things {
		if t.Act != act {
			continue
		}
		to := &e.doer
		switch t.Part {
		case grammar.Doer:
		case grammar.Object:
			to = &e.object
		default:
			if e.beside[t.Part] == "" {
				e.beside[t.Part] = words(whole(f, t, 0))
			}
			continue
		}
		if to.words != "" {
			continue // the first of a list says which it is
		}
		all := whole(f, t, 0)
		*to = thing{words: words(all)}
		for _, o := range all {
			for _, w := range o.Words {
				to.said.words, to.said.may = append(to.said.words, key(w.Text)), append(to.said.may, true)
			}
		}
		e.sure = e.sure && !t.Unsure
	}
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
	x, y := e.doer.words, e.object.words
	z, w := o.doer.words, o.object.words
	if (x == "" || y == "") && (z == "" || w == "") {
		return x+y == z+w
	}
	return x == z && y == w
}

// share is how much of what both events name is the same.
func (e event) share(o event) float64 {
	same, both := 0, 0
	hold := func(a, b string) {
		if a != "" && b != "" {
			both++
			if a == b {
				same++
			}
		}
	}
	hold(e.doer.words, o.doer.words)
	hold(e.object.words, o.object.words)
	for part, thing := range e.beside {
		hold(thing, o.beside[part])
	}
	if both == 0 {
		return 0
	}
	return float64(same) / float64(both)
}

// telling says that what the two events have in common tells one event from another:
// who and what, or something that happens, like a vote or an exploit. Ethereum by
// itself does much, and "the SEC said" is said of everything, so a name alone needs
// something more that both say of it.
func (e event) telling(o event, nodes []string) bool {
	if e.doer.words != "" && e.object.words != "" {
		return true
	}
	for _, t := range []thing{e.doer, e.object} {
		if _, more := t.holds(nodes); more {
			return true
		}
	}
	for part, thing := range e.beside {
		if o.beside[part] == thing {
			return true
		}
	}
	return false
}

// whole is the thing t with those that hang on it: the vote on Aave's fee switch,
// which is another than the vote on its budget.
func whole(f Fact, t grammar.Thing, deep int) []grammar.Thing {
	out := []grammar.Thing{t}
	if deep == mostDeep {
		return out
	}
	for _, o := range f.Things {
		if o.From() > t.From() && o.Act.Word == t.Words[t.Head].Text {
			out = append(out, whole(f, o, deep+1)...)
		} else if o.Part == "of" && o.From() < t.From() && o.Act.Word == t.Words[t.Head].Text {
			out = append(out, o)
		}
	}
	return out
}

// mostDeep is how far a thing is followed into those that hang on it.
const mostDeep = 3

// words is things as they are compared: small, every word without its ending, and one
// name in two spellings alike, see key.
func words(things []grammar.Thing) string {
	var out strings.Builder
	for i, t := range things {
		if i > 0 {
			out.WriteByte('/')
		}
		for _, w := range t.Words {
			out.WriteString(root(key(w.Text)))
		}
	}
	return out.String()
}

// sharesName says that who or what the event is about has a name both facts share, so
// two funds that both launched are not one.
func sharesName(e event, nodes []string) bool {
	doer, _ := e.doer.holds(nodes)
	object, _ := e.object.holds(nodes)
	return doer || object
}

// settled says that an act is so, not only planned or thought of.
func settled(t grammar.Time) bool { return t == grammar.Done || t == grammar.Now }

// fit is Says.Fit of the fact b for the question a. A question that names nobody has
// that third of no fact, and one that only asks what is or has something no act: a
// fact about anything says that much.
func fit(a, b Fact) float64 {
	p, parts := a.Asks, 0.0
	if len(a.Nodes) > 0 {
		parts += float64(count(a.Nodes, b.Names)) / float64(len(a.Nodes))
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
	var asked strings.Builder
	for w := range strings.FieldsSeq(a.Words) {
		asked.WriteString(" " + key(w))
	}
	asked.WriteString(" ")
	other := func(part string) bool {
		return slices.ContainsFunc(b.Things, func(t grammar.Thing) bool {
			return t.Part == part && counts(t) && !t.Unsure && !strings.Contains(asked.String(), " "+phraseOf(t)+" ")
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

// both are the names two facts share. One found in either is looked up in the words of
// the other.
func both(a, b Fact) []string {
	var out []string
	for _, n := range slices.Concat(a.Nodes, b.Nodes) {
		if !slices.Contains(out, n) && (slices.Contains(a.Nodes, n) || a.said.has(n)) && (slices.Contains(b.Nodes, n) || b.said.has(n)) {
			out = append(out, n)
		}
	}
	return out
}

func count(all []string, is func(string) bool) int {
	n := 0
	for _, a := range all {
		if is(a) {
			n++
		}
	}
	return n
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

// OneAnswer says that a and b, the short answers of two sentences to one question, say
// the same: one name in any spelling, or one amount, one maybe cut shorter.
func OneAnswer(a, b string) bool {
	if stories.Counts(a) && stories.Counts(b) {
		return stories.SameAmounts(a, b)
	}
	return key(a) != "" && key(a) == key(b)
}
