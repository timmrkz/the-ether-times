package runes

import "testing"

func TestStyledLettersAreReadAsPlainOnes(t *testing.T) {
	for in, want := range map[string]string{
		"fees 𝗯𝗲𝗹𝗼𝘄 𝟲𝟴 𝗴𝘄𝗲𝗶, $𝟮𝟬𝟬 𝐦𝐢𝐥𝐥𝐢𝐨𝐧, 𝟽𝟹.𝟺 %": "fees below 68 gwei, $200 million, 73.4 %",
		// Unicode keeps a few of these letters elsewhere.
		"𝑤ℎ𝑦 𝒜ℬ𝒞 now": "why ABC now",
		// Signs that only look near to them stay.
		"ℹ️ over ℝ, 10² m, ½, Kraken™": "ℹ️ over ℝ, 10² m, ½, Kraken™",
	} {
		if got := Unstyled(in); got != want {
			t.Errorf("Unstyled(%q) = %q, want %q", in, got, want)
		}
	}
}
