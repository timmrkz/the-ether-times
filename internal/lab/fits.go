package lab

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
)

// fits asks whether the language model that writes can be taught on the user's
// Mac at all: how much memory one lesson takes, by its length, and how long. The
// user asked for a writer that gets better by being used, "because the model is
// not getting smarter", and on 28 December 2026 for its training to be tried
// here: "Check out a pull request, run the laboratory, then we evaluate."
//
// A lesson is made of words by lot, so it reads nothing of theirs, and what was
// learned is thrown away.
var fits = Test{
	Key: "fits", Tab: "Room to learn",
	Name:  "Can the model that writes learn on this Mac?",
	Does:  "Teaches the language model lessons of 7 lengths, made of random words, and measures the memory and the time each takes. Nothing it learns is kept. Please start nothing else in the app while it runs, since the model is taken out of the app's hands for it.",
	Costs: "Costs nothing. The first run loads about 90 MB.", Seconds: 80,
	Says: Words{Told: "Fits", Whole: "Too big"}, Head: "Memory and time",
	Means: "Fits is a lesson that was learned within the memory macOS gives to the graphics chip. Too big is one that would have gone past it, worked out from three short lessons, so it was never begun. What the app reads to write a story is about 6,500 tokens long at the middle.",
	Cases: lengths(512, 1024, 2048, 3072, 4096, 6144, 8192),
	Try:   tryFits,
}

// lengths is a case for a lesson of each length in tokens, the pieces of words
// a language model reads.
func lengths(tokens ...int) []Case {
	out := make([]Case, len(tokens))
	for i, n := range tokens {
		out[i] = Case{No: i + 1, Name: fmt.Sprintf("A lesson of %d tokens", n), Size: n}
	}
	return out
}

// fitted is what training/fit.py prints. Memory is in GB.
type fitted struct {
	Room     float64 `json:"room"`
	Loaded   float64 `json:"loaded"`
	Foreseen float64 `json:"foreseen"`
	Lesson   *struct {
		GB      float64   `json:"gb"`
		Seconds float64   `json:"seconds"`
		Off     []float64 `json:"off"`
	} `json:"lesson"`
}

func tryFits(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
	printed, err := l.Train(ctx, "fit.py", strconv.Itoa(a.Case.Size))
	if err != nil {
		return Outcome{}, err
	}
	var f fitted
	if err := json.Unmarshal(printed, &f); err != nil {
		return Outcome{}, fmt.Errorf("the training said nothing the test can read: %w", err)
	}
	if f.Lesson == nil {
		return Outcome{Came: Whole, Said: fmt.Sprintf("would take %.1f of %.1f GB, the model alone takes %.1f", f.Foreseen, f.Room, f.Loaded)}, nil
	}
	if len(f.Lesson.Off) == 0 {
		return Outcome{}, fmt.Errorf("the training did not say how far off the model was")
	}
	return Outcome{Came: Told, Said: fmt.Sprintf("%.1f of %.1f GB, %.1f seconds, off by %.2f and then %.2f",
		f.Lesson.GB, f.Room, f.Lesson.Seconds, f.Lesson.Off[0], f.Lesson.Off[len(f.Lesson.Off)-1])}, nil
}
