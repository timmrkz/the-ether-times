package lens

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

// happening is one thing that happened, or is so, by all the lines that tell it, in whatever words: who did it, to
// what, where and when.
type happening struct {
	in []standing
	// light is how much falls on it, each voice once.
	light float64
	// acts is how much of it each act it is told by has, and fills is how much of it has each word for each part.
	acts  map[string]float64
	fills map[string]map[string]float64
}

// does says what the word at k of a line does for its act, whichever way round it is told: who "was hacked" is to
// it what "hacked" is done to.
func (l *hung) does(k int) string {
	as := l.slot(k)
	switch {
	case strings.HasPrefix(as, "nsubj:pass"):
		return "obj"
	case strings.HasPrefix(as, "nsubj"):
		return "nsubj"
	case as == "obl:agent" || as == "obl by" && slices.ContainsFunc(l.kids[l.words[k].On], func(x int) bool { return l.words[x].As == "aux:pass" }):
		return "nsubj"
	}
	return as
}

// mood is the small words that say whether an act happened at all: "will", "not", "would".
func (l *hung) mood(k int) string {
	out := ""
	for _, x := range l.kids[k] {
		if l.denies(x) {
			out += " not"
		} else if l.words[x].As == "aux" && !slices.Contains([]string{"has", "have", "had", "is", "are", "was", "were", "been", "'s", "'ve", "did", "do", "does"}, l.keys[x]) {
			out += " " + l.keys[x]
		}
	}
	return out
}

// asked says the act at k is not told as one that happened: it hangs on an if, is asked, or a no stands over it, as
// in "no sign that they lost any".
func (l *hung) asked(k int) bool {
	for at, n := l.words[k].On, 0; at >= 0 && n < len(l.words); at, n = l.words[at].On, n+1 {
		if l.denies(at) || slices.ContainsFunc(l.kids[at], l.denies) {
			return true
		}
	}
	if on := l.words[k].On; on >= 0 {
		// "The framing that coins are safe" says so of a framing, and "selling while prices hold could help" of no price.
		if strings.HasPrefix(l.words[k].As, "acl") && slices.ContainsFunc(l.kids[k], func(x int) bool { return l.keys[x] == "that" }) &&
			slices.ContainsFunc(l.kids[k], func(x int) bool { return strings.HasPrefix(l.words[x].As, "nsubj") && l.keys[x] != "that" }) {
			return true
		}
		if l.words[k].As == "ccomp" && slices.ContainsFunc(l.kids[k], func(x int) bool { return l.keys[x] == "that" && x > on && l.words[x-1].Kind == "NOUN" }) {
			return true // "rejected the claim that they lost coins" says of no lost coins
		}
		if by, _ := l.leader(k); l.words[k].As == "advcl" && len(by) > 1 {
			return true // "only when they sell" says of nobody that sold
		}
		for at, n := on, 0; l.words[k].As == "advcl" && at >= 0 && n < len(l.words); at, n = l.words[at].On, n+1 {
			if slices.ContainsFunc(l.kids[at], func(x int) bool { return strings.Contains(" could would may might ", " "+l.keys[x]+" ") }) {
				return true
			}
		}
	}
	return slices.ContainsFunc(l.kids[k], func(x int) bool {
		// "If the key leaked, they lost all" says neither, and "bans them from trading" is no ban of them.
		if l.words[x].As == "advcl" && slices.ContainsFunc(l.kids[x], func(y int) bool {
			return l.words[y].As == "mark" && strings.Contains(" if unless from ", " "+l.keys[y]+" ")
		}) {
			return true
		}
		// "None of them suffered" says no to the whole of it, and not where the act would say so too.
		if strings.HasPrefix(l.words[x].As, "nsubj") && l.refuses(x) {
			return true
		}
		return slices.Contains([]string{"if", "whether", "unless", "once", "until", "how", "why", "what", "who", "which", "?"}, l.keys[x])
	})
}

// refuses says the word at k, or one under it, is a no.
func (l *hung) refuses(k int) bool {
	return l.denies(k) || slices.ContainsFunc(l.kids[k], func(x int) bool { return l.words[x].Kind != "VERB" && l.refuses(x) })
}

// numbers is the numbers told with the act at k, without the years, which two things that are not the same share.
func (l *hung) numbers(k int) map[string]bool {
	out := map[string]bool{}
	for u := range l.clause(k) {
		if digit(strings.TrimLeft(u, "$")) && !(len(u) == 4 && (u[:2] == "19" || u[:2] == "20")) {
			out[u] = true
		}
	}
	return out
}

