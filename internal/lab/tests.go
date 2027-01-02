package lab

import (
	"context"
	"runtime"

	"ethertimes/internal/lab/memory"
)

// Tests are the tests of this build, in the order they run. The pull request
// that asks a question adds its test here, and the one that builds the answer
// takes it out.
var Tests = []Test{smallMemory(memory.Shapers, memory.Teach, memory.Held, memory.Standard)}

// smallMemory is the test of issue 797, prototype 2: a memory of three spaces
// that text is poured into, each space shaped by a learner of its own,
// learned from teach and judged on held.
func smallMemory(shapers []memory.Shaper, teach, held memory.Text, plan memory.Plan) Test {
	return Test{
		Key: "memory", Tab: "Small memory 2",
		Name:    "Does a memory of three spaces learn from text, its learners shaping only the spaces?",
		Does:    "Pours Simple English Wikipedia into information as words, into causation as the kinds the words are in, and into behavior as the ways that led light to a covered word. Before each text goes in, it covers a word of it and the memory guesses, which teaches each space's learner. The curves show the share found as it learns. The text, 18 MB, is fetched once and kept.",
		Costs:   "Costs nothing.",
		Seconds: 1200,
		Says:    Words{Told: "Judged"}, Head: "Found among its first ten guesses",
		Means: "Each learner's memory is poured twice, each time in another order of chance, and the control once, since it learns nothing, and all are judged on the same covered words of texts they never saw. More or fewer than the control only counts where it holds in both orders.",
		Cases: []Case{{No: 1, Name: "All of the text"}},
		Try: func(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
			taught, err := l.Texts.Read(ctx, teach)
			if err != nil {
				return Outcome{}, err
			}
			judged, err := l.Texts.Read(ctx, held)
			if err != nil {
				return Outcome{}, err
			}
			said, live, err := memory.Run(ctx, taught, judged, shapers, plan, spare(), l.Heard)
			return Outcome{Came: Told, Said: said, Live: &live}, err
		},
	}
}

// spare is how many memories are taught at once: all the cores but a few,
// which stay for what the user does meanwhile.
func spare() int { return max(1, runtime.NumCPU()-4) }
