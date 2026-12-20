package research

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// questionOf is the number the ask user shows the open question holding
// words, 0 when it shows none.
func questionOf(user, words string) int {
	for _, line := range strings.Split(user, "\n") {
		if m := regexp.MustCompile(`^(\d+)\. (.*)$`).FindStringSubmatch(line); m != nil && strings.Contains(m[2], words) {
			n, _ := strconv.Atoi(m[1])
			return n
		}
	}
	return 0
}

func noteQuestions(res store.Research) []store.Question {
	var out []store.Question
	for _, q := range res.Questions {
		if q.Note && q.State != store.QuestionAside {
			out = append(out, q)
		}
	}
	return out
}

// Tim's note is split into the questions it asks, first in the file,
// each with what it is about. Its wording for the draft asks nothing, a
// subject the note does not hold is dropped, and Research again on the
// same note asks the model nothing more.
func TestANoteIsSplitIntoTheQuestionsItAsks(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "Is Goliath a prop-AMM? How much did it trade in its first week? Keep it short."
	var asked string
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` }, split: func(user string) string {
		asked = user
		return `{"questions":[` +
			`{"question":"Is Goliath a prop AMM, quoting its own prices?","subject":["Goliath","prop AMM"]},` +
			`{"question":"How much did Goliath trade in its first week?","subject":["Goliath","Uniswap"]},` +
			`{"question":"How much did Goliath trade in its first week?","subject":["Goliath"]}]}`
	}}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "Headline: Devnet 3 starts") || !strings.Contains(asked, "Keep it short.") {
		t.Errorf("the split was asked %q, want the headline and the whole note", asked)
	}
	got := noteQuestions(res)
	if len(got) != 2 || res.Questions[0].ID != got[0].ID || res.Questions[1].ID != got[1].ID {
		t.Fatalf("questions %+v, want the note's two first", res.Questions)
	}
	if !slices.Equal(got[0].Subject, []string{"Goliath", "prop AMM"}) || !slices.Equal(got[1].Subject, []string{"Goliath"}) {
		t.Errorf("subjects %v and %v, want what the note says, never Uniswap", got[0].Subject, got[1].Subject)
	}
	if res.Note != noteKey(s.Note) {
		t.Errorf("the note split is kept as %q", res.Note)
	}
	s.Research = &res
	if _, _, err := run.Research(context.Background(), s, items); err != nil {
		t.Fatal(err)
	}
	if m.asks["split"] != 1 {
		t.Errorf("the same note was split %d times, want once", m.asks["split"])
	}
}

// A question of the note is answered only by a fact that names what it
// is about. On 19 December 2026 a fact about Bebop's bopAMM closed Tim's
// question on prop AMMs, so the draft told what he had not asked.
func TestANoteQuestionClosesOnlyOnAFactAboutItsSubject(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "What is a prop AMM?"
	items[0].Links = []string{"https://github.com/bebop-dex/docs", "https://github.com/goliath-xyz/docs"}
	read := pages{
		"https://github.com/bebop-dex/docs":   {Title: "Bebop", Text: "Bebop said bopAMM was unaffected by the exploit of its settlement contract."},
		"https://github.com/goliath-xyz/docs": {Title: "Goliath", Text: "Goliath is a prop-AMM that quotes its own prices onchain."},
	}
	m := &model{narrow: keepAll, plan: noPlan, split: func(string) string {
		return `{"questions":[{"question":"What is a prop AMM?","subject":["prop AMM"]}]}`
	}}
	m.note = func(user string) string {
		q := questionOf(user, "prop AMM")
		switch {
		case strings.Contains(user, "Page: https://github.com/bebop-dex/docs"):
			return `{"facts":[{"quote":"bopAMM was unaffected by the exploit","answers":[` + strconv.Itoa(q) + `]}],"links":[],"note":"x"}`
		case strings.Contains(user, "Page: https://github.com/goliath-xyz/docs"):
			return `{"facts":[{"quote":"Goliath is a prop-AMM that quotes its own prices onchain","answers":[` + strconv.Itoa(q) + `]}],"links":[],"note":"x"}`
		}
		return `{"facts":[],"links":[],"note":"x"}`
	}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	q := noteQuestions(res)
	if len(q) != 1 {
		t.Fatalf("questions %+v, want the note's one", res.Questions)
	}
	var quotes []string
	for _, f := range res.Facts {
		if slices.Contains(q[0].Answer, f.ID) {
			quotes = append(quotes, f.Quote)
		}
	}
	if q[0].State != store.QuestionAnswered || len(quotes) != 1 || !strings.Contains(quotes[0], "Goliath") {
		t.Errorf("the note's question is %s on %q, want answered by Goliath's page alone", q[0].State, quotes)
	}
}

// A note that only says how to write the story asks research nothing,
// and the run goes on with the questions of Settings.
func TestANoteForTheDraftAloneAsksNothing(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "Shorter, and lead with the date."
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` },
		split: func(string) string { return `{"questions":[]}` }}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if got := noteQuestions(res); len(got) != 0 || res.Note != noteKey(s.Note) || len(res.Trail) == 0 {
		t.Errorf("note questions %+v, note %q, %d pages, want none, the note kept and the run read on", got, res.Note, len(res.Trail))
	}
}

