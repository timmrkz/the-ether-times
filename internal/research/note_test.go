package research

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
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
	if res.Note != stories.NoteKey(s.Note) {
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
	m := &model{narrow: keepAll, plan: func(user string) string {
		return `{"open":[` + answered(user, questionOf(user, "prop AMM"), "Goliath is a prop-AMM") + `],"own":[]}`
	}, split: func(string) string {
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
	if got := noteQuestions(res); len(got) != 0 || res.Note != stories.NoteKey(s.Note) || len(res.Trail) == 0 {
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
// three, of a subject only the terms the note or headline says, as
// written or with its spaces and hyphens gone, and as its words only a run
// of the note's.
func TestASplitKeepsOnlyWhatTheNoteSays(t *testing.T) {
	t.Parallel()
	got := held([]noteQuestion{
		{Question: "  Is it a  prop AMM? ", Words: "is goliath\n a propAMM", Subject: []string{"prop-AMM", "Solana", "A"}},
		{Question: "Is it a prop AMM?", Subject: []string{"prop AMM"}},
		{Question: "", Subject: []string{"Goliath"}},
		{Question: "Who runs Goliath?", Words: "Is Goliath run", Subject: []string{"Goliath", "Goliath"}},
		{Question: "When?", Words: "?", Subject: nil},
		{Question: "Why?", Subject: []string{"Goliath"}},
	}, "Is Goliath a propAMM?", "Goliath goes live", "", nil)
	want := []noteQuestion{
		{Question: "Is it a prop AMM?", Words: "is goliath a propAMM", Subject: []string{"prop-AMM"}},
		{Question: "Who runs Goliath?", Subject: []string{"Goliath"}},
		{Question: "When?"},
	}
	if len(got) != len(want) {
		t.Fatalf("held %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].Question != want[i].Question || got[i].Words != want[i].Words || !slices.Equal(got[i].Subject, want[i].Subject) {
			t.Errorf("question %d is %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A question is made only from words of the note that ask something: what
// the user states is theirs to state, and an answer to it is none.
func TestWhatTheUserOnlyStatesIsNoQuestion(t *testing.T) {
	t.Parallel()
	for words, want := range map[string]bool{
		"why our assets are leaving the sky vault":           true,
		"It's unclear what RFQ means here":                   true,
		"I cannot confirm the numbers":                       true,
		"is this just like a generic automated market maker": true,
		"the migration, really?":                             true,
		"unklar ist der Grund":                               true,
		"Was ist ein prop AMM":                               true,
		"Monad is also not Ethereum":                         false,
		"that was the largest one":                           false,
		"multiple orgs together build a shared verifier":     false,
	} {
		got := held([]noteQuestion{{Question: "Which?", Words: words}}, words, "", "", nil)
		if (len(got) == 1) != want {
			t.Errorf("of %q the questions are %+v, want one: %v", words, got, want)
		}
	}
}

// A name dictation got wrong by a letter is asked for as the headline has it,
// and a word that is another name, or one of the language, stays.
func TestANameMisheardIsWrittenAsTheHeadlineHasIt(t *testing.T) {
	t.Parallel()
	known := func(word string) ways {
		switch word {
		case "stark":
			return ways{capital: 9}
		case "bridges":
			return ways{small: 9, capital: 1}
		}
		return ways{}
	}
	for _, c := range []struct{ said, headline, want string }{
		{"What is Bob AMM?", "bopAMM up 289 % in a week in Prop AMM volume", "What is bopAMM?"},
		{"What is a prop AM?", "Goliath, a PropAMM, climbs", "What is a PropAMM?"},
		{"When did Aztek's rollup become stage two?", "Weekly operations on Aztec down", "When did Aztec's rollup become stage two?"},
		{"What does Stark do?", "Spark lends more", "What does Stark do?"},
		{"Which Bridges are used?", "Bridged tokens at a high", "Which Bridges are used?"},
		{"Who runs Swarm?", "Swarm moves to Ethereum", "Who runs Swarm?"},
	} {
		if got := heard(c.said, c.headline, known); got != c.want {
			t.Errorf("%q on %q is %q, want %q", c.said, c.headline, got, c.want)
		}
	}
}

// FuzzANoteOnAnySplit runs research on any note and any answer of the
// split: no panic, at most three questions of the note open, each term
// of its subject a name the note or the headline holds, and the note's
// link read or waiting, whatever the split said.
func FuzzANoteOnAnySplit(f *testing.F) {
	f.Add("Is Goliath a prop AMM? See https://goliath.example/docs", `{"questions":[{"question":"Is Goliath a prop AMM?","subject":["prop AMM","Uniswap","is"],"words":"Is Goliath"}]}`)
	f.Add("Shorter. https://goliath.example/docs", `{"questions":[]}`)
	f.Add("Why? https://goliath.example/docs", `{"chain":"","score":5}`)
	f.Add("", "null")
	f.Add("See https://goliath.example/docs2 and https://goliath.example/docs.", `{"questions":[]}`)
	f.Add("a b c https://goliath.example/docs", `{"questions":[{"question":"x","subject":["a","b","c","d"]},{"question":"y","subject":[]},{"question":"z","subject":null},{"question":"w","subject":["c"]}]}`)
	f.Fuzz(func(t *testing.T, note, answer string) {
		s, items := story()
		s.Note = note
		m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` }, split: func(string) string { return answer }}
		read := pages{"https://goliath.example/docs": {Text: "Goliath quotes its own prices."}}
		res, _, err := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		open := 0
		for _, q := range res.Questions {
			if !q.Note {
				continue
			}
			if q.State != store.QuestionAside {
				open++
			}
			if !strings.Contains(strings.Join(words(note), " "), strings.Join(words(q.Words), " ")) {
				t.Fatalf("the words %q of %+v are not in the note", q.Words, q)
			}
			if len(q.Subject) > subjectsMost {
				t.Fatalf("question %+v is about more than %d terms", q, subjectsMost)
			}
			for _, term := range q.Subject {
				if !names(stories.NoteKey(note)+" "+s.Headline, term) {
					t.Fatalf("the term %q of %+v is not in the note or the headline", term, q)
				}
			}
		}
		if open > 3 {
			t.Fatalf("%d questions of the note, want 3 at most: %+v", open, res.Questions)
		}
		for _, l := range stories.NoteLinks(note) {
			if l = clean(l); l == "" || shareLink(l) {
				continue
			}
			if !slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == l }) && !slices.ContainsFunc(res.Frontier, func(f store.Lead) bool { return f.Link == l }) {
				t.Fatalf("the note's link %s is neither read nor waiting: trail %+v", l, res.Trail)
			}
		}
	})
}

// A story of Tim's own whose note asks research nothing still reads the
// links of its note, which are its sources, and a link added to a note
// whose question keeps its words is read too.
func TestTheNotesLinksAreReadWhateverItAsks(t *testing.T) {
	t.Parallel()
	own := store.Story{ID: store.OwnPrefix + "1", Headline: "Grants round", Note: "The EF opened a new grants round. https://grants.example/round"}
	read := pages{"https://grants.example/round": {Text: "The round opens on Monday."}, "https://goliath.example/docs": {Text: "Goliath is a prop AMM."}}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` },
		split: func(user string) string {
			if strings.Contains(user, "Goliath") {
				return `{"questions":[{"question":"Is Goliath a prop AMM?","subject":["Goliath"]}]}`
			}
			return `{"questions":[]}`
		}}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), own, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(res.Trail, func(r store.Read) bool { return r.Link == "https://grants.example/round" }) {
		t.Errorf("trail %+v, want the note's link read", res.Trail)
	}
	s, items := story()
	s.Note = "Is Goliath a prop AMM?"
	first, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	s.Research = &first
	s.Note = "Is Goliath a prop AMM? https://goliath.example/docs"
	again, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(again.Trail, func(r store.Read) bool { return r.Link == "https://goliath.example/docs" }) {
		t.Errorf("trail %+v, want the link added to the note read", again.Trail)
	}
}

// A fact the plan ties to a question of the note that does not name its
// subject stays tied, so the file keeps it, but never closes it, and a
// page's fact the model ties to the note's question and to one of
// Settings counts for the one of Settings when it is not about the
// note's.
func TestAFactOffTheSubjectNeverClosesTheNotesQuestion(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "What is a prop AMM?"
	items[0].Links = []string{"https://defillama.com/protocol/bebop"}
	read := pages{"https://defillama.com/protocol/bebop": {Title: "Bebop", Text: "Bebop said bopAMM was unaffected by the exploit."}}
	plan := func(user string) string {
		return `{"open":[{"question":` + strconv.Itoa(questionOf(user, "prop AMM")) + `,"says":"yes","facts":[1,2,3]},` + answered(user, questionOf(user, "What exactly happened?"), "bopAMM was unaffected") + `],"own":[]}`
	}
	m := &model{narrow: keepAll, plan: plan, split: func(string) string {
		return `{"questions":[{"question":"What is a prop AMM?","subject":["prop AMM"]}]}`
	}}
	m.note = func(user string) string {
		if strings.Contains(user, "Page: https://defillama.com/protocol/bebop") {
			return `{"facts":[{"quote":"bopAMM was unaffected by the exploit","answers":[` + strconv.Itoa(questionOf(user, "prop AMM")) + `,` + strconv.Itoa(questionOf(user, "What exactly happened?")) + `]}],"links":[],"note":"x"}`
		}
		return `{"facts":[],"links":[],"note":"x"}`
	}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?"}}
	res, _, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	note := noteQuestions(res)
	if len(note) == 1 && !slices.Equal(note[0].Beside, note[0].Answer) {
		t.Errorf("of the facts %v tied to the note's question %v are about something else, want all of them", note[0].Answer, note[0].Beside)
	}
	if len(note) != 1 || note[0].State == store.QuestionAnswered || len(note[0].Answer) == 0 {
		t.Errorf("the note's question is %+v, want the dashboard's bopAMM fact tied to it by the plan and the question still open", note)
	}
	if i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Text == "What exactly happened?" }); i < 0 || res.Questions[i].State != store.QuestionAnswered {
		t.Errorf("questions %+v, want Settings' question answered by the dashboard's fact", res.Questions)
	}
}

// A split that fails is asked once a run, not once a turn, though the
// note is read before every turn.
func TestAFailedSplitIsAskedOnceARun(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "Which clients are ready?"
	read := pages{}
	for i := range 8 {
		link := "https://client" + strconv.Itoa(i) + ".example/devnet"
		items[0].Links = append(items[0].Links, link)
		read[link] = Page{Text: "Client " + strconv.Itoa(i) + " started devnet 3 on Monday."}
	}
	failed := 0
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string {
		return `{"facts":[{"quote":"started devnet 3 on Monday","answers":[]}],"links":[],"note":"x"}`
	}, split: func(string) string { failed++; return `not json` }}
	run := Run{Model: m.ask, Read: read.read, Questions: []string{"What exactly happened?", "Compared to what?"}, Note: func() string { return s.Note }}
	_, c, err := run.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if c.Turns < 2 || failed != tries || c.NoteFailed != 1 {
		t.Errorf("%d turns, the split asked %d times and failed %d, want it asked %d times once in the run", c.Turns, failed, c.NoteFailed, tries)
	}
}

// An answered question of the note, closed before by a fact about
// something else, is opened again once the split gives its subject.
func TestAnAnswerOffTheSubjectOpensTheNotesQuestionAgain(t *testing.T) {
	t.Parallel()
	s, items := story()
	s.Note = "What is a prop AMM?"
	s.Research = &store.Research{
		Facts:     []store.Fact{{ID: 1, Quote: "Bebop said bopAMM was unaffected", Page: "https://github.com/bebop-dex/docs", Kind: KindCode}},
		Questions: []store.Question{{ID: 1, Text: "What is a prop AMM?", Note: true, State: store.QuestionAnswered, Answer: []int{1}}},
	}
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` },
		split: func(string) string {
			return `{"questions":[{"question":"What is a prop AMM?","subject":["prop AMM"]}]}`
		}}
	res, _, err := Run{Model: m.ask, Read: pages{}.read}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if q := noteQuestions(res); len(q) != 1 || q[0].State == store.QuestionAnswered {
		t.Errorf("the note's question is %+v, want it opened again", q)
	}
}

// names finds a term only as whole words of the text.
func TestANameIsFoundOnlyAsWholeWords(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text, term string
		want       bool
	}{
		{"Goliath is a prop-AMM", "prop AMM", true},
		{"two propAMMs went live", "prop AMM", true},
		{"prop AMMs quote their own prices", "prop AMM", true},
		{"Bebop said bopAMM was unaffected", "prop AMM", false},
		{"based on a database", "Base", false},
		{"https://www.coinbase.com/blog", "Base", false},
		{"Fees on Base fell", "Base", true},
		{"https://base.org/blog", "Base", true},
		{"Fees skyrocketed, risky yields", "Sky", false},
		{"valid odds", "Lido", false},
		{"EIP-7732 enshrines it", "EIP 7732", true},
		{"anything", "", false},
	} {
		if got := names(c.text, c.term); got != c.want {
			t.Errorf("names(%q, %q) is %v, want %v", c.text, c.term, got, c.want)
		}
	}
}

// A note that asks why the news happened asks the question every story has
// for that, once: a fact that only names its subject answers nothing, as 80
// million ARB for another chain had closed the user's "why was the surge
// even happening" on 20 December 2026, and what a page gives as the reason
// does. It keeps the note's words, is the first searched for, and goes back
// to the story's own once the note asks something else.
func TestANoteThatAsksWhyIsAnsweredOnlyByAReason(t *testing.T) {
	t.Parallel()
	const asks = "Why did the client teams start devnet 3?"
	for _, says := range []bool{false, true} {
		s, items := story()
		s.Note = "Interesting if we knew why devnet 3 was started."
		m := &model{narrow: keepAll, plan: noPlan, tied: tiedBy("Client teams", "the teams", "Devnet 3 runs because client teams started it on Monday."), split: func(string) string {
			return `{"questions":[{"words":"why devnet 3 was started","question":"` + asks + `","subject":["devnet 3"],"asks":"reason"}],"part":"none"}`
		}, note: func(user string) string {
			if questionOf(user, "Why did") != 0 {
				t.Error("the page is asked why beside its facts too")
			}
			return `{"facts":[{"quote":"Client teams started devnet 3 on Monday","answers":[1,2]}],"links":[],"note":"x"}`
		}, why: func(user string) string {
			if !strings.Contains(user, "The question: "+asks) {
				t.Errorf("the page is asked %q, want the note's words", user)
			}
			if says {
				return `{"why":[{"quote":"Client teams started devnet 3 on Monday","kind":"reason"}]}`
			}
			return `{"why":[]}`
		}}
		var open []store.Question
		run := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"},
			Seek: func(_ context.Context, _ store.Research, wanted []store.Question, _ func(string) bool) []store.Lead {
				open = wanted
				return nil
			}}
		res, _, err := run.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		got := noteQuestions(res)
		if len(got) != 1 || !got[0].Reason || got[0].Text != asks || (got[0].State == store.QuestionAnswered) != says {
			t.Errorf("with a reason %v the note asks %+v, want the one question for the reason, answered only by one", says, got)
		}
		if !says && (len(open) == 0 || !open[0].Note || !open[0].Reason) {
			t.Errorf("the web is asked for %+v, want what the note asks first", open)
		}
		s.Note, s.Research = "Keep it short.", &res
		m.split = func(string) string { return `{"questions":[],"part":"none"}` }
		m.why = func(string) string { return `{"why":[]}` }
		if res, _, err = run.Research(context.Background(), s, items); err != nil {
			t.Fatal(err)
		}
		if i := slices.IndexFunc(res.Questions, func(q store.Question) bool { return q.Reason }); i < 0 || res.Questions[i].Note || res.Questions[i].Text == asks || res.Questions[i].State == store.QuestionAside {
			t.Errorf("once the note asks nothing the questions are %+v, want the reason the story's own again", res.Questions)
		}
	}
}

// What the note asks is searched for on the web whatever leads are left
// for it, before what the story raised itself. What Ethereum's share
// answers is not, and neither is a note no model could split, which is the
// note itself.
func TestTheWebIsAskedForWhatTheNoteAsksFirst(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{Note: "What does it mean for stakers, and for Ethereum?", Questions: []store.Question{
		{ID: 1, Text: "Compared to what?", State: store.QuestionOpen},
		{ID: 2, Text: "Who runs it?", Own: true, State: store.QuestionUnfound},
		{ID: 3, Text: "What does it mean for stakers?", Note: true, State: store.QuestionOpen},
		{ID: 4, Text: "How much did it cost?", Note: true, State: store.QuestionAside},
		{ID: 5, Text: "Why did this happen, and why now?", Reason: true, State: store.QuestionOpen},
		{ID: 6, Text: "What does it mean for Ethereum?", Note: true, Share: &store.Share{By: "DefiLlama"}, State: store.QuestionOpen},
	}, Frontier: []store.Lead{{Link: "https://a.example/1", For: []int{3}}}}}
	for note, want := range map[string][]int{st.res.Note: {3, 5, 2}, "": {5, 2}} {
		st.res.Note = note
		var got []int
		for _, q := range st.wanted() {
			got = append(got, q.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("of the note %q the web is asked for %v, want %v", note, got, want)
		}
	}
}

// A note that asks what the news means for Ethereum gets Ethereum's share
// of what the news is about, where a dashboard counts it, and no other
// question does.
func TestANoteOnEthereumGetsItsShare(t *testing.T) {
	t.Parallel()
	shares := []store.Share{{Subject: store.ShareStablecoins, Ethereum: 46.7, By: "DefiLlama"}}
	for _, c := range []struct {
		asks, part string
		judged     *store.Share
		want       bool
	}{
		{asksEthereum, store.ShareStablecoins, nil, true},
		{asksEthereum, store.ShareLending, nil, false},
		{asksEthereum, "none", nil, false},
		{asksEthereum, "none", &shares[0], true},
		{"other", store.ShareStablecoins, nil, false},
	} {
		s, items := story()
		s.Note, s.Share = "What does this mean for Ethereum?", c.judged
		m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[],"note":"x"}` }, split: func(string) string {
			return `{"questions":[{"question":"What does it mean for Ethereum?","subject":["Ethereum"],"asks":"` + c.asks + `"}],"part":"` + c.part + `"}`
		}}
		res, _, err := Run{Model: m.ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}, Shares: shares}.Research(context.Background(), s, items)
		if err != nil {
			t.Fatal(err)
		}
		if got := noteQuestions(res); len(got) != 1 || (got[0].Share != nil) != c.want || c.want && got[0].Share.Ethereum != 46.7 {
			t.Errorf("%s of %s: the note asks %+v, want its share %v", c.asks, c.part, got, c.want)
		}
	}
}

