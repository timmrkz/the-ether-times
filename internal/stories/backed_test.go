package stories

import (
	"context"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// backedModel answers a drafting from drafts in turn and the check of a
// round from checks in turn, the last again once they run out, and
// keeps every ask.
type backedModel struct {
	drafts, checks []string
	asks           []Ask
}

func (m *backedModel) ask(_ context.Context, a Ask) (string, error) {
	m.asks = append(m.asks, a)
	list := &m.drafts
	if strings.Contains(a.Schema, `"unbacked"`) {
		list = &m.checks
	}
	answer := (*list)[0]
	if len(*list) > 1 {
		*list = (*list)[1:]
	}
	return answer, nil
}

// A draft that says what no source of its story states is left out and
// written again, from its angle, told the claim it made, and only the
// new draft is checked in turn, as Tim asked on 14 December 2026, when
// drafts made up what no source said. The drafts the fact check found
// backed stay as they were, in their places.
func TestADraftThatSaysWhatNoSourceStatesIsWrittenAgain(t *testing.T) {
	t.Parallel()
	m := &backedModel{
		drafts: []string{
			`{"drafts":[{"angle":"change","headline":"Fork date set","blurb":"` + told(aBlurb, "change") + `"},{"angle":"how","headline":"Devnet in March","blurb":"` + told(aBlurb, "how") + `"}]}`,
			`{"drafts":[{"angle":"how","headline":"How devnets work","blurb":"` + told(aBlurb, "again") + `"}]}`,
		},
		checks: []string{`{"unbacked":[{"draft":2,"says":["the devnet starts on 3 March"]}]}`, `{"unbacked":[]}`},
	}
	e := &Editor{Model: m.ask}
	r := &Result{}
	drafts, err := e.checked(context.Background(), settings{words: 40}, 2, r, nil, func(angles []Angle) Ask {
		keys := ""
		for _, a := range angles {
			keys += a.Key + " "
		}
		return Ask{User: "Angles: " + keys, Think: draftThink}
	}, func(drafts []store.Draft) Ask { return BackedAsk(store.Story{}, drafts, nil, nil, "", nil) })
	if err != nil {
		t.Fatal(err)
	}
	if got := draftHeadlines(drafts); got != "Fork date set|How devnets work" || r.Unbacked != 1 || r.FactChecks != 2 || r.FactCheckFails != 0 {
		t.Errorf("the round is %v after %d fact checks and %d unbacked, want the unbacked draft written again", got, r.FactChecks, r.Unbacked)
	}
	if len(m.asks) != 4 {
		t.Fatalf("%d asks, want a drafting, a fact check, a drafting again and a fact check", len(m.asks))
	}
	again := m.asks[2].User
	if !strings.Contains(again, "Angles: how ") || !strings.Contains(again, "- the devnet starts on 3 March") || !strings.Contains(again, "- Fork date set: ") {
		t.Errorf("the drafting asked again is not told the angle it lacks, the claim and the draft it keeps:\n%s", again)
	}
	if m.asks[2].Think != 0 {
		t.Errorf("the drafting asked again thinks for %d tokens, want none: it only leaves out the claims named, issue 187", m.asks[2].Think)
	}
	if second := m.asks[3].User; !strings.Contains(second, "1. How devnets work: ") || strings.Contains(second, "Fork date set") {
		t.Errorf("the second fact check does not read the new draft alone:\n%s", second)
	}
}

// A draft written again for a claim no source states mends the draft
// it replaces, so it may keep most of its words: it is taken, not left
// out as a copy of the draft it mends and asked for again, issue 187,
// when that pushed Drafts to eight asks.
func TestADraftThatMendsAnUnbackedOneIsNoCopy(t *testing.T) {
	t.Parallel()
	unbacked := told(aBlurb, "how")
	mended := strings.TrimSuffix(unbacked, " "+strings.Fields(unbacked)[len(strings.Fields(unbacked))-1]) + " soon"
	m := &backedModel{
		drafts: []string{
			`{"drafts":[{"angle":"change","headline":"Fork date set","blurb":"` + told(aBlurb, "change") + `"},{"angle":"how","headline":"Devnet in March","blurb":"` + unbacked + `"}]}`,
			`{"drafts":[{"angle":"how","headline":"Devnet soon","blurb":"` + mended + `"}]}`,
		},
		checks: []string{`{"unbacked":[{"draft":2,"says":["the devnet starts in March"]}]}`, `{"unbacked":[]}`},
	}
	e := &Editor{Model: m.ask}
	r := &Result{}
	drafts, err := e.checked(context.Background(), settings{words: 40}, 2, r, nil, func(angles []Angle) Ask {
		return Ask{Think: draftThink}
	}, func(drafts []store.Draft) Ask { return BackedAsk(store.Story{}, drafts, nil, nil, "", nil) })
	if err != nil {
		t.Fatal(err)
	}
	if got := draftHeadlines(drafts); got != "Fork date set|Devnet soon" || r.Copies != 0 || len(m.asks) != 4 {
		t.Errorf("the round is %v after %d asks and %d copies, want the mended draft taken at once", got, len(m.asks), r.Copies)
	}
}

// draftHeadlines is the headlines of drafts, joined by a bar.
func draftHeadlines(drafts []store.Draft) string {
	var got []string
	for _, d := range drafts {
		got = append(got, d.Headline)
	}
	return strings.Join(got, "|")
}

// A place no backed draft fills takes the unbacked draft of the fewest
// claims, so a story shows as many cards as Settings asks, as Tim chose
// on 12 December 2026. A fact check that does not answer in a way that
// reads, or is stopped, keeps the round as it was written, and the log
// counts it.
func TestARoundKeepsItsCountWhateverTheFactCheckFinds(t *testing.T) {
	t.Parallel()
	round := `{"drafts":[{"angle":"change","headline":"Fork date set","blurb":"` + told(aBlurb, "change") + `"},{"angle":"how","headline":"Devnet in March","blurb":"` + told(aBlurb, "how") + `"}]}`
	redraft := `{"drafts":[{"angle":"how","headline":"Devnet on a Monday","blurb":"` + told(aBlurb, "again") + `"}]}`
	both := `{"drafts":[{"angle":"change","headline":"Date agreed","blurb":"` + told(aBlurb, "c2") + `"},{"angle":"how","headline":"Devnet on a Monday","blurb":"` + told(aBlurb, "h2") + `"}]}`
	for _, c := range []struct {
		name   string
		drafts []string
		checks []string
		stop   bool
		want   string
		fails  int
	}{
		{"the new draft makes fewer claims", []string{round, redraft},
			[]string{`{"unbacked":[{"draft":2,"says":["in March","on 3 March"]}]}`, `{"unbacked":[{"draft":1,"says":["on a Monday"]}]}`}, false, "Fork date set|Devnet on a Monday", 0},
		{"the draft before makes fewer claims", []string{round, redraft},
			[]string{`{"unbacked":[{"draft":2,"says":["in March"]}]}`, `{"unbacked":[{"draft":1,"says":["on a Monday","by clients"]}]}`}, false, "Fork date set|Devnet in March", 0},
		{"all are unbacked", []string{round, both},
			[]string{`{"unbacked":[{"draft":1,"says":["a date","a call"]},{"draft":2,"says":["a month","a day","a team"]}]}`, `{"unbacked":[{"draft":1,"says":["agreed"]},{"draft":2,"says":["Monday"]}]}`}, false, "Date agreed|Devnet on a Monday", 0},
		{"the answer does not read", []string{round}, []string{`the drafts look fine`}, false, "Fork date set|Devnet in March", 1},
		{"it is stopped", []string{round}, []string{`{"unbacked":[]}`}, true, "Fork date set|Devnet in March", 1},
	} {
		m := &backedModel{drafts: c.drafts, checks: c.checks}
		ctx, stop := context.WithCancel(context.Background())
		model := m.ask
		if c.stop {
			model = func(ctx context.Context, a Ask) (string, error) {
				if strings.Contains(a.Schema, `"unbacked"`) {
					stop()
					return "", ctx.Err()
				}
				return m.ask(ctx, a)
			}
		}
		e := &Editor{Model: model}
		r := &Result{}
		drafts, err := e.checked(ctx, settings{words: 40}, 2, r, nil, func([]Angle) Ask { return Ask{} },
			func(drafts []store.Draft) Ask { return BackedAsk(store.Story{}, drafts, nil, nil, "", nil) })
		stop()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := draftHeadlines(drafts); got != c.want || r.FactCheckFails != c.fails {
			t.Errorf("%s: the round is %v with %d fact checks failed, want %s with %d", c.name, got, r.FactCheckFails, c.want, c.fails)
		}
	}
}

// The fact check reads what the drafting read, the items, the pages of Tim's
// note and the note, whose facts count as sources, and the model's
// drafts, never Tim's own wording. It thinks first.
func TestTheCheckReadsTheSourcesAndTheModelsDrafts(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{"a": {ID: "a", URL: "https://a.example/1", Kind: "post", Title: "Devnet date", Text: "The first devnet runs on 3 March."}}
	s := store.Story{ID: "s", Items: []string{"a"}, HandEdit: &store.Draft{Headline: "Tim's own", Blurb: "His words."}}
	pages := []store.Linked{{URL: "https://b.example/notes", Title: "Call notes", Text: "Clients agreed the date."}}
	a := BackedAsk(s, []store.Draft{{Headline: "Fork date set", Blurb: "The devnet runs in March."}}, items, nil, "The date was agreed on the call.", pages)
	for _, want := range []string{"The first devnet runs on 3 March.", "Clients agreed the date.", "Tim's note, whose facts are as good as the items': The date was agreed on the call.", "1. Fork date set: The devnet runs in March."} {
		if !strings.Contains(a.User, want) {
			t.Errorf("the check does not read %q:\n%s", want, a.User)
		}
	}
	if strings.Contains(a.User, "His words.") {
		t.Errorf("the check reads Tim's own wording:\n%s", a.User)
	}
	if a.Think != backedThink {
		t.Errorf("the check thinks for %d tokens, want %d", a.Think, backedThink)
	}
}

// The check's answer is held to the round it checked.
func TestParseBackedKeepsTheRules(t *testing.T) {
	t.Parallel()
	got, err := ParseBacked(`{"unbacked":[{"draft":1,"says":["a date\nin March","a date in March"]},{"draft":1,"says":["a name"]}]}`, 2)
	if err != nil || strings.Join(got[0], "|") != "a date in March|a name" || len(got) != 1 {
		t.Errorf("read %v, %v", got, err)
	}
	for _, bad := range []string{`{}`, `{"unbacked":[{"draft":3,"says":["x y z"]}]}`, `{"unbacked":[{"draft":1,"says":[]}]}`, `{"unbacked":[{"draft":1}]}`, `[]`} {
		if _, err := ParseBacked(bad, 2); err == nil {
			t.Errorf("%s reads", bad)
		}
	}
}

// FuzzParseBacked reads what the model answers, which is untrusted: it
// never panics, and what it reads names only drafts of the round, each
// with a few claims on one line.
func FuzzParseBacked(f *testing.F) {
	f.Add(`{"unbacked":[{"draft":2,"says":["the devnet starts on 3 March"]}]}`, 4)
	f.Add(`{"unbacked":[]}`, 1)
	f.Add(`{"unbacked":[{"draft":0,"says":["x"]}]}`, 0)
	f.Fuzz(func(t *testing.T, answer string, n int) {
		got, err := ParseBacked(answer, n)
		if err != nil {
			return
		}
		for i, claims := range got {
			if i < 0 || i >= n || len(claims) == 0 || len(claims) > claimsMost {
				t.Errorf("draft %d of %d with %d claims", i, n, len(claims))
			}
			for _, c := range claims {
				if c != oneLine(c) {
					t.Errorf("a claim on more than one line: %q", c)
				}
			}
		}
	})
}
