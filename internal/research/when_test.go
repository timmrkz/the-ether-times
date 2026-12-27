package research

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// truebit is a post of 24 December 2026 that tells the hack of 8 January as
// new, and the page that dates it.
func truebit() (store.Story, []store.Item, pages) {
	it := store.Item{ID: "a", URL: "https://x.example/post", Kind: "post", Title: "A hacker drained $26 million from Truebit", Text: "A hacker drained $26 million from Truebit with tokens he got for free.",
		At: time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC), Links: []string{"https://blocksec.example/truebit"}}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, pages{
		"https://blocksec.example/truebit": {Title: "The Truebit incident", Text: "On January 8, 2026, the Truebit Protocol was exploited for $26 million."},
	}
}

func truebitNotes(user string) string {
	if strings.Contains(user, "On January 8, 2026, the Truebit") {
		return `{"facts":[{"quote":"On January 8, 2026, the Truebit Protocol was exploited for $26 million.","answers":[1]}],"links":[]}`
	}
	return `{"facts":[],"links":[]}`
}

// whenRun researches s with a model that answers the ask for the day of the
// news by day, and says how often it was asked.
func whenRun(t *testing.T, s store.Story, items []store.Item, read pages, notes func(string) string, answer string) (store.Research, Counts, int, error) {
	t.Helper()
	m := &model{narrow: keepAll, plan: noPlan, note: notes}
	asked := 0
	run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day }, Model: func(ctx context.Context, a stories.Ask) (string, error) {
		if strings.Contains(a.User, "The days its pages name:\n") {
			asked++
			if a.Name == "" || a.Try != asked || a.Fits == nil {
				t.Errorf("ask %d is %q, try %d, and says how it went %v", asked, a.Name, a.Try, a.Fits != nil)
			}
			if answer == "" {
				return "", errors.New("the model stopped")
			}
			return answer, nil
		}
		return m.ask(ctx, a)
	}}
	res, c, err := run.Research(context.Background(), s, items)
	return res, c, asked, err
}

// Research says when old news happened, in the list of what it did alone,
// with the page's own sentence, and asks no second time.
func TestResearchFindsTheDayOldNewsHappened(t *testing.T) {
	t.Parallel()
	s, items, read := truebit()
	res, c, asked, err := whenRun(t, s, items, read, truebitNotes, `[[0.03,0.97]]`)
	if err != nil {
		t.Fatal(err)
	}
	const says, page = "On January 8, 2026, the Truebit Protocol was exploited for $26 million.", "https://blocksec.example/truebit"
	if h := res.Happened; asked != 1 || c.Dates != 1 || c.WhenFailed || h == nil || h.On.Format(time.DateOnly) != "2026-01-08" || h.Words != says || h.Page != page {
		t.Fatalf("asked %d times, counts %+v, it keeps %+v", asked, c, h)
	}
	steps := res.Ran[0].Steps
	if got, want := steps[len(steps)-1], (store.Step{What: store.StepWhen, Words: "When did it happen?", Found: true, Answer: says, Short: "8 January 2026, old news", Link: page, At: day}); got != want {
		t.Errorf("the history says %+v, want %+v", got, want)
	}
	s.Research = &res
	again, _, asked, err := whenRun(t, s, items, read, truebitNotes, `[[1,0]]`)
	if err != nil || asked != 0 || again.Happened == nil {
		t.Errorf("a second run asked %d times and keeps %+v, %v", asked, again.Happened, err)
	}
}

// News that is news, or that nothing dates, stays as it was and says
// nothing, and so does one the model gave no fit answer on.
func TestNewsOfTheDayIsNotOld(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, answer string
		undated      bool
		asked        int
		failed       bool
	}{
		{"the day is of something else", `[[0.9,0.1]]`, false, 1, false},
		{"no answer fits", `[[1]]`, false, tries, true},
		{"nothing names an old day", `[[0,1]]`, true, 0, false},
	} {
		s, items, read := truebit()
		notes := truebitNotes
		if c.undated {
			notes = func(string) string { return `{"facts":[],"links":[]}` }
		}
		res, counts, asked, err := whenRun(t, s, items, read, notes, c.answer)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if asked != c.asked || counts.WhenFailed != c.failed || res.Happened != nil {
			t.Errorf("%s: asked %d times, failed %v, keeps %+v", c.name, asked, counts.WhenFailed, res.Happened)
		}
		for _, step := range res.Ran[0].Steps {
			if step.What == store.StepWhen {
				t.Errorf("%s: the history says %+v", c.name, step)
			}
		}
	}
}

