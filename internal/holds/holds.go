// Package holds says how much memory a value holds, by walking everything it leads to. Go can say that of
// the whole app alone, in which one part is lost among the others.
package holds

import (
	"cmp"
	"math/bits"
	"reflect"
	"slices"
)

// Of is how many bytes the values hold together. What two of them share, or two parts of one,
// counts once. Of a map, whose insides Go keeps to itself, it is worked out from how many it holds.
// Channels, functions and what hangs on them are left out. Nothing in the values may change meanwhile.
func Of(values ...any) int64 {
	w := walk{seen: map[uintptr]bool{}, bare: map[reflect.Type]bool{}}
	for _, v := range values {
		w.into(reflect.ValueOf(v))
	}
	slices.SortFunc(w.spans, func(a, b span) int { return cmp.Compare(a.from, b.from) })
	var all int64
	var to uintptr
	for _, s := range w.spans {
		if from := max(s.from, to); s.to > from {
			all += int64(s.to - from)
			to = s.to
		}
	}
	return all + w.maps
}

// span is a stretch of memory, its end not in it.
type span struct{ from, to uintptr }

type walk struct {
	spans []span
	maps  int64
	// seen are the pointers and maps followed so far, and bare the types that lead nowhere or not.
	seen map[uintptr]bool
	bare map[reflect.Type]bool
}

// into follows what v leads to. The memory v itself stands in is counted by whoever leads to it.
func (w *walk) into(v reflect.Value) {
	if !v.IsValid() || w.leadsNowhere(v.Type()) {
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() || w.seen[v.Pointer()] {
			return
		}
		w.seen[v.Pointer()] = true
		w.holds(v.Pointer(), v.Type().Elem().Size())
		w.into(v.Elem())
	case reflect.Interface:
		w.into(v.Elem())
	case reflect.String:
		if s := v.String(); s != "" {
			w.holds(v.Pointer(), uintptr(len(s)))
		}
	case reflect.Slice:
		if v.Cap() == 0 {
			return
		}
		w.holds(v.Pointer(), uintptr(v.Cap())*v.Type().Elem().Size())
		w.each(v)
	case reflect.Array:
		w.each(v)
	case reflect.Struct:
		for i := range v.NumField() {
			w.into(v.Field(i))
		}
	case reflect.Map:
		if v.IsNil() || w.seen[v.Pointer()] {
			return
		}
		w.seen[v.Pointer()] = true
		w.maps += mapOf(v.Len(), v.Type().Key().Size()+v.Type().Elem().Size())
		for at := v.MapRange(); at.Next(); {
			w.into(at.Key())
			w.into(at.Value())
		}
	}
}

func (w *walk) each(v reflect.Value) {
	if w.leadsNowhere(v.Type().Elem()) {
		return
	}
	for i := range v.Len() {
		w.into(v.Index(i))
	}
}

func (w *walk) holds(from, n uintptr) {
	if n > 0 {
		w.spans = append(w.spans, span{from, from + n})
	}
}

// mapOf is about what a map of n takes: a byte beside each of its places, of which one in eight at
// least is free, and which double as they run out.
func mapOf(n int, each uintptr) int64 {
	if n == 0 {
		return 0
	}
	places := int64(8)
	if n > 8 {
		places = 1 << bits.Len64(uint64(n)*8/7)
	}
	return places * (int64(each) + 1)
}

// leadsNowhere says a value of t holds nothing outside itself, so a million of them need no look each.
func (w *walk) leadsNowhere(t reflect.Type) bool {
	if is, ok := w.bare[t]; ok {
		return is
	}
	is := true
	switch t.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.String, reflect.Slice, reflect.Map:
		is = false
	case reflect.Array:
		is = w.leadsNowhere(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			is = is && w.leadsNowhere(t.Field(i).Type)
		}
	}
	w.bare[t] = is
	return is
}
