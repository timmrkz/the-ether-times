package grammar

import (
	"slices"
	"strings"
	"unicode"
)

// A question is a fact with one place empty, and Ask reads it as that. Pose goes the
// other way: it says the question that asks for one place of a fact, in the fact's own
// words and with no language model, so it points at the gap and at nothing else. What
// cannot be said cleanly gives no question.

// Gap is a place of a fact that says too little: nothing at all, or a thing and not
// which one, or several and not how many.
type Gap struct {
	// Part is the place, as in Place, and empty where When says that it is the day.
	Part string
	When bool
	// Which says that a thing stands there and nobody says which, "several banks", and
	// Many that nobody says how many. With neither the place is empty.
	Which, Many bool
}

// Cause is the place of why something was done, as Ask names it: "because".
const Cause = "because"

// causeToo begins what may be the cause itself, "sanctions rose as regulators targeted
// them", so a question for the cause leaves it out.
const causeToo = "as"

// Why is the gap of a fact that doesn't say why. ok is false where it does, and where it
// names nothing beside who did it: "why did the company say?" asks for nothing. So it is
// where the act only tells which thing is meant: of "wallets had their worst year, said
// experts who spoke with us" nobody asks why they spoke.
func (f Fact) Why() (gap Gap, ok bool) {
	if f.Act.Aside {
		return Gap{}, false
	}
	done := 0
	for _, p := range f.Places {
		if p.On == Whole && (p.Part == Cause || p.Part == Doer && len(p.Words) == 0) {
			return Gap{}, false
		}
		if p.On == Whole && !p.When && p.Part != Doer {
			done++
		}
	}
	return Gap{Part: Cause}, done > 0 && !f.Act.Not && f.Act.Asked == ""
}

// Unsure says that the parser nearly read a place of f otherwise.
func (f Fact) Unsure() bool {
	return slices.ContainsFunc(f.Places, func(p Place) bool { return p.Unsure })
}

// vague are the words before a thing that say it is one or some, and not which.
var vague = []string{"a", "an", "several", "some", "multiple", "various", "certain", "many", "numerous"}

// meant are the words before a thing that say the reader knows which is meant, or that it
// is about any there is.
var meant = []string{
	"the", "this", "that", "these", "those", "its", "their", "his", "her", "our", "your", "my",
	"no", "all", "any", "every", "each", "both", "other", "such",
}

// Gaps is where f, a fact text tells, says too little: who did it, when it will be, and
// each place where a thing stands and nobody says which one or how many. That the day of
// what is done is missing is no gap, since the page's own day says about when.
func (f Fact) Gaps(text string) []Gap {
	if f.Act.Not || f.Act.Asked != "" || f.Unsure() {
		return nil
	}
	var out []Gap
	if !slices.ContainsFunc(f.Places, func(p Place) bool { return p.On == Whole && p.Part == Doer }) {
		out = append(out, Gap{Part: Doer})
	}
	if f.Act.Time == Coming && !slices.ContainsFunc(f.Places, func(p Place) bool { return p.On == Whole && p.When }) {
		out = append(out, Gap{When: true})
	}
	for i, p := range f.Places {
		if p.On != Whole || p.When || p.Back || p.Part == "" || !f.unnamed(i) || slices.ContainsFunc(p.Words, compares) {
			continue
		}
		head := p.Words[p.Head]
		before := ""
		if all := strings.Fields(strings.ToLower(text[:p.Words[0].From])); len(all) > 0 {
			before = all[len(all)-1]
		}
		several := plural(head)
		if slices.Contains(meant, before) || !several && before != "a" && before != "an" {
			continue
		}
		out = append(out, Gap{Part: p.Part, Which: true})
		if several && p.Part == Object {
			out = append(out, Gap{Part: p.Part, Many: true})
		}
	}
	return out
}

// compares says that w only holds a thing against others. "Most losses" and "newer attacks"
// are no kind of thing to ask one of.
func compares(w Word) bool { return w.Compares }

// unnamed says that the place at i holds a thing, and neither it nor what hangs on it
// has a name or an amount that would tell which.
func (f Fact) unnamed(i int) bool {
	tells := func(p Place) bool {
		return len(p.Amount) > 0 || slices.ContainsFunc(p.Words, func(w Word) bool { return w.Name > likelyName })
	}
	p := f.Places[i]
	return len(p.Words) > 0 && p.Kinds.Name < 1-likelyName && !tells(p) &&
		!slices.ContainsFunc(f.Places, func(o Place) bool { return o.On == i && tells(o) })
}

// likelyName is from where a word is taken for a part of a name here, sooner than not:
// "which Ledger devices" asked of a thing with a name reads oddly.
const likelyName = 0.5