// A story is old by the day of its brief: one of the 14th, researched four
// days later and still open, has news of the 13th.
func TestNewsIsOldByTheDayOfItsBrief(t *testing.T) {
	t.Parallel()
	s, items, _ := truebit()
	const says = "On December 13, 2026, the Truebit Protocol was exploited."
	read := pages{"https://blocksec.example/truebit": {Title: "The Truebit incident", Text: says}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string {
		return `{"facts":[{"quote":"` + says + `","answers":[1]}],"links":[]}`
	}}
	for of, want := range map[time.Time]int{day: 0, day.AddDate(0, 0, 4): 1} {
		run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Day: of, Now: func() time.Time { return day.AddDate(0, 0, 4) }, Model: func(ctx context.Context, a stories.Ask) (string, error) {
			if strings.Contains(a.User, "The days its pages name:\n") {
				return `[[1,0]]`, nil
			}
			return m.ask(ctx, a)
		}}
		if _, c, err := run.Research(context.Background(), s, items); err != nil || c.Dates != want {
			t.Errorf("for the brief of %s it asked about %d days, %v, want %d", of.Format(time.DateOnly), c.Dates, err, want)
		}
	}
}

// The user's own story is what he says it is, and a model that stops keeps
// what the run found.
func TestTheDayIsNotAskedOfTheUsersOwnStory(t *testing.T) {
	t.Parallel()
	s, items, read := truebit()
	own := s
	own.ID = store.OwnPrefix + "mine"
	if res, _, asked, err := whenRun(t, own, items, read, truebitNotes, `[[0,1]]`); err != nil || asked != 0 || res.Happened != nil {
		t.Errorf("asked %d times, %+v, %v", asked, res.Happened, err)
	}
	if res, _, _, err := whenRun(t, s, items, read, truebitNotes, ""); err == nil || len(res.Facts) != 1 {
		t.Errorf("stopped, it keeps %d facts, %v", len(res.Facts), err)
	}
}

// letter is an article of today on a letter of 3 August 2026, whose own page
// has the answer as still due on 14 August, as the brief of 27 December 2026
// had it.
func letter() (store.Story, []store.Item, pages) {
	const link = "https://desk.example/letter"
	it := store.Item{ID: "a", URL: link, Kind: "article", Title: "Senators urge the CFTC to halt wildfire contracts", Text: "Nine senators warned the CFTC of wildfire contracts.",
		At: time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC)}
	return store.Story{ID: "s", Items: []string{"a"}, Headline: it.Title}, []store.Item{it}, pages{
		link: {Title: it.Title, Text: letterDue},
	}
}

const (
	letterDue  = "The CFTC has been asked to answer the senators' questions on wildfire contracts by August 14, 2026."
	letterSent = "On August 3, 2026, nine senators sent the CFTC a letter on wildfire contracts."
	letterNo   = "The CFTC refused the senators' letter on wildfire contracts on September 10, 2026."
	letterSoon = "Nine senators sent the CFTC a letter on wildfire contracts this week."
)

