package core

import (
	"maps"
	"slices"
	"strings"

	"ethertimes/internal/grammar"
)

const (
	// settles is how rare what two tellings share has to be, added up, for them to tell one happening.
	settles = 14
	// says is how rare a word is that one happening is found by.
	says = 8
	// own is how often what a small word leads to is the thing's before it, for the two to be one thing: "the price of
	// gold". What follows others belongs to the act, "sold to".
	own = .7
	// asLike is how much more like a thing further back has to be. With less of it the nearest is missed where the teacher
	// takes that one, and with more the second of two sums goes to the wrong one.
	asLike = .2
	// onward is how sure two happenings belong to one story that were told one after the other once.
	onward = .5
)

// No word leads from one happening to another where it is only told next, and where it is what somebody says, thinks or
// does: "the mayor says the mill closes".
const (
	next Word = 1<<31 + iota
	that
)

// Pour takes texts in. Their words settle as nodes, and each act they tell becomes a happening, or makes one surer that
// is there already.
func (w *Web) Pour(texts ...Text) {
	type line struct {
		said   string
		opens  bool // a text
		words  []string
		labels []label
		sure   []float64
	}
	var all []line
	for _, t := range texts {
		for i, said := range t {
			all = append(all, line{said: said, opens: i == 0})
		}
	}
	each(len(all), func(i int) {
		l := &all[i]
		if l.words = grammar.Words(l.said); len(l.words) >= 3 && len(l.words) <= longest {
			l.labels, l.sure = w.reader.read(l.words, short(l.said))
		}
	})
	var before []Hap
	for _, l := range all {
		if l.opens {
			before = nil
		}
		if l.labels == nil {
			continue
		}
		at := make([]Word, len(l.words))
		for k, word := range l.words {
			at[k] = w.At(word)
		}
		said := w.told(at, l.labels, l.sure)
		if strings.HasSuffix(strings.TrimSpace(l.said), "?") {
			for i := range said {
				said[i].asked = true
			}
		}
		if now := w.join(said); len(now) > 0 {
			if len(before) > 0 && before[0] != now[0] {
				w.tie(Tie{before[0], now[0], next, onward})
			}
			before = now
		}
	}
}

// told is a happening as one line tells it, and how it is tied to the one before.
type told struct {
	Happening
	// order is its places as they were told, the act among them.
	order []Place
	by    Word
	tied  int  // which of the line it is tied to, -1 for none
	main  bool // the line is about it
	on    bool // it goes on in another one
	asked bool // the line asks, so it is about it and doesn't tell it
	sure  float32
}

// part is a run of words of a line that is one thing, or an act.
type part struct {
	words []Word
	what  label
	sure  float32
	link  Word // the small word that leads to it
	linked,
	marked bool // a mark stands before it, mark
	mark   Word
	again  bool // the small word says one more of what stood before, and beside is which part that is, or -1
	beside int
	led    []Word // "the"
	before []Word // what an act is told with
}

// parts are the things and acts of a line.
func (w *Web) parts(at []Word, labels []label, sure []float64) []part {
	var out []part
	var p part
	clear := func() { p = part{} }
	for k := 0; k < len(at); k++ {
		switch l := labels[k]; l {
		case act, actDone, act2:
			p.words, p.what, p.sure = []Word{at[k]}, l, float32(sure[k])
			out = append(out, p)
			clear()
		case link, also:
			p.link, p.linked, p.again, p.led = at[k], true, l == also, nil
		case the:
			p.led = append(p.led, at[k])
		case helper, rest:
			p.before = append(p.before, at[k])
		case mark:
			marked := !w.fused(at[k])
			clear()
			p.marked, p.mark = marked, at[k]
		default:
			from := k
			for k++; k < len(at) && w.runsOn(at, labels, k); k++ {
			}
			p.words, p.what = slices.Clone(at[from:k]), kind(l)
			for x := from; x < k; x++ {
				p.sure = max(p.sure, float32(sure[x]))
			}
			k--
			p.beside = -1
			if p.again {
				p.beside = w.beside(out, p.words)
				if p.beside >= 0 && out[p.beside].what != who2Head && leadsOn(labels[k+1:]) {
					p.beside = -1
				}
				p.linked = p.beside < 0 // it goes with what comes
			}
			if n := len(out) - 1; n >= 0 && p.beside == n {
				out[n].words = append(append(append(out[n].words, p.link), p.led...), p.words...) // "gold and silver"
				for ; n > 0 && out[n].marked && !out[n].linked && out[n].what == thingHead && !isAct(out[n-1].what); n-- {
					out[n-1].words = append(append(append(out[n-1].words, out[n].mark), out[n].led...), out[n].words...) // "tin, gold and silver"
					out = out[:n]
				}
			} else if n >= 0 && p.linked && !isAct(out[n].what) && (w.fused(p.link) || w.reader.owns(w.Words[p.link], slices.ContainsFunc(out, func(p part) bool { return isAct(p.what) }))) {
				// "The price of gold" is one thing, and so is "Ada's mill".
				out[n].words = append(append(append(out[n].words, p.link), p.led...), p.words...)
			} else {
				out = append(out, p)
			}
			clear()
		}
	}
	return out
}

