package lens

import (
	"context"
	"runtime"
	"slices"
	"strings"
	"sync"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

// Forms is how lines are built, learned from all of them and from none of a story: which parts an act is told
// with, in which order, and what a thing is hardly ever said without. It holds no line.
type Forms struct {
	// acts is how often each act is told in each form, and any how often an act of any kind is.
	acts map[string]map[string]float64
	any  map[string]float64
	// things is how often each thing is said, and with how often with a part of that kind.
	things map[string]float64
	with   map[string]map[string]float64
	// sum is how many acts were read, and of how many of each.
	sum float64
	of  map[string]float64
	// counts is how often each is told with an amount as what it is done to or how far.
	counts map[string]float64
	// helped is how often each is told with a word like "has" or "was" before it.
	helped map[string]float64
	// behind is how often a small word stands behind the act it hangs on, and how often before it.
	behind map[string][2]float64
	// whom is how often a thing is gone on about with "who", and with "which", see whom.
	whom map[string][2]float64
	// beside is how often an act of one ending stands beside one of the other in a line, "rose and fell".
	beside map[[2]string]float64
	// heads is what stands before the first line under it on many pages, see heads.
	heads map[string]bool
	// names is what each name is, see names.
	names map[string]called
	// cases is how plain sentences write words, for reading headlines.
	cases cases
	// ways is the words for a move of a number, see learnWay.
	ways map[string]*way
	// usual are the forms any act is mostly told in.
	usual []string
}

// usualForms is how many of the forms of all acts are tried on each.
const usualForms = 150

// here is where the act itself stands in a form.
const here = "*"

// LearnForms reads how every one of the lines is built, at most read of them, as far apart as they come.
// Once ctx ends it stops, and what it gives is of no use.
func (w *Web) LearnForms(ctx context.Context, read int, written func(bubbles.Telling) string) *Forms {
	f := &Forms{counts: map[string]float64{}, acts: map[string]map[string]float64{}, any: map[string]float64{}, things: map[string]float64{}, with: map[string]map[string]float64{}, of: map[string]float64{}, helped: map[string]float64{}, behind: map[string][2]float64{}, beside: map[[2]string]float64{}, ways: map[string]*way{}}
	// How lines open, and who is a who, is read off all of them, and how they are built off some: that takes longer.
	var texts, every []string
	var from []bubbles.Telling
	for i := range w.lines {
		if w.lines[i].worn {
			continue
		}
		every, from = append(every, written(w.lines[i].Telling)), append(from, w.lines[i].Telling)
		if i%max(1, len(w.lines)/read) == 0 {
			texts = append(texts, every[len(every)-1])
		}
	}
	f.heads, f.whom, f.cases, f.names = heads(every), whom(every), learnCases(every), names(every, from)
	for _, words := range f.hangAll(ctx, texts) {
		f.learn(words, 1)
	}
	// Few lines say from what to what a number went, so all of them are read, each once.
	moved := slices.DeleteFunc(every, func(line string) bool { return !fromTo(line) })
	slices.Sort(moved)
	for _, words := range f.hangAll(ctx, slices.Compact(moved)) {
		f.learnWay(words)
	}
	f.usual = most(f.any, usualForms)
	return f
}

// hangAll is how the words of each of texts hang on each other, as many at once as the machine has cores.
func (f *Forms) hangAll(ctx context.Context, texts []string) [][]grammar.Hung {
	hangs := make([][]grammar.Hung, len(texts))
	var all sync.WaitGroup
	at := make(chan int)
	for range runtime.NumCPU() {
		// No recover: hangSafely recovers from each line by itself.
		all.Go(func() {
			for i := range at {
				hangs[i] = hangSafely(f.read(texts[i]))
			}
		})
	}
	for i := range texts {
		if ctx.Err() != nil {
			break
		}
		at <- i
	}
	close(at)
	all.Wait()
	return hangs
}

// read is a line as the grammar should read it, without the heading before it and a headline as a sentence.
func (f *Forms) read(text string) string { return f.cases.plain(headless(text, f.heads)) }

// hangSafely hangs the words of one line. One the grammar falls over teaches nothing.
func hangSafely(text string) (words []grammar.Hung) {
	defer func() {
		if recover() != nil {
			words = nil
		}
	}()
	return grammar.Hang(text)
}

// learn takes one line in.
func (f *Forms) learn(words []grammar.Hung, counts float64) {
	l := hang(words)
	for k := range words {
		if on := words[k].On; on >= 0 && words[k].As == "conj" && words[k].Kind == "VERB" && words[on].Kind == "VERB" {
			f.beside[[2]string{l.ending(on), l.ending(k)}] += counts
		}
		if words[k].As == "parataxis" && !slices.ContainsFunc(l.kids[k], func(x int) bool { return core(words[x].As) }) {
			continue // in "fees fell, they said" what they said is the line around it
		}
		if as := words[k].As; words[k].On >= 0 && (as == "advmod" || as == "compound:prt") && words[words[k].On].Kind == "VERB" {
			by := f.behind[l.keys[k]]
			if k > words[k].On {
				by[0] += counts
			} else {
				by[1] += counts
			}
			f.behind[l.keys[k]] = by
		}
		if l.acts(k) {
			form := strings.Join(l.form(k), "|")
			if f.acts[l.keys[k]] == nil {
				f.acts[l.keys[k]] = map[string]float64{}
			}
			f.acts[l.keys[k]][form] += counts
			f.any[form] += counts
			f.sum += counts
			f.of[l.keys[k]] += counts
			if slices.ContainsFunc(l.kids[k], func(x int) bool { return l.amounts(x) }) {
				f.counts[l.keys[k]] += counts
			}
			if slices.ContainsFunc(l.kids[k], func(x int) bool { return strings.HasPrefix(words[x].As, "aux") }) {
				f.helped[l.keys[k]] += counts
			}
			continue
		}
		f.things[l.keys[k]] += counts
		for _, as := range slices.Compact(slices.Sorted(func(yield func(string) bool) {
			for _, x := range l.kids[k] {
				if !yield(l.slot(x)) {
					return
				}
			}
		})) {
			if f.with[l.keys[k]] == nil {
				f.with[l.keys[k]] = map[string]float64{}
			}
			f.with[l.keys[k]][as] += counts
		}
	}
}

// hang is a line by itself.
func hang(words []grammar.Hung) hung {
	l := hung{words: words, kids: kidsOf(words)}
	for _, x := range words {
		l.keys = append(l.keys, strings.ToLower(x.Text))
	}
	return l
}

// acts says the word at k is an act somebody does, or what something is said to be.
func (l *hung) acts(k int) bool {
	if l.words[k].Kind == "VERB" && l.words[k].As == "xcomp" {
		return true // whoever does the act before it does it, "plans to appeal"
	}
	says := false
	for _, x := range l.kids[k] {
		says = says || strings.HasPrefix(l.words[x].As, "nsubj")
	}
	return says && (l.words[k].Kind == "VERB" || slices.ContainsFunc(l.kids[k], func(x int) bool { return l.words[x].As == "cop" }))
}

// form is the parts the act at k is told with, in their order, itself among them.
func (l *hung) form(k int) []string {
	var out []string
	put := false
	for _, x := range l.kids[k] {
		if x > k && !put {
			out, put = append(out, here), true
		}
		if part(l.words[x].As) {
			out = append(out, l.slot(x))
		}
	}
	if !put {
		out = append(out, here)
	}
	return out
}

// part says a word of that role is one of those an act is told with, and not one that could be a line of its own.
func part(as string) bool {
	return core(as) || strings.HasPrefix(as, "nsubj") || strings.HasPrefix(as, "obl") || as == "compound:prt" || as == "aux:pass" || as == "cop" || as == "expl" || as == "csubj"
}

// chance is how often act is told in form, by its own lines and, where it has few, by those of all acts.
func (f *Forms) chance(act, form string) float64 {
	return (f.acts[act][form] + 4*f.any[form]/max(f.sum, 1)) / (f.of[act] + 4)
}

// asks is how often act is told with that part, in any form.
func (f *Forms) asks(act, as string) float64 {
	all := 0.0
	for form, x := range f.acts[act] {
		if slots := strings.Split(form, "|"); slices.ContainsFunc(slots, func(slot string) bool { return fill(slot, slices.Contains(slots, "aux:pass")) == as }) {
			all += x
		}
	}
	return all / (f.of[act] + 1)
}

// passive is how often act is told by whom it was done to.
func (f *Forms) passive(act string) float64 {
	all := 0.0
	for form, x := range f.acts[act] {
		if strings.Contains(form, "aux:pass") {
			all += x
		}
	}
	return all / (f.of[act] + 1)
}

// takes is how often act is told with what it is done to, or what it leads to.
func (f *Forms) takes(act string) float64 {
	all := 0.0
	for form, x := range f.acts[act] {
		if slices.ContainsFunc(strings.Split(form, "|"), core) {
			all += x
		}
	}
	return all / (f.of[act] + 1)
}

// needs is how often a thing is said with a part of that kind, where it is known well enough.
func (f *Forms) needs(thing, slot string) float64 {
	return f.with[thing][slot] / (f.things[thing] + 2)
}

// ends says word is one that stands behind an act and belongs to it, "put away", and not one like "just" that is said before it.
func (f *Forms) ends(word string) bool {
	by := f.behind[word]
	return by[0] >= 2 && by[0] > 3*by[1]
}

// misread says the grammar took an act of l for a thing, "the budget omits taxes" for taxes of some kind. One that stands
// behind the act it hangs on, "Vaultco pauses withdrawals after odd moves", is the thing it was taken for.
func (f *Forms) misread(l *hung) bool {
	return slices.ContainsFunc(l.words, func(x grammar.Hung) bool {
		key := strings.ToLower(x.Text)
		if x.Kind == "VERB" || x.Kind == "AUX" || !strings.HasSuffix(key, "s") || f.of[key] <= 3 || f.of[key] <= f.things[key] {
			return false
		}
		for at := x.On; at >= 0; at = l.words[at].On {
			if l.words[at].Kind == "VERB" && slices.ContainsFunc(l.kids[at], func(y int) bool { return strings.HasPrefix(l.words[y].As, "nsubj") }) {
				return !slices.ContainsFunc(l.words[at:], func(y grammar.Hung) bool { return y == x })
			}
		}
		return true
	})
}

// amounts says the word at k is an amount that is what an act is about: "rose 5 %", "hit $2 million".
func (l *hung) amounts(k int) bool {
	if as := l.words[k].As; as != "obj" && !strings.HasPrefix(as, "obl") || monthly(l.keys[k]) || l.keys[k] == "days" {
		return false
	}
	if by := l.slot(k); by == "obl in" || by == "obl on" || by == "obl at" || by == "obl during" || by == "obl over" {
		return false
	}
	return digit(strings.TrimLeft(l.keys[k], "$")) || (l.keys[k] == "%" || l.keys[k] == "$" || l.keys[k] == "million" || l.keys[k] == "billion") && slices.ContainsFunc(l.kids[k], func(x int) bool { return digit(l.keys[x]) })
}

// Counts is the share of the tellings of an act that say how much.
func (f *Forms) Counts(act string) float64 { return f.counts[act] / max(f.of[act], 4) }

// moves says the noun is a move: the same word as an act says how much, as "increase" and "drop" do.
func (f *Forms) moves(noun string) bool { return f.of[noun] >= 3 && f.Counts(noun) >= .2 }
