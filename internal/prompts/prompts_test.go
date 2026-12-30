package prompts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"ethertimes/engine"
	"ethertimes/internal/store"

	"github.com/spf13/afero"
)

// noon is the end of the newest brief's window.
var noon = time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)

// yours is what the user typed, which no question may hold.
const yours = "Vesper Bridge pays back 412 wallets"

func item(id string) store.Item {
	return store.Item{ID: id, URL: "https://news.example/" + id, Title: "News of " + id, Text: "What happened at " + id + ".", At: noon.Add(-3 * time.Hour), Kind: "post"}
}

// folder is an app's folder with three briefs: two that went out and one the
// user is still at work on. Bridge waited in the first with their words on it
// and went out in the second.
func folder() fstest.MapFS {
	mine := &store.Draft{Headline: yours, Blurb: yours + " after the hack in May."}
	bridge := store.Story{ID: "bridge", Items: []string{"bridge"}, Headline: "News of bridge", Judged: "x", Score: 4, Note: "say who gets paid"}
	typed := bridge
	typed.Drafts, typed.HandEdit, typed.Mine = []store.Draft{{Headline: "Old words", Blurb: "Old."}}, mine, true
	queued := typed
	queued.State = store.StateQueued
	first := store.Brief{ID: "2026-12-21", Window: store.Window{To: noon.Add(-24 * time.Hour)}, Step: store.StepSent, Order: []string{"fork"},
		Items: []store.Item{item("fork"), item("bridge")},
		Stories: []store.Story{
			{ID: "fork", Items: []string{"fork"}, Headline: "News of fork", Judged: "x", Score: 5, Drafts: []store.Draft{{Headline: "A fork is dated", Blurb: "The fork has a date."}}},
			queued,
		}}
	second := store.Brief{ID: "2026-12-22", Window: store.Window{To: noon}, Step: store.StepSent, Link: "https://brief.example/2", Order: []string{"bridge"},
		Items: []store.Item{item("bridge"), item("loud"), item("quiet"), item("old")},
		Stories: []store.Story{
			typed,
			{ID: "loud", Items: []string{"loud"}, Headline: "News of loud", Judged: "x", Score: 4, State: store.StateReject},
			{ID: "quiet", Items: []string{"quiet"}, Headline: "News of quiet", Judged: "x", Score: 2},
			{ID: "old", Items: []string{"old"}, Headline: "News of old", Judged: "x", Score: 5, Again: &store.Again{}},
		}}
	third := store.Brief{ID: "2026-12-23", Window: store.Window{To: noon.Add(24 * time.Hour)}, Order: []string{},
		Stories: []store.Story{{ID: "later", Headline: "News of later"}}}
	files := fstest.MapFS{store.DecisionsName: {Data: []byte(`{"seq":1,"act":"auto_take_in","brief":"2026-12-22","story":"bridge"}
{"seq":2,"act":"auto_take_in","brief":"2026-12-21","story":"before"}
a line cut sho`)}, store.FileName: {Data: marshal(map[string]any{
		"version": 1, "language_model": "/models/one.gguf",
		"settings": map[string]any{store.EditorialBrief: map[string]any{"value": "Only what forks change"}},
	})}}
	for _, b := range []store.Brief{first, second, third} {
		files[store.BriefsDir+"/"+b.ID+"/"+store.BriefFile] = &fstest.MapFile{Data: marshal(b)}
		files[store.BriefsDir+"/"+b.ID+"/pages/bridge.json"] = &fstest.MapFile{Data: marshal([]store.ResearchPage{{Link: "https://bridge.example/" + b.ID, Title: "The bridge", Text: "It pays."}})}
	}
	files[store.BriefsDir+"/2026-12-22/pages/loud.json"] = &fstest.MapFile{Data: []byte("a file cut sho")}
	return files
}