// runsOn says the word at k still belongs to the thing the one before it is of: a word of the same thing that is not done
// yet, and what is written onto it.
func (w *Web) runsOn(at []Word, labels []label, k int) bool {
	if labels[k] == mark && k < len(at)-1 && w.shortens(at[k]) || labels[k-1] == mark && w.shortens(at[k-1]) && labels[k] != link && labels[k] != also && !isAct(labels[k]) {
		return labels[k] == mark || kind(labels[k]) != rest
	}
	if labels[k] == mark && !w.fused(at[k]) {
		return false
	}
	if w.onto(at[k-1], at[k]) || w.fused(at[k-1]) {
		return true
	}
	if labels[k] == mark || isAct(labels[k]) || labels[k] == link || labels[k] == also || labels[k] == helper || labels[k] == the {
		return false
	}
	return kind(labels[k]) == kind(labels[k-1]) && (labels[k-1] != kind(labels[k-1]) || labels[k] != kind(labels[k]))
}

// leadsOn says what stands before labels does another act of the line: "silver mined in Spain".
func leadsOn(labels []label) bool {
	i := slices.IndexFunc(labels, func(l label) bool { return l != helper && l != rest })
	return i >= 0 && labels[i] == act2
}

// beside is which of parts the thing of words is one more of, or -1: of the things since the last act, by how far back such
// a one mostly stands and by how like it is.
func (w *Web) beside(parts []part, words []Word) int {
	at, best := -1, 0.0
	for i, p := range slices.Backward(parts) {
		if isAct(p.what) {
			break
		}
		x := float64(w.reader.like(words, p.words))/asLike + w.reader.back[min(len(parts)-1-i, len(w.reader.back)-1)]
		if at < 0 || x > best {
			at, best = i, x
		}
	}
	return at
}

func isAct(l label) bool { return l == act || l == actDone || l == act2 }

// kind is a label without where in its thing the word stands.
func kind(l label) label {
	switch l {
	case whoPart:
		return whoHead
	case whatPart:
		return whatHead
	case who2Part:
		return who2Head
	case what2Part:
		return what2Head
	case thingPart:
		return thingHead
	}
	return l
}

