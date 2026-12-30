package stories

import (
	"context"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

func TestTheSentenceThatAnswersIsPicked(t *testing.T) {
	t.Parallel()
	sentences := []string{"The vote opened in March.", "The bridge lost\nits keys."}
	for answer, want := range map[string]int{"[[0.1,0.2,0.7]]": 1, "[[0.35,0.2,0.45]]": Unsure, "[[0.9,0.1,0.0]]": -1} {
		var asked Ask
		at, sure, err := AnswerOf(t.Context(), func(_ context.Context, a Ask) (string, error) { asked = a; return answer, nil }, "The bridge\nopens again", "What did the\nbridge lose?", sentences)
		if err != nil || at != want || sure <= 0 {
			t.Errorf("%s picks %d, sure %v, %v, want %d", answer, at, sure, err, want)
		}
		if !strings.Contains(asked.User, "The news: The bridge opens again\nThe question: What did the bridge lose?\n") || !strings.Contains(asked.User, "b. The bridge lost its keys.\n") || len(asked.Choices) != 3 {
			t.Errorf("the model is asked %q of %q", asked.User, asked.Choices)
		}
	}
}

// What answers a question the story raised reaches Write, word for word with its
// page and day, the two surest, and only what nothing else it reads says.
func TestWriteIsHandedWhatAnswersAnOpenQuestion(t *testing.T) {
	t.Parallel()
	day := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	fact := func(id int, quote string) store.Fact {
		return store.Fact{ID: id, Quote: quote, Page: "https://news.example/vote"}
	}
	of := func(best int, sure float64) store.Question {
		return store.Question{ID: best, Text: "What of it?", Own: true, State: store.QuestionAnswered, Best: best, Sure: sure, Day: day}
	}
	unnamed, unsaid, open := fact(5, "Somebody else lost more."), of(6, 1), of(7, 1)
	unnamed.Unnamed, unsaid.Unsaid, open.State = []string{"The bridge"}, true, store.QuestionOpen
	s := store.Story{ID: "s", Items: []string{"i"}, Research: &store.Research{
		Facts:     []store.Fact{fact(1, "It holds $4 million."), fact(2, "Acme runs it."), fact(3, "It opened in 2024."), fact(4, "The bridge opens again."), unnamed, fact(6, "Nobody knows."), fact(7, "Not checked.")},
		Questions: []store.Question{of(1, 0.6), of(2, 0.9), of(3, 0.7), of(4, 1), of(5, 1), unsaid, open},
	}}
	items := map[string]store.Item{"i": {ID: "i", Title: "News of today", Text: "The bridge  opens again."}}
	text, give := sourcesText(s, items, nil, true)
	want := answersHead + "\nnews.example on 19 December 2026: \"Acme runs it.\"\nnews.example on 19 December 2026: \"It opened in 2024.\"\n"
	if !strings.Contains(text, want) || strings.Contains(text, "$4 million") || strings.Contains(text, "lost more") || strings.Contains(text, "Nobody") || strings.Contains(text, "Not checked") {
		t.Errorf("the sources read:\n%s", text)
	}
	if strings.Count(text, "opens again") != 1 {
		t.Errorf("what the item says is said twice:\n%s", text)
	}
	// The user pressed Right on it, so it answers whoever its page names.
	s.Research.Questions[4].Was = &store.Guided{}
	if text, _ := sourcesText(s, items, nil, true); !strings.Contains(text, "Somebody else lost more.") {
		t.Errorf("what the user said is right does not reach Write:\n%s", text)
	}
	// "It opened in 2024" says of nobody what opened, and the title of its page does.
	s.Research.Trail = []store.Read{{Link: "https://news.example/vote", Title: "The bridge's\nlong year"}}
	if text, _ := sourcesText(s, items, nil, true); !strings.Contains(text, "news.example on 19 December 2026, under the title \"The bridge's long year\": \"Acme runs it.\"\n") {
		t.Errorf("an answer stands without its page's title:\n%s", text)
	}
	// One memory or a tool gave comes of no page this run read, so its title stands with it.
	s.Research.Trail = nil
	s.Research.Questions[0].Held = []store.Sentence{{Words: "Acme runs it.", Page: "https://news.example/vote", Title: "Acme's roadmap"}}
	if text, _ := sourcesText(s, items, nil, true); !strings.Contains(text, "news.example on 19 December 2026, under the title \"Acme's roadmap\": \"Acme runs it.\"\n") {
		t.Errorf("an answer from memory stands without its page's title:\n%s", text)
	}
	// What was read off an earlier brief stands as the page it came from said it, under that
	// page's title and never under the headline the app gave it then.
	s.Research.Trail = append(s.Research.Trail, store.Read{Link: "brief:2026-12-18/a", Title: "The Ether Times of 2026-12-18: Acme wins"})
	s.Research.Facts[1] = store.Fact{ID: 2, Quote: "(news) \"Acme runs it.\"", Page: "brief:2026-12-18/a", First: &store.Known{Quote: "Acme runs it.", Page: "https://first.example/acme", Title: "Who runs it", Day: day.AddDate(0, 0, -2)}}
	if text, _ := sourcesText(s, items, nil, true); !strings.Contains(text, "\nfirst.example on 17 December 2026, under the title \"Who runs it\": \"Acme runs it.\"\n") {
		t.Errorf("an answer an earlier brief kept does not reach Write:\n%s", text)
	}
	// A likely answer stays out, and what was picked for this news comes after the answers.
	s.Research.Questions = s.Research.Questions[6:]
	s.Research.Questions[0].Likely = true
	if text, _ := sourcesText(s, items, nil, true); strings.Contains(text, "Not checked.") {
		t.Errorf("an answer of one source reaches Write:\n%s", text)
	}
	s.Research.Facts[2].Joins = store.JoinsAdds
	if text, _ := sourcesText(s, items, nil, true); !strings.Contains(text, "It opened in 2024.") {
		t.Errorf("what adds to the news does not reach Write:\n%s", text)
	}
	if len(give) == 0 || !strings.Contains(give[0].text, "Acme runs it") {
		t.Errorf("what gives way first is %+v", give)
	}
}