// A letter told as new months later gets its day: from the page the web has
// for it, or else the latest day it can have been, and never the deadline's
// own as the day it happened.
func TestAStoryWithADeadlineLongGoneIsDated(t *testing.T) {
	t.Parallel()
	const found = "https://senate.example/letter"
	for _, c := range []struct {
		name    string
		page    Page
		answer  string
		want    string
		latest  bool
		asked   int
		history string
	}{
		{"the web gives the day", Page{Title: "Senators write to the CFTC", Text: letterSent}, `[[0.02,0.98]]`, "2026-08-03", false, 1, "3 August 2026, old news"},
		{"the web gives a page of those days", Page{Title: "Senators write to the CFTC", Text: letterSoon, At: time.Date(2026, 8, 5, 9, 0, 0, 0, time.UTC)}, `[[0.02,0.98]]`, "2026-08-05", true, 1, "by 5 August 2026, old news"},
		{"the page is of something else", Page{Title: "Senators write to the CFTC", Text: letterSoon, At: time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)}, `[[0.9,0.1]]`, "2026-08-14", true, 1, "by 14 August 2026, old news"},
		{"the page came out after the deadline", Page{Title: "Senators write to the CFTC", Text: letterSoon, At: time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)}, `[[0,1]]`, "2026-08-14", true, 1, "by 14 August 2026, old news"},
		{"the web only has it told again", Page{Title: "Senators write to the CFTC", Text: letterSoon, At: time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)}, `[[0,1]]`, "2026-08-14", true, 0, "by 14 August 2026, old news"},
		{"the day is after the deadline", Page{Title: "The CFTC refuses", Text: letterNo}, `[[0,1]]`, "2026-09-10", false, 1, "10 September 2026, old news"},
		{"it is news of now after all", Page{Title: "Senators write to the CFTC", Text: "On December 14, 2026, nine senators sent the CFTC a letter on wildfire contracts. They wrote on wildfire contracts on August 3, 2026."}, `[[0,1,0]]`, "", false, 1, ""},
		{"the web gives nothing", Page{}, "", "2026-08-14", true, 0, "by 14 August 2026, old news"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, items, read := letter()
			if c.page.Text != "" {
				read[found] = c.page
			}
			m := &model{narrow: keepAll, plan: noPlan, note: func(user string) string {
				var facts []string
				for _, says := range []string{letterDue, letterSent, letterSoon, letterNo, "On December 14, 2026, nine senators sent the CFTC a letter on wildfire contracts.", "They wrote on wildfire contracts on August 3, 2026."} {
					if strings.Contains(user, says) {
						facts = append(facts, `{"quote":"`+says+`","answers":[]}`)
					}
				}
				return `{"facts":[` + strings.Join(facts, ",") + `],"links":[]}`
			}}
			asked := 0
			var first string
			run := Run{Read: read.read, Questions: []string{"What exactly happened?"}, Now: func() time.Time { return day },
				Model: func(ctx context.Context, a stories.Ask) (string, error) {
					if strings.Contains(a.User, "The days its pages name:\n") {
						asked++
						return c.answer, nil
					}
					return m.ask(ctx, a)
				},
				Seek: func(_ context.Context, _ store.Research, open []store.Question, _ func(string) bool) []store.Lead {
					first = open[0].Text
					if c.page.Text == "" {
						return nil
					}
					return []store.Lead{{Link: found, Why: FromWeb, For: []int{open[0].ID}}}
				}}
			res, counts, err := run.Research(context.Background(), s, items)
			if err != nil {
				t.Fatal(err)
			}
			if first != stories.WhenQuestion || !counts.PastDue || asked != c.asked {
				t.Errorf("the web was asked %q first, past due %v, the model %d times", first, counts.PastDue, asked)
			}
			got, short := "", ""
			if h := res.Happened; h != nil {
				got = h.On.Format(time.DateOnly)
				if h.Latest != c.latest {
					t.Errorf("it keeps %+v, want latest %v", h, c.latest)
				}
			}
			if steps := res.Ran[0].Steps; len(steps) > 0 && steps[len(steps)-1].What == store.StepWhen {
				short = steps[len(steps)-1].Short
			}
			if got != c.want || short != c.history {
				t.Errorf("it happened on %q, the history says %q, want %q and %q", got, short, c.want, c.history)
			}
		})
	}
}

