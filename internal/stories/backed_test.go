package stories

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// looks and mends say a is an ask of the fact check, for its odds or for
// the sentences it doubts.
func looks(a Ask) bool { return a.Choices != nil }
func mends(a Ask) bool { return strings.Contains(a.Schema, `"mends"`) }

// sentencesAsked is the sentences a asks the fact check of, by their
// numbers from 1.
func sentencesAsked(a Ask) []string {
	var out []string
	asked := ""
	for _, head := range []string{"The sentences to check:\n", "The sentences:\n", "a number:\n"} {
		if _, after, ok := strings.Cut(a.User, head); ok {
			asked = after
			break
		}
	}
	for line := range strings.Lines(asked) {
		if strings.HasPrefix(line, " ") {
			// A line of the sources under a sentence.
			continue
		}
		n, text, ok := strings.Cut(strings.TrimSpace(line), ". ")
		if k, err := strconv.Atoi(n); ok && err == nil && k == len(out)+1 {
			out = append(out, text)
		}
	}
	return out
}

// ruled is the fact check's look at the sentences of a, or its reading of
// their numbers: each is right, but one that has the words of a key of
// rulings, which takes that one. How likely it mixes a number up is only in
// what is asked of the numbers, and is there its wrong when it has none.
func ruled(a Ask, rulings map[string]ruling) string {
	odds := [][]float64{}
	for _, text := range sentencesAsked(a) {
		of, mixed := []float64{1, 0, 0, 0}, 0.0
		for words, r := range rulings {
			if strings.Contains(text, words) {
				of, mixed = []float64{1 - r.wrong - r.unsaid, r.wrong, r.unsaid, 0}, cmp.Or(r.mixed, r.wrong)
			}
		}
		if ofNumbers(a) || ofOwners(a) {
			of = []float64{1 - mixed, mixed}
		}
		odds = append(odds, of)
	}
	return asJSON(odds)
}

// put is the fact check's mending of the sentences a names: each as it is,
// with nothing to say of it, but one that has the words of a key of
// instead, which takes that text.
func put(a Ask, instead map[string]string) string {
	type mend struct {
		N       int    `json:"n"`
		Says    string `json:"says"`
		Instead string `json:"instead"`
	}
	all, out := sentencesAsked(a), []mend{}
	_, named, _ := strings.Cut(a.User, "what no source states: ")
	named, _, _ = strings.Cut(named, ". For each")
	for _, n := range strings.Split(named, ", ") {
		k, err := strconv.Atoi(n)
		if err != nil {
			panic(err)
		}
		m := mend{N: k, Instead: all[k-1]}
		for words, text := range instead {
			if strings.Contains(all[k-1], words) {
				m.Says, m.Instead = "x", text
			}
		}
		out = append(out, m)
	}
	return asJSON(map[string][]mend{"mends": out})
}

func asJSON(v any) string {
	answer, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(answer)
}

// wrong and unsaid are rulings of a sentence the sources surely say
// otherwise and of one none states, and doubt of one that is more likely
// right.
var (
	wrong  = ruling{wrong: 1}
	unsaid = ruling{unsaid: 1}
	doubt  = ruling{wrong: 0.3}
)

// checker answers a drafting from drafts in turn, a look of the fact check
// from checks in turn, see ruled, the last again once they run out and the
// same for the reading of its numbers, and its mending from instead, and keeps every ask.
type checker struct {
	drafts  []string
	checks  []map[string]ruling
	instead map[string]string
	asks    []Ask
}

// ofNumbers says a asks of the numbers alone.
func ofNumbers(a Ask) bool { return slices.Equal(a.Choices, sameOrNot) }

// ofOwners says a asks whose the numbers are that somebody told.
func ofOwners(a Ask) bool { return slices.Equal(a.Choices, owners) }

func (m *checker) ask(_ context.Context, a Ask) (string, error) {
	m.asks = append(m.asks, a)
	switch {
	case ofNumbers(a), ofOwners(a):
		return ruled(a, m.checks[0]), nil
	case looks(a):
		return ruled(a, next(&m.checks)), nil
	case mends(a):
		return put(a, m.instead), nil
	}
	return next(&m.drafts), nil
}

// next takes the first of list, and keeps the last for good.
func next[T any](list *[]T) T {
	v := (*list)[0]
	if len(*list) > 1 {
		*list = (*list)[1:]
	}
	return v
}

