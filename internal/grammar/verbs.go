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
// number space, VerbSpace, and what else was told with both, which is the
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

// telling are verbs that give what hangs under them as so.
// Of going are those that say an act goes on, "began selling", or let it be done. Of
// holding are those that keep one from being done, "barred it from selling".
var (
	telling = []string{"say", "announce", "confirm", "show", "find", "report", "reveal", "know", "note", "add", "write", "rule", "determine", "stress"}
	going   = []string{"begin", "continue", "keep", "remain", "help", "let", "make"}
	holding = []string{"prevent", "stop", "keep", "bar", "block", "prohibit", "discourage", "refrain", "ban", "avoid"}
)

// among says that the verb words begin with is one of those of kind: "states" and
// "discloses" are of telling, since one of their two usual meanings is one of a verb of
// telling. "Claims" and "fears" have none, and neither has a word the dictionary lacks. The
// word behind the verb counts, since "ruled that" and "ruled out that" are two verbs.
func (d *dictionary) among(words, kind []string) bool {
	usual := func(v string) []uint16 { return d.senses[v][:min(2, len(d.senses[v]))] }
	verb := d.lemma(words[0])
	if len(words) > 1 {
		if two := verb + " " + strings.ToLower(words[1]); d.senses[two] != nil {
			verb = two
		}
	}
	of := usual(verb)
	return slices.ContainsFunc(kind, func(v string) bool {
		return slices.ContainsFunc(usual(v), func(m uint16) bool { return slices.Contains(of, m) })
	})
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

// past is a verb as it stands in "who stole it", of the "stolen" in "it was stolen".
func (d *dictionary) past(done string) string {
	if strings.HasSuffix(done, "ed") {
		return done
	}
	base, out := d.plain(done), ""
	for form, of := range d.odd {
		if of == base && form != done && !strings.HasSuffix(form, "ing") && (out == "" || form < out) {
			out = form
		}
	}
	if out == "" {
		return done // "bought", "hit"
	}
	return out
}

// VerbText is the text whose point in the number space stands for a verb: the verb once,
// in a short sentence. A verb alone is taken for a noun as often, "run", and one small
// sentence tells two verbs apart about as well as the mean of all their uses does.
func VerbText(verb string) string { return "It will " + Lemma(verb) + " them soon." }

// VerbSpace is where verbs lie in the number space. The caller asks the embedding model
// for the point of each verb's VerbText once and keeps it.
type VerbSpace struct {
	points map[string][]float32
	sum    []float64
}

// fewestVerbs is how many have to be placed before their middle says anything.
const fewestVerbs = 20

// Has says that the verb is placed.
func (s *VerbSpace) Has(verb string) bool { return s.points[Lemma(verb)] != nil }

// Put places a verb. A second point for it, or one of another length than the first
// had, is of another model and is left out.
func (s *VerbSpace) Put(verb string, point []float32) {
	if s.points == nil {
		s.points, s.sum = map[string][]float32{}, make([]float64, len(point))
	}
	if verb = Lemma(verb); s.points[verb] != nil || len(point) == 0 || len(point) != len(s.sum) {
		return
	}
	s.points[verb] = point
	for i, x := range point {
		s.sum[i] += float64(x)
	}
}

// Near is how near two verbs lie, as SameAct takes it: the cosine of their points once
// the middle of all of them is taken off, since the same sentence stands around each.
// Unplaced where one has no point yet, or too few have.
func (s *VerbSpace) Near(a, b string) float64 {
	x, y := s.points[Lemma(a)], s.points[Lemma(b)]
	if x == nil || y == nil || len(s.points) < fewestVerbs {
		return Unplaced
	}
	var xy, xx, yy float64
	for i, sum := range s.sum {
		middle := sum / float64(len(s.points))
		p, q := float64(x[i])-middle, float64(y[i])-middle
		xy, xx, yy = xy+p*q, xx+p*p, yy+q*q
	}
	return xy / math.Sqrt(xx*yy) // not a number where a point is the middle itself
}

// Unplaced is how near two verbs lie of which the number space knows nothing.
var Unplaced = math.NaN()

// SameAct is how likely two verbs mean one act, from 0 to 1, by the dictionary and the
// number space. It says nothing of who does it to whom, of "not" and of when, which
// are the facts' own. What the graph knows of the two goes on top by Weigh.
func SameAct(a, b string, near float64) float64 {
	d := verbs()
	a, b = d.lemma(a), d.lemma(b)
	if a == b {
		return 1
	}
	w := placed
	if math.IsNaN(near) {
		w, near = byWords, 0
	}
	t := d.tie(a, b)
	return chance(w.base + w.space*near + w.same*t.same + w.near*t.near + w.against*t.against)
}

// Weigh is a chance with what somebody else knows on top, as log odds: 0 changes
// nothing, 1 makes it nearly three times as likely as not.
func Weigh(p, odds float64) float64 {
	p = min(max(p, 1e-6), 1-1e-6)
	return chance(math.Log(p/(1-p)) + odds)
}

// tieWeights are what each says, learned from 1,770 pairs of verbs a reader marked, for
// two verbs the number space knows and for two it doesn't.
type tieWeights struct{ base, space, same, near, against float64 }

var (
	placed  = tieWeights{-4.847, 5.855, 1.226, 1.296, -3.468}
	byWords = tieWeights{-3.402, 0, 3.393, 3.199, -3.303}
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
