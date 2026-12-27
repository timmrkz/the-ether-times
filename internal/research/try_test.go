package research

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"ethertimes/engine"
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
	// Long enough to be known again under another link, and of other news.
	const acme = "https://acme.example/report"
	words := strings.Repeat("Acme opened a new office by the river and hired more people for it this year. ", 30)
	other := Page{Title: "The year of Acme", Text: words, Whole: words}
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
		aside, wrong       string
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
		"other news is read here, though a run leaves it, and read before it is read again": {links: []string{acme}, note: says(none("")), check: says(`{"open":[]}`), page: acme, aside: acme},
		"the check fails and nobody finds it":                                               {links: []string{spec}, note: says(none("")), check: says(`no`), again: says(`{"q1":{"from":1,"says":"","misses":"the limit","answers":"no"}}`), page: spec, wrong: "its check of the questions"},
		"the look fails":                                                                    {links: []string{spec}, note: says(none("")), check: says(`{"open":[]}`), again: says(`no`), page: spec, wrong: "its look through what was read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := researched()
			s.Headline = "Nethermind joins Devnet 3 first"
			// It was read before, for another question, and is noted again.
			s.Research.Questions[2].State, s.Research.Questions[2].Answer = store.QuestionDead, nil
			s.Research.Trail = append(s.Research.Trail, store.Read{Link: acme + "/2026", Print: fingerprint(words), Turn: 2},
				store.Read{Link: acme, Other: true, Turn: 2, Lead: &store.Lead{Why: "a link of the page", Step: 1, For: []int{1}}})
			before := fmt.Sprintf("%+v", *s.Research)
			m := &model{narrow: keepAll, plan: noPlan, note: c.note, check: c.check, again: c.again}
			var read []string
			run := Run{Model: m.ask, Read: func(ctx context.Context, link string) (Page, error) {
				read = append(read, link)
				return pages{spec: page, acme: other}.read(ctx, link)
			}}
			got, err := run.Try(t.Context(), s, items, 3, c.links, false)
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
			if len(got.Read) == 1 && got.Read[0].Note != "" {
				t.Errorf("the page was left unread, %s", got.Read[0].Note)
			}
			if strings.Join(got.Aside, " ") != c.aside || strings.Join(got.Wrong, " ") != c.wrong {
				t.Errorf("a run would leave %q, and %q went wrong, want %q and %q", got.Aside, got.Wrong, c.aside, c.wrong)
			}
			if fmt.Sprintf("%+v", *s.Research) != before {
				t.Error("the story's research was changed")
			}
		})
	}
	s, items := researched()
	if _, err := (Run{}).Try(t.Context(), s, items, 99, nil, false); err == nil {
		t.Error("a question the research does not have was tried")
	}
}

// With whole, the model is shown every sentence of a page, also the one that
// shares no word with the question, which lookAgain never shows it. It is asked
// three times, the first counts, and each is told, so an answer that comes and
// goes is seen.
func TestAQuestionIsTriedOnAWholePage(t *testing.T) {
	t.Parallel()
	const spec, limit = "https://spec.example/devnet", "Blocks there stop at 150 million."
	page := Page{Title: "Devnet 3 in numbers", Text: "Devnet 3 is a network for tests.",
		Whole: strings.Repeat("The gas limit of devnet 3 is told below. ", 3) + "What is a gas limit? Devnet 3 has one. Who sets the gas limit? Devnet 3 is new. Is the gas limit of devnet 3 high? The limit is on gas. Devnet 3 counts gas. " + limit}
	const yes, no, partly = `"says":"150 million","misses":"nothing","answers":"yes"`, `"says":"","misses":"the limit","answers":"no"`, `"says":"150 million","misses":"its unit","answers":"yes"`
	for name, c := range map[string]struct {
		whole   bool
		answers []string
		taken   string
		want    string
	}{
		"every time":            {whole: true, answers: []string{yes, yes, yes}, taken: "true true true", want: limit},
		"the first counts":      {whole: true, answers: []string{no, yes, yes}, taken: "false true true"},
		"something is missing":  {whole: true, answers: []string{partly, partly, partly}, taken: "false false false"},
		"the closest are asked": {answers: []string{yes}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, items := researched()
			s.Headline = "Nethermind joins Devnet 3 first"
			asked := 0
			m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` }, check: func(string) string { return `{"open":[]}` },
				again: func(user string) string {
					n := 0
					for l := range strings.Lines(user) {
						if strings.Contains(l, limit) {
							_, _ = fmt.Sscanf(l, "%d.", &n)
						}
					}
					if (n > 0) != c.whole {
						t.Errorf("shown the sentence: %v, want %v, in\n%s", n > 0, c.whole, user)
					}
					asked++
					return fmt.Sprintf(`{"q1":{"from":%d,%s}}`, n, c.answers[min(asked, len(c.answers))-1])
				}}
			got, err := Run{Model: m.ask, Read: pages{spec: page}.read}.Try(t.Context(), s, items, 3, []string{spec}, c.whole)
			if err != nil {
				t.Fatal(err)
			}
			var taken []string
			for _, l := range got.Looks {
				taken = append(taken, fmt.Sprint(l.Taken))
				if l.Passage != limit {
					t.Errorf("a look names %q, want %q", l.Passage, limit)
				}
			}
			said := ""
			if len(got.Answer) > 0 {
				said = got.Answer[0].Quote
			}
			if strings.Join(taken, " ") != c.taken || said != c.want || asked != len(c.answers) {
				t.Errorf("taken %q of %d asks and answered %q, want %q and %q", taken, asked, said, c.taken, c.want)
			}
		})
	}
}

// What is shown of what was read ends before it needs the model loaded with
// more room, see wholeMost.
func TestALookThroughAllThatWasReadHasAnEnd(t *testing.T) {
	t.Parallel()
	s, items := researched()
	var lines strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&lines, "Devnet 3 ran its test number %d. ", i)
	}
	st := newState(s.Research, s, items, nil, nil)
	st.had = []Page{{Link: "https://spec.example/devnet", Whole: lines.String()}}
	shown := 0
	m := &model{again: func(user string) string {
		shown = len(user)
		return `{"q1":{"from":1,"says":"","misses":"all","answers":"no"}}`
	}}
	if _, _, err := (Run{Model: m.ask}).lookThrough(t.Context(), st, store.Question{ID: 3, Text: "What is the gas limit of devnet 3?"}); err != nil {
		t.Fatal(err)
	}
	if room := engine.PromptRoom(120, 0); shown < wholeMost || shown+len(againSystem) > room {
		t.Errorf("%d letters were shown, want about %d and at most %d", shown, wholeMost, room)
	}
}
