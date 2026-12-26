package research

import "testing"

// A question of the plan is asked of the archive and the web and shown to
// the user, so it stands alone. These are of 26 December 2026.
func TestAQuestionOfThePlanStandsAlone(t *testing.T) {
	t.Parallel()
	for said, want := range map[string]string{
		"R9. What is the CPU usage of Lighthouse on Hegota devnet?":                                         "What is the CPU usage of Lighthouse on Hegota devnet?",
		"2. Which wallets will be compatible with JPYSC after Jan 6?":                                       "Which wallets will be compatible with JPYSC after Jan 6?",
		"Which entities received the $42 million mentioned in fact 9?":                                      "Which entities received the $42 million?",
		"Which entities received the money mentioned in facts 9 and 12?":                                    "Which entities received the money?",
		"What is meant by fact 9?":                                                                          "",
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