// told is what a line says happened.
func (w *Web) told(at []Word, labels []label, sure []float64) []told {
	parts := w.parts(at, labels, sure)
	var acts []int
	main := -1
	for i, p := range parts {
		if isAct(p.what) {
			if p.what != act2 {
				main = len(acts)
			}
			acts = append(acts, i)
		}
	}
	if len(acts) == 0 {
		return nil
	}
	out := make([]told, len(acts))
	for n, i := range acts {
		p := parts[i]
		out[n] = told{Happening: Happening{
			Act: map[Word]float32{p.words[0]: p.sure}, At: map[Place]map[Thing]float32{}, N: 1, done: p.what == actDone,
			with: map[Word][]Word{p.words[0]: p.before}, led: map[Thing][]Word{},
		}, tied: -1, sure: p.sure}
		switch {
		case len(p.before) > 0:
			out[n].behind = p.before[0]
		case p.linked:
			out[n].behind = p.link
		default:
			out[n].behind = bare
		}
	}
	nearest := func(i int) int {
		n := 0
		for k, a := range acts {
			if a < i {
				n = k
			}
		}
		if acts[n] > i && main >= 0 {
			n = main
		}
		return n
	}
	type stands struct {
		part  int
		place Place
	}
	order := make([][]stands, len(acts))
	// telling is which telling of each act what comes now belongs to. An act is told once more for one more of what stood
	// before: "sends gold to Rome and silver to Troy".
	telling := make([]int, len(acts))
	for n := range telling {
		telling[n] = n
	}
	put := func(n, i int, place Place, much float32) {
		p := parts[i]
		n, its := telling[n], acts[n]
		t := w.bubble(p.words)
		o := &out[n]
		if (place == Who || place == What) && o.At[place] != nil {
			if i > its || p.linked {
				return // what stands nearest to the act is it, but nothing a small word leads to
			}
			o.At[place] = nil
			order[n] = slices.DeleteFunc(order[n], func(s stands) bool { return s.place == place })
		}
		if o.At[place] == nil {
			o.At[place] = map[Thing]float32{}
		}
		o.At[place][t] = max(o.At[place][t], p.sure*much)
		o.led[t] = p.led
		order[n] = append(order[n], stands{i, place})
	}
	oncemore := func(i int) {
		p := parts[i]
		for n, now := range telling {
			k := slices.IndexFunc(order[now], func(s stands) bool { return s.part == p.beside })
			if k < 0 {
				continue
			}
			place := order[now][k].place
			once := out[n]
			once.At, once.led, once.tied, once.by, once.main = map[Place]map[Thing]float32{}, map[Thing][]Word{}, n, p.link, n == main
			var before []stands
			for _, s := range order[now] {
				if s.place == Who && place != Who || s.part < p.beside {
					before = append(before, s)
					once.At[s.place] = maps.Clone(out[now].At[s.place])
					maps.Copy(once.led, out[now].led)
				}
			}
			out, order = append(out, once), append(order, before)
			telling[n] = len(out) - 1
			put(n, i, place, 1)
			return
		}
	}
	// What leads on to an act and is nobody's yet does that act: "as the streak grows".
	for i := 1; i < len(parts); i++ {
		p := &parts[i-1]
		if parts[i].what == act2 && !parts[i].linked && !parts[i].marked && p.linked && p.what == thingHead && i >= 2 {
			p.what, parts[i].link, parts[i].linked = who2Head, p.link, true
		}
	}
	for i, p := range parts {
		if p.beside >= 0 && !isAct(p.what) {
			oncemore(i)
			continue
		}
		switch p.what {
		case whoHead, whatHead:
			if main < 0 {
				continue
			}
			place := What
			if p.what == whoHead {
				place = Who
			}
			if p.linked && i > acts[main] {
				put(nearest(i), i, w.Place(w.Words[p.link]), 1)
				continue
			}
			put(main, i, place, 1)
		case who2Head:
			if k := slices.IndexFunc(acts, func(a int) bool { return a > i }); k >= 0 {
				put(k, i, Who, 1)
			}
		case what2Head:
			n := nearest(i)
			if p.linked {
				put(n, i, w.Place(w.Words[p.link]), 1)
			} else {
				put(n, i, What, 1)
			}
		case thingHead:
			switch n := nearest(i); {
			case p.linked:
				put(n, i, w.Place(w.Words[p.link]), 1)
			case i > 0 && i-1 == acts[n]:
				put(n, i, Beside, .5)
			}
		}
	}
	if main >= 0 {
		out[main].main = true
	}
	for n, i := range acts {
		p := parts[i]
		order[n] = append(order[n], stands{i, itself})
		slices.SortStableFunc(order[n], func(a, b stands) int { return a.part - b.part })
		for _, s := range order[n] {
			out[n].order = append(out[n].order, s.place)
		}
		// What an act before this one is done to, right before this one, does this: "diluted value rose".
		if k := i - 1; k >= 0 && !p.linked && !p.marked && !out[n].done && out[n].At[Who] == nil && (parts[k].what == what2Head || parts[k].what == whatHead) {
			t := w.bubble(parts[k].words)
			out[n].At[Who], out[n].led[t] = map[Thing]float32{t: parts[k].sure}, parts[k].led
			out[n].order = slices.Insert(out[n].order, 0, Who)
		}
		if n == main {
			continue
		}
		to := main
		if n > 0 && acts[n-1] > acts[max(main, 0)] {
			to = n - 1
		}
		if to < 0 || to == n {
			continue
		}
		if k := i - 1; !p.linked && k >= 0 && parts[k].what == who2Head && parts[k].linked {
			p.link, p.linked = parts[k].link, true
		}
		switch {
		case p.linked:
			out[n].tied, out[n].by = to, p.link
			out[to].on = out[to].on || w.Words[p.link] == "to"
		case !p.marked && p.what == act2 && acts[to] < i && len(out[to].At[What]) == 0:
			out[n].tied, out[n].by, out[to].on = to, that, true
		}
		// Whoever did the one before does this too, where nobody else is named, but less surely.
		if out[n].At[Who] == nil && !out[n].done && !out[to].done {
			for t, x := range out[to].At[Who] {
				out[n].At[Who] = map[Thing]float32{t: x * .5}
				out[n].led[t] = out[to].led[t]
			}
		}
	}
	for n := len(acts); n < len(out); n++ {
		o, first := &out[n], &out[out[n].tied]
		if _, ok := o.At[Who]; !ok && first.At[Who] != nil {
			o.At[Who] = maps.Clone(first.At[Who])
			maps.Copy(o.led, first.led)
		}
		at := slices.IndexFunc(order[n], func(s stands) bool { return s.part > acts[o.tied] })
		if at < 0 {
			at = len(order[n])
		}
		for _, s := range slices.Insert(order[n], at, stands{acts[o.tied], itself}) {
			o.order = append(o.order, s.place)
		}
	}
	return out
}

