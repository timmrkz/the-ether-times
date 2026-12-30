package grammar

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"io"
	"math"
	"slices"
	"strings"
	"sync"
)

// Two verbs can mean one act, "Kraken runs Ink" and "Kraken operates Ink". Three things
// say so, none of them enough alone: the dictionary here, how near the two lie in the
// number space, which the caller knows, and what else was told with both, which is the
// graph's and is weighed in by its odds.

// verbsFile is which verbs share a meaning, from the verbs of WordNet, made by the
// command teach.
//
//go:embed verbs.bin
var verbsFile []byte

// meaning is one sense of a verb by its number, with the wider ones it is a kind of.
type meaning struct{ wider []uint16 }

type dictionary struct {
	meanings []meaning
	senses   map[string][]uint16 // the meanings of a verb, the usual ones first
	against  map[string][]string // "buy" and "sell"
	odd      map[string]string   // "bought" to "buy"
}

var verbs = sync.OnceValue(func() *dictionary {
	d, err := readVerbs(verbsFile)
	if err != nil {
		panic("grammar: the verbs in the program: " + err.Error())
	}
	return d
})

// tie is what the dictionary says of two verbs, each from 0 to 1: same where they share
// a meaning, near where one is a kind of the other or both are of a third, less the
// rarer the meaning, and against where they are opposites.
type tie struct{ same, near, against float64 }

func (d *dictionary) tie(a, b string) tie {
	if slices.Contains(d.against[a], b) {
		return tie{against: 1}
	}
	same, near := 0, 0
	least := func(x *int, by int) {
		if *x == 0 || by < *x {
			*x = by
		}
	}
	for i, x := range d.senses[a] {
		for j, y := range d.senses[b] {
			if x == y {
				least(&same, max(i, j)+1)
				continue
			}
			up, over := d.meanings[x].wider, d.meanings[y].wider
			if slices.Contains(up, y) || slices.Contains(over, x) || slices.ContainsFunc(up, func(z uint16) bool { return slices.Contains(over, z) }) {
				least(&near, i+j+2)
			}
		}
	}
	switch {
	case same > 0:
		return tie{same: 1 / math.Sqrt(float64(same))}
	case near > 0:
		return tie{near: 1 / math.Sqrt(float64(near))}
	}
	return tie{}
}

// Lemma is a verb as the dictionary has it, "operate" of "operated" and "take in" of
// "took in", and the word in small letters where it has none.
func Lemma(verb string) string { return verbs().lemma(verb) }

func (d *dictionary) lemma(verb string) string {
	verb = strings.ToLower(verb)
	first, rest, two := strings.Cut(verb, " ")
	base := d.plain(first)
	if two {
		if whole := base + " " + rest; d.senses[whole] != nil {
			return whole
		}
		return base + " " + rest
	}
	return base
}

func (d *dictionary) plain(w string) string {
	if b, ok := d.odd[w]; ok {
		return b
	}
	if d.senses[w] != nil {
		return w
	}
	for _, e := range [][2]string{{"ies", "y"}, {"es", "e"}, {"es", ""}, {"s", ""}, {"ied", "y"}, {"ed", "e"}, {"ed", ""}, {"ing", "e"}, {"ing", ""}} {
		b, ok := strings.CutSuffix(w, e[0])
		if !ok {
			continue
		}
		if b += e[1]; d.senses[b] != nil {
			return b
		}
		if n := len(b); n > 3 && b[n-1] == b[n-2] && d.senses[b[:n-1]] != nil {
			return b[:n-1] // "swapped"
		}
	}
	return w
}

// Nearness is how near two verbs lie in the number space, as the cosine of their points
// once the mean of all verbs' points is taken off each. Not known is NaN.
type Nearness struct {
	// Use is of the two words in their sentences.
	Use float64
	// Verb is of the two verbs, each at the mean of the points of all its uses so far, so
	// it knows more the more was read.
	Verb float64
}

// Unplaced is two verbs of which the number space knows nothing.
var Unplaced = Nearness{Use: math.NaN(), Verb: math.NaN()}

// SameAct is how likely two verbs mean one act, from 0 to 1, by the dictionary and the
// number space. It says nothing of who does it to whom, of "not" and of when, which
// are the facts' own. What the graph knows of the two goes on top by Weigh.
func SameAct(a, b string, near Nearness) float64 {
	d := verbs()
	a, b = d.lemma(a), d.lemma(b)
	if a == b {
		return 1
	}
	w := byWords
	use, verb := near.Use, near.Verb
	switch lost, never := math.IsNaN(use), math.IsNaN(verb); {
	case !lost && !never:
		w = byAll
	case !never:
		w, use = byVerb, 0
	case !lost:
		w, verb = byUse, 0
	default:
		use, verb = 0, 0
	}
	t := d.tie(a, b)
	return chance(w.base + w.use*use + w.verb*verb + w.same*t.same + w.near*t.near + w.against*t.against)
}

// Weigh is a chance with what somebody else knows on top, as log odds: 0 changes
// nothing, 1 makes it nearly three times as likely as not.
func Weigh(p, odds float64) float64 {
	p = min(max(p, 1e-6), 1-1e-6)
	return chance(math.Log(p/(1-p)) + odds)
}

// tieWeights are what each says, learned from 1,770 pairs of verbs a reader marked, for
// each case of what the number space knows.
type tieWeights struct{ base, use, verb, same, near, against float64 }

var (
	byAll   = tieWeights{-5.667, 3.282, 5.498, 2.848, 1.930, -3.395}
	byVerb  = tieWeights{-5.051, 0, 6.967, 2.347, 1.739, -3.502}
	byUse   = tieWeights{-5.146, 6.247, 0, 3.850, 2.839, -3.050}
	byWords = tieWeights{-3.402, 0, 0, 3.393, 3.199, -3.303}
)

// readVerbs reads what WriteVerbs wrote.
func readVerbs(b []byte) (*dictionary, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	all, err := io.ReadAll(z)
	if err != nil {
		return nil, err
	}
	r := &reader{b: all}
	short := func() uint16 {
		if b := r.take(2); b != nil {
			return binary.LittleEndian.Uint16(b)
		}
		return 0
	}
	shorts := func() []uint16 {
		out := make([]uint16, 0, 4)
		for n := short(); n > 0 && r.err == nil; n-- {
			out = append(out, short())
		}
		return out
	}
	text := func() string { return string(r.take(int(short()))) }
	d := &dictionary{senses: map[string][]uint16{}, against: map[string][]string{}, odd: map[string]string{}}
	d.meanings = make([]meaning, short())
	for i := range d.meanings {
		d.meanings[i].wider = shorts()
	}
	for n := short(); n > 0 && r.err == nil; n-- {
		w := text()
		d.senses[w] = shorts()
	}
	for n := short(); n > 0 && r.err == nil; n-- {
		a, b := text(), text()
		d.against[a] = append(d.against[a], b)
	}
	for n := short(); n > 0 && r.err == nil; n-- {
		w := text()
		d.odd[w] = text()
	}
	for _, s := range d.senses {
		for _, m := range s {
			if int(m) >= len(d.meanings) {
				return nil, errShort
			}
		}
	}
	return d, r.err
}