// The question for the story's reason stays the reason's when the note asks
// it: a page is not about the story for being read for it.
func TestTheReasonANoteAsksKeepsItsOwnRules(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{
		Questions: []store.Question{{ID: 7, Text: "Why did fees on Base rise?", Note: true, Reason: true, State: store.QuestionOpen}},
	}, subject: subject{names: []string{"Base"}}}
	if lead := (store.Lead{Link: "https://a.example/solana", For: []int{7}}); st.aboutStory(lead, Page{Link: lead.Link, Title: "Solana hack", Text: "Solana was hacked."}) {
		t.Error("a page on Solana read for the reason is taken to be about Base")
	}
}

// A note's why is the question for the story's reason only when it asks it
// of the news. Asked of something behind the news it is a question of its
// own, which any fact on it answers.
func TestOnlyAWhyOfTheNewsIsTheReasons(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		headline, question, want string
	}{
		{"Daily active addresses on ZKsync Era, weekly average up 78 % in a week", "Why did the number of daily active addresses on ZKsync Era increase by 78% in a week?", asksReason},
		{"USDS at $1.0140, 1.40 % over its dollar peg", "Why is USDS trading at $1.0140 instead of its dollar peg?", asksReason},
		{"Value secured by Codex at its lowest in a year, $2.64 million", "Why is Codex's thirty-minute transaction settlement time considered a selling point?", asksOther},
		{"Ethereum Foundation sells 10,000 ETH to BitMine", "Why did the Ethereum Foundation sell ETH to BitMine?", asksReason},
		{"Ethereum Foundation sells 10,000 ETH to BitMine", "Why does the Ethereum Foundation still hold no public treasury report?", asksOther},
		{"Weekly fees of Titan Builder up 236 % in a week", "Why is Titan Builder not open source?", asksOther},
		{"50-47: Senate Fills Four SEC and CFTC Seats With Crypto on the Docket", "Why was there a deadlock in the Senate?", asksOther},
	} {
		if got := held([]noteQuestion{{Question: c.question, Asks: asksReason}}, "", c.headline, "", nil); got[0].Asks != c.want {
			t.Errorf("on %q, %q asks for %s, want %s", c.headline, c.question, got[0].Asks, c.want)
		}
	}
}

