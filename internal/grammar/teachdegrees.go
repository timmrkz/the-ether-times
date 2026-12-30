package grammar

import (
	"math/rand"
	"strings"
)

// degreeRounds is how often the words are gone through.
const degreeRounds = 4

// TeachDegrees learns from trees which words compare, "most" and "newer", and gives the
// bytes of internal/grammar/degrees.bin. The trees have to say the degree of each word, as
// the treebanks people made do. Trees a parser made leave it out.
func TeachDegrees(trees []Tree) []byte {
	type degreeCase struct {
		hints []uint64
		right int
	}
	var cases []degreeCase
	for _, t := range trees {
		for i, form := range t.Forms {
			if !is(t.Tags[i], "ADJ", "ADV") {
				continue
			}
			c := degreeCase{hints: degreeHints(t.Words[i])}
			if strings.Contains(form, "Degree=Cmp") || strings.Contains(form, "Degree=Sup") {
				c.right = compared
			}
			cases = append(cases, c)
		}
	}
	l := newLearner(degrees)
	order := rand.New(rand.NewSource(1)) //nolint:gosec // the same order each time, so the same weights
	var score [degrees]float32
	for range degreeRounds {
		for _, i := range order.Perm(len(cases)) {
			l.score(cases[i].hints, score[:])
			l.learn(cases[i].hints, cases[i].right, best(score[:]))
		}
	}
	return pack(degrees, l.average(), leastDegree, mostWeight).bytes(nil)
}

// leastDegree is how small a weight is left out.
const leastDegree = 0.02