// happenings is what the lines tell, with the lines that tell the same put together: who and what it is about are
// the same there, or one of them and a number.
func (s *speaker) happenings() []happening {
	type found struct {
		standing
		who, what, mood, act string
		counts               map[string]bool
		light                float64
	}
	// A line that is no whole sentence tells only where there are hardly any others.
	n := 0
	for i := range s.lines {
		if s.lines[i].light > 0 && s.lines[i].sound() {
			n++
		}
	}
	anySound := n >= leastSound
	var all []found
	for i := range s.lines {
		l := &s.lines[i]
		if s.forms.misread(l) {
			continue
		}
		for k := range l.words {
			if !l.acts(k) || l.light <= 0 || l.words[k].As == "xcomp" || l.asked(k) || l.within[k] || s.cutOff(l) || !s.clear(l, k) || !l.sound() && anySound ||
				slices.ContainsFunc(l.kids[k], func(x int) bool { return core(l.words[x].As) && l.stands(x) }) {
				continue
			}
			o := found{standing: standing{i, k}, mood: l.mood(k), act: l.keys[k], light: l.light * l.voice, counts: l.numbers(k)}
			for _, x := range l.kids[k] {
				switch l.does(x) {
				case "nsubj":
					o.who = l.keys[x]
				case "obj":
					o.what = l.keys[x]
				}
			}
			all = append(all, o)
		}
	}
	slices.SortStableFunc(all, func(a, b found) int { return cmp.Compare(b.light, a.light) })
	var out []happening
	var first []found
	for _, o := range all {
		at := slices.IndexFunc(first, func(f found) bool {
			if f.mood != o.mood {
				return false
			}
			number := false
			for u := range o.counts {
				number = number || f.counts[u]
			}
			if !number && len(f.counts) > 0 && len(o.counts) > 0 {
				return false
			}
			who, what := f.who != "" && f.who == o.who, f.what != "" && f.what == o.what
			return who && what || (who || what) && (number || f.act == o.act && (f.what == "" || o.what == ""))
		})
		if at < 0 {
			at = len(out)
			out = append(out, happening{})
			first = append(first, o)
		}
		out[at].in = append(out[at].in, o.standing)
	}
	for i := range out {
		out[i] = s.happened(out[i].in)
	}
	return out
}

// leastSound is how many whole sentences a story needs for the others not to be read for what happened.
const leastSound = 12

// sound says l is one whole sentence, told by nobody of themselves: one that opens large and ends in a mark, as
// a headline needs none, with no link.
func (l *hung) sound() bool {
	n := len(l.words)
	if n < 5 || n > 50 || l.keys[n-1] == "." && l.keys[n-2] == "." || !large(l.words[0].Text) && !digit(strings.TrimLeft(l.words[0].Text, "abcdefghijklmnopqrstuvwxyz")) || l.Line > 0 && !strings.Contains(".!", l.keys[n-1]) {
		return false
	}
	for k, x := range l.words {
		if strings.Contains(" dep list discourse vocative orphan ", " "+x.As+" ") || strings.Contains(" | • … ... ", " "+l.keys[k]+" ") || strings.Contains(l.keys[k], "http") {
			return false
		}
	}
	return true
}

// ours says somebody tells it of themselves, or of who reads it: memory has no "we" and no "you".
func ours(words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool {
		return strings.Contains(" i we you your our my us ", " "+strings.ToLower(w)+" ") && w != "US"
	})
}

// clear says the act at k is the line's own and nobody's words: no quote and no list is in what hangs on it, it is none
// of two sentences run together, and no "Zenbank said" behind it says that somebody only says so.
func (s *speaker) clear(l *hung, k int) bool {
	for at, n := k, 0; at >= 0 && n < len(l.words); at, n = l.words[at].On, n+1 {
		if l.words[at].As == "parataxis" {
			return false
		}
	}
	for _, x := range l.kids[k] {
		from, to := l.reach(x)
		if l.words[x].As == "parataxis" {
			if slices.ContainsFunc(l.keys[from:to+1], func(key string) bool { return s.forms.asks(key, "ccomp") > .3 }) {
				return false
			}
			continue
		}
		if slices.ContainsFunc(l.keys[from:to+1], func(key string) bool { return strings.Contains(" : \" “ ” ", " "+key+" ") }) {
			return false
		}
		// Who does it stands bare: of "after approval, bought coins were burned" the grammar made approval buy.
		if strings.HasPrefix(l.words[x].As, "nsubj") && slices.ContainsFunc(l.kids[x], func(y int) bool { return y < x && l.words[y].As == "case" }) {
			return false
		}
	}
	return true
}

