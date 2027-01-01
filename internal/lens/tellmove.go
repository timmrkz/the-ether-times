package lens

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

// A number that moved opens questions of its own, in this order: how much, since when, what whose it is is, who made the
// move, what else happened then, and whether a page says why. One no page answers is left out, but for the last. That
// memory looked and found nothing is worth telling.
const (
	asksMuch  = "How much?"
	asksSince = "Since when?"
	asksWhat  = "What is it?"
	asksWho   = "Who made it?"
	asksWith  = "What moved with it?"
	asksElse  = "What else happened then?"
	asksWhy   = "Does a page say why?"
)

// Set by hand, as the thread that built it found them on eleven stories of numbers.
const (
	// dimmer is what is asked of a line of a story with few pages, in place of faint.
	dimmer = .2
	// countsOn is from which share of its tellings with an amount an act says how much rather than what happened.
	countsOn = .2
	// shortest is how few words a line has that says what happened.
	shortest = 5
	// sharesWords is how many words two lines share that tell one event.
	sharesWords = 2
)

// could is a line memory could tell of what the lens lights, and how much light is on it.
type could struct {
	own
	said  Said
	light float64
	// named says that who does it is a name, and is that it says what somebody is. kind is that as a thing, and no "fast".
	named, is, kind bool
	// theirs says one of the lines it is from names whose number moved, and plan that it is no act of the past.
	theirs, plan bool
	// day is the day those tell, and dated that one has it written in it.
	day   time.Time
	dated bool
	// counts is how mostly its act says how much, and tied in how many lines who does it stands beside a move of whose
	// number moved.
	counts float64
	tied   int
}

// TellMove tells how a number moved, from the days it did and the words of the pages that speak of them. What one page
// tells beside the move is told only with what the page says of the two, since being told together is no cause.
func (w *Web) TellMove(m Moved, until time.Time, by Weights, f *Forms, written func(bubbles.Telling) string) (Lens, []Said) {
	m.of = grammar.Words(strings.ToLower(m.Whose))
	lens, light := w.around(&m, until)
	word, way := f.went(m.Times)
	out := []Said{w.much(&m, word), w.since(&m)}
	tell := func(asks string, c could) {
		c.said.Asks = asks
		out = append(out, c.said)
	}
	for _, c := range w.coulds(&m, until, lens, w.naming(&m), by, f, written) {
		if c.is && c.kind && strings.EqualFold(strings.Join(c.does.words, " "), m.Whose) {
			tell(asksWhat, c)
			break
		}
	}
	whys := w.whys(&m, until, f, way, written)
	if i := slices.IndexFunc(whys, func(t why) bool { return t.part != "" && t.who != "" }); i >= 0 {
		t := whys[i]
		out = append(out, w.plainly(asksWho, "made", []bubbles.Telling{t.Telling}, t.who, "made", t.part,
			Asked{Slot: "nsubj", Of: "made", Answer: t.who}, Asked{Slot: "obj", Of: "made", Answer: t.part}))
	}
	with, did := m.beside(w.coulds(&m, until, lens, light, by, f, written), way)
	if len(with) > 0 {
		tell(asksWith, with[0])
	}
	var doubts *why
	for _, c := range did {
		if at := slices.IndexFunc(whys, func(t why) bool { return t.moves && w.sameEvent(c, t, &m, f) }); at >= 0 {
			tell(asksElse, c)
			for i := range whys {
				if t := &whys[i]; t.doubt && t.Of == whys[at].Of && (doubts == nil || len(t.said) < len(doubts.said)) {
					doubts = t
				}
			}
			break
		}
	}
	switch {
	case doubts != nil:
		out = append(out, w.plainly(asksWhy, "doubts", []bubbles.Telling{doubts.Telling}, "The page that tells the two together", "doubts", "that one made the other",
			Asked{Slot: "nsubj", Of: "doubts", Answer: "page"}, Asked{Slot: "ccomp", Of: "doubts", Answer: "made"}))
	case slices.ContainsFunc(whys, func(t why) bool { return t.cause }):
		// A page may say why, and memory can't read it well enough yet to tell it.
	default:
		out = append(out, w.plainly(asksWhy, "found", nil, "I", "found", "no page that says why", Asked{Slot: "obj", Of: "found", Answer: "no page"}))
	}
	return lens, out
}

