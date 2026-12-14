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

func checksOf(asks []Ask) (n int) {
	for _, a := range asks {
		if strings.Contains(a.Schema, `"unbacked"`) {
			n++
		}
	}
	return n
}

// A draft that says what no source of its story states is left out and
// written again, from its angle, told the claim it made, and the round
// is checked once more, as Tim asked on 14 December 2026, when drafts
// made up what no source said. The drafts the check found backed stay
// as they were.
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
	var got []string
	for _, d := range drafts {
		got = append(got, d.Headline)
	}
	if strings.Join(got, "|") != "Fork date set|How devnets work" || r.Unbacked != 1 || r.Checks != 2 {
		t.Errorf("the round is %v after %d checks and %d drafts left out, want the unbacked draft written again", got, r.Checks, r.Unbacked)
	}
	if len(m.asks) != 4 {
		t.Fatalf("%d asks, want a drafting, a check, a drafting again and a check", len(m.asks))
	}
	again := m.asks[2].User
	if !strings.Contains(again, "Angles: how ") || !strings.Contains(again, "- the devnet starts on 3 March") || !strings.Contains(again, "- Fork date set: ") {
		t.Errorf("the drafting asked again is not told the angle it lacks, the claim and the draft it keeps:\n%s", again)
	}
	if m.asks[2].Think != draftThink {
		t.Errorf("the drafting asked again thinks for %d tokens, want %d: it writes the draft anew", m.asks[2].Think, draftThink)
	}
}

// A draft that still makes a claim no source states after the second
// check is left out, and a round the check finds wholly unbacked, or
// cannot read the answer of, stays as it was: Tim reads the sources
// himself, and a story with no cards is worse.
func TestADraftStillUnbackedIsLeftOut(t *testing.T) {
	t.Parallel()
	round := `{"drafts":[{"angle":"change","headline":"Fork date set","blurb":"` + told(aBlurb, "change") + `"},{"angle":"how","headline":"Devnet in March","blurb":"` + told(aBlurb, "how") + `"}]}`
	for _, c := range []struct {
		name, check string
		want        string
		checks      int
	}{
		{"one stays unbacked", `{"unbacked":[{"draft":2,"says":["it starts in March"]}]}`, "Fork date set", 2},
		{"all stay unbacked", `{"unbacked":[{"draft":1,"says":["a date"]},{"draft":2,"says":["a month"]}]}`, "Fork date set|Devnet in March", 2},
		{"the answer does not read", `the drafts look fine`, "Fork date set|Devnet in March", 1},
	} {
		m := &backedModel{drafts: []string{round}, checks: []string{c.check}}
		e := &Editor{Model: m.ask}
		r := &Result{}
		drafts, err := e.checked(context.Background(), settings{words: 40}, 2, r, nil, func([]Angle) Ask { return Ask{} },
			func(drafts []store.Draft) Ask { return BackedAsk(store.Story{}, drafts, nil, nil, "", nil) })
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, d := range drafts {
			got = append(got, d.Headline)
		}
		if strings.Join(got, "|") != c.want || r.Checks != c.checks || checksOf(m.asks) > backedTries {
			t.Errorf("%s: the round is %v after %d checks, want %s after %d", c.name, got, r.Checks, c.want, c.checks)
		}
	}
}

// The check reads what the drafting read, the items, the pages of Tim's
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