// cutOff says l is the last line of a longer text and ends in no mark: the text was cut there, in the middle of a word.
func (s *speaker) cutOff(l *hung) bool {
	p := s.w.pages[s.w.lines[l.line].page]
	return p.end > p.first+3 && l.line == p.end-1 && !strings.Contains(".!?\"”)", l.keys[len(l.keys)-1])
}

// happened is the happening told at all of in.
func (s *speaker) happened(in []standing) happening {
	h := happening{in: in, acts: map[string]float64{}, fills: map[string]map[string]float64{}}
	for _, at := range in {
		l := &s.lines[at.line]
		light := l.light * l.voice
		h.light += light
		h.acts[l.keys[at.at]] += light
		for _, x := range l.kids[at.at] {
			if as := l.does(x); part(l.words[x].As) && !l.stands(x) && !l.loose(x) {
				if h.fills[as] == nil {
					h.fills[as] = map[string]float64{}
				}
				h.fills[as][l.keys[x]] += light
			}
		}
	}
	return h
}

// loose says the thing at k hangs on its act by no small word, and is no time and no amount. The grammar lost what it
// belongs to, "came from leaks rather than bugs".
func (l *hung) loose(k int) bool {
	return l.slot(k) == "obl" && strings.Contains(" NOUN PROPN ", " "+l.words[k].Kind+" ") && !monthly(l.keys[k]) &&
		!slices.ContainsFunc(l.kids[k], func(x int) bool { return l.words[x].As == "nummod" })
}

// small says a part of a form is a small word of the act itself.
func small(slot string) bool {
	return slices.Contains([]string{here, "aux:pass", "cop", "expl", "compound:prt"}, slot)
}

// fill is what a slot of a form is filled with, by what it does for the act, see does.
func fill(slot string, passive bool) string {
	switch {
	case strings.HasPrefix(slot, "nsubj:pass"):
		return "obj"
	case passive && (slot == "obl by" || slot == "obl:agent"):
		return "nsubj"
	case strings.HasPrefix(slot, "nsubj"):
		return "nsubj"
	}
	return slot
}

// shape is the act and the form a happening is best told in: one such an act is often told in, all of whose parts
// are known, and the more that is bright has a place in it the better. led says somebody else says who does it.
func (s *speaker) shape(h happening, led bool) (act, form string, score float64) {
	for _, a := range most(h.acts, len(h.acts)) {
		forms := most(s.forms.acts[a], usualForms)
		for _, f := range append(forms, s.forms.usual...) {
			if led == strings.Contains(f, "nsubj") {
				continue
			}
			if x := s.fits(h, a, f); x > score {
				act, form, score = a, f, x
			}
		}
	}
	return act, form, score
}

// asItStands is the act at at in the form its own line has it in, for one that no other line tells that way, like the act
// led by another in "plans to move from Porto to Turin". It is none where part of it but who stands before it, or where it
// is done to somebody.
func (s *speaker) asItStands(at standing, led bool) (act, form string, score float64) {
	l := &s.lines[at.line]
	form = "*"
	for _, k := range l.kids[at.at] {
		switch as := l.does(k); {
		case !led && strings.HasPrefix(as, "nsubj") && k < at.at && form == "*" && !l.stands(k):
			form = "nsubj|*"
		case l.words[k].As == "aux:pass" || l.words[k].As == "cop" || part(l.words[k].As) && (k < at.at || l.stands(k)):
			return "", "", 0
		case part(l.words[k].As):
			form += "|" + as
		}
	}
	if form == "*" || form == "nsubj|*" || led == strings.HasPrefix(form, "nsubj") || l.words[at.at].Kind != "VERB" {
		return "", "", 0
	}
	act = l.keys[at.at]
	if slots := strings.Split(form, "|"); !led && !slices.ContainsFunc(slots, core) && s.forms.takes(act) > .3 && !slices.ContainsFunc(slots, func(slot string) bool {
		// But "warned about the keys" and "fell to 3 %" are told so now and then, whenever that was.
		return strings.HasPrefix(slot, "obl ") && !strings.Contains(" in on at of during among ", " "+slot[4:]+" ") && s.forms.acts[act]["nsubj|*|"+slot] >= .04*s.forms.of[act]
	}) {
		return "", "", 0 // "the provider released in November" misses what
	}
	return act, form, l.light
}

