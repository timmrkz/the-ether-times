package lab

import (
	"context"
	"runtime"

	"ethertimes/internal/lab/spaces"
)

// Tests are the tests of this build, in the order they run. The pull request
// that asks a question adds its test here, and the one that builds the answer
// takes it out.
var Tests = []Test{smallMemory(spaces.Shapers, spaces.Teach, spaces.Held, spaces.MemoryStandard)}

// smallMemory is the test of issue 797: a memory of spaces that text is poured
// into, with each learner of its rules, learned from teach and judged on held.
func smallMemory(shapers []spaces.Shaper, teach, held spaces.Text, plan spaces.MemoryPlan) Test {
	return Test{
		Key: "spaces", Tab: "Small memory",
		Name:    "Does a memory of spaces learn from text, with its learners shaping it?",
		Does:    "Pours all of Simple English Wikipedia into the memory's spaces, a word a node, and on the way covers words and lets the memory guess them, which teaches behavior its ways, causation what kind was missing, and the learner which connections of the graph grow and which nodes join a bubble. Then it judges each memory on texts it never saw. The text, 18 MB, is fetched once and kept.",
		Costs:   "Costs nothing.",
		Seconds: 900,
		Says:    Words{Told: "Judged"}, Head: "Found among its first ten guesses",
		Means: "Judged is a memory poured full with each learner, twice, each time in another order of chance, and judged on the same covered words.",
		Cases: []Case{{No: 1, Name: "Graph and bubbles shaped by each learner, against no learner"}},
		Try: func(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
			taught, err := l.Texts.Read(ctx, teach)
			if err != nil {
				return Outcome{}, err
			}
			judged, err := l.Texts.Read(ctx, held)
			if err != nil {
				return Outcome{}, err
			}
			said, err := spaces.RunMemory(ctx, taught, judged, shapers, plan, spare(), l.Learned)
			return Outcome{Came: Told, Said: said}, err
		},
	}
}

// spare is how many learners are taught at once: all the cores but a few, which
// stay for what the user does meanwhile.
func spare() int { return max(1, runtime.NumCPU()-4) }
