package prompts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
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
	files := fstest.MapFS{store.FileName: {Data: marshal(map[string]any{
		"version": 1, "language_model": "/models/one.gguf",
		"settings": map[string]any{store.EditorialBrief: map[string]any{"value": "Only what forks change"}},
	})}}
	for _, b := range []store.Brief{first, second, third} {
		files[store.BriefsDir+"/"+b.ID+"/"+store.BriefFile] = &fstest.MapFile{Data: marshal(b)}
	}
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
		"The report/settings.json": {Data: []byte(`{"llmModel":"/models/one.gguf","settings":{"editorial_brief":"Only what forks change"}}`)},
		"The report/sources.json":  {Data: []byte(`{"sources":[{"id":7,"kind":"feed","address":"https://news.example"}]}`)},
	}
	for name, file := range app {
		if id, ok := strings.CutSuffix(name, "/"+store.BriefFile); ok {
			report["The report/"+id+".json"] = file
		}
	}
	for name, files := range map[string]fs.FS{"the app's folder": app, "a report": report} {
		f := opened(t, files)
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
	}
	if _, err := Read(fstest.MapFS{"holiday.txt": {}}); err == nil {
		t.Error("a folder that is neither was read")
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
	b, _ := st.Brief("2026-12-22")
	if b.Out() || len(b.Order) > 0 || b.Stories[1].State != "" || len(b.Stories[0].Drafts) > 0 || b.Stories[0].Note != "say who gets paid" {
		t.Errorf("the brief before is %+v", b)
	}
	if first, _ := st.Brief("2026-12-21"); !first.Out() || len(first.Stories[0].Drafts) != 1 {
		t.Errorf("the brief sent the day before lost what it sent: %+v", first)
	}
	// The folder itself is as it was, for the next question.
	if set, err := f.Pick(Write, 10); err != nil || len(set.Stories) != 2 || set.Stories[0].Words.Headline != yours {
		t.Errorf("the stories to write after that are %+v, %v", set, err)
	}
}