func marshal(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

func opened(t *testing.T, files fs.FS) *Folder {
	t.Helper()
	f, err := Read(files)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A report of a problem is read as the app's folder is: the same briefs, the
// same words of Settings, the same model.
func TestAReportIsReadAsTheFolder(t *testing.T) {
	t.Parallel()
	app := folder()
	report := fstest.MapFS{
		"The report/settings.json":   {Data: []byte(`{"llmModel":"/models/one.gguf","settings":{"editorial_brief":"Only what forks change"}}`)},
		"The report/decisions.jsonl": app[store.DecisionsName],
		"The report/sources.json":    {Data: []byte(`{"sources":[{"id":7,"kind":"feed","address":"https://news.example"}]}`)},
	}
	for name, file := range app {
		if id, ok := strings.CutSuffix(name, "/"+store.BriefFile); ok {
			report["The report/"+id+".json"] = file
		}
		if story, ok := strings.CutPrefix(name, store.BriefsDir+"/"); ok && strings.Contains(story, "/pages/") {
			report["The report/pages/"+strings.Replace(story, "/pages/", "/", 1)] = file
		}
	}
	for name, files := range map[string]fs.FS{"the app's folder": app, "a report": report} {
		f := opened(t, files)
		if f.Bare || f.log == nil || !f.app["bridge"] || f.app["fork"] {
			t.Errorf("%s says Bare %v, and of the stories the app took in %v", name, f.Bare, f.app)
		}
		if f.Model != "/models/one.gguf" || f.Says() != "3 briefs, 2 of them sent, 2026-12-21 to 2026-12-22" {
			t.Errorf("%s has the model %q and %s", name, f.Model, f.Says())
		}
		st, err := f.Before("2026-12-22")
		if err != nil {
			t.Fatal(err)
		}
		st.Read(func(d *store.Data) {
			if got := d.Text(store.EditorialBrief); got != "Only what forks change" {
				t.Errorf("%s says the editorial brief is %q", name, got)
			}
		})
		// Write is asked with the pages research read, up to this brief.
		var links []string
		for _, p := range st.PagesOf("bridge") {
			links = append(links, p.Link)
		}
		if want := []string{"https://bridge.example/2026-12-22", "https://bridge.example/2026-12-21"}; !slices.Equal(links, want) {
			t.Errorf("%s has the pages %q, want %q", name, links, want)
		}
	}
	if _, err := Read(fstest.MapFS{"holiday.txt": {}}); err == nil {
		t.Error("a folder that is neither was read")
	}
	// A report that says the user changed nothing is asked with what the app
	// comes with as well, but knows it.
	for said, bare := range map[string]bool{`{"settings":{}}`: false, `{}`: true} {
		f := opened(t, fstest.MapFS{"settings.json": {Data: []byte(said)}, "sources.json": {Data: []byte(`{}`)}})
		if f.Bare != bare {
			t.Errorf("a report of the settings %s says Bare %v", said, f.Bare)
		}
	}
	// Write is tested only where the report says how long the user's blurbs
	// are, since drafts of another length say nothing beside what they sent.
	if _, err := opened(t, report).Pick(Write, 12, 0); err != nil {
		t.Errorf("a report that says the settings is no test of Write: %v", err)
	}
	report["The report/settings.json"] = &fstest.MapFile{Data: []byte(`{"llmModel":"/models/one.gguf"}`)}
	bare := opened(t, report)
	if set, err := bare.Pick(Write, 12, 0); err == nil {
		t.Errorf("Write is tested on %d stories of a report that does not say how long a blurb is", len(set.Stories))
	}
	if _, err := bare.Pick(Judge, 12, 0); err != nil {
		t.Errorf("the judge is not tested on a report without the settings: %v", err)
	}
}

// What an earlier brief sent stays sent, also where the story is in this one
// again, since the judge is told what went out before.
func TestWhatAnEarlierBriefSentStays(t *testing.T) {
	t.Parallel()
	draft := []store.Draft{{Headline: "It went out", Blurb: "So."}}
	brief := func(id string, day int) store.Brief {
		return store.Brief{ID: id, Window: store.Window{To: noon.AddDate(0, 0, day)}, Step: store.StepSent, Order: []string{"a"},
			Stories: []store.Story{{ID: "a", Drafts: draft}}}
	}
	st, err := (&Folder{main: []byte(`{}`), briefs: []store.Brief{brief("2026-12-21", 0), brief("2026-12-22", 1)}}).Before("2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int{"2026-12-21": 1, "2026-12-22": 0} {
		if b, err := st.Brief(id); err != nil || len(b.Stories[0].Drafts) != want || len(b.Order) != want {
			t.Errorf("of the brief %s there are the drafts %v in the order %v, %v", id, b.Stories[0].Drafts, b.Order, err)
		}
	}
}

// Asked before the user decided, a version sees neither what they did with
// the brief, nor a later one, nor the words they put on the story while it
// waited in an earlier one. Their note stays, and what earlier briefs sent.
func TestNothingTheUserDidIsSeenBefore(t *testing.T) {
	t.Parallel()
	f := opened(t, folder())
	st, err := f.Before("2026-12-22")
	if err != nil {
		t.Fatal(err)
	}
	ids, err := st.Briefs()
	if err != nil || strings.Join(ids, " ") != "2026-12-21 2026-12-22" {
		t.Fatalf("the briefs before are %v, %v", ids, err)
	}
	if !st.Now().Equal(noon) {
		t.Errorf("the day is %s, want the brief's", st.Now())
	}
	for _, id := range ids {
		b, err := st.Brief(id)
		if err != nil {
			t.Fatal(err)
		}
		if raw := string(marshal(b)); strings.Contains(raw, yours) {
			t.Errorf("%s still holds what the user typed", id)
		}
	}
	// Who took a story in is known of the briefs before, and never of this one.
	if log, err := st.Decisions().All(); err != nil || len(log) != 1 || log[0].Story != "before" {
		t.Errorf("the decision log before is %+v, %v", log, err)
	}
	b, _ := st.Brief("2026-12-22")
	if b.Out() || len(b.Order) > 0 || b.Stories[1].State != "" || len(b.Stories[0].Drafts) > 0 || b.Stories[0].Note != "say who gets paid" {
		t.Errorf("the brief before is %+v", b)
	}
	if first, _ := st.Brief("2026-12-21"); !first.Out() || len(first.Stories[0].Drafts) != 1 {
		t.Errorf("the brief sent the day before lost what it sent: %+v", first)
	}
	// The folder itself is as it was, for the next question.
	if set, err := f.Pick(Write, 10, 0); err != nil || len(set.Stories) != 1 || set.Stories[0].Words.Headline != yours {
		t.Errorf("the stories to write after that are %+v, %v", set, err)
	}
}

// The judge is tested on what the user sent, and on as many they left out
// that the app called good and called small. What waited in Queued was not
// left out, and neither old news told again nor what the judge is never asked
// says anything of it.
func TestTheJudgeIsTestedOnWhatWasSentAndLeftOut(t *testing.T) {
	t.Parallel()
	files := folder()
	name := store.BriefsDir + "/2026-12-22/" + store.BriefFile
	var b store.Brief
	if err := json.Unmarshal(files[name].Data, &b); err != nil {
		t.Fatal(err)
	}
	number, code, gone := item("number"), item("code"), store.Item{ID: "gone", Kind: "post"}
	number.Kind, code.Code = "finding", true
	b.Items = append(b.Items, number, code, gone, item("quiet-2"))
	for _, s := range []store.Story{{ID: "number"}, {ID: "code"}, {ID: "gone"}, {ID: "quiet-2"}, {ID: "aside", Aside: true}, {ID: "unread"}, {ID: "stale", Research: &store.Research{Happened: &store.Happened{On: noon.AddDate(0, 0, -9)}}}} {
		s.Items, s.Score = []string{strings.NewReplacer("aside", "quiet", "unread", "quiet", "stale", "quiet").Replace(s.ID)}, 3
		if s.ID != "unread" {
			s.Judged = "x"
		}
		b.Stories = append(b.Stories, s)
	}
	files[name] = &fstest.MapFile{Data: marshal(b)}
	f := opened(t, files)
	set, err := f.Pick(Judge, 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range set.Stories {
		got = append(got, fmt.Sprintf("%s %s %v %v %v %v", s.Brief, strings.TrimSuffix(s.ID, "-2"), s.Sent, s.Hand, s.Good, s.For))
	}
	// The app took bridge in, so the user did not pick it by hand.
	want := []string{"2026-12-22 bridge true false true 0", "2026-12-22 loud false false true 1", "2026-12-22 quiet false false false 2", "2026-12-21 fork true true true 0"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") || set.Days() != 2 {
		t.Errorf("the set of %d days is\n%s\nwant\n%s", set.Days(), strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if one, err := f.Pick(Judge, 1, 0); err != nil || one.Days() != 1 {
		t.Errorf("one story asked for gave %d days, %v", one.Days(), err)
	}
	// A version chosen on one story is tried on days that story is not from.
	if rest, err := f.Pick(Judge, 4, 1); err != nil || len(rest.Stories) != 1 || rest.Stories[0].ID != "fork" {
		t.Errorf("without the newest day the stories are %+v, %v", rest.Stories, err)
	}
	if _, err := f.Pick(Judge, 4, 4); err == nil {
		t.Error("with every day left out there were stories to test on")
	}
	if _, err := (&Folder{}).Pick(Judge, 4, 0); err == nil {
		t.Error("a folder with nothing sent gave stories to test on")
	}
}

// A day gives the judge three stories sent and as many of each kind left out,
// and news of another chain, however high it was scored, stood in nobody's way.
func TestADayGivesAFewStories(t *testing.T) {
	t.Parallel()
	b := store.Brief{ID: "d", Step: store.StepSent}
	for i := range 5 {
		for _, s := range []store.Story{{ID: "sent", Score: 4}, {ID: "good", Score: 5}, {ID: "low", Score: 5, Elsewhere: true}} {
			s.ID += fmt.Sprint(i)
			s.Items, s.Judged = []string{s.ID}, "x"
			b.Items, b.Stories = append(b.Items, item(s.ID)), append(b.Stories, s)
			if s.Score == 4 {
				b.Order = append(b.Order, s.ID)
			}
		}
	}
	set, err := (&Folder{briefs: []store.Brief{b}}).Pick(Judge, 60, 0)
	if err != nil {
		t.Fatal(err)
	}
	of := map[string]int{}
	for _, s := range set.Stories {
		of[fmt.Sprint(s.ID[:len(s.ID)-1], s.Sent, s.Good, s.Hand)]++
	}
	if fmt.Sprint(of) != "map[goodfalse true false:3 lowfalse false false:3 senttrue true false:3]" {
		t.Errorf("a day gives %v", of)
	}
}

// Write is tested on two stories a day that went out in the user's words: not
// on their own stories, nor on what the model wrote, a polish of it included.
func TestWriteIsTestedOnTheUsersWords(t *testing.T) {
	t.Parallel()
	model := store.Draft{Headline: "The model's", Blurb: "The model wrote this."}
	polish := store.Draft{Headline: "The model's", Blurb: "The model wrote it.", From: store.Words{Headline: model.Headline, Blurb: model.Blurb}}
	theirs := store.Draft{Headline: "Theirs", Blurb: "They wrote this."}
	theirsPolished := store.Draft{Headline: "Theirs", Blurb: "They wrote it.", From: store.Words{Headline: theirs.Headline, Blurb: theirs.Blurb}}
	for _, c := range []struct {
		what  string
		words store.Draft
		id    string
		want  int
	}{
		{"what the model wrote", model, "s", 0},
		{"a polish of what the model wrote", polish, "s", 0},
		{"their words", theirs, "s", 2},
		{"a polish of their words", theirsPolished, "s", 2},
		{"a story of their own", theirs, store.OwnPrefix, 0},
	} {
		b := store.Brief{ID: "d", Step: store.StepSent}
		for i := range 4 {
			s := store.Story{ID: fmt.Sprint(c.id, i), Drafts: []store.Draft{model}, HandEdit: &c.words, Mine: true}
			b.Stories, b.Order = append(b.Stories, s), append(b.Order, s.ID)
		}
		set, _ := (&Folder{briefs: []store.Brief{b}}).Pick(Write, 12, 0)
		if len(set.Stories) != c.want {
			t.Errorf("of four stories sent in %s %d are tested, want %d", c.what, len(set.Stories), c.want)
		}
	}
}

// With other words for an item, only the stories told from it are tested, and
// the model reads those words. An item no brief holds is said.
func TestItemsAreAskedAboutInOtherWords(t *testing.T) {
	t.Parallel()
	f := opened(t, folder())
	if err := f.Reword(map[string]Reworded{"loud": {Text: "What a source writes of loud now."}}); err != nil {
		t.Fatal(err)
	}
	set, err := f.Pick(Judge, 60, 0)
	if err != nil || len(set.Stories) != 1 || set.Stories[0].ID != "loud" {
		t.Fatalf("tested on %+v, %v, want loud alone", set.Stories, err)
	}
	if set, err := f.Pick(Write, 12, 0); err == nil {
		t.Errorf("Write is tested on %+v, none of which has other words", set.Stories)
	}
	m := &model{answer: func(engine.Question) (engine.Answer, error) {
		return engine.Answer{Text: `{"chain":"","section":"defi","score":2}`}, nil
	}}
	if _, err := (&Runner{Folder: f, Ask: m.ask}).Run(context.Background(), set, 1); err != nil {
		t.Fatal(err)
	}
	if first := says(m.asked[0]); !strings.Contains(first, "What a source writes of loud now.") || strings.Contains(first, "What happened at loud.") {
		t.Errorf("the model does not read the other words:\n%s", first)
	}
	if err := f.Reword(map[string]Reworded{"nowhere": {Text: "x"}}); err == nil {
		t.Error("an item no brief holds was given other words")
	}
}

// read is research that found a fact in its first turn and one after it.
func read() *store.Research {
	return &store.Research{
		Facts:     []store.Fact{{ID: 1, Quote: "The fork has a date", Page: "https://news.example/one"}, {ID: 2, Quote: "The date is 3 May", Page: "https://news.example/two"}},
		Questions: []store.Question{{ID: 1, Text: "What happened?", State: store.QuestionAnswered}},
		Trail:     []store.Read{{Link: "https://news.example/one", Turn: 1}, {Link: "https://news.example/two", Turn: 2}},
	}
}

// The plan is tested on stories whose research went on after its first turn,
// a few a day, from a brief not sent too. One that waited over two briefs is
// asked about once, and leaving out the newest day leaves it out with it.
func TestThePlanIsTestedOnResearchThatWentOn(t *testing.T) {
	t.Parallel()
	older, newest := store.Brief{ID: "2026-12-21", Step: store.StepSent}, store.Brief{ID: "2026-12-22"}
	newest.Stories = []store.Story{{ID: "waited", Research: read()}, {ID: "never read"}}
	older.Stories = []store.Story{{ID: "waited", Research: read()}}
	for i := range 7 {
		older.Stories = append(older.Stories, store.Story{ID: fmt.Sprint("read", i), Research: read()})
	}
	f := &Folder{briefs: []store.Brief{older, newest}}
	for skip, want := range map[int]string{0: "waited 5", 1: "5"} {
		set, err := f.Pick(Plan, 40, skip)
		if err != nil {
			t.Fatal(err)
		}
		got, n := "", 0
		for _, s := range set.Stories {
			if s.ID == "waited" {
				got += "waited "
				if s.Brief != newest.ID {
					t.Errorf("the story that waited is taken from %s", s.Brief)
				}
			} else if n++; s.Brief != older.ID {
				t.Errorf("%s is taken from %s", s.ID, s.Brief)
			}
		}
		if got += fmt.Sprint(n); got != want {
			t.Errorf("with %d left out the stories are %q, want %q", skip, got, want)
		}
	}
}

// Asked again, the plan's questions come with what the facts say of them, the
// table counts them, and what is shown says of each what became of it.
func TestThePlansQuestionsAreHeldToTheFacts(t *testing.T) {
	t.Parallel()
	b := store.Brief{ID: "2026-12-22", Window: store.Window{To: noon}, Items: []store.Item{item("fork")},
		Stories: []store.Story{{ID: "fork", Items: []string{"fork"}, Headline: "News of fork", Research: read()}}}
	f := &Folder{main: []byte(`{}`), briefs: []store.Brief{b}}
	n := 0
	m := &model{answer: func(engine.Question) (engine.Answer, error) {
		n++
		return engine.Answer{Text: []string{
			`{"open":[],"own":[{"text":"Has the fork a date?","serves":1,"from":1,"guess":"g","links":[]},{"text":"Which day does the fork start?","serves":1,"from":1,"guess":"g","links":[]}]}`,
			`{"open":[{"question":2,"says":"a date","facts":[1]},{"question":3,"says":"","facts":[]}]}`,
			`{"open":[{"question":3,"says":"3 May","facts":[2]}]}`,
		}[n-1]}, nil
	}}
	set, err := f.Pick(Plan, 40, 0)
	if err != nil {
		t.Fatal(err)
	}
	answers, err := (&Runner{Folder: f, Ask: m.ask}).Run(context.Background(), set, 1)
	if err != nil || len(answers) != 1 || answers[0].Failed != "" {
		t.Fatalf("the plan gave %+v, %v", answers, err)
	}
	if !strings.Contains(says(m.asked[0]), "https://news.example/fork") {
		t.Errorf("the plan is not told of the story's own post:\n%s", says(m.asked[0]))
	}
	rows := Compare(set, nil, answers)
	for i, want := range []float64{0.5, 0.5, 2} {
		if !same(rows[i].After, want) {
			t.Errorf("%s is %v, want %v", rows[i].What, rows[i].After, want)
		}
	}
	shown := Show(set, nil, answers)
	for _, want := range []string{"Has the fork a date?: had read it already", "Which day does the fork start?: a later page answered it"} {
		if !strings.Contains(shown, want) {
			t.Errorf("what is shown does not say %q:\n%s", want, shown)
		}
	}
}

// model answers for a language model and keeps what it was asked.
type model struct {
	mu     sync.Mutex
	asked  []engine.Question
	answer func(q engine.Question) (engine.Answer, error)
}

func (m *model) ask(_ context.Context, q engine.Question) (engine.Answer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, q)
	return m.answer(q)
}

// says is what the model was asked, whole.
func says(q engine.Question) string {
	var b strings.Builder
	for _, m := range q.Messages {
		b.WriteString(m.Content + "\n")
	}
	return b.String()
}

// The judge's question is the app's, with nothing of what the user did, and
// its answer is how likely each score was, wherever in the answer it stands.
// Asked for again it comes from what was kept, and a second time is another
// answer.
func TestTheJudgeIsAskedOnceForEachAnswer(t *testing.T) {
	t.Parallel()
	m := &model{answer: func(q engine.Question) (engine.Answer, error) {
		return engine.Answer{
			Text: `{"chain":"","reach":2,"section":"security","score":4,"event":true}`,
			Odds: [][]float64{{0, 1, 0, 0, 0}, {0, 0, 0.25, 0.5, 0.25}},
		}, nil
	}}
	f := opened(t, folder())
	set, err := f.Pick(Judge, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	r := &Runner{Folder: f, Ask: m.ask, Model: "one", Slots: 2, Files: afero.NewMemMapFs(), Kept: "/kept"}
	answers, err := r.Run(context.Background(), set, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(answers) != 6 || len(m.asked) != 6 {
		t.Fatalf("%d answers to %d questions, want 6 of both", len(answers), len(m.asked))
	}
	seeds := map[string]bool{}
	for i, a := range answers {
		if a.ID != set.Stories[i%3].ID || a.Time != i/3 || a.Failed != "" || fmt.Sprint(a.Odds) != "[0 0 0.25 0.5 0.25]" || !a.Event || a.Reach != 2 || a.Letters == 0 {
			t.Errorf("answer %d is %+v", i, a)
		}
	}
	for _, q := range m.asked {
		said := says(q)
		if !strings.Contains(said, "Only what forks change") || strings.Contains(said, yours) {
			t.Errorf("the question holds what it should not, or not Settings' words:\n%s", said)
		}
		if strings.Join(q.Choices, "") != "12345" {
			t.Errorf("the judge is asked how likely %v are, want every score", q.Choices)
		}
		seeds[fmt.Sprint(q.Seed, said)] = true
	}
	if len(seeds) != 6 {
		t.Errorf("%d different questions and seeds, want 6", len(seeds))
	}
	again, err := r.Run(context.Background(), set, 2)
	if err != nil || len(m.asked) != 6 || string(marshal(again)) != string(marshal(answers)) {
		t.Errorf("run again, the model was asked %d questions in all, want the 6 of before, %v", len(m.asked), err)
	}
	r.Model = "another"
	if _, err := r.Run(context.Background(), set, 2); err != nil || len(m.asked) != 12 {
		t.Errorf("another model was answered for by the first, %d questions in all, %v", len(m.asked), err)
	}
}

// A story many items tell is asked for its lead first, as in the app, and the
// score is the lead's, not that of a further event told before it.
func TestAStoryOfManyItemsIsAskedForItsLead(t *testing.T) {
	t.Parallel()
	b := store.Brief{ID: "2026-12-22", Window: store.Window{To: noon}, Step: store.StepSent, Order: []string{"many"},
		Stories: []store.Story{{ID: "many", Headline: "News of many", Judged: "x", Score: 4}}}
	for i := range 8 {
		it := item(fmt.Sprint("many-", i))
		b.Items, b.Stories[0].Items = append(b.Items, it), append(b.Stories[0].Items, it.ID)
	}
	f := &Folder{main: []byte(`{}`), briefs: []store.Brief{b}}
	m := &model{answer: func(engine.Question) (engine.Answer, error) {
		return engine.Answer{
			Text: `{"lead":{"headline":"It is out","items":[1],"title":1},"others":[{"headline":"More","items":[2],"score":2}],"chain":"","section":"defi","score":5,"event":true,"reach":3}`,
			Odds: [][]float64{{1, 0, 0, 0, 0}, {0, 1, 0, 0, 0}, {0, 0, 0, 0, 1}, {0, 0, 1, 0, 0}},
		}, nil
	}}
	r := &Runner{Folder: f, Ask: m.ask}
	set, err := f.Pick(Judge, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	answers, err := r.Run(context.Background(), set, 1)
	if err != nil || len(answers) != 1 || answers[0].Failed != "" {
		t.Fatalf("the answers are %+v, %v", answers, err)
	}
	if answers[0].Reach != 3 || !strings.Contains(says(m.asked[0]), "further events") {
		t.Errorf("the lead was not asked for:\n%s", says(m.asked[0]))
	}
	if got := fmt.Sprint(answers[0].Odds); got != "[0 0 0 0 1]" {
		t.Errorf("the odds are %s, want the lead's", got)
	}
}

// What the judge says of the chain decides where a story stands, and so does a
// hack, both by the app's own rules.
func TestTheJudgeSaysWhereAStoryStands(t *testing.T) {
	t.Parallel()
	b := store.Brief{ID: "2026-12-22", Window: store.Window{To: noon}, Step: store.StepSent, Order: []string{"solana", "hack"},
		Items: []store.Item{
			{ID: "1", Kind: "post", Title: "A lender on Solana opens"},
			{ID: "2", Kind: "post", Title: "Vesper Bridge hacked for $9 million on Arbitrum"},
		},
		Stories: []store.Story{{ID: "solana", Items: []string{"1"}}, {ID: "hack", Items: []string{"2"}}}}
	set := Set{Prompt: Judge, Stories: []Story{{Brief: b.ID, ID: "solana"}, {Brief: b.ID, ID: "hack"}}}
	for chain, want := range map[string]string{"Solana": "true false, false true", "": "false false, false true"} {
		m := &model{answer: func(q engine.Question) (engine.Answer, error) {
			on := chain
			if strings.Contains(says(q), "Vesper") {
				on = ""
			}
			return engine.Answer{Text: fmt.Sprintf(`{"chain":%q,"section":"defi","score":3}`, on), Odds: [][]float64{{0, 0, 1, 0, 0}}}, nil
		}}
		r := &Runner{Folder: &Folder{main: []byte(`{}`), briefs: []store.Brief{b}}, Ask: m.ask}
		a, err := r.Run(context.Background(), set, 1)
		if err != nil || a[0].Failed+a[1].Failed != "" {
			t.Fatal(a, err)
		}
		if got := fmt.Sprint(a[0].Elsewhere, a[0].Hack) + ", " + fmt.Sprint(a[1].Elsewhere, a[1].Hack); got != want {
			t.Errorf("with the chain %q they are elsewhere and a hack: %s, want %s", chain, got, want)
		}
	}
}

// An answer is forgotten with the words of an item. What somebody else keeps in
// the folder stays.
func TestKeptAnswersAreForgotten(t *testing.T) {
	t.Parallel()
	r := &Runner{Files: afero.NewMemMapFs(), Kept: "/kept"}
	for name, days := range map[string]int{hash("old") + ".json": 61, hash("new") + ".json": 59, "other.json": 61} {
		if err := afero.WriteFile(r.Files, "/kept/"+name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := r.Files.Chtimes("/kept/"+name, noon, noon.AddDate(0, 0, -days)); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Forget(noon); err != nil {
		t.Fatal(err)
	}
	left, _ := afero.Glob(r.Files, "/kept/*")
	if len(left) != 2 || !slices.Contains(left, "/kept/"+hash("new")+".json") || !slices.Contains(left, "/kept/other.json") {
		t.Errorf("%v are left", left)
	}
}

// Write is the app's own, whole: its drafts are checked against the sources,
// and what would be red on a card is red here.
func TestWriteIsTheAppsOwn(t *testing.T) {
	t.Parallel()
	m := &model{answer: func(q engine.Question) (engine.Answer, error) {
		if q.Choices != nil {
			return engine.Answer{Text: `{}`, Odds: [][]float64{}}, nil
		}
		if strings.Contains(says(q), "find the news of a story") {
			return engine.Answer{Text: `{"news":1}`}, nil
		}
		return engine.Answer{Text: `{"drafts":[{"headline":"A bridge pays","blurb":"The bridge pays back 77 people it owed since the hack."}]}`}, nil
	}}
	f := opened(t, folder())
	r := &Runner{Folder: f, Ask: m.ask}
	answers, err := r.Run(context.Background(), Set{Prompt: Write, Stories: []Story{{Brief: "2026-12-22", ID: "bridge"}}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	a := answers[0]
	if a.Failed != "" || len(a.Drafts) == 0 || a.Drafts[0].Headline != "A bridge pays" || !strings.Contains(a.Drafts[0].Red, "77") {
		t.Fatalf("Write gave %+v", a)
	}
	first := says(m.asked[1])
	if !strings.Contains(first, "What happened at bridge.") || !strings.Contains(first, "say who gets paid") || strings.Contains(first, yours) {
		t.Errorf("the question is not the story's and its note's, or holds what the user typed:\n%s", first)
	}
}

// A story the model fails on is an answer that says so, and a model that
// fails on everything ends the run with its reason.
func TestAModelThatFailsIsSaid(t *testing.T) {
	t.Parallel()
	f := opened(t, folder())
	set, err := f.Pick(Judge, 4, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := &model{answer: func(engine.Question) (engine.Answer, error) {
		return engine.Answer{}, errors.New("no memory left")
	}}
	r := &Runner{Folder: f, Ask: m.ask}
	if _, err := r.Run(context.Background(), set, 1); err == nil || !strings.Contains(err.Error(), "no memory left") {
		t.Errorf("a model that never answers ends in %v", err)
	}
	n := 0
	m.answer = func(engine.Question) (engine.Answer, error) {
		if n++; n == 2 {
			return engine.Answer{}, errors.New("busy")
		}
		return engine.Answer{Text: `{"chain":"","section":"defi","score":3}`, Odds: [][]float64{{0, 0, 1, 0, 0}}}, nil
	}
	answers, err := r.Run(context.Background(), set, 1)
	if err != nil || len(answers) != 4 || answers[1].Failed != "busy" || answers[2].Failed != "" {
		t.Errorf("one failure of four gave %+v, %v", answers, err)
	}
}

// surely is the judge giving score to the story every time.
func surely(id string, score int) Answer {
	a := Answer{Brief: "d", ID: id, Odds: make([]float64, 5), Asked: fmt.Sprint(id, score), Letters: 100}
	a.Odds[score-1] = 1
	return a
}

// same says two numbers are the same but for the rounding of a computer.
func same(a, b float64) bool {
	return math.Abs(a-b) < 1e-9 || math.IsNaN(a) && math.IsNaN(b)
}

// What the judge did on the days themselves is counted from their briefs:
// fork the user picked, bridge the app did. Old was left aside for its news
// told before, and still judged.
func TestHowTheJudgeDidOnTheDays(t *testing.T) {
	t.Parallel()
	want := `
As the app judged them on the day, whatever this checkout changes

| Brief      | News judged | Called good | Picked by the user | Of those good | Taken in by the app | Of those sent |
| ---------- | ----------: | ----------: | -----------------: | ------------: | ------------------: | ------------: |
| 2026-12-21 |           2 |           2 |                  1 |             1 |                   0 |             0 |
| 2026-12-22 |           4 |           3 |                  0 |             0 |                   1 |             1 |
| Together   |           6 |           5 |                  1 |             1 |                   1 |             1 |
`
	if got := opened(t, folder()).Judged(); got != want {
		t.Errorf("counted\n%s\nwant\n%s", got, want)
	}
	// Without a log nobody knows who took a story in.
	files := folder()
	delete(files, store.DecisionsName)
	if got := opened(t, files).Judged(); got != "" {
		t.Errorf("counted without a log:\n%s", got)
	}
}

// The table counts what a person would by hand.
func TestTheJudgesTable(t *testing.T) {
	t.Parallel()
	set := Set{Prompt: Judge, Stories: []Story{
		{Brief: "d", ID: "a", Sent: true, Good: true}, {Brief: "d", ID: "b", Sent: true, Hand: true},
		{Brief: "d", ID: "x", Good: true, For: 1}, {Brief: "d", ID: "y", For: 3},
		// Another day's story is compared with none of these.
		{Brief: "e", ID: "z", Good: true, For: 1},
	}}
	other := surely("z", 5)
	other.Brief = "e"
	before := []Answer{surely("a", 4), surely("b", 3), surely("x", 4), surely("y", 3), other}
	torn := surely("a", 5)
	torn.Odds = []float64{0, 0, 0, 0.5, 0.5}
	after := []Answer{torn, surely("b", 4), surely("x", 4), surely("y", 1), other}
	rows := Compare(set, before, after)
	for i, want := range []struct{ before, after float64 }{
		// Before, a is even with x and above y, which stands for three, and
		// b under x and even with y. After, a is above x half of the time and
		// even the other half, and above y, and b even with x and above y.
		{(3.5/4 + 1.5/4) / 2, (3.75/4 + 3.5/4) / 2},
		// The user took in b alone.
		{1.5 / 4, 3.5 / 4},
		{0.25, 0.625},
		{0.5, 1},
		{1, 1},
		{0, 0},
		{0, 0.1},
		{100, 100},
		{0, 0},
	} {
		if !same(rows[i].Before, want.before) || !same(rows[i].After, want.after) {
			t.Errorf("%s is %v and %v, want %v and %v", rows[i].What, rows[i].Before, rows[i].After, want.before, want.after)
		}
	}
	table := Table(rows)
	for _, line := range strings.Split(strings.TrimSpace(table), "\n") {
		if len([]rune(line)) != len([]rune(strings.Split(table, "\n")[0])) {
			t.Errorf("the table does not line up:\n%s", table)
			break
		}
	}
	if !strings.Contains(table, "|   62 % |  91 % |  45 % more |") {
		t.Errorf("the first row does not say 62, 91 and the change:\n%s", table)
	}
	if one := Table(Compare(set, nil, after)); strings.Contains(one, "Change") || !strings.Contains(one, "91 %") {
		t.Errorf("one version alone is shown as\n%s", one)
	}
}

// A change every story shows is proven, one that hangs on a story or on a day
// is not, one that costs answers is not better, and versions that ask the same are said to be the same.
func TestTheVerdictNeedsMoreThanAStory(t *testing.T) {
	t.Parallel()
	set := Set{Prompt: Judge}
	var low, high, one, day []Answer
	for i := range 12 {
		sent, left := fmt.Sprint("s", i), fmt.Sprint("l", i)
		on := fmt.Sprint("d", i/3)
		set.Stories = append(set.Stories, Story{Brief: on, ID: sent, Sent: true}, Story{Brief: on, ID: left, For: 1})
		better := func(yes bool) []Answer {
			a := []Answer{surely(sent, 3), surely(left, 3)}
			if yes {
				a[0] = surely(sent, 5)
			}
			a[0].Brief, a[1].Brief = on, on
			return a
		}
		low = append(low, better(false)...)
		high = append(high, better(true)...)
		one = append(one, better(i == 0)...)
		// Every story of one day of four, which shares what the prompt says.
		day = append(day, better(i/3 == 0)...)
	}
	broken := slices.Clone(high)
	for i := range broken {
		if i%3 == 0 {
			broken[i].Failed, broken[i].Odds = "busy", nil
		}
	}
	shorter := func(all []Answer) []Answer {
		all = slices.Clone(all)
		for i := range all {
			all[i].Letters = 60
		}
		return all
	}
	for _, c := range []struct {
		before, after []Answer
		want          string
	}{
		{low, high, "Better"},
		{high, low, "Worse"},
		{low, one, "Not proven"},
		{low, day, "Not proven"},
		{low, broken, "Not better"},
		{low, low, "Both versions ask the same"},
		{nil, low, "Only this version"},
		{low, shorter(low), "Shorter, and neither better nor worse by more than chance: it reads 40 % less, and the first row could really be up to 0 % worse."},
		{high, shorter(low), "Worse"},
		{high, shorter(broken), "Not better"},
	} {
		if got := Verdict(Compare(set, c.before, c.after), c.before, c.after); !strings.HasPrefix(got, c.want) {
			t.Errorf("the verdict is %q, want %q", got, c.want)
		}
	}
}

// What a draft tells is counted by the numbers, names and longer words of
// what was sent, however they are bent, and a round with no draft tells
// nothing.
func TestHowMuchADraftTells(t *testing.T) {
	t.Parallel()
	set := Set{Prompt: Write, Stories: []Story{{Brief: "d", ID: "a", Sent: true, Words: store.Words{Headline: "DAO launches 1,500 vaults", Blurb: "It is up."}}}}
	draft := func(headline, red string) Draft {
		return Draft{Words: store.Words{Headline: headline, Blurb: "Two words"}, Red: red}
	}
	after := []Answer{
		{Brief: "d", ID: "a", Letters: 10, Drafts: []Draft{draft("The DAO launched 1500 of them quickly", ""), draft("Nothing of it, for the dao", "Nothing")}},
		{Brief: "d", ID: "a", Time: 1, Letters: 30, Failed: "busy"},
	}
	rows := Compare(set, nil, after)
	for i, want := range []float64{
		// Four things were sent: dao, launch, 1500 and vault. The first draft
		// tells three of them and two more, quickly and words, the second
		// none, and the round after that is empty.
		2 * 3.0 / 9 / 4, 2 * 3.0 / 9 / 2,
		0.1875, 0.5, 1, 2, 20, 0.5,
	} {
		if !same(rows[i].After, want) {
			t.Errorf("%s is %v, want %v", rows[i].What, rows[i].After, want)
		}
	}
}

// Among stories the judge scored 4 or 5, a hack put forward stands first, then
// what happened before what only talks, and what touches more people before the
// higher score. News of another chain is under all of them, as on Today.
func TestTheOrderIsTheOneOfToday(t *testing.T) {
	t.Parallel()
	told := func(score, reach int, event bool) Answer {
		a := surely("a", score)
		a.Event, a.Reach = event, reach
		return a
	}
	elsewhere, hack := told(5, 5, true), told(4, 1, false)
	elsewhere.Elsewhere, hack.Hack = true, true
	order := []Answer{elsewhere, told(2, 0, false), told(3, 0, false), told(5, 5, false), told(5, 2, true), told(4, 3, true), told(5, 3, true), hack}
	for i, low := range order {
		for j, high := range order {
			want := 0.5
			if i < j {
				want = 1
			} else if i > j {
				want = 0
			}
			if got := over(high, low); got != want {
				t.Errorf("%d stands over %d by %v, want %v", j, i, got, want)
			}
		}
	}
}

// Answers of one time are compared with those of the same time, since each
// time is asked with seeds of its own.
func TestEachTimeIsComparedWithItself(t *testing.T) {
	t.Parallel()
	set := Set{Prompt: Judge, Stories: []Story{{Brief: "d", ID: "a", Sent: true}, {Brief: "d", ID: "x", For: 1}}}
	again := func(a Answer) Answer { a.Time = 1; return a }
	rows := Compare(set, nil, []Answer{surely("a", 3), surely("x", 2), again(surely("a", 1)), again(surely("x", 1))})
	if rows[0].After != 0.75 {
		t.Errorf("above and then even is %v, want 0.75", rows[0].After)
	}
}

// What one version hands another is read by versions already merged, so the
// recorded files keep their meaning. A field that is new is left out of them.
func TestWhatVersionsHandEachOtherKeepsItsMeaning(t *testing.T) {
	t.Parallel()
	recorded := func(name string, into any) {
		// On the real disk: the recorded files.
		raw, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.DisallowUnknownFields()
		if err := d.Decode(into); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	var set Set
	var answers []Answer
	recorded("set.json", &set)
	recorded("answers.json", &answers)
	if fmt.Sprintf("%+v", set) != "{Prompt:judge Stories:["+
		"{Brief:2026-12-22 ID:a Sent:true Hand:true Good:true For:0 Words:{Headline:A fork is dated Blurb:The fork has a date.}} "+
		"{Brief:2026-12-22 ID:x Sent:false Hand:false Good:true For:2 Words:{Headline: Blurb:}} "+
		"{Brief:2026-12-22 ID:y Sent:false Hand:false Good:false For:30 Words:{Headline: Blurb:}}]}" {
		t.Errorf("the set reads %+v", set)
	}
	if answers[3].Drafts[0].Red != "a date" || answers[3].Drafts[0].Headline != "A fork" || answers[2].Failed != "busy" || answers[3].Time != 1 || !answers[0].Hack {
		t.Errorf("the answers read %+v", answers)
	}
	if rows := Compare(set, nil, answers); rows[0].After != 1 || rows[1].After != 1 || !same(rows[8].After, 1.0/3) {
		t.Errorf("the rows are %+v", rows)
	}
}