// Research again still looks for the day where only the latest is known, and
// keeps that where it finds none.
func TestResearchAgainLooksForTheDayStillMissing(t *testing.T) {
	t.Parallel()
	s, items, read := letter()
	s.Research = &store.Research{Runs: 1, Happened: &store.Happened{On: time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC), Latest: true},
		Facts:     []store.Fact{{ID: 1, Quote: letterDue, Page: items[0].URL}},
		Questions: []store.Question{{ID: 1, Text: stories.WhenQuestion, Own: true, State: store.QuestionUnfound}}}
	notes := func(string) string { return `{"facts":[],"links":[]}` }
	res, _, asked, err := whenRun(t, s, items, read, notes, `[[1]]`)
	if err != nil || asked != 0 || res.Happened == nil || res.Happened.On.Day() != 5 || !res.Happened.Latest {
		t.Fatalf("asked %d times, it keeps %+v, %v, want 5 August", asked, res.Happened, err)
	}
	s.Research.Facts = append(s.Research.Facts, store.Fact{ID: 2, Quote: letterSent, Page: "https://senate.example/letter"})
	if res, _, asked, err = whenRun(t, s, items, read, notes, `[[0,1]]`); err != nil || asked != 1 || res.Happened.On.Day() != 3 || res.Happened.Latest {
		t.Errorf("asked %d times, it keeps %+v, %v, want 3 August itself", asked, res.Happened, err)
	}
}

// A latest day kept from the run before goes once the news is surely of now.
func TestALatestDayGoesWhenTheNewsIsOfNow(t *testing.T) {
	t.Parallel()
	s, items, read := letter()
	s.Research = &store.Research{Runs: 1, Happened: &store.Happened{On: time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC), Latest: true},
		Facts: []store.Fact{{ID: 1, Quote: "On December 14, 2026, nine senators sent the CFTC a letter on wildfire contracts.", Page: "https://senate.example/letter"},
			{ID: 2, Quote: letterSent, Page: "https://senate.example/old"}}}
	res, _, asked, err := whenRun(t, s, items, read, func(string) string { return `{"facts":[],"links":[]}` }, `[[0,1,0]]`)
	if err != nil || asked != 1 || res.Happened != nil {
		t.Errorf("asked %d times, it keeps %+v, %v, want nothing", asked, res.Happened, err)
	}
}

// Only the story's own pages say its news is old, and only a page searched
// for the day says by when it was. Its question is answered by a day, not
// after the deadline.
func TestADeadlineOfAnotherPageSaysNothing(t *testing.T) {
	t.Parallel()
	s, items, _ := letter()
	items[0].Links = []string{"https://linked.example/a"}
	for page, want := range map[string]bool{"https://other.example/b": false, "https://linked.example/a": true, items[0].URL: true} {
		st := newState(&store.Research{Facts: []store.Fact{{ID: 1, Quote: letterDue, Page: page}}}, s, items, nil, nil)
		if st.askWhen(&items[0], day); (st.due != nil) != want || (st.whenQuestion() != nil) != want {
			t.Errorf("%s: due %+v, question %+v, want %v", page, st.due, st.whenQuestion(), want)
		}
	}
	st := newState(&store.Research{Facts: []store.Fact{{ID: 1, Quote: letterDue, Page: items[0].URL}}}, s, items, nil, nil)
	st.askWhen(&items[0], day)
	q := *st.whenQuestion()
	for quote, want := range map[string]bool{letterSent: true, letterSoon: false, letterDue: false, letterNo: false} {
		if got := st.about(store.Fact{Quote: quote}, q); got != want {
			t.Errorf("%q answers it %v, want %v", quote, got, want)
		}
	}
	at := time.Date(2026, 8, 5, 9, 0, 0, 0, time.UTC)
	for _, link := range []string{"https://found.example/a", "https://cited.example/b", "https://why.example/c"} {
		st.had = append(st.had, Page{Link: link, Title: "Senators write", At: at})
		st.led[link] = store.Lead{Link: link, For: []int{q.ID}}
		st.sought[link] = link != "https://cited.example/b"
	}
	st.led["https://why.example/c"] = store.Lead{Link: "https://why.example/c", For: []int{q.ID + 1}}
	if got := st.toldOn(store.FreshFrom(day)); len(got) != 1 || got[0].Facts[0].Page != "https://found.example/a" {
		t.Errorf("asked about by their day are %+v, want the page found for it alone", got)
	}
}
