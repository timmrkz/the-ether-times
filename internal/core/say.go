package core

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Say says what happened in the places asked for, in the order such an act is mostly told in. It reads the web and
// nothing else.
func (w *Web) Say(h Hap, places []Place) string { return w.write(w.said(h, places, 0)) }

// said is the words of what happened. What an act leads on to is a part of it,
// "plans to sell the mill" and "says the mill closes".
func (w *Web) said(h Hap, places []Place, deep int) []Word {
	o := &w.Haps[h]
	act, _ := surest(o.Act, func(a, b Word) bool { return a < b })
	places = slices.DeleteFunc(slices.Clone(places), func(p Place) bool { return len(o.At[p]) == 0 })
	slices.Sort(places)
	places = append(slices.Compact(places), itself)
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
		t, _ := surest(o.At[p], func(a, b Thing) bool {
			return len(w.Things[a]) > len(w.Things[b]) || len(w.Things[a]) == len(w.Things[b]) && a < b
		})
		if p > Beside {
			words = append(words, w.At(w.Places[p]))
		}
		words = append(append(words, o.led[t]...), w.Things[t]...)
	}
	to, _ := w.Find("to")
	for _, i := range w.leads[h] {
		t := w.Ties[i]
		if deep == 2 || t.By != to && t.By != that {
			continue
		}
		all := slices.Collect(maps.Keys(w.Haps[t.To].At))
		if t.By == to {
			words = append(words, to)
			all = slices.DeleteFunc(all, func(p Place) bool { return p == Who })
		}
		words = append(words, w.said(t.To, all, deep+1)...)
		break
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
