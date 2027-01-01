// Package bubbles is a web of words that whole sentences are poured into. Every word is
// there once, a node of its own, however many sentences tell it, and nothing of a sentence is cut or
// left out: a Telling is all its words in their order, the marks between them too. So a
// telling is what connects its words, and each word leads to everything told with it.
//
// It knows nothing of news, of grammar or of what a word means. It keeps no sentence as text,
// but its words in their order are the sentence, so they are forgotten with it: a telling
// says which text it is of, and whoever holds the texts holds the sentence as it was written. It lives
// in memory alone and is made again from the texts, so nothing in it can be out of date, and
// what is forgotten there is forgotten here.
// See docs/decisions/2027-01-01-one-memory-of-words.md.
package bubbles

import (
	"iter"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Word is a word's number in its Space.
type Word uint32

// A Place is a word where it stands in a telling, and whether it starts with a large letter
// there: "Optimism" and "optimism" are one word, told in two ways.
type Place uint32

const large Place = 1 << 31

// Word is the word at p.
func (p Place) Word() Word { return Word(p &^ large) }

// Large says it starts with a large letter there.
func (p Place) Large() bool { return p&large != 0 }

// Text is one text, a post or a page, as its lines, a sentence or a heading each, and each line
// as its words.
type Text struct {
	// Of is what the text is known by, one of a kind, and Day when it came out, zero for not known.
	Of    string
	Day   time.Time
	Lines [][]string
}

// Telling is one line of a text, whole.
type Telling struct {
	Of   string
	Day  time.Time
	Line int
	// Places is its words in order, for reading alone.
	Places []Place
}

// Space is the web. Its zero value is empty and ready to use, and it is safe from several
// goroutines at once.
type Space struct {
	mu    sync.RWMutex
	known map[string]Word
	words []word
	// texts is where each text stands in all, and free the places there of those
	// forgotten, for the next to take.
	texts map[string]uint32
	all   []text
	free  []uint32
}

type word struct {
	spelled string
	in      []at
}

// at is the line of a text a word stands in. There is one for every word of every line, so it is two
// numbers and no pointer.
type at struct{ text, line uint32 }

type text struct {
	of     string
	day    time.Time
	places []Place
	// ends is where each line ends in places.
	ends []uint32
}

func (t *text) line(i int) []Place {
	from := uint32(0)
	if i > 0 {
		from = t.ends[i-1]
	}
	return t.places[from:t.ends[i]:t.ends[i]]
}

// Pour puts every line of t in. A text known by the same name makes room for it.
func (s *Space) Pour(t Text) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forget([]string{t.Of})
	if s.known == nil {
		s.known, s.texts = map[string]Word{}, map[string]uint32{}
	}
	if len(s.free) == 0 {
		s.all, s.free = append(s.all, text{}), append(s.free, uint32(len(s.all)))
	}
	stands := s.free[len(s.free)-1]
	s.free = s.free[:len(s.free)-1]
	n := 0
	for _, l := range t.Lines {
		n += len(l)
	}
	in := text{of: t.Of, day: t.Day, places: make([]Place, 0, n), ends: make([]uint32, 0, len(t.Lines))}
	for i, l := range t.Lines {
		here := at{stands, uint32(i)}
		for _, spelled := range l {
			w := s.word(spelled)
			p := Place(w)
			if r, _ := utf8.DecodeRuneInString(spelled); unicode.IsUpper(r) {
				p |= large
			}
			// A word said twice in a line leads to it once.
			if had := s.words[w].in; len(had) == 0 || had[len(had)-1] != here {
				s.words[w].in = append(had, here)
			}
			in.places = append(in.places, p)
		}
		in.ends = append(in.ends, uint32(len(in.places)))
	}
	s.texts[t.Of], s.all[stands] = stands, in
}

// word is the node of spelled, made when it is new.
func (s *Space) word(spelled string) Word {
	key := strings.ToLower(spelled)
	w, ok := s.known[key]
	if !ok {
		w = Word(len(s.words))
		// The key is a part of a whole page, which it would hold on to.
		key = strings.Clone(key)
		s.known[key], s.words = w, append(s.words, word{spelled: key})
	}
	return w
}

// Forget takes the texts known by of out, and every word nothing tells any more.
func (s *Space) Forget(of ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forget(of)
}

// forget is Forget under mu. Every word is looked at once, however many texts go, since a
// common word stands in thousands of lines.
func (s *Space) forget(of []string) {
	var gone []bool
	for _, o := range of {
		i, ok := s.texts[o]
		if !ok {
			continue
		}
		if gone == nil {
			gone = make([]bool, len(s.all))
		}
		gone[i] = true
		delete(s.texts, o)
		s.all[i], s.free = text{}, append(s.free, i)
	}
	if gone == nil {
		return
	}
	for i := range s.words {
		w := &s.words[i]
		if len(w.in) == 0 {
			continue
		}
		w.in = slices.DeleteFunc(w.in, func(a at) bool { return gone[a.text] })
		if len(w.in) == 0 {
			// Its number is never given to another word, whoever still holds it.
			delete(s.known, w.spelled)
			*w = word{}
		}
	}
}

// Find is the word spelled so, however its letters stand.
func (s *Space) Find(spelled string) (Word, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	w, ok := s.known[strings.ToLower(spelled)]
	return w, ok
}

// Spelled is w in small letters, empty for a word forgotten since.
func (s *Space) Spelled(w Word) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if int(w) >= len(s.words) {
		return ""
	}
	return s.words[w].spelled
}

// Tellings is every line w stands in, in the order they were poured.
func (s *Space) Tellings(w Word) []Telling {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if int(w) >= len(s.words) || len(s.words[w].in) == 0 {
		return nil
	}
	out := make([]Telling, len(s.words[w].in))
	for i, a := range s.words[w].in {
		t := &s.all[a.text]
		out[i] = Telling{Of: t.of, Day: t.day, Line: int(a.line), Places: t.line(int(a.line))}
	}
	return out
}

// All is every line of every text, each text's in their order, for whoever reads the whole web at
// once. Nothing may be poured or forgotten from inside it.
func (s *Space) All() iter.Seq[Telling] {
	return func(yield func(Telling) bool) {
		s.mu.RLock()
		defer s.mu.RUnlock()
		for i := range s.all {
			t := &s.all[i]
			for l := range t.ends {
				if !yield(Telling{Of: t.of, Day: t.day, Line: l, Places: t.line(l)}) {
					return
				}
			}
		}
	}
}

// Size is how much a Space holds.
type Size struct{ Texts, Tellings, Words, Places int }

// Size is how much s holds now.
func (s *Space) Size() Size {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := Size{Texts: len(s.texts), Words: len(s.known)}
	for _, t := range s.all {
		n.Tellings += len(t.ends)
		n.Places += len(t.places)
	}
	return n
}