// frame is what fills each slot of a form told by act, all of it from one line, the one the most voices agree with: who,
// what and when of several lines told something nobody says. It is nil where no line has all of it.
func (s *speaker) frame(h happening, act string, slots []string, passive bool) map[string]string {
	var best map[string]string
	most := 0.0
	for _, at := range h.in {
		l := &s.lines[at.line]
		if l.keys[at.at] != act {
			continue
		}
		with := map[string]string{}
		x := l.light * l.voice
		for _, k := range l.kids[at.at] {
			if as := l.does(k); part(l.words[k].As) && !l.stands(k) && with[as] == "" {
				with[as] = l.keys[k]
			}
		}
		for _, slot := range slots {
			if small(slot) {
				continue
			}
			as := fill(slot, passive)
			if with[as] == "" {
				x = 0
				break
			}
			x += h.fills[as][with[as]]
		}
		if x > most {
			most, best = x, with
		}
	}
	return best
}

// fits is how well h is told by act in form, nothing where a part is missing.
func (s *speaker) fits(h happening, act, form string) float64 {
	slots := strings.Split(form, "|")
	passive := slices.Contains(slots, "aux:pass")
	// "Would trade" and "has traded" are acts, whatever "trade" mostly is.
	acts := slices.ContainsFunc(h.in, func(at standing) bool {
		l := &s.lines[at.line]
		return l.keys[at.at] == act && slices.ContainsFunc(l.kids[at.at], func(x int) bool { return l.words[x].As == "aux" })
	})
	// Nobody is "holds" by somebody else, so "the premium holds at 2 %" is all there is to it.
	stays := strings.HasSuffix(act, "s") && s.forms.of[act] > s.forms.things[act] && h.fills["obj"] == nil && slices.ContainsFunc(slots, func(slot string) bool { return strings.HasPrefix(slot, "obl ") })
	// And where many lines tell it so, "coins moved to safer addresses", that is how it is told.
	goes := s.forms.acts[act][form] >= 3 && slices.ContainsFunc(slots, func(slot string) bool { return strings.HasPrefix(slot, "obl ") })
	if !passive && !acts && !stays && !goes && !slices.ContainsFunc(slots, core) && (s.forms.passive(act) > .5 || s.forms.takes(act) > .45) {
		return 0 // what is mostly done to somebody is not done by nobody to nothing
	}
	if !acts && s.forms.things[act] > 2*s.forms.of[act] && !slices.Contains(slots, "cop") && !s.whole(h, act) {
		return 0 // it is nearly always a thing, "the exploit", and the grammar took it for an act, but "Vaultco refunds $5" is one
	}
	if !slices.Contains(slots, "cop") && !slices.ContainsFunc(h.in, func(at standing) bool {
		return s.lines[at.line].keys[at.at] == act && s.lines[at.line].words[at.at].Kind == "VERB"
	}) {
		return 0
	}
	if form == "nsubj|*" && s.forms.of[act] >= 10 && s.forms.acts[act][form] < s.forms.of[act]/10 {
		return 0 // hardly anybody just "went"
	}
	frame := s.frame(h, act, slots, passive)
	if frame == nil {
		return 0 // no line tells all of it together
	}
	if slices.Contains(slots, "iobj") && !slices.Contains(slots, "obj") && !slices.Contains(slots, "ccomp") && !slices.Contains(slots, "xcomp") {
		return 0 // "the snapshots give a node" misses what they give it
	}
	if slices.Contains(slots, "obl of") && s.forms.asks(act, "obl of") < .3 {
		return 0 // the grammar hung it on the wrong word, "tripled of all 2025"
	}
	if !passive && slices.Contains(slots, "nsubj:pass") {
		return 0 // "$64.7 million paid" misses its "was"
	}
	dated := 1.0
	for as, with := range frame {
		if !slices.ContainsFunc(slots, func(slot string) bool { return !small(slot) && fill(slot, passive) == as }) && strings.HasPrefix(as, "obl") {
			if len(frame) == 2 {
				return 0 // "the relief lasts" says nothing without until when
			}
			if digit(with) || months[with] {
				dated = .3 // nor is a number told well without its day
			}
		}
	}
	weighs, had := .1, map[string]bool{}
	for _, slot := range slots {
		if small(slot) {
			if slot != here && !slices.ContainsFunc(h.in, func(at standing) bool {
				l := &s.lines[at.line]
				return l.keys[at.at] == act && slices.ContainsFunc(l.kids[at.at], func(x int) bool { return l.words[x].As == slot })
			}) {
				return 0
			}
			had[slot] = true
			continue
		}
		as := fill(slot, passive)
		with := frame[as]
		if with == "" || had[with] || had[as] {
			return 0
		}
		had[with], had[as] = true, true
		weighs += h.fills[as][with] / h.light * (.15 + s.bright(with))
	}
	for as := range h.fills {
		// What most of the lines have belongs to what happened, if the act is mostly told with it.
		if h.total(as) > h.light/2 && !had[as] && as != "nsubj" && (core(as) || s.forms.asks(act, as) > .3) {
			return 0
		}
	}
	return dated * weighs * math.Pow(s.forms.chance(act, form), .25) * math.Sqrt(h.acts[act]/h.light)
}

