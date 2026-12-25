package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// sure is one piece of an answer as llama-server streams it when it is asked
// how likely each was: the piece, and how likely each of could was there.
func sure(piece string, could map[string]float64) string {
	top := []map[string]any{}
	for t, p := range could {
		top = append(top, map[string]any{"token": t, "logprob": math.Log(p)})
	}
	event, err := json.Marshal(map[string]any{"choices": []any{map[string]any{
		"delta":    map[string]any{"content": piece},
		"logprobs": map[string]any{"content": []any{map[string]any{"token": piece, "logprob": 0, "top_logprobs": top}}},
	}}})
	if err != nil {
		panic(err)
	}
	return "data: " + string(event) + "\n\n"
}

// A question that names its choices is answered with how likely each was at
// every place one stands, whichever was written, however the server cuts
// them into pieces, and what could not stand there counts for nothing.
func TestAskSaysHowSureTheModelWas(t *testing.T) {
	t.Parallel()
	var asked map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&asked)
		for _, e := range []string{
			sure(`{"checks":["`, nil),
			sure("right", map[string]float64{"right": 0.6, "wrong": 0.2, "The": 0.2}),
			sure(`","`, map[string]float64{`","`: 1}),
			sure("un", map[string]float64{"un": 0.5, "right": 0.5}),
			sure("said", map[string]float64{"said": 1}),
			sure(`", "`, nil),
			sure("wrong", map[string]float64{"wrong": 1}),
			sure(`"]}`, nil),
		} {
			fmt.Fprint(w, e)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	a, err := askEngine().Ask(context.Background(), Options{LLMURL: server.URL}, Question{MaxTokens: 30, Choices: []string{"right", "wrong", "unsaid"}})
	if err != nil {
		t.Fatal(err)
	}
	want := [][]float64{{0.75, 0.25, 0}, {0.5, 0, 0.5}, {0, 1, 0}}
	if !slices.EqualFunc(a.Odds, want, func(got, want []float64) bool {
		return slices.EqualFunc(got, want, func(a, b float64) bool { return math.Abs(a-b) < 1e-9 })
	}) {
		t.Errorf("the odds are %v, want %v", a.Odds, want)
	}
	if a.Text != `{"checks":["right","unsaid", "wrong"]}` || asked["logprobs"] != true || asked["top_logprobs"] != 20.0 {
		t.Errorf("the answer %q to %v", a.Text, asked)
	}
}

// A word that is a choice counts only where it is the whole of a value, not
// among other words or as a key.
func TestOnlyAWholeValueIsAChoice(t *testing.T) {
	t.Parallel()
	var written []token
	for _, piece := range []string{`{"no":[{"lines":"`, "no", " fee", `","same":"`, "yes", `"},{"lines":"yes`, ` it is","same"`, `:"`, "no", `"}]}`} {
		w := token{Token: piece}
		if err := json.Unmarshal([]byte(`[{"token":"`+strings.ReplaceAll(piece, `"`, "")+`","logprob":0}]`), &w.Top); err != nil {
			t.Fatal(err)
		}
		written = append(written, w)
	}
	if got := odds(written, []string{"yes", "no"}); !slices.EqualFunc(got, [][]float64{{1, 0}, {0, 1}}, slices.Equal) {
		t.Errorf("the odds are %v, want yes and then no", got)
	}
	// A server that leaves them out does not make its word a sure one.
	written[4].Top = nil
	if got := odds(written, []string{"yes", "no"}); got != nil {
		t.Errorf("the odds are %v, want none", got)
	}
}

// A whole number is a choice where it is the value of a key, like the
// judge's score, not in a list and not as part of a longer number.
func TestAWholeNumberIsAChoice(t *testing.T) {
	t.Parallel()
	var written []token
	for _, w := range []struct{ piece, top string }{
		{`{"items":[`, "x"}, {"3", "3"}, {`],"year":`, "x"}, {"2", "2"}, {"026", "026"}, {`,"score":`, "x"}, {" 4", " 4"}, {`}`, "x"},
	} {
		written = append(written, token{Token: w.piece})
		if err := json.Unmarshal([]byte(`[{"token":"`+w.top+`","logprob":0},{"token":"5","logprob":0}]`), &written[len(written)-1].Top); err != nil {
			t.Fatal(err)
		}
	}
	if got := odds(written, []string{"1", "2", "3", "4", "5"}); !slices.EqualFunc(got, [][]float64{{0, 0, 0, 0.5, 0.5}}, slices.Equal) {
		t.Errorf("the odds are %v, want the score's alone, 4 as likely as 5", got)
	}
}
