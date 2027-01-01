package lab

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"ethertimes/internal/stories"
)

// light tells stories of past briefs from the new memory, to see whether it flies, as the user asked
// on 1 January 2027: "so that we can try out the whole thing in its rough shape".
var light = Test{
	Key:     "light",
	Tab:     "Light",
	Name:    "Does the new memory tell a story by itself?",
	Does:    "Pours every post and page the app kept into one memory of words, learns from the briefs you sent before, and lets the light of each story tell it. Your language model only makes a paragraph of each first blurb.",
	Costs:   "No cost, it writes to no story",
	Seconds: 15,
	Says:    Words{Told: "Told"},
	Head:    "First blurb",
	Means:   "Told is a story the light told. Many lines are still broken or wrong.",
	Cases: []Case{
		{1, "2026-12-29", "e46d7a5c21262c5a"},
		{2, "2026-12-29", "53e0d23355f31e8f"},
		{3, "2026-12-29", "725874e6c236161b"},
		{4, "2026-12-29", "542c7ce7ba431f36"},
		{5, "2026-12-29", "3768cc73500500e5"},
		{6, "2026-12-29", "4376d20ee2b6f794"},
		{7, "2026-12-30", "590db49e33a51208"},
		{8, "2026-12-30", "4b90d62189e519d1"},
		{9, "2026-12-30", "c11c64b605eeae0d"},
		{10, "2026-12-30", "b7e43bebdc13c767"},
		{11, "2026-12-30", "c788d170d0c9f5ac"},
		{12, "2026-12-30", "a84089a9eb637fa3"},
		{13, "2026-12-28", "b945d98db8bf1fba"},
	},
	Try: shine,
}

func shine(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
	told, err := l.Lenses.Shine(ctx, l.Store, l.Store.Home(a.Case.Brief, a.Case.Story), a.Case.Story)
	if err != nil {
		return Outcome{}, err
	}
	if told.Written, err = paragraph(ctx, l.Model, told.Blurb); err != nil {
		return Outcome{}, err
	}
	if told.SentencesWritten, err = paragraph(ctx, l.Model, told.Sentences); err != nil {
		return Outcome{}, err
	}
	return Outcome{Came: Told, Said: told.Blurb, Light: &told}, nil
}

// paragraph has the writer make one of the first blurb, with nothing else to go by, in the words the
// user asked for it on 1 January 2027.
func paragraph(ctx context.Context, model stories.Model, blurb string) (string, error) {
	if strings.TrimSpace(blurb) == "" {
		return "", nil
	}
	said, err := model(ctx, stories.Ask{
		Name:   "the paragraph of a first blurb",
		System: "Rewrite this so that it's a nice little paragraph. That's all, nothing else.",
		User:   blurb,
		Schema: `{"type":"object","additionalProperties":false,"required":["paragraph"],"properties":{"paragraph":{"type":"string","minLength":1,"maxLength":900}}}`,
		// A paragraph is no longer than what it is made of, and then some.
		MaxTokens: 400,
		// Always its likeliest words, so two paragraphs differ by their writers and not by chance.
		Temperature: new(0.0),
	})
	if err != nil {
		return "", err
	}
	var out struct {
		Paragraph string `json:"paragraph"`
	}
	if err := json.Unmarshal([]byte(said), &out); err != nil {
		return "", fmt.Errorf("the writer's paragraph could not be read: %w", err)
	}
	return out.Paragraph, nil
}