// whole says a line tells who did act and what it was done to, in a way that no thing stands: "refunds" and "lowered" show
// that they are acts, and "build" with a name before it does.
func (s *speaker) whole(h happening, act string) bool {
	if h.fills["obj"] == nil {
		return false
	}
	return slices.ContainsFunc(h.in, func(at standing) bool {
		l := &s.lines[at.line]
		return l.keys[at.at] == act && (l.words[at.at].As == "xcomp" || slices.ContainsFunc(l.kids[at.at], func(x int) bool {
			return strings.HasPrefix(l.words[x].As, "nsubj") && (strings.HasSuffix(act, "s") || strings.HasSuffix(act, "ed") || l.words[x].Kind == "PROPN")
		}))
	})
}

// months are the words a day is mostly told by.
var months = map[string]bool{"january": true, "february": true, "march": true, "april": true, "may": true, "june": true, "july": true, "august": true, "september": true, "october": true, "november": true, "december": true, "monday": true, "tuesday": true, "wednesday": true, "thursday": true, "friday": true, "saturday": true, "sunday": true, "week": true, "month": true, "year": true, "days": true}

// total is how much light is on that part of what happened, whatever fills it.
func (h *happening) total(as string) float64 {
	all := 0.0
	for _, x := range h.fills[as] {
		all += x
	}
	return all
}

// led says another act says who does this one: "plans to appeal".
func (s *speaker) led(h happening) bool {
	return slices.ContainsFunc(h.in, func(at standing) bool { return s.lines[at.line].words[at.at].As == "xcomp" })
}

// marked is the small word most of those acts are told with, "to" or "that", or none.
func (s *speaker) marked(at []standing) string {
	by := map[string]float64{}
	for _, x := range at {
		l := &s.lines[x.line]
		mark := ""
		for _, k := range l.kids[x.at] {
			if l.words[k].As == "mark" {
				mark = l.keys[k]
			}
		}
		by[mark] += l.light * l.voice
	}
	return heaviest(by)
}

// acted says an act stands at most of at, and no thing.
func (s *speaker) acted(at []standing) bool {
	n := 0
	for _, x := range at {
		if s.lines[x.line].words[x.at].Kind == "VERB" {
			n++
		}
	}
	return 2*n > len(at)
}

// listed is those of at where the thing stands alone, or else the brightest where it is the first of several: who
// stands beside whom is told by one line, since several put together would give one what is another's.
func (s *speaker) listed(at []standing) []standing {
	alone, of := 0.0, 0.0
	first := -1
	var others []standing
	for i, a := range at {
		l := &s.lines[a.line]
		if l.several(a.at) {
			of += l.light * l.voice
			if first < 0 || l.light > s.lines[at[first].line].light {
				first = i
			}
		} else {
			alone += l.light * l.voice
			others = append(others, a)
		}
	}
	if of > alone {
		return at[first : first+1]
	}
	return others
}

// said says a word has a place in a line: it is one, or the sign of a number.
func said(word string) bool { return spoken(word) || strings.Contains(" $ % € £ ", " "+word+" ") }

// stands says the word at k stands for a thing named elsewhere, "it" or "who". "Its" and "itself" stand for who does it.
func (l *hung) stands(k int) bool {
	return l.words[k].Kind == "PRON" && l.words[k].As != "nmod:poss" && !strings.HasSuffix(l.keys[k], "self") && !strings.HasSuffix(l.keys[k], "selves")
}