// join takes what a line told into the memory, and says which happenings that is, what the line is about first.
func (w *Web) join(all []told) []Hap {
	at := make([]Hap, len(all))
	for i, o := range all {
		w.learn(o)
		h, ok := w.same(&o.Happening)
		if !ok {
			h = Hap(len(w.Haps))
			w.Haps = append(w.Haps, Happening{Act: map[Word]float32{}, At: map[Place]map[Thing]float32{}, with: map[Word][]Word{}, led: map[Thing][]Word{}, done: o.done, behind: o.behind})
		}
		w.grow(h, &o.Happening)
		if o.main && !o.asked {
			w.Haps[h].Alone++
			w.Haps[h].behind = o.behind
		}
		at[i] = h
	}
	for i, o := range all {
		if o.tied >= 0 && at[i] != at[o.tied] {
			w.tie(Tie{at[o.tied], at[i], o.by, o.sure})
		}
	}
	if i := slices.IndexFunc(all, func(o told) bool { return o.main }); i > 0 {
		at[0], at[i] = at[i], at[0]
	}
	return at
}

// tie makes two happenings hang together, more surely each time it is told.
func (w *Web) tie(t Tie) {
	for _, i := range w.leads[t.From] {
		if had := &w.Ties[i]; had.To == t.To && had.By == t.By {
			had.Sure = either(had.Sure, t.Sure)
			return
		}
	}
	w.leads[t.From] = append(w.leads[t.From], len(w.Ties))
	w.Ties = append(w.Ties, t)
}

// either is how sure something is that two tell, each as surely.
func either(a, b float32) float32 { return 1 - (1-a)*(1-b) }

// grow adds a telling to what happened.
func (w *Web) grow(h Hap, o *Happening) {
	had := &w.Haps[h]
	had.N++
	for u, x := range o.Act {
		had.Act[u] = either(had.Act[u], x)
		if _, ok := had.with[u]; !ok {
			had.with[u] = o.with[u]
		}
		w.find(u, h)
	}
	for p, things := range o.At {
		if had.At[p] == nil {
			had.At[p] = map[Thing]float32{}
		}
		for t, x := range things {
			had.At[p][t] = either(had.At[p][t], x)
			if _, ok := had.led[t]; !ok {
				had.led[t] = o.led[t]
			}
			for _, u := range w.Things[t] {
				w.find(u, h)
			}
		}
	}
}

