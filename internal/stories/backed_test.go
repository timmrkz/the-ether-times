package stories

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// ruled is the fact check's answer to a: each sentence it asks of agrees,
// but one that has the words of a key of rulings, which takes that one.
func ruled(a Ask, rulings map[string]ruling) string {
	if a.System == whoseSystem {
		return belongs(a, nil)
	}
	type check struct {
		N       int    `json:"n"`
		Says    string `json:"says"`
		Verdict string `json:"verdict"`
	}
	checks := []check{}
	_, asked, _ := strings.Cut(a.User, "The sentences to check:\n")
	for line := range strings.Lines(asked) {
		n, text, ok := strings.Cut(strings.TrimSpace(line), ". ")
		if !ok {
			continue // the head of a draft
		}
		c := check{Verdict: verdictAgrees}
		c.N, _ = strconv.Atoi(n)
		for words, r := range rulings {
			if strings.Contains(text, words) {
				c.Says, c.Verdict = r.says, r.verdict
			}
		}
		checks = append(checks, c)
	}
	answer, err := json.Marshal(map[string][]check{"checks": checks})
	if err != nil {
		panic(err)
	}
	return string(answer)
}

// missing and differs are rulings of a sentence no source states, and of
// one the sources say otherwise, as says.
var missing = ruling{verdict: verdictMissing}

func differs(says string) ruling { return ruling{verdict: verdictDiffers, says: says} }

// backedModel answers a drafting from drafts in turn and the check of a
// round from checks in turn, see ruled, the last again once they run
// out, and keeps every ask but those of whose a number is, which it
// finds right, see belongs.
type backedModel struct {
	drafts []string
	checks []map[string]ruling
	asks   []Ask
}