// When the model cannot split the note, the whole note is one question,
// as it was before, and the next run tries the split again.
func TestANoteTheModelCannotSplitIsOneQuestion(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "Which clients are ready? See https://forkcast.example/devnet-3"
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` }}
	run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	got := noteQuestions(res)
	if len(got) != 1 || got[0].Text != s.Note || got[0].Subject != nil || res.Note != "" {
		t.Errorf("note questions %+v, note %q, want the whole note with no subject, to be split next run", got, res.Note)
	}
	if !slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == "https://forkcast.example/devnet-3" }) &&
		!slices.ContainsFunc(res.Frontier, func(l store.Lead) bool {
			return l.Link == "https://forkcast.example/devnet-3" && slices.Contains(l.For, got[0].ID)
		}) {
		t.Errorf("the note's link is neither read nor a lead for its question: trail %+v", res.Trail)
	}
}

// A note changed while research runs is split again before the next
// turn, and its questions of before are set aside.
func TestANoteChangedWhileResearchRunsIsSplitAgain(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "Which clients are ready?"
	for i := range 6 {
		link := "https://client" + strconv.Itoa(i) + ".example/devnet"
		items[0].Links = append(items[0].Links, link)
	}
	read := pages{}
	for _, l := range items[0].Links {
		read[l] = Page{Text: "Client teams started devnet 3 on Monday."}
	}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string {
		return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[]}],"links":[],"note":"x"}`
	}, split: func(user string) string {
		if strings.Contains(user, "Prysm") {
			return `{"questions":[{"question":"Is Prysm ready for devnet 3?","subject":["Prysm"]}]}`
		}
		return `{"questions":[{"question":"Which clients are ready for devnet 3?","subject":["clients"]}]}`
	}}
	note := s.Note
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"},
		Note: func() string { return note }, Told: func(Turn) { note = "Is Prysm ready?" }}
	res, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	got := noteQuestions(res)
	if c.Turns < 2 || m.asks["split"] != 2 || len(got) != 1 || got[0].Text != "Is Prysm ready for devnet 3?" {
		t.Errorf("turns %d, splits %d, note questions %+v, want Prysm's question alone from the second turn", c.Turns, m.asks["split"], got)
	}
}

// Go keeps of a split what the note holds: a question once, at most
// three, and of a subject only the terms the note or headline says, as
// written or with its spaces and hyphens gone.
func TestASplitKeepsOnlyWhatTheNoteSays(t *testing.T) {
	t.Parallel()
	got := held([]noteQuestion{
		{Question: "  Is it a  prop AMM? ", Subject: []string{"prop-AMM", "Solana", "A"}},
		{Question: "Is it a prop AMM?", Subject: []string{"prop AMM"}},
		{Question: "", Subject: []string{"Goliath"}},
		{Question: "Who runs Goliath?", Subject: []string{"Goliath", "Goliath"}},
		{Question: "When?", Subject: nil},
		{Question: "Why?", Subject: []string{"Goliath"}},
	}, "Is Goliath a propAMM? Goliath goes live")
	want := []noteQuestion{
		{Question: "Is it a prop AMM?", Subject: []string{"prop-AMM"}},
		{Question: "Who runs Goliath?", Subject: []string{"Goliath"}},
		{Question: "When?"},
	}
	if len(got) != len(want) {
		t.Fatalf("held %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Question != want[i].Question || !slices.Equal(got[i].Subject, want[i].Subject) {
			t.Errorf("question %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}