// plain is the word at k as it is written within a line: a common one that opens a line, or a part of one, is not large.
func (l *hung) plain(k int) string {
	text := l.words[k].Text
	if whole, ok := l.whole[k]; ok {
		return whole
	}
	if (k == 0 || l.words[k-1].Kind == "PUNCT") && l.words[k].Kind != "PROPN" && text[1:] == strings.ToLower(text[1:]) {
		return strings.ToLower(text)
	}
	return text
}

// several says the thing at k is the first of several. A single one beside it with no "and" is a mistake of the grammar.
func (l *hung) several(k int) bool {
	n, and := 0, false
	for _, x := range l.kids[k] {
		if l.words[x].As == "conj" {
			if l.words[x].Kind == "VERB" {
				return false
			}
			n++
			and = and || slices.ContainsFunc(l.kids[x], func(y int) bool { return l.words[y].As == "cc" })
		}
	}
	return n > 1 || and
}

// joins is the word before the next of several, "and", or a comma.
func (s *speaker) joins(at []standing) []string {
	l := &s.lines[at[0].line]
	for _, x := range l.kids[at[0].at] {
		if l.words[x].As == "cc" {
			return []string{l.keys[x]}
		}
	}
	return []string{","}
}

// amount is those of at that stand with the same number, the one the most light is on. A number is one thing with
// what it counts, so no part of it comes from another.
func (s *speaker) amount(at []standing) []standing {
	of, in := map[string]float64{}, map[string][]standing{}
	for _, a := range at {
		l := &s.lines[a.line]
		id := ""
		for _, x := range l.kids[a.at] {
			if digit(strings.TrimLeft(l.keys[x], "-+$")) {
				id += " " + l.keys[x]
			}
		}
		of[id] += l.light * l.voice
		in[id] = append(in[id], a)
	}
	// Who leaves the number out doesn't speak against it.
	if none := of[""]; len(of) > 1 {
		delete(of, "")
		if of[heaviest(of)] < none/3 {
			return in[""]
		}
	}
	return in[heaviest(of)]
}

// breaksOff says o leaves a line it is told from in the middle of something: "give a node" of "give a node everything
// it needs", or "7.5% of future" of "7.5% of future fees".
func (s *speaker) breaksOff(o own) bool {
	told := grammar.Words(lined(slices.Clone(o.words)))
	for _, in := range o.in {
		l := &s.lines[in.line]
		if at := l.places(told); at != nil {
			return l.broken(at)
		}
	}
	return false
}

// places is where words stand in l, in their order, and nil where they don't.
func (l *hung) places(words []string) []int {
	var at []int
	x := 0
	for _, word := range words {
		if word == "." {
			continue
		}
		for x < len(l.keys) && l.keys[x] != strings.ToLower(word) {
			x++
		}
		if x == len(l.keys) {
			return nil
		}
		at = append(at, x)
		x++
	}
	return at
}

// broken says one of the places at, told without the word after it, is left in the middle of something.
func (l *hung) broken(at []int) bool {
	for i, p := range at {
		if slices.ContainsFunc(l.kids[p], func(x int) bool { return l.words[x].As == "case" && !slices.Contains(at, x) && !l.within[x] }) {
			return true // "83% North Korea" of "83% by North Korea"
		}
		if p+1 >= len(l.words) || i+1 < len(at) && at[i+1] == p+1 {
			continue
		}
		last, next := l.words[p], l.words[p+1]
		switch next.Kind {
		case "NOUN", "PROPN", "PRON", "NUM", "SYM":
			if strings.Contains(" NOUN PROPN ADJ NUM SYM ", " "+last.Kind+" ") && !strings.HasPrefix(next.As, "nsubj") && next.As != "nummod" {
				return true
			}
		case "DET":
			if on := next.On; strings.Contains(" NOUN PROPN ", " "+last.Kind+" ") && on > p && !strings.HasPrefix(l.words[on].As, "nsubj") && !strings.HasPrefix(l.words[on].As, "obl") {
				return true // "gives firms" of "gives firms a route"
			}
		case "VERB", "AUX":
			ing := strings.HasSuffix(l.keys[p+1], "ing")
			if next.Kind == "VERB" && strings.Contains(" NUM SYM ", " "+last.Kind+" ") && ing {
				return true // "shows $40 million" of "shows $40 million going in"
			}
			if strings.Contains(" NOUN PROPN ", " "+last.Kind+" ") && !ing && !strings.HasSuffix(l.keys[p+1], "ed") && !l.within[p+1] {
				return true // "as Vaultco" of "as Vaultco adds 40 wallets"
			}
		case "ADP":
			if last.Kind == "ADJ" && next.On > p && l.words[next.On].On == p {
				return true // "a fee comparable" of "a fee comparable to others"
			}
			if last.Kind == "ADV" && next.As == "fixed" || last.Kind == "ADP" {
				return true
			}
		}
	}
	return false
}

