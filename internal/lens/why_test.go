package lens

import "testing"

// A line goes on to what came before a move only where the one that moved is the one asked for, and went that way.
func TestTurnsGoesByWhoMovedAndWhichWay(t *testing.T) {
	f := &Forms{counts: map[string]float64{}, of: map[string]float64{"opened": 9, "said": 9}}
	m := Moved{Of: []string{"orbix"}, Also: [][]string{{"orb"}}}
	way := map[string]bool{"rose": true, "fell": false}
	for text, want := range map[string]string{
		"ORB rose 5% after Lumen said it opened a factory.":                    "Lumen said it opened a factory",
		"ORB fell 5% after Lumen said it opened a factory.":                    "",
		"Unlike ORB, Lumen rose 5% after Norway said it opened a factory.":     "",
		"ORB rose 5% after the party.":                                         "",
		"ORB is up 40% in a day, after Lumen said it is ready for a new home.": "Lumen said it is ready for a new home",
	} {
		h := hang(hangSafely(text))
		h.done()
		got := ""
		if k := h.turns(m, f, way, "40"); k > 0 {
			got = after(text, h.keys, k, h.ends(k))
		}
		if got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
