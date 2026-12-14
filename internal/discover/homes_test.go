package discover

import "testing"

// A maker is counted by its name, however the model wrote it around the
// name, and a name that is only "the team" is no maker.
func TestAMakerIsCountedByItsName(t *testing.T) {
	for name, want := range map[string]string{
		"Gattaca":              "gattaca",
		"the Gattaca team":     "gattaca",
		"The Lighthouse Team.": "lighthouse",
		"Sigma Prime":          "sigma prime",
		"LambdaClass (Lambda)": "lambdaclass lambda",
		"the team":             "",
		"  ":                   "",
		"Teamwork Labs":        "teamwork labs",
	} {
		if got := makerKey(name); got != want {
			t.Errorf("%q counts as %q, want %q", name, got, want)
		}
	}
}