// near is how many of words say something, and how many of those the lit line has that has the most of them.
func (s *speaker) near(words []string) (says, near int) {
	var of []string
	for _, word := range strings.FieldsFunc(strings.Join(words, " "), func(r rune) bool { return r == ' ' || r == '-' }) {
		u, ok := s.w.find(strings.ToLower(word))
		if key := strings.ToLower(word); ok && s.w.says[u] > 2 && !slices.Contains(of, key) {
			of = append(of, key)
		}
	}
	for i := range s.lines {
		n := 0
		for _, key := range of {
			if slices.Contains(s.lines[i].keys, key) {
				n++
			}
		}
		near = max(near, n)
	}
	return len(of), near
}

// faded is the light under which the lens is laid on what is not told yet again, against the brightest line of the story.
const faded = .02

// thrown is how much of its light a word gives that the story has not, and its brightest lines throw back.
const thrown = .2

// unnamed says o points to something no line told of yet.
func (s *speaker) unnamed(o own) bool {
	return slices.ContainsFunc(o.points, func(key string) bool {
		u, ok := s.w.find(key)
		return !ok || !s.t.said[uint32(u)]
	})
}

// named is how bright a line has to be beside one that only points to something for a story to open with it instead.
const named = .3

// headlined is how much more light is on what a headline says.
const headlined = 2

// news is how much o says of what the headlines say that are most of the story, and a little where it says none of it: a
// story opens with what happened.
func (s *speaker) news(o own) float64 {
	most := float32(0)
	for i := range s.lines {
		most = max(most, s.t.names[s.lines[i].line])
	}
	words := map[string]bool{}
	for _, word := range strings.FieldsFunc(strings.Join(o.words, " "), func(r rune) bool { return r == ' ' || r == '-' }) {
		words[strings.ToLower(strings.TrimLeft(word, "$"))] = true
	}
	best := 0.0
	for i := range s.lines {
		l := &s.lines[i]
		x := s.t.names[l.line]
		if !s.w.title(l.line) || x < most/2 || most == 0 {
			continue
		}
		of, had := 0.0, 0.0
		for k := range l.words {
			key := strings.TrimLeft(l.keys[k], "$")
			if u, ok := s.w.find(l.keys[k]); ok && int(u) < len(s.w.says) && strings.Contains(" NOUN PROPN VERB ADJ NUM ", " "+l.words[k].Kind+" ") {
				of += float64(s.w.says[u])
				if words[key] {
					had += float64(s.w.says[u])
				}
			}
		}
		if of > 0 {
			best = max(best, had/of*float64(x/most))
		}
	}
	return unheadlined + best*best
}

// unheadlined is how much a story is opened by what its headlines don't say.
const unheadlined = .02