// backing is an editor of m, for a round with no brief.
func backing(t *testing.T, m Model) *Editor {
	t.Helper()
	return &Editor{Store: openStore(t, time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)), Model: m}
}

// A sentence the fact check doubts is written as the sources have it, in
// its place, before the user sees it, and nothing else of the drafts
// changes, as they asked on 24 December 2026: no number may be mixed up,
// no right sentence may turn red, and it has to be faster than writing the
// drafts again. Only one that is surely wrong still is marked. The
// sentences are of the brief of 23 December 2026.
func TestADoubtedSentenceIsPutRightInPlace(t *testing.T) {
	t.Parallel()
	const (
		line  = "SEAL counted 87 incidents. Protocols lost $7.88 million last week, and exploits cost $6.31 million."
		first = "SEAL lost $7.88 million last week."
		blurb = "It was a bad week. " + first + " SEAL counted 87 incidents."
	)
	items := map[string]store.Item{"a": {ID: "a", Title: "Security report", Text: line}}
	s := store.Story{ID: "s", Items: []string{"a"}}
	for name, c := range map[string]struct {
		checks  []map[string]ruling
		instead map[string]string
		answer  map[string]string
		// blurb is the one it ends with, blurb itself when "", and head
		// the headline, marks what is red, mended the sentence put right,
		// first when "", asks how often the model is asked, stays the
		// sentences left unmarked though the sources do not say them, and
		// end how the check ended.
		blurb, head, marks, mended string
		asks, fails                int
		stays                      []string
		end                        CheckEnd
	}{
		"nothing in doubt": {checks: []map[string]ruling{nil}, asks: 2},
		"a wrong one": {checks: []map[string]ruling{{"SEAL lost": wrong}, nil}, instead: map[string]string{"SEAL lost": "Protocols lost $7.88 million last week."},
			blurb: "It was a bad week. Protocols lost $7.88 million last week. SEAL counted 87 incidents.", asks: 4},
		"a right one in doubt stays": {checks: []map[string]ruling{{"SEAL counted": doubt}}, asks: 4},
		"one no source states goes": {checks: []map[string]ruling{{"SEAL lost": unsaid}, nil}, instead: map[string]string{"SEAL lost": ""},
			blurb: "It was a bad week. SEAL counted 87 incidents.", asks: 4},
		"one that then repeats another goes": {checks: []map[string]ruling{{"SEAL lost": wrong}, nil}, instead: map[string]string{"SEAL lost": "SEAL counted 87 incidents"},
			blurb: "It was a bad week. SEAL counted 87 incidents.", asks: 4},
		"a number mixed up by its own line": {checks: []map[string]ruling{{"SEAL lost": {mixed: 1}}, nil}, instead: map[string]string{"SEAL lost": "Protocols lost $7.88 million last week."},
			blurb: "It was a bad week. Protocols lost $7.88 million last week. SEAL counted 87 incidents.", asks: 4},
		"that alone takes nothing out": {checks: []map[string]ruling{{"SEAL lost": {mixed: 1}}}, instead: map[string]string{"SEAL lost": ""}, asks: 4},
		"one still surely wrong is red": {checks: []map[string]ruling{{"$7.88 million": wrong}}, instead: map[string]string{"$7.88 million": "SEAL lost some $7.88 million last week."},
			blurb: "It was a bad week. SEAL lost some $7.88 million last week. SEAL counted 87 incidents.", marks: "SEAL lost some $7.88 million last week.", asks: 4},
		"one it leaves as it is is not":    {checks: []map[string]ruling{{"SEAL lost": wrong}}, instead: map[string]string{"SEAL lost": first}, asks: 4},
		"one it only writes longer is not": {checks: []map[string]ruling{{"SEAL lost": wrong}}, instead: map[string]string{"SEAL lost": "SEAL lost $7,880,000 last week."}, asks: 4},
		"a worse mending goes again":       {checks: []map[string]ruling{{"SEAL counted": doubt}, {"Kraken": wrong}}, instead: map[string]string{"SEAL counted": "Kraken counted 87 incidents."}, asks: 4},
		"one a little in doubt after stays": {checks: []map[string]ruling{{"SEAL counted": doubt}, {"SEAL saw": {wrong: 0.4}}}, instead: map[string]string{"SEAL counted": "SEAL saw 87 incidents."},
			blurb: "It was a bad week. " + first + " SEAL saw 87 incidents.", mended: "SEAL counted 87 incidents.", asks: 4},
		"a worse headline goes again":       {checks: []map[string]ruling{{"SEAL hit": doubt}, {"Kraken": wrong}}, instead: map[string]string{"SEAL hit": "Kraken hit"}, asks: 4},
		"two sentences are not put there":   {checks: []map[string]ruling{{"SEAL counted": doubt}}, instead: map[string]string{"SEAL counted": "SEAL counted. It was 87."}, asks: 4},
		"one it can say nothing of is not":  {checks: []map[string]ruling{{"SEAL lost": wrong}}, asks: 4, stays: []string{first}},
		"one only likely wrong is never":    {checks: []map[string]ruling{{"SEAL lost": {wrong: redAt - 0.01}}}, instead: map[string]string{"SEAL lost": "Protocols lost $9 million."}, asks: 4, stays: []string{first}},
		"a number made up is not put there": {checks: []map[string]ruling{{"SEAL lost": wrong}}, instead: map[string]string{"SEAL lost": "Protocols lost $9 million."}, marks: first, asks: 4},
		"a headline": {checks: []map[string]ruling{{"SEAL hit": wrong}, nil}, instead: map[string]string{"SEAL hit": "The headline: Protocols lose $7.88 million."},
			head: "Protocols lose $7.88 million", asks: 4},
		"a little in doubt, it does not go": {checks: []map[string]ruling{{"SEAL counted": doubt}}, instead: map[string]string{"SEAL counted": ""}, asks: 4},
		"one cut off is not put there":      {checks: []map[string]ruling{{"SEAL counted": doubt}}, instead: map[string]string{"SEAL counted": strings.Repeat("Protocols ", 20)}, asks: 4},
		"a headline is never empty":         {checks: []map[string]ruling{{"SEAL hit": unsaid}}, instead: map[string]string{"SEAL hit": ""}, asks: 4, stays: []string{"SEAL hit"}},
		"one it writes anew is there still": {checks: []map[string]ruling{{"SEAL lost": unsaid}}, instead: map[string]string{"SEAL lost": "SEAL lost $9 million."}, asks: 4, stays: []string{first}},
		"no second look that reads": {checks: []map[string]ruling{{"SEAL hit": unsaid}}, instead: map[string]string{"SEAL hit": ""}, answer: map[string]string{"again": `[]`},
			asks: 4, fails: 1, stays: []string{"SEAL hit"}, end: CheckNotAgain},
		"no look that reads": {checks: []map[string]ruling{nil}, answer: map[string]string{"look": `[[1,0,0,0]]`}, asks: 2, fails: 1, end: CheckUnanswered},
		"no reading of the numbers": {checks: []map[string]ruling{{"SEAL lost": wrong}, nil}, instead: map[string]string{"SEAL lost": "Protocols lost $7.88 million last week."}, answer: map[string]string{"numbers": `[]`},
			blurb: "It was a bad week. Protocols lost $7.88 million last week. SEAL counted 87 incidents.", asks: 4, fails: 1},
		"no mending that reads": {checks: []map[string]ruling{{"SEAL lost": wrong, "SEAL counted": doubt}}, answer: map[string]string{"mend": `{"mends":[]}`}, asks: 3, fails: 1, stays: []string{first}, end: CheckUnmended},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			m := &checker{checks: c.checks, instead: c.instead}
			e := backing(t, func(ctx context.Context, a Ask) (string, error) {
				answer, err := m.ask(ctx, a)
				if ofNumbers(a) && c.answer["numbers"] != "" {
					return c.answer["numbers"], nil
				}
				if looks(a) && len(m.asks) == 4 && c.answer["again"] != "" {
					return c.answer["again"], nil
				}
				if looks(a) && !ofNumbers(a) && c.answer["look"] != "" {
					return c.answer["look"], nil
				}
				if mends(a) && c.answer["mend"] != "" {
					return c.answer["mend"], nil
				}
				return answer, err
			})
			other := store.Draft{Headline: "Week of exploits", Blurb: "Exploits cost $6.31 million."}
			var r Result
			got := e.checked(context.Background(), &r, []store.Draft{{Headline: "SEAL hit", Blurb: blurb}, other}, func(drafts []store.Draft) factCheck {
				return BackedCheck(s, drafts, items, nil, "", nil)
			})
			want := store.Draft{Headline: cmp.Or(c.head, "SEAL hit"), Blurb: cmp.Or(c.blurb, blurb), Unstated: c.marks}
			// A look that reads says how many sentences it read of each.
			if c.answer["look"] == "" {
				want.Checked, other.Checked = 4, 2
			}
			switch {
			case c.blurb != "":
				want.Mended = cmp.Or(c.mended, first)
			case c.head != "":
				want.Mended = "SEAL hit"
			}
			if len(got) != 2 || got[0] != want || got[1] != other {
				t.Errorf("the drafts are %+v, want %+v and the other as it was", got, want)
			}
			if len(m.asks) != c.asks || r.FactChecks != c.asks || r.FactCheckFails != c.fails || (r.Mended > 0) != (want.Mended != "") || (r.Differs > 0) != (c.marks != "") {
				t.Errorf("%d asks, %+v, want %d asks and %d failed", len(m.asks), r, c.asks, c.fails)
			}
			// The reading of the numbers is a help to the look, and the
			// look alone rules without it.
			if r.CheckEnd != c.end || !slices.Equal(r.NoSource, c.stays) {
				t.Errorf("ended %d with %q staying, want %d with %q", r.CheckEnd, r.NoSource, c.end, c.stays)
			}
			// The mending begins as the look before it, so the model reads
			// only its end.
			if len(m.asks) > 2 {
				look, _, _ := strings.Cut(m.asks[1].User, verdictsAsked)
				if !ofNumbers(m.asks[0]) || !strings.HasPrefix(m.asks[2].User, look) || m.asks[1].System != m.asks[2].System {
					t.Errorf("the mending does not begin as the look before it:\n%s", m.asks[2].User)
				}
			}
			for _, a := range m.asks {
				if !json.Valid([]byte(a.Schema)) {
					t.Errorf("the schema does not read: %s", a.Schema)
				}
			}
		})
	}
}

