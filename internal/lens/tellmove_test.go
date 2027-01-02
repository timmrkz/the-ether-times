package lens

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/grammar"
)

// risen is pages of the days the fees of Vaultco rose, and that move.
func risen() (*kept, Moved) {
	k := market()
	for i := range 4 {
		k.pour(fmt.Sprintf("rise%d", i), day, "Numbers", fmt.Sprintf("Fares of Town%d climbed from $%d million to $%d million.", i, 10+i, 42+4*i), fmt.Sprintf("Fares in Town%d rise 12%%.", i))
	}
	for i := range 40 {
		k.pour(fmt.Sprintf("port%d", i), day, "Ports", fmt.Sprintf("Haven%d is a port for boats%d.", i, i))
	}
	k.pour("board", day, "Weekly fees of Vaultco were $40,000.")
	k.pour("what", day, "Banks", "Vaultco is a bank for robots.")
	return k, Moved{Name: "Weekly fees of Vaultco", Whose: "Vaultco", From: "$10,000", To: "$40,000", Took: "a week", Times: 4,
		Days: map[string]float64{"2026-12-19": .4, "2026-12-20": 1}, Began: day.AddDate(0, 0, -1), Text: "board", Board: func(of string) bool { return of == "board" }}
}

func moving(k *kept, m Moved) []Said {
	w := See(&k.space, till(day.Add(time.Hour)))
	_, said := w.TellMove(m, day.Add(time.Hour), Weights{behavior: &Behavior{}}, w.LearnForms(context.Background(), 1000, k.written), k.written)
	return said
}

// answers is the line told to the question asks, "" for none.
func answers(said []Said, asks string) string {
	if i := slices.IndexFunc(said, func(s Said) bool { return s.Asks == asks }); i >= 0 {
		return said[i].Line
	}
	return ""
}

// Nobody wrote an article about the number of a dashboard, and the user saw such a story told in lines of other news.
func TestANumberIsToldByTheQuestionsAMoveOpens(t *testing.T) {
	t.Parallel()
	said := moving(risen())
	for asks, want := range map[string]string{
		asksMuch:  "Weekly fees of Vaultco climbed from $10,000 to $40,000 in a week.",
		asksSince: "It began on 19 December.",
		asksWhat:  "Vaultco is a bank for robots.",
		asksWho:   "",
		asksWhy:   "I found no page that says why.",
	} {
		if got := answers(said, asks); got != want {
			t.Errorf("%s It told %q, want %q", asks, got, want)
		}
	}
}

// A page that says who made the move is believed, and its "none" is nobody.
func TestWhoMadeAMoveIsSomebody(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"Gateway made about 34% of the rise.":                   "Gateway",
		"Against none in the week before made 34% of the rise.": "",
	} {
		k, m := risen()
		k.pour("who", day, "Who made the rise of Vaultco fees", "The fees of Vaultco climbed from $10,000 to $40,000.", line)
		got := answers(moving(k, m), asksWho)
		if want == "" && got != "" || !strings.HasPrefix(got, want) {
			t.Errorf("of %q it told %q, want %q", line, got, want)
		}
	}
}

// Two stories told at once must not turn each other's light down.
func TestTellingAMoveLeavesTheWebAsItWas(t *testing.T) {
	t.Parallel()
	k, m := risen()
	w := See(&k.space, till(day.Add(time.Hour)))
	f := w.LearnForms(t.Context(), 1000, k.written)
	by := Weights{behavior: &Behavior{}}
	l := w.Grind([]string{"robbers broke Bigmart locks1", "police seek Bigmart robbers"})
	before := lines(w.Tell(l, 30, by, f, k.written))
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.TellMove(m, day.Add(time.Hour), by, f, k.written)
	}()
	beside := lines(w.Tell(l, 30, by, f, k.written))
	<-done
	if after := lines(w.Tell(l, 30, by, f, k.written)); !slices.Equal(before, after) || !slices.Equal(before, beside) {
		t.Errorf("it told %q, then %q and %q", before, beside, after)
	}
}

// The word for a move is one pages use for a move that way and about as far.
func TestTheWordForAMoveIsLearned(t *testing.T) {
	f := &Forms{ways: map[string]*way{}}
	for _, line := range []string{
		"Fees rose from $10 million to $11 million.", "Fares rose from $20 million to $23 million.", "Rents rose from $30 million to $31 million.",
		"Costs soared from $10 million to $50 million.", "Fares soared from $1 million to $6 million.", "Rents soared from $10 million to $44 million.",
		"Fees fell from $50 million to $10 million.", "Fares fell from $6 million to $1 million.", "Rents fell from $44 million to $10 million.",
	} {
		f.learnWay(grammar.Hang(line))
	}
	for times, want := range map[float64]string{1.1: "rose", 5: "soared", .2: "fell"} {
		if got, _ := f.went(times); got != want {
			t.Errorf("%v times as much is %q, want %q", times, got, want)
		}
	}
}
