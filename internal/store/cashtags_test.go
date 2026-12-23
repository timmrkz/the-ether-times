package store

import "testing"

// A rewording of Tim's words gets the $ and the @ of his back where the
// name still stands, each once, and nothing else in it changes.
func TestARewordingGetsHisMarksBack(t *testing.T) {
	t.Parallel()
	tags := Tags{
		{ID: 1, Name: "Securitize", X: "Securitize"},
		{ID: 2, Name: "Ethereum Foundation", X: "ethereumfndn"},
		{ID: 3, Name: "Base", X: "base"},
	}
	for _, tc := range []struct{ name, his, text, want string }{
		{"a cashtag", "It pays in $USDC.", "Payment is in USDC, and USDC alone.", "Payment is in $USDC, and USDC alone."},
		{"a cashtag kept", "It pays in $USDC.", "USDC pays, $USDC it is.", "USDC pays, $USDC it is."},
		{"a cashtag kept in small letters", "It pays in $USDC.", "USDC pays, $usdc it is.", "USDC pays, $usdc it is."},
		{"no part of a longer name", "The $ETH fund.", "wETH and ETHFI and stETH.", "wETH and ETHFI and stETH."},
		{"after a longer name", "The $ETH fund.", "stETH follows ETH.", "stETH follows $ETH."},
		{"a name that is gone", "The $ETH fund.", "The fund.", "The fund."},
		{"money is no cashtag", "It took $12 million.", "It took 12 million.", "It took 12 million."},
		{"a tag by its name", "@ethereumfndn backs it.", "The Ethereum Foundation backs it.", "The @ethereumfndn backs it."},
		{"a tag by its handle", "@ethereumfndn backs it.", "Backed by ethereumfndn.", "Backed by @ethereumfndn."},
		{"a handle that is an everyday word", "@base lowers it.", "Base cut the base fee.", "@base cut the base fee."},
		{"no part of an address", "$STRK is listed.", "See x.com/STRK.", "See x.com/STRK."},
		{"a tag kept", "@Securitize takes it.", "Securitize, or @Securitize, takes it.", "Securitize, or @Securitize, takes it."},
		{"the one tag a draft has", "@Securitize and @ethereumfndn.", "Ethereum Foundation and Securitize.", "Ethereum Foundation and @Securitize."},
		{"both", "@Securitize takes $USDC.", "USDC goes to Securitize.", "$USDC goes to @Securitize."},
	} {
		if got := Marked(tc.his, tc.text, tags); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