// A number the drafting made up, marked on its card, loses its mark when
// its sentence is put right.
func TestAMarkGoesWithItsSentence(t *testing.T) {
	t.Parallel()
	m := &checker{checks: []map[string]ruling{{"$9": wrong}, nil}, instead: map[string]string{"$9": "It cost money."}}
	got := backing(t, m.ask).checked(context.Background(), &Result{}, []store.Draft{{Headline: "Up 40 %", Blurb: "It cost $9.", Unstated: "40 %\n$9"}}, func(drafts []store.Draft) factCheck {
		return BackedCheck(store.Story{}, drafts, nil, nil, "", nil)
	})
	if got[0].Blurb != "It cost money." || got[0].Unstated != "40 %" {
		t.Errorf("%+v, want the sentence put right and only 40 %% marked", got[0])
	}
}

// The fact check reads the items, the pages of Tim's note and the note,
// whose facts count as sources, and every sentence of the model's drafts
// by its number, the headline last, never Tim's own wording.
func TestTheCheckReadsTheSourcesAndTheModelsDrafts(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{"a": {ID: "a", URL: "https://a.example/1", Kind: "post", Title: "Devnet date", Text: "The first devnet runs on 3 March."}}
	s := store.Story{ID: "s", Items: []string{"a"}, HandEdit: &store.Draft{Headline: "Tim's own", Blurb: "His words."}}
	pages := []store.Linked{{URL: "https://b.example/notes", Title: "Call notes", Text: "Clients agreed the date."}}
	a := BackedCheck(s, []store.Draft{{Headline: "Fork date set", Blurb: "The devnet runs in March. Clients agreed."}, {Headline: "Devnet soon", Blurb: "It is close."}}, items, nil, "The date was agreed on the call.", pages).lookAsk()
	for _, want := range []string{"The first devnet runs on 3 March.", "Clients agreed the date.", "Tim's note, whose facts are as good as the items': The date was agreed on the call.",
		"Draft 1:\n1. The devnet runs in March.\n2. Clients agreed.\n3. The headline: Fork date set\nDraft 2:\n4. It is close.\n5. The headline: Devnet soon\n"} {
		if !strings.Contains(a.User, want) {
			t.Errorf("the check does not read %q:\n%s", want, a.User)
		}
	}
	if strings.Contains(a.User, "His words.") {
		t.Errorf("the check reads Tim's own wording:\n%s", a.User)
	}
}

