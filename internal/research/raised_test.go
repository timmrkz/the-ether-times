package research

import (
	"testing"

	"ethertimes/internal/store"
)

// A question of the plan is asked of the archive and the web and shown to
// the user, so it stands alone. These are of 26 December 2026.
func TestAQuestionOfThePlanStandsAlone(t *testing.T) {
	t.Parallel()
	for said, want := range map[string]string{
		"R9. What is the CPU usage of Lighthouse on Hegota devnet?":                                         "What is the CPU usage of Lighthouse on Hegota devnet?",
		"2. Which wallets will be compatible with JPYSC after Jan 6?":                                       "Which wallets will be compatible with JPYSC after Jan 6?",
		"Which entities received the $42 million mentioned in fact 9?":                                      "Which entities received the $42 million?",
		"How does fact 9 change what Binance told its customers?":                                           "",
		"The vulnerability involves a single transaction authorization through an internal AI application.": "",
		"What are the 3.53 billion tokens for?":                                                             "What are the 3.53 billion tokens for?",
		"":                                                                                                  "",
	} {
		if got := raised(said); got != want {
			t.Errorf("%q is raised as %q, want %q", said, got, want)
		}
	}
}

// An amount a fact of the file states is not asked for again. One the
// facts have not, or a question for something else, is.
func TestAnAmountTheFileStatesIsNotAskedFor(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{Facts: []store.Fact{{ID: 1, Quote: "The hacker sent 604,095 USDC to Bybit in 17 transactions."}, {ID: 2, Quote: "The maintenance is on Jan. 6 at 16:00 Japan time."}, {ID: 3, Quote: "The hack of December 25, 2026 is the largest of 2026."}, {ID: 4, Quote: "Thefts took $10 billion this year."}}}}
	for _, c := range []struct {
		question, guess string
		want            bool
	}{
		{"How many transactions brought 604,095 USDC to Bybit?", "17 transactions", true},
		{"What was the total amount of USDC sent to Bybit?", "604,095 USDC", true},
		{"How many transactions brought 604,095 USDC to Bybit?", "About 20", false},
		{"How many transactions brought 604,095 USDC to Bybit?", "604,095 USDC in several", false},
		{"Who sent 604,095 USDC to Bybit?", "17 wallets", false},
		{"What is the exact time of the maintenance on Jan. 6?", "16:00 Japan time", true},
		{"When does the maintenance end?", "18:00 Japan time", false},
		{"When was the Series B completed?", "2026", false},
		{"When was the Series B completed?", "March 2026", false},
		{"When was the hack found?", "On 25 December", true},
		{"When were the 604,095 USDC frozen?", "On 25 December", false},
		{"How much was stolen this year?", "$10 million", false},
	} {
		if got := st.states(c.question, c.guess); got != c.want {
			t.Errorf("%q with the guess %q is stated: %v, want %v", c.question, c.guess, got, c.want)
		}
	}
}