func plural(w Word) bool {
	t := strings.ToLower(w.Text)
	return w.Name <= likelyName && strings.HasSuffix(t, "s") && !strings.HasSuffix(t, "ss") && !strings.HasSuffix(t, "us")
}

// Pose is the question that asks for gap of f, a fact text tells. It is empty where the
// question can't be said in plain words, and where Ask reads it as anything but f with
// that gap: then the sentence was cut wrongly, or the question would be read so too.
func Pose(text string, f Fact, gap Gap) string {
	question := strings.Join(strings.Fields(pose(text, f, gap)), " ")
	if question == "" {
		return ""
	}
	question = strings.ToUpper(question[:1]) + question[1:] + "?"
	if back, ok := Ask(question); !ok || !asksFor(back, f, gap) {
		return ""
	}
	return question
}

// asksFor says that asks is f with gap: the same act, the same thing at the head of every
// other place, and the gap where it was.
func asksFor(asks, f Fact, gap Gap) bool {
	if Lemma(asks.Act.Word) != Lemma(f.Act.Word) || asks.Act.Not {
		return false
	}
	at := slices.IndexFunc(asks.Places, func(p Place) bool { return p.Asked != "" })
	if at < 0 {
		return false
	}
	p := asks.Places[at]
	var right bool
	switch {
	case gap.When:
		right = p.Asked == "when"
	case gap.Many:
		right = strings.HasPrefix(p.Asked, "how")
	case gap.Which:
		right = p.Part == gap.Part && len(p.Words) > 0
	default:
		right = p.Part == gap.Part
	}
	return right && !slices.ContainsFunc(f.Places, func(was Place) bool {
		if was.On != Whole || was.When || len(was.Words) == 0 || was.Part == gap.Part || gap.Part == Cause && was.Part == causeToo {
			return false
		}
		return !slices.ContainsFunc(asks.Places, func(o Place) bool {
			return o.On == Whole && o.Part == was.Part && !o.Unsure && len(o.Words) > 0 &&
				strings.EqualFold(o.Words[o.Head].Text, was.Words[was.Head].Text)
		})
	})
}

// phrase is a place of a fact in the words of its text.
type phrase struct {
	words    string
	from, to int
	several  bool
}

// saidAt is the place at i with all that hangs on it, and false where a part of it only
// points at what stands somewhere else, "its reserves": alone that says nothing. behind
// says that the whole fact stands before it, "Why did Metis retire its sequencer?".
func (f Fact) saidAt(text string, i int, behind bool) (phrase, bool) {
	from, to := len(text), 0
	var take func(i int) bool
	take = func(i int) bool {
		p := f.Places[i]
		if p.Back {
			return false
		}
		for _, w := range slices.Concat(p.Words, p.Amount) {
			from, to = min(from, w.From), max(to, w.To)
		}
		for j, o := range f.Places {
			if o.On == i && !o.When && (!behind || !o.Back) && !take(j) {
				return false
			}
		}
		return true
	}
	if !take(i) || to <= from {
		return phrase{}, false
	}
	if before := strings.Fields(text[:from]); len(before) > 0 {
		last := before[len(before)-1]
		switch strings.ToLower(last) {
		case "the", "a", "an":
			from = strings.LastIndex(text[:from], last)
		case "its", "their", "his", "her":
			if !behind {
				return phrase{}, false
			}
			from = strings.LastIndex(text[:from], last)
		case "our", "your", "my", "this", "that", "these", "those":
			return phrase{}, false
		}
	}
	p := f.Places[i]
	words := text[from:to]
	// It began the sentence and is no name. Of any other word a capital says too little:
	// "Russian" keeps its own.
	if first, rest, more := strings.Cut(words, " "); more && (first == "The" || slices.Contains(vague, strings.ToLower(first)) || slices.ContainsFunc(p.Words, func(w Word) bool { return w.From == from && w.Compares })) {
		words = strings.ToLower(first) + " " + rest
	}
	return phrase{words: words, from: from, to: to, several: len(p.Words) > 0 && plural(p.Words[p.Head])}, true
}