// A run that ends by itself says what the note asks has no answer, though
// links are left for it, and one that was stopped does not: nobody looked
// to the end.
func TestOnlyARunThatEndsSaysTheNoteHasNoAnswer(t *testing.T) {
	t.Parallel()
	for _, stopped := range []bool{false, true} {
		s, items := story()
		s.Note = "Who pays for devnet 3?"
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		m := &model{narrow: keepAll, plan: noPlan, note: func(string) string {
			if stopped {
				stop()
			}
			return `{"facts":[],"links":[],"note":"x"}`
		}, split: func(string) string {
			return `{"questions":[{"words":"who pays","question":"Who pays for devnet 3?","subject":["devnet 3"]}]}`
		}}
		ask := func(ctx context.Context, a stories.Ask) (string, error) {
			got, err := m.ask(ctx, a)
			return got, errors.Join(err, ctx.Err())
		}
		res, _, err := Run{Model: ask, Read: pages{}.read, Questions: []string{"What exactly happened?"}}.Research(ctx, s, items)
		if (err != nil) != stopped {
			t.Fatalf("stopped %v: %v", stopped, err)
		}
		want := store.QuestionUnfound
		if stopped {
			want = store.QuestionOpen
		}
		if got := noteQuestions(res); len(got) != 1 || got[0].State != want {
			t.Errorf("stopped %v, the note's question is %+v, want it %s", stopped, got, want)
		}
		// The run says it had no answer, and nothing when nobody looked to
		// the end.
		var steps []store.Step
		if !stopped {
			steps = []store.Step{{What: store.StepAnswer, Words: "Who pays for devnet 3?", Note: "who pays", At: res.At}}
		}
		ran := slices.DeleteFunc(slices.Clone(res.Ran[0].Steps), func(s store.Step) bool { return s.What != store.StepAnswer })
		if !slices.Equal(ran, steps) {
			t.Errorf("stopped %v, the run says of the note %+v, want %+v", stopped, ran, steps)
		}
	}
	st := &state{res: &store.Research{Questions: []store.Question{{ID: 1, Text: "Who pays?", Note: true, State: store.QuestionOpen}},
		Frontier: []store.Lead{{Link: "https://a.example/1", For: []int{1}}}}}
	if st.end(); st.res.Questions[0].State != store.QuestionUnfound {
		t.Errorf("with a link left the question is %+v, want it not found", st.res.Questions[0])
	}
}