// much is the line that says how far the number went.
func (w *Web) much(m *Moved, word string) Said {
	ends := "from " + m.From + " to " + m.To + " in " + m.Took
	return w.plainly(asksMuch, word, w.saying(m.Text), m.Name, word, ends,
		Asked{Slot: "nsubj", Of: word, Answer: m.Whose}, Asked{Slot: "obl from", Of: word, Answer: m.From}, Asked{Slot: "obl to", Of: word, Answer: m.To}, Asked{Slot: "obl in", Of: word, Answer: m.Took})
}

// since is the line that says when it began.
func (w *Web) since(m *Moved) Said {
	day := m.Began.Format("2 January")
	return w.plainly(asksSince, "began", w.saying(m.Text), "It", "began", "on "+day, Asked{Slot: "obl on", Of: "began", Answer: day})
}

// saying is the first lines of the text of.
func (w *Web) saying(of string) []bubbles.Telling {
	for _, p := range w.pages {
		if w.lines[p.first].Of == of {
			return []bubbles.Telling{w.lines[p.first].Telling}
		}
	}
	return nil
}

// plainly is a line of who, what they did and the rest, which memory put together itself.
func (w *Web) plainly(asks, act string, from []bubbles.Telling, who, did, rest string, asked ...Asked) Said {
	out := Said{Line: lined(strings.Fields(who + " " + did + " " + rest)), Asks: asks, Act: act, From: from}
	for i := range asked {
		asked[i].Light, asked[i].Pages = 1, pagesOf(from)
		asked[i].Open = []Open{{asked[i].Slot, asked[i].Of, asked[i].Answer, 1}}
	}
	out.Asked = asked
	out.Parts = w.Parts(out.Line)
	for _, x := range grammar.Words(strings.ToLower(out.Line)) {
		if u, ok := w.find(x); ok {
			out.Places = append(out.Places, bubbles.Place(u))
		}
	}
	return out
}

// naming is the lines that say what whose it is is, each as bright as the other.
func (w *Web) naming(m *Moved) map[uint32]float32 {
	out := map[uint32]float32{}
	n := len(m.of)
	for l := range w.lines {
		if at := &w.lines[l]; !at.worn && !m.Board(at.Of) && len(at.Places) > n+2 {
			words := w.spelledIn(uint32(l))
			if slices.Equal(words[:n], m.of) && words[n] == "is" && (words[n+1] == "a" || words[n+1] == "an") {
				out[uint32(l)] = 1
			}
		}
	}
	return out
}

// coulds is every line memory could tell of what light falls on, the brightest first.
func (w *Web) coulds(m *Moved, until time.Time, lens Lens, light map[uint32]float32, by Weights, f *Forms, written func(bubbles.Telling) string) []could {
	s := w.under(light).speaker(lens, by, f, written)
	s.faint = dimmer
	var out []could
	for _, h := range s.happenings() {
		act, form, x := s.shape(h, false)
		if x == 0 {
			continue
		}
		o, ok := s.ask(h, act, form)
		if !ok || s.breaksOff(o) {
			continue
		}
		slices.SortStableFunc(o.in, func(a, b standing) int { return cmp.Compare(s.lines[b.line].light, s.lines[a.line].light) })
		first := &s.lines[o.in[0].line]
		c := could{own: o, light: h.light, named: s.named(o.does), is: strings.Contains("|"+form+"|", "|cop|"), counts: f.Counts(act)}
		c.kind = first.kind(o.in[0].at)
		c.plan = strings.TrimSpace(first.mood(o.in[0].at)) != ""
		c.said = Said{Line: lined(slices.Clone(o.words)), Act: act, Asked: o.asked, Open: o.open}
		c.said.Parts = w.Parts(c.said.Line)
		c.said.Says, c.said.Near = s.near(o.words)
		for _, x := range o.words {
			if u, ok := w.find(strings.ToLower(x)); ok {
				c.said.Places = append(c.said.Places, bubbles.Place(u))
			}
		}
		for _, a := range o.in {
			l := &s.lines[a.line]
			c.said.From = append(c.said.From, l.Telling)
			words := w.spelledIn(l.line)
			c.theirs = c.theirs || run(words, m.of)
			if at := dayIn(words, until); !c.dated && !at.IsZero() {
				c.day, c.dated = at, true
			}
		}
		if c.named {
			c.tied = s.tied(m, o.does)
		}
		out = append(out, c)
	}
	slices.SortStableFunc(out, func(a, b could) int { return cmp.Compare(b.light, a.light) })
	return out
}