// The judge is tested on what the user sent, and on as many they left out
// that the app called good and called small. One that told old news again
// says nothing of the judge.
func TestTheJudgeIsTestedOnWhatWasSentAndLeftOut(t *testing.T) {
	t.Parallel()
	set, err := opened(t, folder()).Pick(Judge, 4)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range set.Stories {
		got = append(got, fmt.Sprintf("%s %s %v %v", s.Brief, s.ID, s.Sent, s.Good))
	}
	want := []string{"2026-12-22 bridge true true", "2026-12-22 loud false true", "2026-12-22 quiet false false", "2026-12-21 fork true true", "2026-12-21 bridge false true"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the set is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if _, err := (&Folder{}).Pick(Judge, 4); err == nil {
		t.Error("a folder with nothing sent gave stories to test on")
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
	set, err := f.Pick(Judge, 1)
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
		if a.ID != set.Stories[i%3].ID || a.Time != i/3 || a.Failed != "" || fmt.Sprint(a.Odds) != "[0 0 0.25 0.5 0.25]" || a.Letters == 0 {
			t.Errorf("answer %d is %+v", i, a)
		}
	}
	for _, q := range m.asked {
		said := says(q)
		if !strings.Contains(said, "Only what forks change") || strings.Contains(said, yours) {
			t.Errorf("the question holds what it should not, or not Settings' words:\n%s", said)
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

// An answer is forgotten with the words of an item.
func TestKeptAnswersAreForgotten(t *testing.T) {
	t.Parallel()
	r := &Runner{Files: afero.NewMemMapFs(), Kept: "/kept"}
	for name, days := range map[string]int{"old.json": 61, "new.json": 59, "other.txt": 61} {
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
	if strings.Join(left, " ") != "/kept/new.json /kept/other.txt" {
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
		return engine.Answer{Text: `{"core":["the bridge pays"],"drafts":[{"headline":"A bridge pays","blurb":"The bridge pays back 77 people it owed since the hack."}]}`}, nil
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
	first := says(m.asked[0])
	if !strings.Contains(first, "What happened at bridge.") || !strings.Contains(first, "say who gets paid") || strings.Contains(first, yours) {
		t.Errorf("the question is not the story's and its note's, or holds what the user typed:\n%s", first)
	}
}

// A story the model fails on is an answer that says so, and a model that
// fails on everything ends the run with its reason.
func TestAModelThatFailsIsSaid(t *testing.T) {
	t.Parallel()
	f := opened(t, folder())
	set, err := f.Pick(Judge, 5)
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
	if err != nil || len(answers) != 5 || answers[1].Failed != "busy" || answers[2].Failed != "" {
		t.Errorf("one failure of five gave %+v, %v", answers, err)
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

// The table counts what a person would by hand.
func TestTheJudgesTable(t *testing.T) {
	t.Parallel()
	set := Set{Prompt: Judge, Stories: []Story{
		{Brief: "d", ID: "a", Sent: true, Good: true}, {Brief: "d", ID: "b", Sent: true},
		{Brief: "d", ID: "x", Good: true}, {Brief: "d", ID: "y"},
		// Another day's story is compared with none of these.
		{Brief: "e", ID: "z", Good: true},
	}}
	other := surely("z", 5)
	other.Brief = "e"
	before := []Answer{surely("a", 4), surely("b", 3), surely("x", 4), surely("y", 3), other}
	torn := surely("a", 5)
	torn.Odds = []float64{0, 0, 0, 0.5, 0.5}
	after := []Answer{torn, surely("b", 4), surely("x", 4), surely("y", 1), other}
	rows := Compare(set, before, after)
	for i, want := range []struct{ before, after float64 }{
		// Before, a is even with x and above y, and b under x and even with
		// y. After, a is above x half of the time and even the other half,
		// 0.75, and the rest are above, even and above.
		{0.5, 0.8125},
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
	if !strings.Contains(table, "|   50 % |  81 % |  62 % more |") {
		t.Errorf("the first row does not say 50, 81 and the change:\n%s", table)
	}
	if one := Table(Compare(set, nil, after)); strings.Contains(one, "Change") || !strings.Contains(one, "81 %") {
		t.Errorf("one version alone is shown as\n%s", one)
	}
}

// A change every story shows is proven, one that hangs on a story is not, and
// versions that ask the same are said to be the same.
func TestTheVerdictNeedsMoreThanAStory(t *testing.T) {
	t.Parallel()
	set := Set{Prompt: Judge}
	var low, high, one []Answer
	for i := range 6 {
		sent, left := fmt.Sprint("s", i), fmt.Sprint("l", i)
		set.Stories = append(set.Stories, Story{Brief: "d", ID: sent, Sent: true}, Story{Brief: "d", ID: left})
		low = append(low, surely(sent, 3), surely(left, 3))
		high = append(high, surely(sent, 5), surely(left, 3))
		if i == 0 {
			one = append(one, surely(sent, 5), surely(left, 3))
		} else {
			one = append(one, surely(sent, 3), surely(left, 3))
		}
	}
	for _, c := range []struct {
		before, after []Answer
		want          string
	}{
		{low, high, "Better"}, {high, low, "Worse"}, {low, one, "Not proven"}, {low, low, "Both versions ask the same"}, {nil, low, "Only this version"},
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
		{Brief: "d", ID: "a", Letters: 10, Drafts: []Draft{draft("The DAO launched 1500 of them", ""), draft("Nothing of it, for the dao", "Nothing")}},
		{Brief: "d", ID: "a", Time: 1, Letters: 30, Failed: "busy"},
	}
	rows := Compare(set, nil, after)
	for i, want := range []float64{0.1875, 0.375, 0.5, 1, 2, 20, 0.5} {
		if !same(rows[i].After, want) {
			t.Errorf("%s is %v, want %v", rows[i].What, rows[i].After, want)
		}
	}
}