func (w *Web) find(u Word, h Hap) {
	if l := w.by[u]; w.Says(u) >= says && (len(l) == 0 || l[len(l)-1] != h) && !slices.Contains(l, h) {
		w.by[u] = append(l, h)
	}
}

// same is the happening o tells again, if it does: rare words meet at the same places of both, and
// neither names another for who or what.
func (w *Web) same(o *Happening) (Hap, bool) {
	share := map[Hap]bool{}
	for _, things := range o.At {
		for t := range things {
			for _, u := range w.Things[t] {
				for _, h := range w.by[u] {
					share[h] = true
				}
			}
		}
	}
	at := slices.Sorted(maps.Keys(o.At)) // what is added up in any order differs in its last digits
	best, most := Hap(0), float32(settles)
	for h := range share {
		had := &w.Haps[h]
		if had.done != o.done && len(o.At[Who]) > 0 {
			continue
		}
		x, did, acts := float32(0), float32(0), false // did is what is shared beside who it was
		for u := range o.Act {
			if had.Act[u] > 0 {
				x += w.Says(u)
				did += w.Says(u)
				acts = true
			}
		}
		good := true
		for _, p := range at {
			y, all := w.meet(o.At[p], had.At[p])
			x += y
			if p != Who {
				did += y
			}
			switch {
			case y >= all*.4 || len(had.At[p]) == 0:
			case p == Who || p == What:
				good = false
			default:
				x -= all / 2 // another day, another sum
			}
		}
		if did < settles/2 {
			good = false // whoever said this said much else
		}
		if !acts && (len(had.At[What]) == 0 || len(o.At[What]) == 0) {
			good = false // another act of the same one
		}
		if good && (x > most || x == most && h < best) {
			best, most = h, x
		}
	}
	return best, most > settles
}

// meet is how rare the words are that both have, added up, and how rare those of the shorter are.
func (w *Web) meet(a, b map[Thing]float32) (both, all float32) {
	words := func(m map[Thing]float32) map[Word]bool {
		out := map[Word]bool{}
		for t := range m {
			for _, u := range w.Things[t] {
				out[u] = true
			}
		}
		return out
	}
	x, y := words(a), words(b)
	if len(y) < len(x) {
		x, y = y, x
	}
	var of []Word
	for u := range x {
		of = append(of, u)
	}
	slices.Sort(of) // what is added up in any order differs in its last digits
	for _, u := range of {
		r := w.Says(u)
		all += r
		if y[u] {
			both += r
		}
	}
	return both, all
}

// allActs is the act that stands for all acts.
const allActs = Word(1<<32 - 1)

// told is how an act is told: one done to somebody is told another way than one somebody does, "the crew was rescued", so
// each is counted for itself.
func (o *Happening) told(act Word) Word {
	if o.done {
		return act ^ 1<<30
	}
	return act
}

// learn takes in how an act is told: with which places, and in which order.
func (w *Web) learn(o told) {
	var acts []Word
	for u := range o.Act {
		acts = append(acts, u)
	}
	for _, u := range acts {
		w.asAct[u] = true
	}
	for _, key := range append(w.ways(&o.Happening), allWays) {
		n := w.alone[key]
		n[1]++
		if o.main && !o.asked {
			n[0]++
		}
		w.alone[key] = n
	}
	for _, u := range append(acts, allActs) {
		u = o.told(u)
		w.acts[u]++
		if w.had[u] == nil {
			w.had[u], w.order[u], w.Usual[u] = map[Place]float32{}, map[[2]Place]float32{}, map[Place]float32{}
		}
		for i, p := range o.order {
			if !slices.Contains(o.order[:i], p) {
				w.had[u][p]++
			}
			for _, q := range o.order[i+1:] {
				w.order[u][[2]Place{p, q}]++
			}
		}
		if o.on || slices.ContainsFunc(o.order, func(p Place) bool { return p != Who && p != itself }) {
			w.had[u][more]++
		}
		for p, x := range w.had[u] {
			if p < itself {
				w.Usual[u][p] = x / w.acts[u]
			}
		}
	}
}