// A researched story is checked against what its pages say in their own
// words, never the core, the background or the sides, which are the
// model's retelling: research's core had turned the SEC's news round,
// and the check passed the drafts that said it, 17 December 2026.
func TestTheCheckReadsOnlyThePagesOwnWords(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Items: []string{"a"}, Research: &store.Research{Core: "The SEC keeps the rule.", Background: "The rule is old.",
		Facts: []store.Fact{{ID: 1, Says: "The SEC keeps it.", Quote: "the Commission rescinds the rule", Page: "https://sec.example/1", Kind: "primary"}, {ID: 2, Says: "It is from 2005.", Page: "https://sec.example/2", Kind: "primary"}},
		Sides: []store.Side{{Who: "brokers", Says: "They like the rule."}}}}
	a := BackedCheck(s, []store.Draft{{Headline: "SEC keeps the rule", Blurb: "It stays."}}, nil, nil, "", nil).lookAsk()
	sources, _, _ := strings.Cut(a.User, "The sentences to check:")
	for _, want := range []string{"the Commission rescinds the rule", "It is from 2005."} {
		if !strings.Contains(sources, want) {
			t.Errorf("the check does not read %q:\n%s", want, sources)
		}
	}
	for _, never := range []string{"SEC keeps", "rule is old", "They like"} {
		if strings.Contains(sources, never) {
			t.Errorf("the check reads the model's own words, %q:\n%s", never, sources)
		}
	}
	if s.Research.Core == "" || s.Research.Facts[0].Says == "" {
		t.Error("the check changed the story's research")
	}
}

