package stories

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A maker's page is its own only when the model says so with a sentence
// the page has: a quote it made up, or no answer on whose page it is,
// does not fit, and is asked once more.
func TestAMakersOwnPageIsToldByASentenceItHas(t *testing.T) {
	page := Page{Link: "https://gattaca.com/blog", Title: "The Gattaca blog", At: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		Text: "We are Gattaca, and this is where we write about our work on Ethereum block building."}
	ask := HomeAsk("Gattaca", page)
	for _, want := range []string{"Who we look for: Gattaca", "Address: https://gattaca.com/blog", "Published: 12 December 2026", "We are Gattaca"} {
		if !strings.Contains(ask.User, want) {
			t.Errorf("the question lacks %q: %q", want, ask.User)
		}
	}
	for _, c := range []struct {
		answer string
		want   Home
		fits   bool
	}{
		{`{"sentence":"We are Gattaca, and this is where we write about our work","own":true}`, Home{true, "We are Gattaca, and this is where we write about our work"}, true},
		{`{"sentence":"The Gattaca blog","own":false}`, Home{false, "The Gattaca blog"}, true},
		{`{"sentence":"This is Gattaca's own site.","own":true}`, Home{}, false},
		{`{"sentence":"We are Gattaca"}`, Home{}, false},
	} {
		got, err := ParseHome(c.answer, page)
		if (err == nil) != c.fits || got != c.want {
			t.Errorf("%s: got %+v, %v", c.answer, got, err)
		}
	}
	m, asked := answers(`{"sentence":"Gattaca's home","own":true}`, `{"sentence":"The Gattaca blog","own":true}`)
	if h, err := JudgeHome(context.Background(), m, "Gattaca", page); err != nil || !h.Own || *asked != 2 {
		t.Errorf("judged %+v, %v after %d asks, want its own after asking once more", h, err, *asked)
	}
}

func FuzzParseHome(f *testing.F) {
	page := Page{Title: "The Gattaca blog", Text: "We are Gattaca."}
	f.Add(`{"sentence":"The Gattaca blog","own":true}`)
	f.Add(`{"sentence":"we are gattaca","own":false}`)
	f.Fuzz(func(t *testing.T, s string) {
		h, err := ParseHome(s, page)
		if err == nil && (!quotes(h.Sentence, page.Title, page.Text) || strings.ContainsAny(h.Sentence, "\n\r")) {
			t.Errorf("an answer that does not fit: %+v", h)
		}
	})
}