// A second why of the news is a question of its own, so the pane can say
// what became of it.
func TestASecondWhyIsAQuestionOfItsOwn(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{}, near: map[string]bool{}}
	st.setNote("Why, and why now?", []noteQuestion{{Question: "Why did devnet 3 start?", Asks: asksReason}, {Question: "Why does devnet 3 start now?", Asks: asksReason}})
	if got := noteQuestions(*st.res); len(got) != 2 || got[0].Reason == got[1].Reason {
		t.Errorf("two whys ask %+v, want both, one of them for the story's reason", got)
	}
}

// nethermind is a post that names itself only by who posted it, under a
// headline cut before it says what is new, as of the brief of 25 December
// 2026, with the user's note on it.
func nethermind() (store.Story, []store.Item) {
	return store.Story{ID: "s", Headline: "Ethereum keeps growing, and hardware demands have grown with it. We …", Items: []string{"x"},
			Note: "How much faster is the new client version? How big does the server still have to be?"},
		[]store.Item{{ID: "x", Kind: "post", Author: "@Nethermind", Name: "Nethermind", URL: "https://x.com/Nethermind/status/1",
			Text: "Ethereum keeps growing, and hardware demands have grown with it. We built a new way to store Ethereum's state. Full history now fits on an ordinary server. It is faster under real traffic."}}
}

