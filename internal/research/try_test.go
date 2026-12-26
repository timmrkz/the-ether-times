package research

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// A question research left open is asked again on a page of its own: by the
// note of the page first, then in all of its text, and with no page by what
// the story's file holds. No other page is read, and the story stays as it was.
func TestAQuestionIsTriedAgainOnPagesOfItsOwn(t *testing.T) {
	t.Parallel()
	const spec, asks = "https://spec.example/devnet", "What is the gas limit of devnet 3?"
	const limit = "The devnet 3 gas limit is 150 million."
	page := Page{Title: "Devnet 3 in numbers", Text: limit, Whole: limit}
	none := func(string) string { return `{"facts":[],"links":[]}` }
	says := func(answer string) func(string) string {
		return func(user string) string {
			if !strings.Contains(user, asks) {
				t.Errorf("asked without the question:\n%s", user)
			}
			return answer
		}
	}
	for name, c := range map[string]struct {
		links              []string
		note, check, again func(string) string
		want, page         string
		looked, failed     bool
	}{
		"its note keeps the answer": {links: []string{spec},
			note:  says(`{"facts":[{"quote":"` + limit + `","answers":[3]}],"links":[]}`),
			check: says(`{"open":[{"question":3,"says":"150 million","facts":[8]}]}`), want: limit, page: spec},
		"its note misses it and the look finds it": {links: []string{spec}, note: says(none("")),
			check: says(`{"open":[]}`), again: func(user string) string {
				var n int
				for l := range strings.Lines(user) {
					if strings.Contains(l, limit) {
						_, _ = fmt.Sscanf(l, "%d.", &n)
					}
				}
				return says(fmt.Sprintf(`{"q1":{"from":%d,"says":"150 million","misses":"nothing","answers":"yes"}}`, n))(user)
			}, want: limit, page: spec, looked: true},
		"nobody finds it":  {links: []string{spec}, note: says(none("")), check: says(`{"open":[]}`), again: says(`{"q1":{"from":1,"says":"","misses":"the limit","answers":"no"}}`), page: spec},
		"its file has it":  {check: says(`{"open":[{"question":3,"says":"150 million","facts":[7]}]}`), want: "The devnet has a gas limit of 150 million"},
		"the page is gone": {links: []string{"https://gone.example/p"}, note: says(none("")), check: says(`{"open":[]}`), again: says(`{"q1":{"from":1,"says":"","misses":"the limit","answers":"no"}}`), page: "https://gone.example/p", failed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := researched()
			// It was read before, for another question, and is noted again.
			s.Research.Questions[2].State, s.Research.Questions[2].Answer = store.QuestionDead, nil
			before := fmt.Sprintf("%+v", *s.Research)
			m := &model{narrow: keepAll, plan: noPlan, note: c.note, check: c.check, again: c.again}
			var read []string
			run := Run{Model: m.ask, Read: func(ctx context.Context, link string) (Page, error) {
				read = append(read, link)
				return pages{spec: page}.read(ctx, link)
			}}
			got, err := run.Try(t.Context(), s, items, 3, c.links)
			if err != nil {
				t.Fatal(err)
			}
			said := ""
			if len(got.Answer) == 1 {
				said = got.Answer[0].Quote
			}
			if said != c.want || got.Again != c.looked {
				t.Errorf("answered by %+v, by the look %v, want %q, %v", got.Answer, got.Again, c.want, c.looked)
			}
			if strings.Join(read, " ") != strings.Join(c.links, " ") {
				t.Errorf("read %q, want %q", read, c.links)
			}
			if len(got.Read) != len(c.links) || len(c.links) == 1 && (got.Read[0].Link != c.page || (got.Read[0].Failed != "") != c.failed) {
				t.Errorf("the trail says %+v", got.Read)
			}
			if fmt.Sprintf("%+v", *s.Research) != before {
				t.Error("the story's research was changed")
			}
		})
	}
	s, items := researched()
	if _, err := (Run{}).Try(t.Context(), s, items, 99, nil); err == nil {
		t.Error("a question the research does not have was tried")
	}
}
