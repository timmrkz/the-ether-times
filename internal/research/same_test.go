package research

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"testing"
)

// samePair is two questions with the points the embedding model gave their texts,
// recorded once and turned so that a few numbers hold every closeness among them.
type samePair struct {
	New   string `json:"new"`
	Known string `json:"known"`
	Sure  bool   `json:"sure"`
	// Chance is what the six signs came to when it was recorded, so each of them counts.
	Chance float64              `json:"chance"`
	Points map[string][]float32 `json:"points"`
}

// On the real disk: the pairs are recorded in testdata.
func samePairs(t *testing.T) []samePair {
	t.Helper()
	raw, err := os.ReadFile("testdata/same.json")
	if err != nil {
		t.Fatal(err)
	}
	var out []samePair
	if err := json.Unmarshal(raw, &out); err != nil || len(out) == 0 {
		t.Fatal(len(out), err)
	}
	return out
}

func (p samePair) embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		if out[i] = p.Points[text]; out[i] == nil {
			return nil, fmt.Errorf("no point was recorded for %q", text)
		}
	}
	return out, nil
}

// chance is how sure it is that the two are the same.
func (p samePair) chance(t *testing.T) float64 {
	t.Helper()
	a, b := poseOf(p.New), poseOf(p.Known)
	at, err := p.embed(t.Context(), []string{a.text, b.text})
	if err != nil {
		t.Fatal(err)
	}
	a.about, b.about = at[0], at[1]
	same, err := likeness(t.Context(), p.embed, a, []posed{b})
	if err != nil {
		t.Fatal(err)
	}
	return same[0]
}

// Some wordings of one question are surely the same, and no question is that asks
// something else in nearly the same words: what was recovered is not what was stolen. A
// rewording it is not sure of is left to the language model, as three of the five are.
func TestLookalikesAreNotTheSameQuestion(t *testing.T) {
	t.Parallel()
	for _, p := range samePairs(t) {
		if got := p.chance(t); got >= sameSure != p.Sure || math.Abs(got-p.Chance) > 0.01 {
			t.Errorf("%q and %q are the same for %.3f sure, want %.3f, surely: %v", p.New, p.Known, got, p.Chance, p.Sure)
		}
	}
}

// The very same words are the same question, and never is one with a number or a month
// the other lacks, however close the two lie.
func TestAnotherDayIsAnotherQuestion(t *testing.T) {
	t.Parallel()
	near := func(_ context.Context, texts []string) ([][]float32, error) {
		out := make([][]float32, len(texts))
		for i := range out {
			out[i] = []float32{1}
		}
		return out, nil
	}
	const asked = "How much did Lido earn in October 2026?"
	for other, want := range map[string]float64{
		"how much did lido earn in October 2026?":   1,
		"How much did Lido earn in Nov 2026?":       0,
		"How much did Lido earn in October 2025?":   0,
		"How much did Lido earn in 2026?":           0,
		"How much did Lido earn in 3 days of 2026?": 0,
	} {
		a, b := poseOf(asked), poseOf(other)
		a.about, b.about = []float32{1}, []float32{1}
		if got, err := likeness(t.Context(), near, a, []posed{b}); err != nil || got[0] != want {
			t.Errorf("%q is the same for %v sure, want %v, %v", other, got, want, err)
		}
	}
}

// A question about a name is no other question about it, and one asked in other words is
// the same.
func TestQuestionsOfOneStoryThatAskTheSame(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"What is Upshift?", "What did Upshift lose?", false},
		{"What is World Liberty Financial?", "How much did World Liberty Financial lose in the hack?", false},
		{"What is Upshift?", "What is the total value held in the vaults of Upshift?", false},
		{"Who launched Upshift?", "When did Upshift launch?", false},
		{"How much did Upshift lose?", "Who made Upshift lose its deposits?", false},
		{"Which attacker drained the vault of Upshift?", "Why did an attacker drain the vault of Upshift?", false},
		{"What is Upshift?", "What exactly is Upshift?", true},
		{"Who hacked the Upshift vault?", "Which attackers hacked the vault of Upshift in December?", true},
		{"How much did Upshift lose?", "How much money did Upshift lose in the hack?", true},
	} {
		if alike(c.a, c.b) != c.want || alike(c.b, c.a) != c.want {
			t.Errorf("%q and %q ask the same: %v, want %v", c.a, c.b, !c.want, c.want)
		}
	}
}
