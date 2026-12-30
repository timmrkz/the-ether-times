package grammar

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"io"
	"math"
	"math/rand"
	"slices"
	"strconv"
	"strings"
)

// Tree is a sentence with its words, the kind of each, what each hangs on,
// none for the root, and as what: what the parser learns from.
type Tree struct {
	Words, Tags []string
	Heads       []int
	Labels      []string
	// Forms is the form of each word as the treebank writes it, "Tense=Past", and "_"
	// where whoever made the tree says none.
	Forms []string
}

// Question says the tree is one of a question.
func (t Tree) Question() bool { return len(t.Words) > 4 && t.Words[len(t.Words)-1] == "?" }

// ReadTrees reads trees in the CoNLL-U format the treebanks of Universal
// Dependencies come in.
func ReadTrees(r io.Reader) ([]Tree, error) {
	var out []Tree
	var t Tree
	done := func() {
		if len(t.Words) > 0 {
			out = append(out, t)
		}
		t = Tree{}
	}
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		c := strings.Split(lines.Text(), "\t")
		switch {
		case lines.Text() == "":
			done()
		case len(c) < 8 || strings.ContainsAny(c[0], "-."):
			// a comment, or a word the treebank has twice
		default:
			head, err := strconv.Atoi(c[6])
			if err != nil {
				return nil, err
			}
			t.Words, t.Tags = append(t.Words, c[1]), append(t.Tags, c[3])
			t.Heads, t.Labels = append(t.Heads, head-1), append(t.Labels, plainLabel(c[7]))
			t.Forms = append(t.Forms, c[5])
		}
	}
	done()
	return out, lines.Err()
}

// plainLabel leaves out what a treebank says more exactly than the parts need.
func plainLabel(l string) string {
	switch l {
	case "nsubj:pass", "nmod:poss", "obl:agent", "aux:pass":
		return l
	}
	l, _, _ = strings.Cut(l, ":")
	return l
}

// learner is a Scorer while it learns: an averaged perceptron, its weights by
// the whole hash of each hint.
type learner struct {
	classes int
	rows    map[uint64][]lesson
	step    int
}

// lesson is one weight, what it summed up to over the steps until last.
type lesson struct {
	w, sum float64
	last   int
}

func newLearner(classes int) *learner { return &learner{classes: classes, rows: map[uint64][]lesson{}} }

func (l *learner) score(hints []uint64, out []float32) {
	clear(out)
	for _, h := range hints {
		for c, x := range l.rows[h] {
			out[c] += float32(x.w)
		}
	}
}

func (l *learner) learn(hints []uint64, right, said int) {
	l.step++
	if right == said {
		return
	}
	for _, h := range hints {
		row := l.rows[h]
		if row == nil {
			row = make([]lesson, l.classes)
			l.rows[h] = row
		}
		for c, by := range map[int]float64{right: 1, said: -1} {
			x := &row[c]
			x.sum += float64(l.step-x.last) * x.w
			x.w, x.last = x.w+by, l.step
		}
	}
}

// average is the weights over all steps, which know more than the last ones.
func (l *learner) average() []row {
	out := make([]row, 0, len(l.rows))
	for h, r := range l.rows {
		w := make([]float32, l.classes)
		for c, x := range r {
			w[c] = float32((x.sum + float64(l.step-x.last)*x.w) / float64(l.step))
		}
		out = append(out, row{h, w})
	}
	return out
}

// Least is how small a weight is left out of a model, and mostWeight the
// largest one can be. Below 1.5 the file grows and the parts of a question come
// out no better: 14 MB, 4.7 MB and 2.8 MB were alike on 180 questions.
const (
	Least      = 1.5
	mostWeight = 25
)

// Teach makes a model from trees, going through them so many rounds.
func Teach(trees []Tree, rounds int, least float32) *Model {
	r := rand.New(rand.NewSource(1))
	var names []string
	label := map[string]int{}
	for _, t := range trees {
		for _, l := range t.Labels {
			if _, had := label[l]; !had {
				label[l] = len(names)
				names = append(names, l)
			}
		}
	}
	tag := map[string]int{}
	for i, t := range Tags {
		tag[t] = i
	}
	tags, turns, labels, pasts := newLearner(len(Tags)), newLearner(moves), newLearner(len(names)), newLearner(tenses)
	for round := range rounds {
		r.Shuffle(len(trees), func(i, j int) { trees[i], trees[j] = trees[j], trees[i] })
		for _, t := range trees {
			said := teachTags(tags, t, tag)
			if round == 0 {
				said = t.Tags // the first round's are poor, so it learns on the right ones
			}
			teachPasts(pasts, t, said)
			low := lower(t.Words)
			teachMoves(turns, low, said, t.Heads)
			var f []uint64
			score := make([]float32, len(names))
			for i := range t.Words {
				f = labelHints(f, low, said, t.Heads, i)
				labels.score(f, score)
				labels.learn(f, label[t.Labels[i]], best(score))
			}
		}
	}
	return &Model{
		Tags:   pack(len(Tags), tags.average(), least, mostWeight),
		Moves:  pack(moves, turns.average(), least, mostWeight),
		Labels: pack(len(names), labels.average(), least, mostWeight),
		Pasts:  pack(tenses, pasts.average(), least, mostWeight),
		Names:  names,
	}
}

func lower(words []string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = same(w)
	}
	return out
}

func best(score []float32) int {
	b := 0
	for i, x := range score {
		if x > score[b] {
			b = i
		}
	}
	return b
}

