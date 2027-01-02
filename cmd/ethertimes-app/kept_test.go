package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/rs/zerolog"

	"ethertimes/internal/collect"
	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
)

// Every act the decision log takes is a line of the app's log with its
// number there, see kept, so a call that was answered and kept nothing
// stands out. calls.ts marks the calls that make one as kept, so each is
// made here once and has to leave its line, and one marked there and not
// made here fails.
//
// On the real disk: lumberjack writes the log and knows only the disk,
// and what is read is the interface's own source.
func TestEveryCallMarkedKeptLeavesTheLineOfItsDecision(t *testing.T) {
	_, read := testLog(t)
	s, _, _ := todayWith(t)
	s.kinds = collect.Readers(http.DefaultClient)
	s.memory = &memory.Memory{Store: s.store.data}
	now := s.store.data.Now()
	drafts := []istore.Draft{{Headline: "A SECRET one", Blurb: "One."}, {Headline: "A SECRET two", Blurb: "Two."}}
	// The brief of the day before, whose story one of this day goes on from.
	before, err := s.store.data.NewBrief(now.AddDate(0, 0, -1), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(before.ID, func(b *istore.Brief) error {
		b.Stories = []istore.Story{{ID: "s0", Headline: "SECRET z", Drafts: drafts, State: istore.StateAccept}}
		b.Order = []string{"s0"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b, err := s.store.data.NewBrief(now, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
		for i := range 8 {
			n := fmt.Sprint(i)
			b.Items = append(b.Items, istore.Item{ID: "p" + n, Kind: "article", Title: "SECRET " + n, URL: "https://example.org/" + n, At: now})
		}
		b.Stories = []istore.Story{
			{ID: "s1", Headline: "SECRET a", Items: []string{"p1", "p2", "p3"}, Drafts: drafts},
			{ID: "s2", Headline: "SECRET b", Items: []string{"p4"}, Drafts: drafts, State: istore.StateAccept},
			{ID: "s3", Headline: "SECRET c", Items: []string{"p5"}, Drafts: drafts, State: istore.StateAccept},
			{ID: "s4", Headline: "SECRET d", Items: []string{"p6"}, Drafts: drafts},
			{ID: "s5", Headline: "SECRET e", Items: []string{"p7"}, Drafts: drafts},
		}
		b.Order = []string{"s1", "s2", "s3"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	of := func(state istore.SourceState) int64 {
		t.Helper()
		var id int64
		if err := s.store.data.Update(func(d *istore.Data) error {
			id = d.NewID()
			d.Sources = append(d.Sources, &istore.Source{ID: id, Kind: istore.KindX, Address: fmt.Sprintf("https://x.com/a%d", id), State: state})
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	paused, gone := of(istore.Active), of(istore.Active)
	var own string
	var tag TagRow
	var search SearchRow
	var at int
	day := func(_ any, err error) error { return err }
	calls := []struct {
		method string
		make   func() error
	}{
		{"Accept", func() error { return day(s.Accept("s1")) }},
		{"Undone", func() error { return day(s.Undone("s1")) }},
		{"UndoAct", func() error { return day(s.UndoAct()) }},
		{"RedoAct", func() error { return day(s.RedoAct()) }},
		{"TakeIn", func() error { return day(s.TakeIn("s4")) }},
		{"Reject", func() error { return day(s.Reject("s4")) }},
		{"Queue", func() error { return day(s.Queue("s4")) }},
		{"Reopen", func() error { return day(s.Reopen("s4")) }},
		{"SetMain", func() error { return day(s.SetMain("s1", "p2")) }},
		{"FixLink", func() error { return day(s.FixLink("s1", "https://example.org/SECRET")) }},
		{"Split", func() error { return day(s.Split("s1", "p3", "")) }},
		{"Merge", func() error { return day(s.Merge("s1", "s5")) }},
		{"Connect", func() error { return day(s.Connect("s2", before.ID, "s0")) }},
		{"Disconnect", func() error { return day(s.Disconnect("s2", before.ID, "s0")) }},
		{"Move", func() error { return day(s.Move("s3", -1)) }},
		{"Place", func() error { return day(s.Place("s3", "")) }},
		{"PickDraft", func() error { return day(s.PickDraft("s2", 1, 1)) }},
		{"NoteDone", func() error {
			if err := s.Note(b.ID, "s2", "a SECRET note"); err != nil {
				return err
			}
			return day(s.NoteDone(b.ID, "s2"))
		}},
		{"EditDone", func() error {
			if err := s.EditDraft(s.newest(), "s2", 0, "my SECRET words", "Mine."); err != nil {
				return err
			}
			return day(s.EditDone(s.newest(), "s2"))
		}},
		{"AddStory", func() (err error) { own, err = s.AddStory("brief"); return err }},
		{"RemoveStory", func() error { return day(s.RemoveStory(own)) }},
		{"AddSources", func() error { return day(s.AddSources("https://x.com/lookonchain", false)) }},
		{"PauseSource", func() error { return s.PauseSource(paused) }},
		{"UndoSource", func() error { return s.UndoSource(paused) }},
		{"ResumeSource", func() error { return s.ResumeSource(of(istore.Paused)) }},
		{"AcceptSource", func() error { return s.AcceptSource(of(istore.Suggested)) }},
		{"BringBackSource", func() error { return s.BringBackSource(of(istore.Retired)) }},
		{"WireSource", func() error { return s.WireSource(of(istore.Active)) }},
		{"KeepSource", func() error { return s.KeepSource(of(istore.Active)) }},
		{"NameSource", func() error { return s.NameSource(gone, "SECRET name") }},
		{"RemoveSource", func() error { return s.RemoveSource(gone) }},
		{"PutBackSource", func() error { return s.PutBackSource(gone) }},
		{"AddTag", func() (err error) { tag, err = s.AddTag("https://x.com/lido", "", false); return err }},
		{"TagAccount", func() error { return day(s.TagAccount("https://x.com/aave")) }},
		{"AddTags", func() error { return day(s.AddTags("https://x.com/arbitrum")) }},
		{"EditTag", func() error { return day(s.EditTag(tag.ID, "name", "SECRET Lido")) }},
		{"RemoveTag", func() error { return s.RemoveTag(tag.ID, true) }},
		{"ForgetTag", func() error { return s.ForgetTag(tag.ID) }},
		{"PressMemory", func() error {
			return s.PressMemory(b.ID, istore.Press{Kind: istore.ChoiceAnswers, About: "s1?1", Of: "a1", Grade: istore.GradeRight})
		}},
		{"UnpressMemory", func() error {
			return s.UnpressMemory(b.ID, istore.Press{Kind: istore.ChoiceAnswers, About: "s1?1", Of: "a1"})
		}},
		{"AddSearch", func() (err error) { search, err = s.AddSearch("SECRET consensus clients"); return err }},
		{"PauseSearch", func() error { return s.PauseSearch(search.Key, true) }},
		{"RemoveSearch", func() error { return s.RemoveSearch(search.Key) }},
		{"PutBackSearch", func() error { return s.PutBackSearch(search.Key) }},
		{"AddExcluded", func() error { return day(s.AddExcluded("example.org")) }},
		{"RemoveExcluded", func() (err error) { at, err = s.RemoveExcluded("example.org"); return err }},
		{"PutBackExcluded", func() error { return s.PutBackExcluded("example.org", at) }},
	}
	decided := func() int {
		n := 0
		for _, l := range read() {
			if l["from"] == "decisions" && l["seq"] != nil && l["did"] != "" {
				n++
			}
		}
		return n
	}
	// The file is there from the first line on.
	theLog.line(zerolog.InfoLevel, "app").Msg("started")
	made := map[string]bool{}
	for _, c := range calls {
		made[c.method] = true
		before := decided()
		if err := c.make(); err != nil {
			t.Errorf("%s: %v", c.method, err)
		} else if decided() == before {
			t.Errorf("%s left no line of its act in the app's log", c.method)
		}
	}
	for _, l := range read() {
		if strings.Contains(fmt.Sprint(l), "SECRET") {
			t.Errorf("a line holds what a story, a note, a link or a search says: %v", l)
		}
	}
	src, err := os.ReadFile("../../frontend/src/lib/calls.ts")
	if err != nil {
		t.Fatal(err)
	}
	marked := regexp.MustCompile(`(?m)^  (\w+): kept\(.*\),$`).FindAllStringSubmatch(string(src), -1)
	if len(marked) != len(calls) {
		t.Errorf("calls.ts marks %d calls as kept, and %d are made here", len(marked), len(calls))
	}
	for _, m := range marked {
		if !made[m[1]] {
			t.Errorf("calls.ts marks %s as kept, and it is not made here", m[1])
		}
	}
}

// A line of the decision log names no press. A slow act is written after
// the next press, a brief found sent in the background after any, and the
// app takes stories in by itself, so the last press is often another. The
// window says which press it was, see calls.test.ts.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestALineOfTheDecisionLogIsPutOnNoPress(t *testing.T) {
	_, read := testLog(t)
	press := "a7"
	theLog.act.Store(&press)
	theLog.kept(istore.Decision{Seq: 3, Act: istore.ActUndo, Brief: "2026-12-22", Story: "s1", Undoes: 1})
	theLog.kept(istore.Decision{Seq: 4, Act: istore.ActSource, Source: 12})
	lines := read()
	if len(lines) != 2 || lines[0]["act"] != nil || lines[1]["act"] != nil {
		t.Fatalf("the lines are %v, want two with no act", lines)
	}
	has(t, lines[0], map[string]any{"from": "decisions", "seq": 3.0, "did": "undo", "brief": "2026-12-22", "story": "s1", "undoes": 1.0})
	has(t, lines[1], map[string]any{"did": "source", "source": 12.0})
}

// The steps of the language model go into a file of their own, with a
// cap of its own, so they never push what the user did out of the log.
// What went wrong with it stays in the log, and Settings, Remove and a
// report take both files.
//
// On the real disk: lumberjack writes the log and knows only the disk.
func TestTheModelsStepsHaveAFileOfTheirOwn(t *testing.T) {
	path, read := testLog(t)
	press := "a7"
	theLog.act.Store(&press)
	theLog.said("llama-server", 41, slog.LevelDebug, "slot release: stop processing")
	theLog.said("llama-server", 41, slog.LevelWarn, "making room for a prompt")
	lines := read()
	if len(lines) != 1 {
		t.Fatalf("the log holds %v, want the warning alone", lines)
	}
	has(t, lines[0], map[string]any{"level": "warn", "from": "llama-server", "pid": 41.0, "act": press})
	beside := filepath.Join(filepath.Dir(path), "llama-server.log")
	steps, err := os.ReadFile(beside)
	if err != nil || strings.Count(string(steps), "\n") != 1 || !strings.Contains(string(steps), `"act":"a7","pid":41,"msg":"slot release: stop processing"`) {
		t.Fatalf("the steps are %q, %v", steps, err)
	}
	st := (&EtherTimes{}).AppLog()
	if st.Path != path || st.Files != 2 || st.Lines != 2 {
		t.Errorf("Settings shows %+v, want both files under the log's path", st)
	}
	if _, err := theLog.remove(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(beside); !os.IsNotExist(err) {
		t.Errorf("the steps are still there after the log was removed: %v", err)
	}
	theLog.said("llama-server", 41, slog.LevelDebug, "slot launch")
	if steps, err := os.ReadFile(beside); err != nil || !strings.Contains(string(steps), "slot launch") {
		t.Errorf("the steps after the log was removed are %q, %v", steps, err)
	}
}
