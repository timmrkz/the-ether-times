package spaces

import (
	"fmt"
	"math"
	"strings"
)

// seeds are the two orders of chance every memory is poured full in. What
// holds in only one of them does not hold.
var seeds = [2]uint64{1, 2}

// safely is work behind a recover, since it runs on a goroutine of its own,
// where a panic would end the app and not the case.
func safely(name string, work func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s stopped unexpectedly: %v", name, r)
		}
	}()
	return work()
}

// rights are which judged gaps of each size a memory found, in each order of
// chance.
type rights [len(seeds)][exercises][]bool

// against says of each exercise whether a found more than b, fewer, or no
// different, by the gaps only one of the two found. It counts only what holds
// in both orders of chance.
func against(a, b rights, name string) string {
	var parts []string
	for size := range exercises {
		word := ""
		for s := range seeds {
			w := "no different"
			switch z := apart(a[s][size], b[s][size]); {
			case z > sure:
				w = "more"
			case z < -sure:
				w = "fewer"
			}
			if s > 0 && w != word {
				w = "no different"
			}
			word = w
		}
		parts = append(parts, ExerciseName[size]+" "+word)
	}
	return "against " + name + ": " + strings.Join(parts, ", ")
}

// sure is how far apart two memories have to be for luck to bring it about
// once in 100 tries.
const sure = 2.326

// apart is how far a is ahead of b in standard deviations of luck, by the
// gaps only one of them found, which is McNemar's test.
func apart(a, b []bool) float64 {
	only, other := 0, 0
	for i := range a {
		switch {
		case a[i] && !b[i]:
			only++
		case b[i] && !a[i]:
			other++
		}
	}
	if only+other == 0 {
		return 0
	}
	return float64(only-other) / math.Sqrt(float64(only+other))
}

func count(right []bool) int {
	n := 0
	for _, ok := range right {
		if ok {
			n++
		}
	}
	return n
}

// share is n of all as the user reads it, the percentage first.
func share(n, all int) string {
	return fmt.Sprintf("%.0f %% (%d of %d)", 100*float64(n)/float64(max(1, all)), n, all)
}