func teachTags(l *learner, t Tree, tag map[string]int) []string {
	low, shapes := lower(t.Words), make([]string, len(t.Words))
	for i, w := range t.Words {
		shapes[i] = shape(w)
	}
	out := make([]string, len(t.Words))
	var f []uint64
	score := make([]float32, len(Tags))
	before, last := "<s>", "<s>"
	for i := range t.Words {
		f = tagHints(f, low, shapes, i, last, before)
		l.score(f, score)
		said := best(score)
		l.learn(f, tag[t.Tags[i]], said)
		out[i] = Tags[said]
		before, last = last, out[i]
	}
	return out
}

// teachPasts shows it each verb with its form, by the kinds of words it said itself.
func teachPasts(l *learner, t Tree, said []string) {
	low, shapes := lower(t.Words), make([]string, len(t.Words))
	for i, w := range t.Words {
		shapes[i] = shape(w)
	}
	var f []uint64
	var score [tenses]float32
	for i, form := range t.Forms {
		if t.Tags[i] != "VERB" || form == "_" {
			continue
		}
		f = tagHints(f, low, shapes, i, at(said, i-1), at(said, i-2))
		l.score(f, score[:])
		right := 0
		if strings.Contains(form, "Tense=Past") {
			right = past
		}
		l.learn(f, right, best(score[:]))
	}
}

// teachMoves parses the sentence as the learner would and shows it at every step
// a move that loses the least of the right tree. It goes on from its own move,
// so it learns what to do after a mistake too.
func teachMoves(l *learner, low, tags []string, heads []int) {
	want := make([]int, len(heads))
	for i, h := range heads {
		want[i] = h
		if h < 0 {
			want[i] = len(heads)
		}
	}
	s := newState(low, tags)
	var f []uint64
	var score [moves]float32
	for {
		may := s.valid()
		if may == [moves]bool{} {
			return
		}
		f = s.hints(f)
		l.score(f, score[:])
		costs := s.costs(want, may)
		said, right := none, none
		for i, ok := range may {
			if !ok {
				continue
			}
			if said < 0 || score[i] > score[said] {
				said = i
			}
			if right < 0 || costs[i] < costs[right] || costs[i] == costs[right] && score[i] > score[right] {
				right = i
			}
		}
		if costs[said] == costs[right] {
			right = said
		}
		l.learn(f, right, said)
		s.do(said)
	}
}

// costs is what each move loses of the right tree, g, its root at len(w).
func (s *state) costs(g []int, v [moves]bool) (c [moves]int) {
	n := len(s.w)
	k := len(s.st)
	if v[shift] {
		for _, x := range s.st {
			if g[x] == s.n0 || (s.n0 < n && g[s.n0] == x && x != s.st[k-1]) {
				c[shift]++
			}
		}
	}
	if k > 0 {
		s0 := s.st[k-1]
		if v[right] {
			for b := s.n0; b < n; b++ {
				if g[b] == s0 {
					c[right]++
				}
			}
			if g[s0] >= s.n0 {
				c[right]++
			}
		}
		if v[left] {
			for b := s.n0; b < n; b++ {
				if g[b] == s0 || (g[s0] == b && b != s.n0) {
					c[left]++
				}
			}
			if k >= 2 && g[s0] == s.st[k-2] {
				c[left]++
			}
			if g[s0] == n && s.n0 != n {
				c[left]++
			}
		}
	}
	return
}

// row is what one hint says of each class.
type row struct {
	hint    uint64
	weights []float32
}

// pack makes rows a Scorer, the weights smaller than least left out and none
// larger than most.
func pack(classes int, rows []row, least, most float32) *Scorer {
	top := float32(0)
	for _, r := range rows {
		for _, w := range r.weights {
			top = max(top, float32(math.Abs(float64(w))))
		}
	}
	top = min(top, most)
	// The step as it will be read back, in millionths.
	s := &Scorer{Classes: classes, Step: float32(uint32(top/127*1e6)) / 1e6, from: []uint32{0}}
	rows = slices.SortedFunc(slices.Values(rows), func(a, b row) int {
		return cmp.Or(cmp.Compare(fold(a.hint), fold(b.hint)), cmp.Compare(a.hint, b.hint))
	})
	for _, r := range rows {
		k := fold(r.hint)
		if n := len(s.keys); n > 0 && s.keys[n-1] == k {
			continue // two hints of one hash, a few in a hundred thousand
		}
		had := len(s.cells)
		for c, w := range r.weights {
			if float32(math.Abs(float64(w))) < least {
				continue
			}
			if v := math.Round(float64(max(-top, min(top, w)) / top * 127)); v != 0 {
				s.cells = append(s.cells, cell{uint8(c), int8(v)})
			}
		}
		if len(s.cells) > had {
			s.keys, s.from = append(s.keys, k), append(s.from, uint32(len(s.cells)))
		}
	}
	s.index()
	return s
}

// Write gives the bytes of a model, as Read reads them.
func (m *Model) Write() []byte {
	b := []byte(magic)
	for _, s := range []*Scorer{m.Tags, m.Moves, m.Labels, m.Pasts} {
		b = s.bytes(b)
	}
	names := strings.Join(m.Names, " ")
	b = binary.LittleEndian.AppendUint32(b, uint32(len(names)))
	return append(b, names...)
}

// bytes puts the rows of s behind b, as the reader takes them.
func (s *Scorer) bytes(b []byte) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(s.Classes))
	b = binary.LittleEndian.AppendUint32(b, uint32(math.Round(float64(s.Step)*1e6)))
	b = binary.LittleEndian.AppendUint32(b, uint32(len(s.keys)))
	for _, k := range s.keys {
		b = binary.LittleEndian.AppendUint32(b, k)
	}
	for i := range s.keys {
		b = append(b, uint8(s.from[i+1]-s.from[i]))
	}
	for _, c := range s.cells {
		b = append(b, c.class, uint8(c.weight))
	}
	return b
}
