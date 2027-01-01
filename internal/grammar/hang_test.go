package grammar

import (
	"strings"
	"testing"
)

// Every word hangs on the one it belongs to, and the doer on its act.
func TestAWordHangsOnWhatItBelongsTo(t *testing.T) {
	t.Parallel()
	said := "The client cut its archive in half."
	words := Hang(said)
	if got := len(Words(said)); len(words) != got {
		t.Fatalf("%d words hang, the sentence has %d", len(words), got)
	}
	on := map[string]string{}
	for _, w := range words {
		if said[w.From:w.To] != w.Text {
			t.Errorf("%q stands at %q", w.Text, said[w.From:w.To])
		}
		to := "nothing"
		if w.On >= 0 {
			to = words[w.On].Text
		}
		on[w.Text] = w.As + " " + to
	}
	for word, want := range map[string]string{"client": "nsubj cut", "archive": "obj cut", "its": "nmod:poss archive", "cut": "root nothing"} {
		if on[word] != want {
			t.Errorf("%s hangs as %q, not %q", word, on[word], want)
		}
	}
	if Hang("") != nil || Hang(strings.Repeat("word ", MostWords+1)) != nil {
		t.Error("nothing and a line too long to read hang on something")
	}
}