func (m *backedModel) ask(_ context.Context, a Ask) (string, error) {
	if a.System == whoseSystem {
		return belongs(a, nil), nil
	}
	m.asks = append(m.asks, a)
	if strings.Contains(a.Schema, `"verdict"`) {
		return ruled(a, next(&m.checks)), nil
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

func backedNow(drafts []store.Draft) Ask {
	return BackedAsk(store.Story{}, drafts, nil, nil, "", nil)
}

// A draft with a sentence no source of its story states, or one a source
// says otherwise, is left out and written again, from its angle, told
// the sentence and what the sources say, and only the new draft is
// checked in turn, as Tim asked on 14 December 2026, when drafts made up
// what no source said. The drafts the fact check found backed stay as
// they were, in their places.
func TestADraftThatSaysWhatNoSourceStatesIsWrittenAgain(t *testing.T) {
	t.Parallel()
	m := &backedModel{
		drafts: []string{
			`{"drafts":[{"angle":"change","headline":"Fork date set","blurb":"` + told(aBlurb, "change") + `"},{"angle":"how","headline":"Devnet in March","blurb":"` + told(aBlurb, "how") + `"}]}`,
			`{"drafts":[{"angle":"how","headline":"How devnets work","blurb":"` + told(aBlurb, "again") + `"}]}`,
		},
		checks: []map[string]ruling{{"Devnet in March": differs("the devnet runs in April")}, nil},
	}
	r := &Result{}
	drafts, err := backing(t, m.ask).checked(context.Background(), settings{words: 40}, 2, r, nil, func(angles []Angle) Ask {
		keys := ""
		for _, a := range angles {
			keys += a.Key + " "
		}
		return Ask{User: "Angles: " + keys, Think: draftThink}
	}, backedNow)
	if err != nil {
		t.Fatal(err)
	}
	if got := draftHeadlines(drafts); got != "Fork date set|How devnets work" || r.Unbacked != 1 || r.FactChecks != 2 || r.FactCheckFails != 0 || r.Differs != 0 {
		t.Errorf("the round is %v after %+v, want the unbacked draft written again and nothing marked", got, r)
	}
	if len(m.asks) != 4 {
		t.Fatalf("%d asks, want a drafting, a fact check, a drafting again and a fact check", len(m.asks))
	}
	again := m.asks[2].User
	if !strings.Contains(again, "Angles: how ") || !strings.Contains(again, "- Devnet in March (the sources say: the devnet runs in April)") || !strings.Contains(again, "- Fork date set: ") {
		t.Errorf("the drafting asked again is not told the angle it lacks, the sentence and the draft it keeps:\n%s", again)
	}
	if m.asks[2].Think != 0 {
		t.Errorf("the drafting asked again thinks for %d tokens, want none: it only leaves out the sentences named, issue 187", m.asks[2].Think)
	}
	if second := m.asks[3].User; !strings.Contains(second, ". The headline: How devnets work") || strings.Contains(second, "Fork date set") {
		t.Errorf("the second fact check does not read the new draft alone:\n%s", second)
	}
}

// A draft written again for a sentence no source states mends the draft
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
		checks: []map[string]ruling{{"Devnet in March": missing}, nil},
	}
	r := &Result{}
	drafts, err := backing(t, m.ask).checked(context.Background(), settings{words: 40}, 2, r, nil, func(angles []Angle) Ask {
		return Ask{Think: draftThink}
	}, backedNow)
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

// A place no backed draft fills takes the draft with the fewest
// sentences the sources say otherwise, then the fewest none states, so a
// story shows as many cards as Settings asks, as Tim chose on 12
// December 2026, and only a sentence the sources say otherwise is marked
// on it. A fact check that does not answer in a way that reads, or is
// stopped, keeps the round as it was written, and the log counts it.
func TestARoundKeepsItsCountWhateverTheFactCheckFinds(t *testing.T) {
	t.Parallel()
	one := func(angle, headline, mark string) string {
		return fmt.Sprintf(`{"angle":%q,"headline":%q,"blurb":%q}`, angle, headline, told(aBlurb, mark)+". It is "+mark+".")
	}
	round := `{"drafts":[` + one("change", "Fork date set", "change") + `,` + one("how", "Devnet in March", "how") + `]}`
	redraft := `{"drafts":[` + one("how", "Devnet on a Monday", "again") + `]}`
	both := `{"drafts":[` + one("change", "Date agreed", "c2") + `,` + one("how", "Devnet on a Monday", "h2") + `]}`
	for _, c := range []struct {
		name   string
		drafts []string
		checks []map[string]ruling
		// answer takes the place of the check's, and stop stops it.
		answer string
		stop   bool
		want   string
		marks  string
		fails  int
	}{
		{name: "the new draft has fewer", drafts: []string{round, redraft},
			checks: []map[string]ruling{{"Devnet in March": missing, "It is how.": missing}, {"on a Monday": missing}}, want: "Fork date set|Devnet on a Monday", marks: "|"},
		{name: "the draft before has fewer", drafts: []string{round, redraft},
			checks: []map[string]ruling{{"Devnet in March": missing}, {"on a Monday": missing, "It is again.": missing}}, want: "Fork date set|Devnet in March", marks: "|"},
		{name: "one said otherwise is worse than two not stated", drafts: []string{round, redraft},
			checks: []map[string]ruling{{"Devnet in March": missing, "It is how.": missing}, {"on a Monday": differs("on a Tuesday")}}, want: "Fork date set|Devnet in March", marks: "|"},
		{name: "a sentence still said otherwise is marked", drafts: []string{round, redraft},
			checks: []map[string]ruling{{"Devnet in March": differs("in May"), "It is how.": differs("it is not")}, {"It is again.": differs("it is not")}}, want: "Fork date set|Devnet on a Monday", marks: "|It is again."},
		{name: "all are unbacked", drafts: []string{round, both},
			checks: []map[string]ruling{{"Fork date set": missing, "Devnet in March": missing, "It is": missing}, {"Date agreed": missing, "on a Monday": missing}}, want: "Date agreed|Devnet on a Monday", marks: "|"},
		{name: "the answer does not read", drafts: []string{round}, answer: `the drafts look fine`, want: "Fork date set|Devnet in March", marks: "|", fails: 1},
		{name: "it is stopped", drafts: []string{round}, stop: true, want: "Fork date set|Devnet in March", marks: "|", fails: 1},
	} {
		m := &backedModel{drafts: c.drafts, checks: c.checks}
		ctx, stop := context.WithCancel(context.Background())
		e := backing(t, func(ctx context.Context, a Ask) (string, error) {
			if strings.Contains(a.Schema, `"verdict"`) {
				if c.stop {
					stop()
					return "", ctx.Err()
				}
				if c.answer != "" {
					return c.answer, nil
				}
			}
			return m.ask(ctx, a)
		})
		r := &Result{}
		drafts, err := e.checked(ctx, settings{words: 40}, 2, r, nil, func([]Angle) Ask { return Ask{} }, backedNow)
		stop()
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		marks := drafts[0].Unstated + "|" + drafts[1].Unstated
		if got := draftHeadlines(drafts); got != c.want || marks != c.marks || r.FactCheckFails != c.fails {
			t.Errorf("%s: the round is %v marked %q with %d fact checks failed, want %s marked %q with %d", c.name, got, marks, r.FactCheckFails, c.want, c.marks, c.fails)
		}
	}
}

// The fact check reads the items, the pages of Tim's note and the note,
// whose facts count as sources, and every sentence of the model's drafts
// by its number, the headline first, never Tim's own wording.
func TestTheCheckReadsTheSourcesAndTheModelsDrafts(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{"a": {ID: "a", URL: "https://a.example/1", Kind: "post", Title: "Devnet date", Text: "The first devnet runs on 3 March."}}
	s := store.Story{ID: "s", Items: []string{"a"}, HandEdit: &store.Draft{Headline: "Tim's own", Blurb: "His words."}}
	pages := []store.Linked{{URL: "https://b.example/notes", Title: "Call notes", Text: "Clients agreed the date."}}
	a := BackedAsk(s, []store.Draft{{Headline: "Fork date set", Blurb: "The devnet runs in March. Clients agreed."}, {Headline: "Devnet soon", Blurb: "It is close."}}, items, nil, "The date was agreed on the call.", pages)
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
	a := BackedAsk(s, []store.Draft{{Headline: "SEC keeps the rule", Blurb: "It stays."}}, nil, nil, "", nil)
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

// The check's answer is held to the sentences it was asked of.
func TestParseBackedKeepsTheRules(t *testing.T) {
	t.Parallel()
	got, err := ParseBacked(`{"checks":[{"n":2,"says":"in\nApril","verdict":"differs"},{"n":1,"says":"none","verdict":"voice"}]}`, 2)
	if err != nil || !slices.Equal(got, []ruling{{"none", verdictVoice}, {"in April", verdictDiffers}}) {
		t.Errorf("read %v, %v", got, err)
	}
	for _, bad := range []string{`{}`, `[]`, `{"checks":[{"n":1,"says":"","verdict":"agrees"}]}`,
		`{"checks":[{"n":1,"says":"","verdict":"agrees"},{"n":1,"says":"","verdict":"agrees"}]}`,
		`{"checks":[{"n":1,"says":"","verdict":"agrees"},{"n":3,"says":"","verdict":"agrees"}]}`,
		`{"checks":[{"n":1,"says":"","verdict":"agrees"},{"n":2,"says":"","verdict":"wrong"}]}`,
		`{"checks":[{"n":1,"says":"","verdict":"agrees"},{"n":2,"verdict":"agrees"}]}`} {
		if _, err := ParseBacked(bad, 2); err == nil {
			t.Errorf("%s reads", bad)
		}
	}
}

// FuzzParseBacked reads what the model answers, which is untrusted: it
// never panics, and what it reads has one of the four verdicts for each
// sentence, and what the sources say on one line.
func FuzzParseBacked(f *testing.F) {
	f.Add(`{"checks":[{"n":1,"says":"on 3 March","verdict":"differs"}]}`, 1)
	f.Add(`{"checks":[]}`, 0)
	f.Add(`{"checks":[{"n":0,"says":"x","verdict":"agrees"}]}`, 1)
	f.Fuzz(func(t *testing.T, answer string, n int) {
		if n < 0 || n > 100 {
			return
		}
		got, err := ParseBacked(answer, n)
		if err != nil {
			return
		}
		if len(got) != n {
			t.Errorf("%d rulings of %d sentences", len(got), n)
		}
		for _, c := range got {
			if c.says != oneLine(c.says) || !slices.Contains([]string{verdictAgrees, verdictDiffers, verdictMissing, verdictVoice}, c.verdict) {
				t.Errorf("read %+v", c)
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
	m := &backedModel{checks: []map[string]ruling{{"Q3 2027": differs("the release is in Q1 2027"), "Berlin": missing, "I like": {verdict: verdictVoice}}}}
	e.Model = m.ask
	found, took := check()
	if took.Differs != 1 || took.Sentences != 3 || took.FactChecks != 1 {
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
	if asked := m.asks[2].User; !strings.Contains(asked, "its makers told me") || !strings.Contains(asked, "Rattle ships in the third quarter.") {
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
	// What the model gives as said against a sentence has to say something
	// else than the sentence.
	for says, want := range map[string]string{"weak key management causes Gala breach.": verdictMissing, "The bridge was closed.": verdictDiffers} {
		if got := settled("Weak key management causes Gala breach", ruling{says: says, verdict: verdictDiffers}, pool, nil).verdict; got != want {
			t.Errorf("ruled to differ from %q: %s, want %s", says, got, want)
		}
	}
	// A right sum of what the sources say apart is no other number, a
	// wrong one is, and so is one beside a number they do not have.
	says := ruling{says: "Social engineering was $1M, fake support was $779K.", verdict: verdictDiffers}
	for text, want := range map[string]string{
		"The two cost $1.78 million.":                verdictAgrees,
		"The two cost $2.4 million.":                 verdictDiffers,
		"The two cost $1.78 million of $50,000,000.": verdictDiffers,
		"Social engineering cost $779K.":             verdictDiffers,
	} {
		if got := settled(text, says, nil, nil).verdict; got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
	e := &Editor{Store: openStore(t, day), Model: func(context.Context, Ask) (string, error) {
		return `{"checks":[{"n":1,"says":"the cap is £40 billion","verdict":"agrees"}]}`, nil
	}}
	mine := store.Draft{Headline: "UK cap set", Blurb: "The Bank caps issuance at £40 billion."}
	for blurb, want := range map[string]int{"The Bank caps issuance at £40.": 1, "The Bank caps issuance at £40 billion.": 0} {
		d := store.Draft{Blurb: blurb}
		got, ok := e.factCheck(context.Background(), &Result{}, func([]store.Draft) Ask { return PolishCheckAsk(mine, d) }, []store.Draft{d})
		if !ok || differing(got[0]...) != want {
			t.Errorf("%q: %+v, want %d sentences that differ", blurb, got, want)
		}
	}
}
