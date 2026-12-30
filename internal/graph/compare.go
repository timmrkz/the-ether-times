package graph

import (
	"regexp"
	"slices"
	"strings"

	"ethertimes/internal/grammar"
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
// weighs it can: the names both have and whether both tell one act.
type Says struct {
	Is    Relation
	Nodes []string
	Act   bool
	// Fit is how well the fact fills the gap of a question, from 0 to 1, and Filled what
	// fills it, see fill. 0 and empty between two facts. Most is the best fit any fact can
	// have, less than 1 for a question that only asks what something is.
	Fit    float64
	Most   float64
	Filled string
	// Denied is what the fact says does not fill it, the Kraken of "Kraken no longer runs
	// Ink" for who runs Ink.
	Denied string
}

// Compare is what b says of a, part by part. b is the later one where the order
// matters, else they are turned round. verbs says which acts are alike, nil for none
// beyond what the dictionary knows.
func Compare(a, b Fact, verbs *Verbs) Says {
	if a.Asks == nil && a.Day.After(b.Day) && !b.Day.IsZero() {
		a, b = b, a
	}
	out := Says{Nodes: both(a, b)}
	x, y := core(a), core(b)
	out.Act = x.act.Word != "" && root(x.act.Word) == root(y.act.Word)
	given := agree(a, b)
	switch {
	case a.Asks != nil:
		in := fill(a, b, verbs)
		if out.Fit, out.Most, out.Filled, out.Denied = in.fit, in.most, in.words, in.denied; in.whole {
			out.Is = Fills
		}
	case given != Unknown:
		out.Is = given
	case len(a.Nodes) > 0 && len(b.Nodes) > 0 && len(out.Nodes) == 0:
		out.Is = Other
	case !x.sure || !y.sure || !x.alike(y) || !sharesName(x, out.Nodes) || !x.telling(y, out.Nodes):
	case !stories.SameAmounts(a.Words, b.Words):
	case out.Act && x.act.Not != y.act.Not:
		// Denied today and told yesterday may both have been right.
		if a.Day.Equal(b.Day) {
			out.Is = Against
		}
	// What was done on Tuesday and again on Wednesday is two things.
	case out.Act && a.whenOf(x.act).Apart(b.whenOf(y.act)):
	// A headline tells what is done as now: "Aave pauses", "Aave paused".
	case out.Act && (x.act.Time == y.act.Time || settled(x.act.Time) && settled(y.act.Time)):
		out.Is = Same
	// What was to come or only asked is so now, or another act on what was so before.
	case b.Day.After(a.Day) && settled(y.act.Time) && out.Act != settled(x.act.Time):
		out.Is = NextStep
	}
	return out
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
		_, n := t.said.name(i, func(name string) bool { return slices.Contains(names, name) }, heardOf)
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
				to.said.words, to.said.chance = append(to.said.words, key(w.Text)), append(to.said.chance, 1)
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

// agree is what the small facts a and b were given say of each other: Same, Against or
// Unknown. Only what is told of one thing the same way, of the very same days, can agree
// or not. What is said is the app's own name for a list or a chart, so two sites that
// count one thing call it differently, and a site may end its day at another hour. Of
// what has no days, what an app runs on, both may be so.
func agree(a, b Fact) Relation {
	out := Unknown
	for i, x := range a.Given {
		for j, y := range b.Given {
			if x.Of == "" || x.What == "" || x.Of != y.Of || x.What != y.What || x.As != y.As || daysOf(x) != daysOf(y) {
				continue
			}
			is := grammar.SamePlace(a.is(i), b.is(j), nil)
			switch {
			case is.Other >= sure && daysOf(x).Known():
				return Against
			case is.Same >= half:
				out = Same
			}
		}
	}
	return out
}

// is is the place of the small fact at i of f.Given that says what is told.
func (f Fact) is(i int) grammar.Place {
	places := f.Small[len(f.Small)-len(f.Given)+i].Places
	at := slices.IndexFunc(places, func(p grammar.Place) bool { return p.Part == grammar.Object })
	if at < 0 {
		return grammar.Place{}
	}
	return places[at]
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
// the same: one name in any spelling, or one amount of one thing, one maybe cut shorter. A
// small count, "20 validators", is no amount to stories.SameAmounts, so it is the same
// only word for word.
func OneAnswer(a, b string) bool {
	if stories.Counts(a) && stories.Counts(b) && !stories.SameAmounts(a, "") {
		return stories.SameAmounts(a, b) && oneUnit(a, b)
	}
	return key(a) != "" && key(a) == key(b)
}

// MayGive says that words have in them what answer says, so one of their answers may be it,
// see OneAnswer. Whether it is the answer there is for a reader of the sentence to say.
func MayGive(words, answer string) bool {
	if stories.Counts(answer) && !stories.SameAmounts(answer, "") {
		return stories.HasAmounts(words, answer)
	}
	return key(answer) != "" && strings.Contains(key(words), key(answer))
}

// unit is what the first number of an answer counts: its sign before it or the word behind
// it and behind its million.
var unit = regexp.MustCompile(`(?i)([$€£])?\s?\d[\d.,]*\s?(?:[kmbt]\b|thousand|million|billion|trillion)?[\s-]*(%|[a-z]+)?`)

// oneUnit says that a and b count one thing, as "4,000 ETH" and "4,000 BTC" do not. In
// doubt they do: many answers leave out what they count.
func oneUnit(a, b string) bool {
	of := func(s string) string {
		m := unit.FindStringSubmatch(s)
		switch {
		case m == nil:
			return ""
		case m[1] != "":
			return m[1]
		case strings.HasPrefix(strings.ToLower(m[2]), "dollar"), strings.EqualFold(m[2], "usd"):
			return "$"
		case m[2] == "percent":
			return "%"
		}
		return strings.ToLower(m[2])
	}
	x, y := of(a), of(b)
	return x == "" || y == "" || strings.HasPrefix(x, y) || strings.HasPrefix(y, x)
}
