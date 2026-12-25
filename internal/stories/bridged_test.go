package stories

import (
	"slices"
	"strings"
	"testing"
)

// The question which sentences only say the news again holds the news and
// each sentence by its number, on a line of its own, and its answer is read
// by the odds of each. One that is not such a list is no answer.
func TestWhichSentencesSayTheNewsAgain(t *testing.T) {
	t.Parallel()
	a := AddsAsk("Titan Builder took 7,069 ETH.", []string{"Titan\nBuilder earns most of the ETH.", "Bots pay it to be first."})
	if !strings.Contains(a.User, "The news: Titan Builder took 7,069 ETH.\n") || !strings.Contains(a.User, "\n1. Titan Builder earns most of the ETH.\n2. Bots pay it to be first.\n") || len(a.Choices) != 2 {
		t.Errorf("the ask reads\n%s\nwith the choices %q", a.User, a.Choices)
	}
	for answer, want := range map[string][]bool{
		"[[0.1,0.9],[0.8,0.2]]": {true, false},
		"[[0.1,0.9]]":           nil,
		"[[0.1],[0.8]]":         nil,
		"again":                 nil,
	} {
		if got, err := SaysAgain(answer, 2); !slices.Equal(got, want) || (err == nil) != (want != nil) {
			t.Errorf("%s reads %v, %v, want %v", answer, got, err, want)
		}
	}
}
