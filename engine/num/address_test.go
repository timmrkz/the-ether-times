package num

import "testing"

func TestAnAddressIsCutShort(t *testing.T) {
	t.Parallel()
	const whole = "0xa507acb70a78c5cf7acf3367ccd0c121ec3886b1"
	for in, want := range map[string]string{
		"Address " + whole + " got it, from (" + whole + ").": "Address 0xa507…86b1 got it, from (0xa507…86b1).",
		"https://etherscan.io/address/" + whole:               "https://etherscan.io/address/" + whole,
		// A transaction's hash is longer.
		whole + "0123456789abcdef01234567": whole + "0123456789abcdef01234567",
		whole:                              "0xa507…86b1",
	} {
		if got := CutAddresses(in); got != want {
			t.Errorf("%q is cut to %q, want %q", in, got, want)
		}
	}
}
