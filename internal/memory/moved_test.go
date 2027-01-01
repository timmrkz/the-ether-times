package memory

import (
	"maps"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A dashboard's finding says in words and values what moved, and a story with an article in it is told from that.
func TestAFindingIsReadAsTheMoveItTells(t *testing.T) {
	t.Parallel()
	it := store.Item{ID: "number", Kind: "finding", URL: "https://board.example/fees", Author: "Weekly fees of Vaultco", About: "Vaultco",
		Title:  "Weekly fees of Vaultco up 300 % in a week",
		Text:   "Weekly fees of Vaultco stood at $40,000 on 20 December 2026. A week before: $10,000.",
		Series: &store.Series{First: time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC), Values: []float64{10000, 10000, 10000, 10000, 10000, 10000, 25000, 40000}}}
	s := store.Story{Items: []string{"number"}}
	m, ok := movedIn(store.Brief{Items: []store.Item{it}}, s)
	if !ok {
		t.Fatal("it tells no move")
	}
	if m.From != "$10,000" || m.To != "$40,000" || m.Took != "a week" || m.Times != 4 {
		t.Errorf("it went from %q to %q in %q, %v times", m.From, m.To, m.Took, m.Times)
	}
	if want := map[string]float64{"2026-12-19": 1, "2026-12-20": 1}; !maps.Equal(m.Days, want) || m.Began.Day() != 19 {
		t.Errorf("its days are %v from %v, want %v", m.Days, m.Began, want)
	}
	if !m.Board("https://board.example/other") || m.Board("https://news.example/one") {
		t.Error("the dashboard's own pages and the news are taken for each other")
	}
	post := store.Item{ID: "post", Kind: "post"}
	if _, ok := movedIn(store.Brief{Items: []store.Item{it, post}}, store.Story{Items: []string{"number", "post"}}); ok {
		t.Error("a story somebody wrote of is told as a number alone")
	}
	it.About = ""
	if _, ok := movedIn(store.Brief{Items: []store.Item{it}}, s); ok {
		t.Error("nobody knows whose number it is, and it is told")
	}
}
