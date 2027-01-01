package stories

import (
	"slices"
	"testing"
)

// Memory and research read pages by their sentences, and "Mt." alone tells nothing of Gox.
func TestAShortFormEndsNoSentence(t *testing.T) {
	text := "Sen. Warren and Rep. Hill read H.R. 1919. J.P. Morgan and Mt. Gox did not. Acme Pte. Ltd. pays on Dec. 26."
	want := []string{"Sen. Warren and Rep. Hill read H.R. 1919.", "J.P. Morgan and Mt. Gox did not.", "Acme Pte. Ltd. pays on Dec. 26."}
	if got := Sentences(text); !slices.Equal(got, want) {
		t.Errorf("the sentences are %q, want %q", got, want)
	}
}
