package stories

import (
	"strings"
	"testing"

	"ethertimes/internal/store"
)

func FuzzParseEvent(f *testing.F) {
	f.Add(`[[0.2,0.8]]`)
	f.Add(`[[0,0]]`)
	f.Add(`{}`)
	f.Fuzz(func(t *testing.T, answer string) {
		if sure, err := ParseEvent(answer); !(sure >= 0 && sure <= 1) || err != nil && sure != 0 {
			t.Errorf("%q is read as %v, %v", answer, sure, err)
		}
	})
}

// Two posts of a day make one story with their next step in it. Beside what a brief
// told, the reader knows the first, so the model is given the days and asked whether
// the second tells anything since.
func TestBesideWhatWasToldANextStepIsAskedFor(t *testing.T) {
	t.Parallel()
	p := Pair{A: post("a", "A vote opens", day), B: post("b", "The vote passed", day.AddDate(0, 0, 2))}
	of := func(told bool) string {
		p.Told = told
		a := EventAsk(p)
		return a.System + a.User
	}
	for _, words := range []string{"happened since", "First, of " + day.In(store.Berlin).Format("2 January") + ": ", "Second, of " + day.AddDate(0, 0, 2).In(store.Berlin).Format("2 January")} {
		if !strings.Contains(of(true), words) || strings.Contains(of(false), words) {
			t.Errorf("%q is asked beside what was told %v, and of a day %v", words, strings.Contains(of(true), words), strings.Contains(of(false), words))
		}
	}
}
