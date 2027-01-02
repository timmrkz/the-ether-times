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
		Seconds: 180,
		Says:    Words{Told: "Judged"}, Head: "Found among its first ten guesses",
		Means: "Each case is the memories poured as far as it says, with each learner, twice, each time in another order of chance, and judged on the same covered words. The next case goes on pouring from there.",
		Curve: Curve{X: "texts poured in", Y: "of the same 200 words covered in texts never poured in, found among ten guesses"},
		Lines: spaces.Memories(shapers),
		Cases: []Case{{No: 1, Name: "After an eighth of the text"}, {No: 2, Name: "After half of the text"}, {No: 3, Name: "After all of the text"}},
		Try: func(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
			taught, err := l.Texts.Read(ctx, teach)
			if err != nil {
				return Outcome{}, err
			}
			judged, err := l.Texts.Read(ctx, held)
			if err != nil {
				return Outcome{}, err
			}
			said, err := spaces.RunMemory(ctx, taught, judged, shapers, plan, parts[a.Case.No-1], spare(), l.Learned, func(p spaces.Point) {
				if l.Watch != nil {
					done := spaces.Work(p.Texts, plan, a.Case.No-1) + p.Judged
					l.Watch(Point{Test: "spaces", Line: p.Line, X: p.Texts, Of: p.Of, Y: p.Found, Done: done, Whole: spaces.Work(p.Of, plan, len(parts))})
				}
			})
			return Outcome{Came: Told, Said: said}, err
		},
	}
}

// parts are how much of the text each case of the small memory has poured in,
// each going on from the one before, so the first says within minutes whether
// anything works.
var parts = []float64{1.0 / 8, 1.0 / 2, 1}

// spare is how many learners are taught at once: all the cores but a few, which
// stay for what the user does meanwhile.
func spare() int { return max(1, runtime.NumCPU()-4) }
