package weigh

import "math"

// overChance is how far what was learned has to lead, in how far chance alone takes
// it: of the cases one of the two had right and the other wrong, as many would go one
// way as the other. Two is by chance in about two of a hundred.
const overChance = 2

// Trial is how what was learned did beside what it would take the place of, on the
// same cases, none of which it learned from. One gate for every kind of choice: with
// one more right answer enough, hints that meant nothing were used in 92 of 200
// made-up rounds, as the review of 29 December 2026 counted.
type Trial struct {
	// Tried is how many cases there were, Right how many it had right, and Start
	// how many the other. A case counts for as many as it stands for.
	Tried, Right, Start float64
	// apart is the square of what each case the two came out otherwise on counts.
	apart float64
}

// Add is one more case, whether each of the two had it right, and what it counts for.
func (t *Trial) Add(learned, start bool, counts float64) {
	t.Tried += counts
	if learned {
		t.Right += counts
	}
	if start {
		t.Start += counts
	}
	if learned != start {
		t.apart += counts * counts
	}
}

// Won says what was learned did better by more than chance gives.
func (t Trial) Won() bool {
	lead := t.Right - t.Start
	return lead > 0 && lead >= overChance*math.Sqrt(t.apart)
}