// The check's answers are held to the sentences they were asked of.
func TestTheChecksAnswersKeepTheRules(t *testing.T) {
	t.Parallel()
	got, err := ParseOdds(`[[0.5,0.25,0.25,0],[0,0,0,1]]`, 2)
	if err != nil || !slices.Equal(got, []ruling{{wrong: 0.25, unsaid: 0.25}, {}}) {
		t.Errorf("read %v, %v", got, err)
	}
	for _, bad := range []string{`{}`, `null`, `[]`, `[[1,0,0,0]]`, `[[1,0,0,0],[1,0,0]]`, `[[1,0,0,0],[1,-1,0,0]]`, `[[1,0,0,0],[2,0,0,0]]`} {
		if _, err := ParseOdds(bad, 2); err == nil {
			t.Errorf("%s reads", bad)
		}
	}
	entry := func(n int, rest string) string { return fmt.Sprintf(`{"n":%d,"says":"x"%s}`, n, rest) }
	if got, err := ParseMends(`{"mends":[`+entry(2, `,"instead":"In\nApril."`)+`,`+entry(5, `,"instead":"The headline: It is set"`)+`]}`, []int{1, 4}); err != nil || !slices.Equal(got, []mend{{"x", "In April."}, {"x", "It is set"}}) {
		t.Errorf("read %q, %v", got, err)
	}
	for _, bad := range []string{`{}`, `{"mends":[` + entry(2, `,"instead":""`) + `]}`, `{"mends":[` + entry(5, `,"instead":""`) + `,` + entry(2, `,"instead":""`) + `]}`, `{"mends":[` + entry(2, ``) + `,` + entry(5, `,"instead":""`) + `]}`} {
		if _, err := ParseMends(bad, []int{1, 4}); err == nil {
			t.Errorf("%s reads", bad)
		}
	}
}

// FuzzParseOdds reads what comes back for a look, which is untrusted: it
// never panics, and what it reads is how likely each sentence is wrong,
// whether it says the news again and whose the things in it are.
func FuzzParseOdds(f *testing.F) {
	f.Add(`[[0.9,0.1,0,0]]`, 1)
	f.Add(`[]`, 0)
	f.Add(`[[1e999,0,0,0]]`, 1)
	f.Add(`[[0.2,0.8]]`, 1)
	f.Add(`{"whose":["Lido"]}`, 1)
	f.Fuzz(func(t *testing.T, answer string, n int) {
		if n < 0 || n > 100 {
			return
		}
		if again, err := SaysAgain(answer, n); err == nil && len(again) != n {
			t.Errorf("%d answers of %d sentences", len(again), n)
		}
		if another, err := Another(answer, make([]Belonging, n)); err == nil && len(another) != n {
			t.Errorf("%d owners of %d things", len(another), n)
		}
		got, err := ParseOdds(answer, n)
		if err != nil {
			return
		}
		if len(got) != n {
			t.Errorf("%d rulings of %d sentences", len(got), n)
		}
		for _, r := range got {
			if !(r.wrong >= 0 && r.wrong <= 1 && r.unsaid >= 0 && r.unsaid <= 1) {
				t.Errorf("read %+v", r)
			}
		}
	})
}