// A question of the note is asked with the name of whose it is, so the split
// reads what the story's items say and who posted them.
func TestTheSplitOfANoteReadsWhoseTheStoryIs(t *testing.T) {
	t.Parallel()
	s, items := nethermind()
	var asked string
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` }, split: func(user string) string {
		asked = user
		return `{"questions":[{"words":"How much faster is the new client version","question":"How much faster is Nethermind's new version?","subject":["Nethermind"]}]}`
	}}
	res, _, err := Run{Model: m.ask, Read: pages{}.read}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Full history now fits on an ordinary server", "Posted by Nethermind", s.Note} {
		if !strings.Contains(asked, want) {
			t.Errorf("the split was asked %q, which lacks %q", asked, want)
		}
	}
	if got := noteQuestions(res); len(got) != 1 || !slices.Equal(got[0].Subject, []string{"Nethermind"}) {
		t.Errorf("questions %+v, want one that is about Nethermind", got)
	}
}

// What the model leaves out of a question Go puts in: the name in the story
// whose it is, first in the subject too. Ethereum says of no story whose it
// is, and a name the story does not hold is made up.
func TestAQuestionNamesWhoseItIs(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		of, question, want string
		subject            []string
	}{
		{"Nethermind", "How big does the server have to be?", "Nethermind: How big does the server have to be?", []string{"Nethermind", "server"}},
		{"Nethermind", "How big is Nethermind's server?", "How big is Nethermind's server?", []string{"Nethermind", "server"}},
		{"Ethereum", "How big is the server?", "How big is the server?", []string{"server"}},
		{"Geth", "How big is the server?", "How big is the server?", []string{"server"}},
		{"", "How big is the server?", "How big is the server?", []string{"server"}},
	} {
		got := held([]noteQuestion{{Of: c.of, Question: c.question, Words: "How big is the server", Subject: []string{"server"}}},
			"How big is the server?", "We built a new way", "Headline: We built a new way\nPosted by Nethermind on Ethereum", nil)
		if len(got) != 1 || got[0].Question != c.want || !slices.Equal(got[0].Subject, c.subject) {
			t.Errorf("of %q, %q gives %+v, want %q about %q", c.of, c.question, got, c.want, c.subject)
		}
	}
}

// What the Bank of Japan's tests have to do with Ethereum is answered by no
// fact that leaves out the bank or Ethereum, report of 25 December 2026.
func TestWhatItMeansForEthereumNamesBoth(t *testing.T) {
	t.Parallel()
	got := held([]noteQuestion{{Of: "Bank of Japan", Question: "What does Ethereum have to do with the Bank of Japan's tests?", Words: "What does Ethereum have to do with this?",
		Subject: []string{"Ethereum", "Bank of Japan"}, Asks: asksEthereum}}, "What does Ethereum have to do with this?", "Bank of Japan links its ledger", "Bank of Japan links its ledger", nil)
	if len(got) != 1 || !slices.Equal(got[0].Subject, []string{"Ethereum", "Bank of Japan"}) {
		t.Fatalf("questions %+v, want one about both", got)
	}
	st := &state{titles: map[string]string{}}
	q := store.Question{Note: true, Text: got[0].Question, Subject: got[0].Subject}
	for quote, want := range map[string]bool{
		"The Bank of Japan's sandbox reaches Ethereum over a bridge.": true,
		"Ethereum's gas limit rose to 60 million.":                    false,
		"The Bank of Japan tests a ledger of its own.":                false,
	} {
		if st.about(store.Fact{Quote: quote}, q) != want {
			t.Errorf("%q answers it: %v, want %v", quote, !want, want)
		}
	}
}

// A note goes on about what its last question named, until it names something
// else.
func TestAQuestionIsAboutWhatTheNoteWasOn(t *testing.T) {
	t.Parallel()
	got := held([]noteQuestion{
		{Question: "What is a server?", Words: "what is a server", Subject: []string{"server"}},
		{Of: "Nethermind", Question: "How fast is Nethermind?", Words: "how fast is it"},
		{Question: "How big does the server have to be for Ethereum?", Words: "how big is the server", Subject: []string{"server", "Ethereum"}},
	}, "what is a server, how fast is it, how big is the server", "", "Nethermind built a new way on Ethereum", nil)
	if len(got) != 3 || got[0].Question != "What is a server?" || got[2].Question != "Nethermind: How big does the server have to be for Ethereum?" || !slices.Equal(got[2].Subject, []string{"Nethermind", "server"}) {
		t.Errorf("questions %+v, want the last to name Nethermind and the first nothing", got)
	}
	got = held([]noteQuestion{
		{Of: "Nethermind", Question: "How fast is Nethermind?", Words: "how fast is it"},
		{Question: "How fast is Reth?", Words: "how fast is Reth", Subject: []string{"Reth"}},
	}, "how fast is it, how fast is Reth", "", "Nethermind built a new way", nil)
	if len(got) != 2 || got[1].Question != "How fast is Reth?" {
		t.Errorf("questions %+v, want the second about Reth", got)
	}
	for _, c := range []struct{ of, question, subject, want string }{
		{"", "How much RAM does the server need?", "RAM", "Nethermind: How much RAM does the server need?"},
		{"server", "How fast is it?", "server", "Nethermind: How fast is it?"},
		{"", "What does restaking mean?", "restaking", "What does restaking mean?"},
		{"Nethermind", "What does restaking mean?", "restaking", "What does restaking mean?"},
		{"", "Who built it?", "it", "Who built it?"},
	} {
		got := held([]noteQuestion{
			{Of: "Nethermind", Question: "How fast is Nethermind?"},
			{Of: c.of, Question: c.question, Subject: []string{c.subject}},
		}, "how fast is it, how much RAM does the server need, what is restaking", "", "Nethermind built a new way", nil)
		if len(got) != 2 || got[1].Question != c.want {
			t.Errorf("%q of %q gives %+v, want %q", c.question, c.of, got, c.want)
		}
	}
}

// A question is for a number alone only where it asks for nothing else.
func TestAsksCount(t *testing.T) {
	t.Parallel()
	for question, want := range map[string]bool{
		"How big does the server have to be?":             true,
		"Nethermind: How big does the server have to be?": true,
		"By how much did fees fall?":                      true,
		"Who bought the stake and how much was paid?":     false,
		"Why did deposits fall, and by how much?":         false,
		"How much was paid, and who paid it?":             false,
		"How much does this matter for Aave?":             false,
		"How does Nethermind keep the history?":           false,
	} {
		if asksCount(question) != want {
			t.Errorf("%q asks for a number: %v, want %v", question, !want, want)
		}
	}
}

// A note an older build read without the name of the story is read again,
// and the questions it had made give way, answered or not.
func TestANoteReadTheOldWayIsReadAgain(t *testing.T) {
	t.Parallel()
	s, items := nethermind()
	splits := 0
	m := &model{narrow: keepAll, plan: noPlan, note: func(string) string { return `{"facts":[],"links":[]}` }, split: func(string) string {
		splits++
		return `{"questions":[{"words":"How much faster is the new client version","question":"How much faster is Nethermind's new version?","of":"Nethermind","subject":["Nethermind"]}]}`
	}}
	s.Research = &store.Research{Note: stories.NoteKey(s.Note), Facts: []store.Fact{{ID: 1, Says: "Lido has 5 new modules.", Quote: "Lido has 5 new modules."}},
		Questions: []store.Question{{ID: 1, Text: "How much better is it?", Note: true, State: store.QuestionAnswered, Answer: []int{1}}}}
	res, _, err := Run{Model: m.ask, Read: pages{}.read}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	s.Research = &res
	res, _, err = Run{Model: m.ask, Read: pages{}.read}.Research(context.Background(), s, items)
	if err != nil {
		t.Fatal(err)
	}
	if splits != 1 {
		t.Errorf("the note was read %d times, want once more and not again", splits)
	}
	for _, q := range res.Questions {
		if q.Note && !q.Reason && q.Asked() != (q.Text == "How much faster is Nethermind's new version?") {
			t.Errorf("question %+v, want the old one aside and the new one asked", q)
		}
	}
}

// How much and how big are answered by a number, and by one of what the
// question is about: not by a sentence with none, nor by another client's.
func TestHowMuchIsAnsweredByANumberOfItsOwn(t *testing.T) {
	t.Parallel()
	st := &state{res: &store.Research{}, titles: map[string]string{}}
	big := store.Question{Text: "How big does the server for Nethermind have to be?", Subject: []string{"server", "Nethermind"}}
	for quote, want := range map[string]bool{
		"Full history of Nethermind now fits on an ordinary server.":        false,
		"MiB, and the engine server sets 128 MiB.":                          false,
		"A full archive of Nethermind takes 2.3 TB, and 3 TB are advised.":  true,
		"We built a new way for Nethermind to store state, on 25 December.": false,
	} {
		if got := st.about(store.Fact{Quote: quote, Page: "https://a.example/b"}, big); got != want {
			t.Errorf("%q answers %q: %v, want %v", quote, big.Text, got, want)
		}
	}
	if q := (store.Question{Text: "How does it work?"}); !st.about(store.Fact{Quote: "It keeps the state flat."}, q) {
		t.Errorf("%q wants a number, and asks for none", q.Text)
	}
}
