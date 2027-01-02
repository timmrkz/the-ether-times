package core

import (
	"math"
	"slices"
)

// allWays stands for every way of telling an act.
var allWays = [2]Word{allActs, allActs}

// bare and doer are what a way of telling starts with where no small word stands before the act, and where it is the word
// that did it.
const (
	bare Word = 1<<31 + 16 + iota
	doer
)

// ways are how a happening is told: its act with the small word before it, be it "was" or the "to" that leads to it, and
// the first word of who did it.
func (w *Web) ways(o *Happening) [][2]Word {
	act, _ := surest(o.Act, func(a, b Word) bool { return a < b })
	out := [][2]Word{{o.behind, act}}
	who := Word(allActs)
	if len(o.At[Who]) > 0 {
		t, _ := surest(o.At[Who], func(a, b Thing) bool { return a < b })
		who = w.Things[t][0]
	}
	return append(out, [2]Word{doer, who})
}

// Whole is how surely what happened stands as a line of its own, from 0 to 1. "The mill closed" does, and "the man
// closing the mill" and "which closed the mill" do not. Nobody said so: most lines with "closed" are about that, and hardly
// one with "closing" or with "which" is.
func (w *Web) Whole(h Hap) float32 {
	o := &w.Haps[h]
	all := w.alone[allWays]
	usual := (all[0] + 1) / (all[1] + 2)
	odds := func(x float32) float64 { return math.Log(float64(x / (1 - x))) }
	sum := odds(usual)
	for _, key := range w.ways(o) {
		n := w.alone[key]
		sum += odds((n[0]+2*usual)/(n[1]+2)) - odds(usual)
	}
	x := float32(1 / (1 + math.Exp(-sum)))
	x = (o.Alone + 2*x) / (o.N + 2)
	// Nobody who did it, or it was done to, leaves a hole where such an act is nearly always told with somebody: "was approved on Tuesday".
	if len(o.At[Who]) == 0 {
		x *= 1 - w.needs(h, Who)
	}
	if o.done && len(o.At[What]) == 0 {
		x *= 1 - w.needs(h, What)
	}
	// Nothing but who did it leaves a hole where such an act is nearly always told with more: "the council said".
	if len(o.At) == min(1, len(o.At[Who])) && !w.leadsOn(h) {
		x *= 1 - w.needs(h, more)
	}
	return x
}

// leadsOn says h goes on in another happening that is a part of it, "plans to" and "says".
func (w *Web) leadsOn(h Hap) bool {
	to, _ := w.Find("to")
	return slices.ContainsFunc(w.leads[h], func(i int) bool { return w.Ties[i].By == to || w.Ties[i].By == that })
}

// needs is how sure it is that what happened is told with something at p, by how its act was told so far, and how others
// were.
func (w *Web) needs(h Hap, p Place) float32 {
	o := &w.Haps[h]
	act, _ := surest(o.Act, func(a, b Word) bool { return a < b })
	act, all := o.told(act), o.told(allActs)
	others := w.had[all][p] / max(w.acts[all], 1)
	return (w.had[act][p] + others) / (w.acts[act] + 1)
}