func pose(text string, f Fact, gap Gap) string {
	verb := strings.ToLower(f.Act.Word)
	base := Lemma(verb)
	if base == "" || base == "be" || base == "have" || base == "do" || strings.Contains(verb, "'") || strings.Contains(text, "-"+f.Act.Word) {
		return ""
	}
	// The Locked of "Total Value Locked" is a word of a name and nothing somebody did, but
	// for a headline that gives every word a capital.
	if from := f.From; from > 0 && unicode.IsUpper(rune(text[from])) && len(Uncapped(text)) > 0 {
		return ""
	}
	// "Exploits to drain wallets" says what for, and only "will" that it is to come.
	if f.Act.Time == Coming && !strings.Contains(strings.ToLower(text), "will "+verb) && !strings.Contains(strings.ToLower(text), "will be "+verb) ||
		f.Act.Time != Coming && f.Act.Time != Done && (f.Act.Time != Now || gap.Part != Cause) {
		return ""
	}
	parts := map[string]phrase{}
	var order []string
	for i, p := range f.Places {
		if p.On != Whole || p.When || gap.Part == Cause && p.Part == causeToo {
			continue
		}
		s, ok := f.saidAt(text, i, gap.Part == Cause && p.Part != Doer)
		if _, twice := parts[p.Part]; !ok || twice {
			return ""
		}
		parts[p.Part] = s
		order = append(order, p.Part)
	}
	asked := ""
	if gap.Which || gap.Many {
		asked = without(parts[gap.Part].words)
		if asked == "" {
			return ""
		}
	}
	if gap.Part == Doer && gap.Which {
		return subject(text, f, parts[Doer], asked)
	}
	var rest strings.Builder
	for _, part := range order {
		if part != Doer && part != Object && part != "" && part != gap.Part {
			rest.WriteString(" " + part + " " + parts[part].words)
		}
	}
	// "Fees paid on Ethereum" and "Total Value Locked" only name a thing. That somebody
	// did it is told with a verb beside it: "the fees were paid".
	if _, acted := parts[Doer]; !acted && !told(text, f) {
		return ""
	}
	doer, acted := parts[Doer]
	object, done := parts[Object]
	// What is asked of the fact: how it goes on behind the word that asks, with a doer and
	// without one.
	goes := ""
	switch {
	case acted && f.Act.Time == Coming:
		goes = " will " + doer.words + " " + base
	case acted && f.Act.Time == Now && verb == base:
		goes = " do " + doer.words + " " + base
	case acted && f.Act.Time == Now && strings.HasSuffix(verb, "ing"):
		return "" // "Outpacing Bitcoin" only hangs on what they did.
	case acted && f.Act.Time == Now:
		goes = " does " + doer.words + " " + base
	case acted:
		goes = " did " + doer.words + " " + base
	case done && f.Act.Time == Done:
		goes = " was "
		if object.several {
			goes = " were "
		}
		if gap.Part != Object {
			goes += object.words + " "
		}
		goes += verb
	default:
		return ""
	}
	if acted && done && gap.Part != Object {
		goes += " " + object.words
	}
	goes += rest.String()
	switch {
	case gap.When:
		return "when" + goes
	case gap.Part == Cause:
		return "why" + goes
	case gap.Part == Doer:
		return "who " + verbs().past(verb) + " " + object.words + rest.String()
	case gap.Many:
		return "how many " + asked + goes
	case gap.Which && gap.Part == Object:
		return "which " + asked + goes
	case gap.Which:
		return gap.Part + " which " + asked + goes
	}
	return ""
}

// without is a thing without the words that say it is one of several.
func without(words string) string {
	first, rest, more := strings.Cut(words, " ")
	if more && slices.Contains(vague, strings.ToLower(first)) {
		return rest
	}
	return words
}

// subject is the question that asks which of the things asked did it: the text itself from
// the doer on, since a question about its subject turns nothing round.
func subject(text string, f Fact, doer phrase, asked string) string {
	end := doer.to
	for _, p := range f.Places {
		for _, w := range slices.Concat(p.Words, p.Amount) {
			end = max(end, w.To)
		}
	}
	at := strings.Index(text[doer.to:], f.Act.Word)
	if at < 0 {
		return ""
	}
	end = max(end, doer.to+at+len(f.Act.Word))
	between := strings.Fields(text[doer.to : doer.to+at])
	// "Banks that hold it" and "banks holding it" only say which banks are meant.
	if len(between) > 2 || strings.ContainsAny(text[doer.to:end], ",;:()\"“”") ||
		slices.ContainsFunc(between, func(w string) bool { return slices.Contains([]string{"that", "which", "who", "to"}, w) }) ||
		len(between) == 0 && strings.HasSuffix(f.Act.Word, "ing") {
		return ""
	}
	return "which " + asked + text[doer.to:end]
}

// told says that text has a form of "to be" right before the act of f.
func told(text string, f Fact) bool {
	for at := range text {
		if !strings.HasPrefix(text[at:], f.Act.Word) {
			continue
		}
		before := strings.Fields(strings.ToLower(text[:at]))
		for _, w := range before[max(0, len(before)-2):] {
			if slices.Contains([]string{"is", "are", "was", "were", "been", "be", "being"}, w) {
				return true
			}
		}
	}
	return false
}
