package reader

import (
	_ "embed"
	"encoding/json"
	"testing"
)

// piecesJSON is texts and the pieces the makers' own program cuts them into.
//
//go:embed testdata/pieces.json
var piecesJSON []byte

// testdata/pieces.json is what the tokenizer of the model's makers gave for each text,
// Hugging Face transformers 5.27.1, recorded on 30 December 2026. The long texts are from
// SQuAD 2.0, CC BY-SA 4.0.
func TestATextIsCutAsTheModelWasTaught(t *testing.T) {
	t.Parallel()
	var cases []struct {
		Text string
		IDs  []int
		At   [][2]int
	}
	if err := json.Unmarshal(piecesJSON, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		got := cut(c.Text)
		if len(got) != len(c.IDs) {
			t.Errorf("%q is cut into %v, want %v", c.Text, got, c.IDs)
			continue
		}
		for i, p := range got {
			if p != (piece{c.IDs[i], c.At[i][0], c.At[i][1]}) {
				t.Errorf("%q: piece %d is %v, want %d at %v", c.Text, i, p, c.IDs[i], c.At[i])
			}
		}
	}
}
