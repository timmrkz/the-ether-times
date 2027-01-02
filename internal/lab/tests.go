package lab

import (
	"context"
	"runtime"

	"ethertimes/internal/lab/spaces"
)

// Tests are the tests of this build, in the order they run. The pull request
// that asks a question adds its test here, and the one that builds the answer
// takes it out.
var Tests = []Test{smallMemory(spaces.Trials, spaces.Teach, spaces.Held, spaces.Standard)}

// smallMemory is the test of issue 797, a case for each of trials, learned from
// teach and judged on held.
func smallMemory(trials []spaces.Trial, teach, held spaces.Text, plan spaces.Plan) Test {
	t := Test{
		Key: "spaces", Tab: "Small memory",
		Name:    "Does a small memory of three spaces learn from text by itself?",
		Does:    "Covers words in Simple English Wikipedia, lets each learner guess them and corrects it, then judges it on texts it never saw. The text, 18 MB, is fetched once and kept, and so is what every learner learned, so a stop loses nothing and the next run goes on from there.",
		Costs:   "Costs nothing.",
		Seconds: 3600,
		Says:    Words{Told: "Judged"}, Head: "Found among its first ten guesses",
		Means: "Judged is a trial whose learners were all taught twice, each time in another order of chance, and judged on the same covered words.",
		Try: func(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
			taught, err := l.Texts.Read(ctx, teach)
			if err != nil {
				return Outcome{}, err
			}
			judged, err := l.Texts.Read(ctx, held)
			if err != nil {
				return Outcome{}, err
			}
			said, err := trials[a.Case.No-1].Run(ctx, taught, judged, plan, spare(), l.Learned)
			return Outcome{Came: Told, Said: said}, err
		},
	}
	for i, trial := range trials {
		t.Cases = append(t.Cases, Case{No: i + 1, Name: trial.Name})
	}
	return t
}

// spare is how many learners are taught at once: all the cores but a few, which
// stay for what the user does meanwhile.
func spare() int { return max(1, runtime.NumCPU()-4) }