// Tell tells a story in memory's own words: what happened as all the lines the lens lights know it together, said in
// the form such an act mostly has. It goes on with what the light goes on with, looks again once that is faint,
// and ends with what is of the story, or once that many words are told.
func (w *Web) Tell(lens Lens, long int, by Weights, f *Forms, written func(bubbles.Telling) string) []Said {
	s := w.speaker(lens, by, f, written)
	var all []own
	for _, h := range s.happenings() {
		act, form, x := s.shape(h, false)
		for i := 0; x == 0 && i < len(h.in); i++ {
			act, form, x = s.asItStands(h.in[i], false)
		}
		if x == 0 {
			continue
		}
		// What breaks off with all that is bright enough may stand with less: without the acts that hang on it, and then with
		// only its brightest parts.
	tries:
		for _, s.faint = range []float64{faint, 1.5 * faint, 2.2 * faint} {
			for _, s.bare = range []bool{false, true} {
				if o, ok := s.ask(h, act, form); ok && !ours(o.words) && !s.breaksOff(o) && !s.holed(o) {
					all = append(all, o)
					break tries
				}
			}
		}
		s.faint = faint
	}
	if by.enough.long > 0 {
		long = min(long, by.enough.long)
	}
	var out []Said
	first, opened := 0.0, 0.0
	met := map[string]bool{} // who was told of already
	for told := 0; told < long; {
		lines, of := s.t.choice()
		chances := by.Chances(of)
		sure := map[int]float64{}
		for i, l := range lines {
			if n, ok := s.at[l]; ok {
				sure[n] = chances[i] * math.Sqrt(s.t.belongs(l))
			}
		}
		// A title is no step that could be learned from, so it stands beside the surest of them by its own light.
		for n := range s.lines {
			if l := s.lines[n].line; w.title(l) {
				sure[n] = slices.Max(chances) * float64(s.t.names[l]) * math.Sqrt(s.t.belongs(l))
			}
		}
		light := make([]float64, len(all))
		at, points, most := -1, -1, 0.0
		for i, o := range all {
			for _, in := range o.in {
				light[i] += sure[in.line] * s.lines[in.line].voice
			}
			// What a headline of it says is the news.
			if slices.ContainsFunc(o.in, func(in standing) bool { return w.title(s.lines[in.line].line) }) {
				light[i] *= headlined
			}
			fresh := 0.0
			for _, u := range slices.Compact(slices.Sorted(slices.Values(o.words))) {
				if at, ok := w.find(u); ok && !s.t.said[uint32(at)] {
					fresh += max(s.bright(strings.ToLower(u)), thrown*float64(s.t.back[uint32(at)]))
				}
			}
			if len(out) == 0 {
				fresh *= s.news(o)
			}
			if light[i] *= fresh; light[i] > 0 && s.unnamed(o) {
				if points < 0 || light[i] > most {
					points, most = i, light[i]
				}
				light[i] = 0
			}
			if light[i] > 0 && (at < 0 || light[i] > light[at]) {
				at = i
			}
		}
		if len(out) == 0 && points >= 0 && (at < 0 || light[at] < named*most) {
			at, light[points] = points, most // a story whose own line only points is told all the same
		}
		if at < 0 {
			break
		}
		// Once the light is faint beside the line that opened the story, the lens is laid on what is not told yet again:
		// the brightest of what is still the story's own goes on, and where nothing is, the story is over.
		again := light[at] < first*faded
		if len(out) > 0 {
			at = -1
			for i, o := range all {
				if light[i] > 0 && (at < 0 || light[i] > light[at]) && s.goesOn(o, opened, by.enough) {
					at = i
				}
			}
			if at < 0 {
				break
			}
			again = light[at] < first*faded
		}
		o, best := all[at], light[at]
		first = max(first, best)
		if len(out) == 0 {
			opened = s.gives(o)
		}
		// What else is known of somebody in it is told with it, if it is bright too.
		more, much := -1, 0.0
		for i, p := range all {
			if i == at || light[i] <= best*faded {
				continue
			}
			x := light[i]
			if _, ok := s.join(o, p, 0); ok && x > much {
				more, much = i, x
			}
		}
		if more >= 0 {
			o, _ = s.join(o, all[more], min(1, light[more]/best))
		}
		var known []bubbles.Telling
		if name := strings.ToLower(strings.Join(o.does.words, " ")); !met[name] {
			met[name] = true
			o, known = s.introduced(o, light[at]/first)
		}
		gone := []int{at, more}
		kept := all[:0:0]
		for i, p := range all {
			if !slices.Contains(gone, i) {
				kept = append(kept, p)
			}
		}
		all = kept
		line := Said{Line: lined(o.words), Again: again, Act: o.act, Asked: o.asked, Open: o.open}
		line.Parts = w.Parts(line.Line)
		line.Says, line.Near = s.near(o.words)
		for _, u := range strings.FieldsFunc(strings.Join(o.words, " "), func(r rune) bool { return r == ' ' || r == '-' }) {
			if u, ok := w.find(u); ok {
				s.t.said[uint32(u)] = true
				line.Places = append(line.Places, bubbles.Place(u))
			}
		}
		slices.SortStableFunc(o.in, func(a, b standing) int { return cmp.Compare(s.lines[b.line].light, s.lines[a.line].light) })
		lit := s.lines[o.in[0].line].line
		s.t.told = append(s.t.told, lit)
		if _, ok := s.t.does[lit]; !ok {
			s.t.does[lit] = w.doing(lit)
		}
		for _, x := range o.in {
			line.From = append(line.From, s.lines[x.line].Telling)
		}
		line.From = append(line.From, known...)
		told += len(o.words)
		out = append(out, line)
	}
	return out
}