// kind says the word at k is a thing to be, and not the first of several words that say how one is, "a faster, cheaper
// chain".
func (l *hung) kind(k int) bool {
	return slices.Contains([]string{"NOUN", "PROPN"}, l.words[k].Kind) && (k+2 >= len(l.words) || l.keys[k+1] != "," || l.words[k+2].Kind != "ADJ")
}

// tied is in how many texts who stands in one line with a move of whose number moved.
func (s *speaker) tied(m *Moved, who one) int {
	key := s.lines[who.at[0].line].keys[who.at[0].at]
	if slices.Contains(m.of, key) {
		return 0
	}
	on := map[string]bool{}
	for i := range s.lines {
		if l := &s.lines[i]; slices.Contains(l.keys, key) && run(l.keys, m.of) && l.moved(m.of, key) {
			on[l.Of] = true
		}
	}
	return len(on)
}

// moved says the line tells that something of how much moved, and that it is no thing of key.
func (l *hung) moved(of []string, key string) bool {
	for k, word := range l.words {
		if word.Kind != "VERB" && !slices.Contains([]string{"root", "parataxis", "conj"}, word.As) || !slices.ContainsFunc(l.kids[k], l.amounts) {
			continue
		}
		if slices.ContainsFunc(l.kids[k], func(x int) bool {
			from, to := l.reach(x)
			return strings.HasPrefix(l.words[x].As, "nsubj") && run(l.keys[from:to+1], of) && !slices.Contains(l.keys[from:to+1], key)
		}) {
			return true
		}
	}
	return false
}

// beside sorts what could be told into what moved with the number and what else happened as it began, the likeliest
// first. A line with no day written in it says what is, not what happened then.
func (m *Moved) beside(all []could, way map[string]bool) (with, did []could) {
	for _, c := range all {
		near := m.near(c.day)
		if len(strings.Fields(c.said.Line)) < shortest || c.is || !c.dated || near == 0 || slices.ContainsFunc(c.does.words[:min(1, len(c.does.words))], func(x string) bool { return monthly(strings.ToLower(x)) }) {
			continue
		}
		c.light *= near
		if !c.theirs {
			c.light *= half
		}
		if c.plan {
			c.light *= half
		}
		if c.counts > countsOn || way[c.act] {
			if c.theirs && !c.plan && strings.ContainsAny(c.said.Line, "0123456789") {
				if !strings.Contains(strings.ToLower(c.said.Line), strings.ToLower(m.Whose)) {
					c.light *= half
				}
				with = append(with, c)
			}
			continue
		}
		if !c.named {
			c.light *= half
		}
		// Who stands beside the move on many pages has more to do with it.
		c.light *= 1 + 2*math.Log(1+float64(c.tied))
		did = append(did, c)
	}
	brightest := func(a, b could) int { return cmp.Compare(b.light, a.light) }
	slices.SortStableFunc(with, brightest)
	slices.SortStableFunc(did, brightest)
	return with, did
}

// sameEvent says the line t, which tells the move, tells what c does too, by words few pages have that don't themselves
// say how much. The line c is from tells it anyway, and says nothing of the two.
func (w *Web) sameEvent(c could, t why, m *Moved, f *Forms) bool {
	had := map[string]bool{}
	for _, a := range c.said.From {
		if a.Of == t.Of && a.Line == t.Line {
			return false
		}
		for l := range w.lines {
			if w.lines[l].Of == a.Of && w.lines[l].Line == a.Line {
				for _, x := range w.telling(uint32(l), m) {
					had[x] = true
				}
			}
		}
	}
	n := 0
	for _, x := range t.words {
		if had[x] && f.Counts(x) < countsOn {
			n++
		}
	}
	return n >= sharesWords
}
