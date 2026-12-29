package stories

import "testing"

func FuzzParseEvent(f *testing.F) {
	f.Add(`[[0.2,0.8]]`)
	f.Add(`[[0,0]]`)
	f.Add(`{}`)
	f.Fuzz(func(t *testing.T, answer string) {
		if sure, err := ParseEvent(answer); !(sure >= 0 && sure <= 1) || err != nil && sure != 0 {
			t.Errorf("%q is read as %v, %v", answer, sure, err)
		}
	})
}
