package lab

import (
	"context"
	"fmt"
	"strings"

	"ethertimes/internal/store"
)

// The three ways a story is drafted.
const (
	newsAlone = "The news alone"
	allLinks  = "All answers"
	oneLink   = "One answer a draft"
)

// links tries what the drafts are given of the pages that do not tell the news but
// answer a question it raises: nothing, all such answers together, or one for each
// draft, which then holds nothing it could mix up with another. The cases are
// stories of the last days whose research answered a question of its own on such
// a page, none of them with a note of the user.
var links = Test{
	Key: "links", Tab: "Answers by a link",
	Name:  "Do drafts get better by one answer from another page, tied to the news by a question?",
	Does:  "Writes 7 of your past stories in three ways: from the pages that tell the news alone, with every answer research found elsewhere, and with one such answer a draft. Your stories stay as they are.",
	Costs: "Costs nothing.", Seconds: 170,
	Says: Words{Told: "Written", Whole: "No answer"}, Head: "Answers",
	Means: "Written is a story with drafts in the three ways, under the table. No answer is a story where no page answers a question of it for sure, so all three ways would be the same and nothing is written. Each way is written once, so a small difference may be chance.",
	Cases: []Case{
		{1, "2026-12-28", "2685c3310167691b"},
		{2, "2026-12-26", "9036405df9587ff7"},
		{3, "2026-12-27", "8dd668ca8e64c999"},
		{4, "2026-12-28", "1f2fd8da1f04040b"},
		{5, "2026-12-28", "f15588034d5eca7b"},
		{6, "2026-12-28", "739a3bfd1e3a334c"},
		{7, "2026-12-27", "06a72646e0d1e0fe"},
	},
	Try: tryLinks,
}

func tryLinks(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
	s, err := l.Ready(ctx, a.Brief, a.Story)
	if err != nil {
		return Outcome{}, err
	}
	found := s.Research.Links
	if len(found) == 0 {
		return Outcome{Came: Whole}, nil
	}
	said := make([]string, len(found))
	for i, link := range found {
		said[i] = fmt.Sprintf("%d. %s %q %s", i+1, link.Question, link.Says, link.Page)
	}
	o := Outcome{Came: Told, Said: strings.Join(said, "\n")}
	alone, none := s, *s.Research
	none.Links = nil
	alone.Research = &none
	for _, w := range []struct {
		name  string
		s     store.Story
		apart bool
	}{{newsAlone, alone, false}, {allLinks, s, false}, {oneLink, s, true}} {
		drafts, err := l.Draft(ctx, a.Brief, w.s, a.Day, w.apart)
		if err != nil {
			return o, fmt.Errorf("%s: %w", w.name, err)
		}
		way := Way{Name: w.name}
		for _, d := range drafts {
			way.Drafts = append(way.Drafts, Written{Headline: d.Headline, Blurb: d.Blurb})
		}
		o.Ways = append(o.Ways, way)
	}
	return o, nil
}
