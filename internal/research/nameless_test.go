package research

import (
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// A question is for names where it asks which of things that each have one, and
// for nothing else.
func TestAsksNames(t *testing.T) {
	t.Parallel()
	for question, want := range map[string]bool{
		"Which specific wallets or platforms will take the coin?":       true,
		"Coinbase: Which exchanges list it?":                            true,
		"On which networks does it settle?":                             true,
		"Who are the four unnamed institutions paid from the trust?":    true,
		"Which exchange was drained, Bybit or Coinbase?":                false,
		"Which chains, such as Base, does it run on?":                   false,
		"Which commodities can be traded?":                              false,
		"Which specific tickers made up the fifteen tickers behind it?": true,
		"What are the fifteen tickers that drew most of the volume?":    true,
		"What are the names of the 12 clients they work with?":          true,
		"What are the implications for other protocols?":                false,
		"What are the four banks and what do they hold?":                false,
		"Which users can move their coins?":                             false,
		"Who can use the platform?":                                     false,
		"Which number is assigned to the protocol?":                     false,
		"Which clients merged the rule, and when?":                      false,
		"How many clients merged the rule?":                             false,
		"What does it change for the wallets that take it?":             false,
		"Which changes to its fees does the vote on the token bring?":   false,
	} {
		if asksNames(question) != want {
			t.Errorf("%q asks for names: %v, want %v", question, !want, want)
		}
	}
}

// Which wallets is answered by a fact that names one, and not by one that
// names what the question names itself. What may be a name is taken for one.
func TestWhichIsAnsweredByAName(t *testing.T) {
	t.Parallel()
	small := map[string]bool{"external": true, "users": true, "both": true}
	st := &state{res: &store.Research{}, titles: map[string]string{}, written: func(w string) ways {
		if small[strings.ToLower(w)] {
			return ways{small: 9, capital: 2}
		}
		return ways{}
	}}
	q := store.Question{Text: "Which specific wallets or platforms will take JPYSC after January 6?"}
	for quote, want := range map[string]bool{
		"External support means users can send JPYSC to self-custody wallets and to platforms of other providers.": false,
		"Users can move it from January 6, in USD too.":                                                            false,
		"Both kinds of wallet take it, and so will other platforms.":                                               false,
		"External support starts with MetaMask.":                                                                   true,
		"Rabby takes the coin from the first day.":                                                                 true,
		"The coin can be sent to ether.fi and other platforms.":                                                    true,
		"You can hold it in @rainbowdotme from today.":                                                             true,
		"It is swapped for ether on the way.":                                                                      true,
		"The coin can be sent to 0x6b17 alone.":                                                                    true,
		"JPYSC Opens To External Wallets":                                                                          true,
	} {
		if got := st.about(store.Fact{Quote: quote, Page: "https://a.example/b"}, q); got != want {
			t.Errorf("%q answers %q: %v, want %v", quote, q.Text, got, want)
		}
	}
	tickers := store.Question{Text: "Which specific tickers made up the fifteen tickers generating $77.07 billion?"}
	if st.about(store.Fact{Quote: "Fifteen tickers generated $77.07 billion in spot volume from January through Dec. 13, 2026.", Page: "https://a.example/b"}, tickers) {
		t.Error("the tickers are answered by how many there are")
	}
	before := store.Fact{Before: "MetaMask is the first.", Quote: "Users can send the coin to it.", Page: "https://a.example/b"}
	if !st.about(before, q) {
		t.Error("a fact whose sentence before names the wallet does not answer which it is")
	}
}
