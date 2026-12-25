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

// Whose a thing is that a sentence gives to somebody by name.
func TestWhoseThingsASentenceNames(t *testing.T) {
	t.Parallel()
	for text, want := range map[string][]Belonging{
		"Lido's breach forces Launchnodes to exit.":                    {{"Lido", "breach forces"}},
		"Launchnodes’ breach, and the ETH of Lido's operators.":        {{"Launchnodes", "breach"}, {"Lido", "operators"}},
		"The Bank of Japan's test. The Bank of Japan's test again.":    {{"Japan", "test"}, {"Japan", "test again"}},
		"It's closing EigenDA, and that's why its six customers move.": nil,
		"Eigen Labs closes EigenDA, its data service.":                 nil,
	} {
		if got := Belongings(text); !slices.Equal(got, want) {
			t.Errorf("%q gives %+v, want %+v", text, got, want)
		}
	}
}

// The news gives a thing to another only where it names one that is not the
// sentence's.
func TestAThingTheNewsGivesToAnother(t *testing.T) {
	t.Parallel()
	things := []Belonging{{"Lido", "breach forces"}, {"Ethereum", "building rewards"}, {"Coinbase", "operating profit"}}
	if a := WhoseAsk("Launchnodes leaves Lido after a breach.", things); !strings.Contains(a.User, "The news: Launchnodes leaves Lido after a breach.\n") || !strings.Contains(a.User, "\n1. Whose is the “breach forces”?\n2. ") || strings.Contains(a.User, "Lido's") {
		t.Errorf("the ask names the owner the sentence gives, or lacks the news or a thing:\n%s", a.User)
	}
	for answer, want := range map[string][]bool{
		`{"whose":["Launchnodes","Ethereum block builders",""]}`: {true, false, false},
		`{"whose":["the Lido protocol","",""]}`:                  {false, false, false},
		`{"whose":["Launchnodes"]}`:                              nil,
		`Launchnodes`:                                            nil,
	} {
		if got, err := Another(answer, things); !slices.Equal(got, want) || (err == nil) != (want != nil) {
			t.Errorf("%s reads %v, %v, want %v", answer, got, err, want)
		}
	}
}