// FuzzParseMends reads what the model writes in place of a sentence, which
// is untrusted: it never panics, and what it reads is one line for each.
func FuzzParseMends(f *testing.F) {
	f.Add(`{"mends":[{"n":1,"says":"on 3 March","instead":"It runs on 3 March."}]}`, 1)
	f.Add(`{"mends":[]}`, 0)
	f.Add(`{"mends":[{"n":0,"says":"x","instead":"a\nb"}]}`, 1)
	f.Fuzz(func(t *testing.T, answer string, n int) {
		if n < 0 || n > 100 {
			return
		}
		at := make([]int, n)
		for i := range at {
			at[i] = i
		}
		got, err := ParseMends(answer, at)
		if err != nil {
			return
		}
		if len(got) != n {
			t.Errorf("%d mended of %d sentences", len(got), n)
		}
		for _, m := range got {
			if m.says != oneLine(m.says) || m.instead != oneLine(m.instead) {
				t.Errorf("read %+v", m)
			}
		}
	})
}

// Tim's own words are checked too, as he asked on 23 December 2026: he
// typed £40 where the source says £35. Only what he wrote himself is
// asked of, against the story's sources and his note, and of it only a
// sentence the sources say otherwise is marked, never his own voice nor
// what no source speaks of. The number a draft made up stays marked.
func TestYourOwnWordsAreCheckedAgainstTheSources(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	mine := store.Draft{Headline: "Rattle checks 570k signatures", Blurb: "It synced a devnet of 37,045 blocks. The release comes in Q3 2027. Its makers met in Berlin. I like where this goes."}
	edit := func(d store.Draft, note string) {
		t.Helper()
		if err := st.UpdateBrief(id, func(b *store.Brief) error {
			s := &b.Stories[0]
			s.HandEdit, s.Note = &d, note
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	edit(mine, "")
	// check is what the app does once he leaves the field, with the
	// review's part of it left to its own tests.
	check := func() ([]Checked, Result) {
		t.Helper()
		w, ok, err := e.Words(id, story)
		if err != nil || !ok {
			return nil, Result{}
		}
		found, took, err := e.CheckWords(context.Background(), w)
		if err != nil {
			t.Fatal(err)
		}
		return found, took
	}
	m := &checker{checks: []map[string]ruling{{"Q3 2027": wrong, "Berlin": unsaid, "I like": doubt}}, instead: map[string]string{"Q3 2027": "The release comes in Q1 2027."}}
	e.Model = m.ask
	found, took := check()
	if took.Differs != 1 || took.Sentences != 3 || took.FactChecks != 2 {
		t.Fatalf("%+v, want his three sentences asked of and one the sources say otherwise", took)
	}
	if want := []Checked{{"The release comes in Q3 2027.", true}, {"Its makers met in Berlin.", false}, {"I like where this goes.", false}}; !slices.Equal(found, want) {
		t.Errorf("found %+v, want %+v", found, want)
	}
	if _, asked, _ := strings.Cut(m.asks[0].User, "The sentences to check:\n"); strings.Contains(asked, "37,045") || strings.Contains(asked, "The headline") {
		t.Errorf("a sentence of the model's is checked again:\n%s", asked)
	}
	if !strings.Contains(m.asks[0].User, "whole:\n"+mine.Blurb) {
		t.Errorf("the check does not read his blurb whole:\n%s", m.asks[0].User)
	}

	// One that is found right when it is to be put right is not marked.
	m = &checker{checks: m.checks}
	e.Model = m.ask
	if found, took := check(); took.Doubted != 1 || slices.ContainsFunc(found, func(c Checked) bool { return c.Differs }) {
		t.Errorf("found %+v, want none marked where the two answers do not agree", found)
	}

	// A part of a model's sentence is his: cut, it may say the opposite.
	cutOff := mine
	cutOff.Blurb = "A devnet of 37,045 blocks."
	edit(cutOff, "")
	m.checks = []map[string]ruling{nil}
	if found, _ := check(); len(found) != 1 || found[0].Text != cutOff.Blurb {
		t.Errorf("checked %+v, want the part he left of the model's sentence", found)
	}

	// His note is a source, and so is a page it links to. What the check
	// reads has its key: the same words with another note are another.
	edit(mine, "")
	was, _, _ := e.Words(id, story)
	e.Pages = func(_ context.Context, link string) (store.Linked, error) {
		return store.Linked{URL: link, Text: "Rattle ships in the third quarter."}, nil
	}
	edit(mine, "The release moved to Q3 2027, its makers told me: https://rattle.example/plan")
	m.checks = []map[string]ruling{nil}
	check()
	if asked := m.asks[len(m.asks)-1].User; !strings.Contains(asked, "its makers told me") || !strings.Contains(asked, "Rattle ships in the third quarter.") {
		t.Errorf("the check does not read his note and its page:\n%s", asked)
	}
	if now, _, _ := e.Words(id, story); was.Key == now.Key {
		t.Error("another note makes the same check")
	}

	// Words that are all the model's ask nothing.
	edit(mineTaken, "")
	if _, ok, err := e.Words(id, story); err != nil || ok {
		t.Errorf("err %v, there is a check to make of sentences of the model's drafts", err)
	}
}

// Of his words, a number further off than rounding is red, and one the
// model would only write out is not. One the look finds right is doubted
// where Go says it is given to who only told it, and red only when the model
// says the number is another's too.
func TestYourOwnNumberIsRedOnlyWhenItIsAnother(t *testing.T) {
	t.Parallel()
	const source = "The Bank caps issuance at £35 billion. The rate is 4.5 %. Coinbase reported revenue of $1.91 billion. Securitize reports that tokenized assets added $16.6 billion."
	sure := map[string]ruling{"": wrong}
	for _, c := range []struct {
		typed, instead string
		checks         map[string]ruling
		red            bool
		asks           int
	}{
		{"The Bank caps issuance at £40 billion.", "The Bank caps issuance at £35 billion.", sure, true, 2},
		{"The rate is 45 %.", "The rate is 4.5 %.", sure, true, 2},
		{"The Bank caps issuance at £35bn.", "The Bank caps issuance at £35 billion.", sure, false, 2},
		{"The Bank caps issuance at £35.", "The Bank caps issuance at £35 billion.", nil, true, 2},
		{"Coinbase made $1.91 billion.", "Coinbase had revenue of $1.91 billion.", nil, false, 2},
		{"Securitize added $16.6 billion.", "Tokenized assets added $16.6 billion.", map[string]ruling{"": {mixed: 1}}, true, 3},
		{"Securitize added $16.6 billion.", "Securitize added $16.6 billion.", map[string]ruling{"": {mixed: 1}}, false, 3},
	} {
		m := &checker{checks: []map[string]ruling{c.checks}, instead: map[string]string{"": c.instead}}
		d := store.Draft{Blurb: c.typed}
		s := store.Story{ID: "s", Items: []string{"a"}, HandEdit: &d}
		w := WordsCheck{story: s, mine: typedSentences(s), in: reading{items: map[string]store.Item{"a": {ID: "a", Title: "News", Text: source}}}}
		found, _, err := backing(t, m.ask).CheckWords(context.Background(), w)
		if err != nil || len(found) != 1 || found[0].Differs != c.red || len(m.asks) != c.asks {
			t.Errorf("%q: %+v after %d asks, err %v, want it red: %v after %d", c.typed, found, len(m.asks), err, c.red, c.asks)
		}
	}
}

// A check of his words whose mending did not answer found nothing, so it is
// made again and no mark goes meanwhile.
func TestAMendingThatFailsFindsNothing(t *testing.T) {
	t.Parallel()
	d := store.Draft{Blurb: "The cap is £40 billion."}
	s := store.Story{ID: "s", Items: []string{"a"}, HandEdit: &d}
	w := WordsCheck{story: s, mine: typedSentences(s), in: reading{items: map[string]store.Item{"a": {ID: "a", Title: "The cap is £35 billion."}}}}
	m := &checker{checks: []map[string]ruling{{"": wrong}}}
	found, took, err := backing(t, func(ctx context.Context, a Ask) (string, error) {
		if mends(a) {
			return "", errors.New("the model is gone")
		}
		return m.ask(ctx, a)
	}).CheckWords(context.Background(), w)
	if err != nil || found != nil || took.FactCheckFails != 1 {
		t.Errorf("found %+v, %+v, err %v, want nothing", found, took, err)
	}
}

// A number that lost its billion is another number, and the model reads
// over it: Tim typed £40 for a cap of £40 billion, and it said the two
// agree. A number the sources state, one rounded and one no source has at
// any scale stay as the model ruled.
func TestANumberAtAnotherScaleDiffers(t *testing.T) {
	t.Parallel()
	pool := amounts("The Bank caps issuance at £40 billion per issuer. 3,500,000,000 tokens were minted, 22 % of supply, for $9.9M.")
	for text, want := range map[string]bool{
		"UK caps stablecoin issuance at £40":           true,
		"UK caps stablecoin issuance at £40bn":         false,
		"Attackers minted 3.5 million tokens":          true,
		"Attackers minted 3.5 billion tokens":          false,
		"It drained nearly $10 million":                false,
		"It drained $9.9 billion":                      true,
		"The price fell 22 percent":                    false,
		"The bridge had run for $77 a day":             false,
		"I would not bet £5 on it, and I like to bet.": false,
	} {
		if got := offScale(text, pool); got != want {
			t.Errorf("%q is off by a scale: %v, want %v", text, got, want)
		}
	}
	// It is red whatever the model says of it.
	m := &checker{checks: []map[string]ruling{nil}}
	mine := store.Draft{Headline: "UK cap set", Blurb: "The Bank caps issuance at £40 billion."}
	for blurb, want := range map[string]bool{"The Bank caps issuance at £40.": true, "The Bank caps issuance at £40 billion.": false} {
		got, ok := backing(t, m.ask).look(context.Background(), &Result{}, polishCheck(mine, store.Draft{Blurb: blurb}))
		if !ok || got[0].red() != want {
			t.Errorf("%q: %+v, want it red: %v", blurb, got, want)
		}
	}
}

// A record the finding has far off is never told as near, in a headline or in
// a blurb, and one that is near is left as it was.
func TestARecordFarOffIsNotNear(t *testing.T) {
	t.Parallel()
	const far = "It is 69 % under its record: 22.8 million on 14 December 2023."
	for _, tc := range []struct{ text, sources, want string }{
		{"Gnosis Chain activity nears 2023 record", far, "Gnosis Chain activity stays under 2023 record"},
		{"Token value nears previous records", "It is 96 % under its record: $802 million on 31 January 2024.", "Token value stays under previous records"},
		{"ZKsync Era is close to its all-time high", "It is less than 1 % of its record: 465k on 25 January 2024.", "ZKsync Era is under its all-time high"},
		{"Activity grew 88 percent, nearing the old peak.", far, "Activity grew 88 percent, still under the old peak."},
		{"Fraxtal activity nears all time high", "It is 12 % under its record: 512k on 1 June 2025.", ""},
		{"Fraxtal activity nears all time high", "Its record: 512k on 1 June 2025.", ""},
		{"Fraxtal market cap trails its all time high", far, ""},
		{"Nearly 7 million operations are far below the record", far, ""},
		{"Fraxtal token value nears $35 million", far, ""},
	} {
		drafts := []store.Draft{{Headline: tc.text, Blurb: "One. " + tc.text + " Two."}}
		got := underRecord(drafts, tc.sources)
		if tc.want == "" {
			if got != nil {
				t.Errorf("%q with %q became %+v", tc.text, tc.sources, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Headline != tc.want || got[0].Blurb != "One. "+tc.want+" Two." || drafts[0].Headline != tc.text {
			t.Errorf("%q with %q became %+v, want %q", tc.text, tc.sources, got, tc.want)
		}
	}
}

// Write's own check puts it right, whatever the model says of the draft.
func TestTheCheckPutsAFarRecordRight(t *testing.T) {
	t.Parallel()
	m := &checker{checks: []map[string]ruling{nil}}
	check := func(drafts []store.Draft) factCheck {
		return factCheck{sources: "It is 69 % under its record: 22.8 million on 14 December 2023.", all: sentencesOfDrafts(drafts)}
	}
	got := backing(t, m.ask).checked(context.Background(), &Result{}, []store.Draft{{Headline: "Activity nears 2023 record", Blurb: "It grew."}}, check)
	if len(got) != 1 || got[0].Headline != "Activity stays under 2023 record" {
		t.Errorf("the check left %+v", got)
	}
}
