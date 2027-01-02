package core

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Part is what stands at a place of what happened.
type Part struct {
	At Place
	By Thing
}

// barely is how much counts that tellings share where a light falls on none of it.
const barely = 1e-3

// Parts is what belongs in one line about h: what one of its tellings told together, so that a line neither joins what no
// text did nor leaves a hole. What stands at each place is named as the web names it most surely.
func (w *Web) Parts(h Hap, light map[Word]float64) []Part {
	o := &w.Haps[h]
	best := w.telling(h, light)
	var out []Part
	for _, p := range slices.Sorted(maps.Keys(best.At)) {
		t, _ := surest(best.At[p], w.fuller)
		names := map[Thing]float32{}
		for u, x := range o.At[p] {
			if both, all := w.meet(map[Thing]float32{t: 1}, map[Thing]float32{u: 1}); u == t || both == all && all > 0 {
				names[u] = x
			}
		}
		name, _ := surest(names, w.fuller)
		out = append(out, Part{p, name})
	}
	return out
}

// telling is the one of h that memory understood well and that says most of what light falls on and the others tell as well.
func (w *Web) telling(h Hap, light map[Word]float64) (best *Happening) {
	o := &w.Haps[h]
	shared := map[Word]float64{}
	for _, told := range o.tellings {
		for _, u := range w.wordsOf(told) {
			shared[u] += float64(w.Says(u)) * (light[u] + barely)
		}
	}
	most := -1.0
	for _, told := range o.tellings {
		sum := 0.0
		for _, u := range w.wordsOf(told) {
			sum += shared[u]
		}
		if sum *= told.kept; sum > most {
			best, most = told, sum
		}
	}
	return best
}

// hearBack has memory say back each telling it took in, by itself and in its own order, and hold that against the words it
// heard. What it took apart wrongly comes back with neighbours that never stood together.
func (w *Web) hearBack() {
	for i := range w.Haps {
		for _, o := range w.Haps[i].tellings {
			if o.heard == nil {
				continue
			}
			beside := map[[2]Word]bool{}
			for k := range o.heard[1:] {
				beside[[2]Word{o.heard[k], o.heard[k+1]}] = true
			}
			var parts []Part
			for _, p := range slices.Sorted(maps.Keys(o.At)) {
				t, _ := surest(o.At[p], w.fuller)
				parts = append(parts, Part{p, t})
			}
			words := w.said(Hap(i), o, parts, 0)
			for k := range words[1:] {
				if beside[[2]Word{words[k], words[k+1]}] {
					o.kept += 1 / float64(max(len(words), len(o.heard))-1)
				}
			}
			o.heard = nil
		}
	}
}

// wordsOf is every word of what one line told, once.
func (w *Web) wordsOf(o *Happening) []Word {
	out := slices.Collect(maps.Keys(o.Act))
	for _, things := range o.At {
		for t := range things {
			out = append(out, w.Things[t]...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// fuller says a has more words than b.
func (w *Web) fuller(a, b Thing) bool {
	return len(w.Things[a]) > len(w.Things[b]) || len(w.Things[a]) == len(w.Things[b]) && a < b
}

// Say says what happened with these parts, in the order such an act is mostly told in. It reads the web and nothing else.
func (w *Web) Say(h Hap, parts []Part) string { return w.write(w.said(h, &w.Haps[h], parts, 0)) }

// said is the words of what happened. What an act leads on to is a part of it,
// "plans to sell the mill" and "says the mill closes".
func (w *Web) said(h Hap, o *Happening, parts []Part, deep int) []Word {
	words := w.inOrder(o, parts)
	to, _ := w.Find("to")
	for _, i := range w.leads[h] {
		t := w.Ties[i]
		if deep == 2 || t.By != to && t.By != that {
			continue
		}
		more := w.Parts(t.To, nil)
		if t.By == to {
			words = append(words, to)
			more = slices.DeleteFunc(more, func(p Part) bool { return p.At == Who })
		}
		words = append(words, w.said(t.To, &w.Haps[t.To], more, deep+1)...)
		break
	}
	return words
}

// inOrder is the words of an act and these parts.
func (w *Web) inOrder(o *Happening, parts []Part) []Word {
	act, _ := surest(o.Act, func(a, b Word) bool { return a < b })
	places, by := []Place{itself}, map[Place]Thing{}
	for _, p := range parts {
		places, by[p.At] = append(places, p.At), p.By
	}
	before := func(p, q Place) float32 {
		few := w.order[o.told(allActs)]
		a, b := [2]Place{p, q}, [2]Place{q, p}
		general := (few[a] + 1) / (few[a] + few[b] + 2)
		own := w.order[o.told(act)]
		return (own[a] + 4*general) / (own[a] + own[b] + 4)
	}
	// Who or what it was done to opens the line, and each next is the one most told before all that are left.
	var order []Place
	for len(places) > 0 {
		at, most := 0, float32(-1)
		for i, p := range places {
			x := float32(1)
			for _, q := range places {
				if q != p {
					x = min(x, before(p, q))
				}
			}
			if x > most {
				at, most = i, x
			}
		}
		order = append(order, places[at])
		places = slices.Delete(places, at, at+1)
	}
	var words []Word
	for _, p := range order {
		if p == itself {
			words = append(append(words, o.with[act]...), act)
			continue
		}
		t := by[p]
		if p > Beside {
			words = append(words, w.At(w.Places[p]))
		}
		words = append(append(words, o.led[t]...), w.Things[t]...)
	}
	return words
}

// surest is the key of m with the highest number, and of two alike the one that comes first.
func surest[K cmp.Ordered](m map[K]float32, first func(a, b K) bool) (best K, most float32) {
	most = -1
	for k, x := range m {
		if x > most || x == most && first(k, best) {
			best, most = k, x
		}
	}
	return best, most
}

// write puts words beside each other as they are mostly written.
func (w *Web) write(words []Word) string {
	var b strings.Builder
	for i, u := range words {
		word := w.Words[u]
		if len(w.spelled[u]) == 0 && w.asAct[u] {
			word = strings.ToLower(word)
		}
		if i > 0 {
			if !w.onto(words[i-1], u) {
				b.WriteByte(' ')
			}
		} else {
			r, n := utf8.DecodeRuneInString(word)
			word = string(unicode.ToUpper(r)) + word[n:]
		}
		b.WriteString(word)
	}
	b.WriteByte('.')
	return b.String()
}
