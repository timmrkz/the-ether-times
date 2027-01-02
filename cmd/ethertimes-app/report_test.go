package main

import (
	"archive/zip"
	"compress/gzip"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/internal/prompts"
	istore "ethertimes/internal/store"
)

// oneWay is how every name in a report is written.
var oneWay = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*(\.[a-z0-9]+)*$`)

func unzipped(t *testing.T, path string) map[string]string {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	files := map[string]string{}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[strings.TrimPrefix(f.Name, "The Ether Times report/")] = string(b)
	}
	return files
}

// On the real disk: the report holds the log lumberjack keeps on the disk.
func TestAReportHoldsTheLogWithTheHomeFolderAsTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	desk := filepath.Join(home, "Desktop")
	if err := os.Mkdir(desk, 0o755); err != nil {
		t.Fatal(err)
	}
	path, _ := testLog(t)
	file := filepath.Join(home, "Movies", "start.mp4")
	theLog.line(zerolog.WarnLevel, "files").Str("path", file).Msg("the stream failed")
	theLog.line(zerolog.TraceLevel, "files").Str("path", file).Msg("read n 16 skip 0")
	// An older file of the log, the way lumberjack keeps it.
	older, err := os.Create(filepath.Join(filepath.Dir(path), "app-2026-10-09T10-00-00.000.log.gz"))
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(older)
	_, _ = gz.Write([]byte(`{"level":"info","msg":"started yesterday"}` + "\n"))
	_ = gz.Close()
	_ = older.Close()

	var shown []string

	st, err := openStoreIn(afero.NewOsFs(), t.TempDir(), testClock)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSettings(func(s *Settings) { s.ASRModel = filepath.Join(home, "speech") }); err != nil {
		t.Fatal(err)
	}
	// A site Find sources suggested, which Tim added: the report says
	// where it came from, which his report of 14 December 2026 could not.
	if err := st.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources, &istore.Source{ID: 900, Kind: "feed", Address: "https://blog.example.org/feed", State: istore.Probation, By: "Exa"})
		return d.SetSetting(istore.EditorialBrief, json.RawMessage(`"Only what forks change"`), st.data.Now())
	}); err != nil {
		t.Fatal(err)
	}
	f := &EtherTimes{store: st, showReport: func(p string) error { shown = append(shown, p); return nil }}
	first, err := f.ReportProblem("  The picture stopped at 46 s in " + file + ".  ")
	if err != nil {
		t.Fatal(err)
	}
	// Before there is a brief the report has none, after it holds every
	// brief, whole: its items, Tim's notes and every draft with what its
	// Write was asked, as Tim chose on 14 December 2026. His report of
	// that day had none of his notes: they were on yesterday's brief,
	// and Today showed the one a collection had just opened.
	b, err := st.data.NewBrief(st.data.Now(), st.data.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.data.UpdateOpen(b.ID, func(b *istore.Brief) error {
		b.Items = append(b.Items, istore.Item{ID: "x1", Kind: "post", URL: "https://x.com/a/status/1", Text: "Glamsterdam ships ePBS"})
		b.Stories = append(b.Stories, istore.Story{ID: "s1", Items: []string{"x1"}, Note: "Say what ePBS changes for builders, as " + file + " shows",
			Drafts: []istore.Draft{{Headline: "ePBS ships", Blurb: "Builders bid in the protocol.", Round: 1, Asked: "Shorter, and name the fork"}}})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.data.AddTexts(b.ID, []istore.Text{{Of: "x1", Kind: "post", Text: "Glamsterdam ships ePBS, and every word after it", At: st.data.Now()}}); err != nil {
		t.Fatal(err)
	}
	if err := st.data.AddPages(b.ID, "s1", []istore.ResearchPage{{Link: "https://blog.example.org/epbs", Text: "ePBS moves block building into the protocol", At: st.data.Now()}}); err != nil {
		t.Fatal(err)
	}
	if err := st.data.AddChoices(b.ID, []istore.Choice{{Kind: istore.ChoiceEvent, About: "x1", Of: []string{"x2"}, By: istore.ChosenByModel}}); err != nil {
		t.Fatal(err)
	}
	// Tim takes the story in, thinks better of it and takes that back,
	// which the brief shows nothing of.
	taken, err := st.data.Decisions().Append(istore.Decision{Act: istore.ActTakeIn, Brief: b.ID, Story: "s1", Note: "As in " + file})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.data.Decisions().Undo(taken.Seq, ""); err != nil {
		t.Fatal(err)
	}
	newer, err := st.data.NewBrief(st.data.Now().Add(48*time.Hour), st.data.Now())
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.ReportProblem("")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(first) != desk || first == second {
		t.Errorf("the reports are %s and %s, want two files on the Desktop", first, second)
	}
	if len(shown) != 2 || shown[0] != first {
		t.Errorf("Finder was asked to show %v, want each report", shown)
	}

	files := unzipped(t, first)
	var names []string
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	want := []string{"about.json", "goroutines.txt", "logs/app-2026-10-09-10-00-00.000.log", "logs/app.log", "logs/recent-frames.log", "settings.json", "sources.json", "what-happened.txt"}
	sort.Strings(want)
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Errorf("the report holds %v, want %v", names, want)
	}
	// Every name in it is written one way, small letters with a hyphen
	// between words, the way Tim asked for after the folder Pictures and
	// What happened.txt stood beside logs and about.json.
	for _, name := range names {
		for _, part := range strings.Split(name, "/") {
			if !oneWay.MatchString(part) {
				t.Errorf("%s in the report is not written in small letters with hyphens", name)
			}
		}
	}
	if got := files["what-happened.txt"]; got != "The picture stopped at 46 s in ~/Movies/start.mp4.\n" {
		t.Errorf("what happened reads %q", got)
	}
	if !strings.Contains(files["logs/app.log"], `"path":"~/Movies/start.mp4"`) {
		t.Errorf("the log in the report does not name the file under ~:\n%s", files["logs/app.log"])
	}
	if !strings.Contains(files["logs/recent-frames.log"], `"path":"~/Movies/start.mp4","msg":"read n 16 skip 0"`) {
		t.Errorf("the trace lines kept in memory are not in the report:\n%s", files["logs/recent-frames.log"])
	}
	if !strings.Contains(files["logs/app-2026-10-09-10-00-00.000.log"], "started yesterday") {
		t.Error("the older file of the log is not in the report, unpacked")
	}
	if !strings.Contains(files["settings.json"], `"asrModel": "~/speech"`) {
		t.Errorf("the settings in the report do not write the home folder as ~:\n%s", files["settings.json"])
	}
	// What the user changed of what the prompts are made of, and nothing
	// they left, so a question can be asked again as it was, and a change to
	// what the app comes with still shows.
	if !strings.Contains(files["settings.json"], `"editorial_brief": "Only what forks change"`) || strings.Contains(files["settings.json"], istore.HouseStyle) {
		t.Errorf("the settings in the report are not those the user changed:\n%s", files["settings.json"])
	}
	// The test of the prompts reads what this writes.
	if whole, err := zip.OpenReader(first); err != nil {
		t.Error(err)
	} else {
		defer whole.Close()
		read, err := prompts.Read(whole)
		if err != nil || read.Bare || read.Says() != "0 briefs, none of them sent" {
			t.Errorf("the test of the prompts reads the report as %+v, %v", read, err)
		}
	}
	var found foundInReport
	if err := json.Unmarshal([]byte(files["sources.json"]), &found); err != nil {
		t.Fatalf("the report's sources.json cannot be read: %v\n%s", err, files["sources.json"])
	}
	if !slices.ContainsFunc(found.Sources, func(s *istore.Source) bool { return s.Address == "https://blog.example.org/feed" && s.By == "Exa" }) {
		t.Errorf("sources.json does not hold the sources:\n%s", files["sources.json"])
	}
	if strings.Contains(files["about.json"], `"video"`) || !strings.Contains(files["about.json"], `"run": "`+theLog.run+`"`) {
		t.Errorf("about.json names a video, or not the run:\n%s", files["about.json"])
	}
	// What the app's own process used, and where its goroutines stood,
	// the report's own among them.
	var about aboutMachine
	if err := json.Unmarshal([]byte(files["about.json"]), &about); err != nil || about.Process.Goroutines < 1 || about.Process.CPUMs < 0 {
		t.Errorf("about.json does not say what the app's process used, err %v:\n%s", err, files["about.json"])
	}
	if !strings.Contains(files["goroutines.txt"], "ReportProblem") {
		t.Errorf("goroutines.txt does not show the goroutine making the report:\n%s", files["goroutines.txt"])
	}
	for name, text := range files {
		if strings.Contains(text, home) {
			t.Errorf("%s names the home folder", name)
		}
	}
	later := unzipped(t, second)
	if _, ok := later["what-happened.txt"]; ok {
		t.Error("a report with nothing written holds an empty what-happened.txt")
	}
	var got, newest istore.Brief
	earlier := "briefs/" + b.ID + ".json"
	if err := json.Unmarshal([]byte(later[earlier]), &got); err != nil {
		t.Fatalf("the report's %s cannot be read: %v\n%s", earlier, err, later[earlier])
	}
	if len(got.Items) != 1 || got.Items[0].Text != "Glamsterdam ships ePBS" || len(got.Stories) != 1 ||
		got.Stories[0].Note != "Say what ePBS changes for builders, as ~/Movies/start.mp4 shows" || len(got.Stories[0].Drafts) != 1 ||
		got.Stories[0].Drafts[0].Asked != "Shorter, and name the fork" {
		t.Errorf("the report does not hold the earlier brief with its item, note and draft:\n%s", later[earlier])
	}
	// And the pages research read for its story, so a way of asking can
	// be tried again on them.
	if pages := later["pages/"+b.ID+"/s1.json"]; !strings.Contains(pages, "ePBS moves block building into the protocol") {
		t.Errorf("the report does not hold the pages research read for the story:\n%s", pages)
	}
	if texts := later["texts/"+b.ID+".jsonl"]; !strings.Contains(texts, "and every word after it") {
		t.Errorf("the report does not hold the whole texts of the brief:\n%s", texts)
	}
	if chosen := later["choices/"+b.ID+".json"]; !strings.Contains(chosen, `"about":"x1"`) {
		t.Errorf("the report does not hold what the app chose for the brief:\n%s", chosen)
	}
	if err := json.Unmarshal([]byte(later["briefs/"+newer.ID+".json"]), &newest); err != nil || !newest.Window.To.Equal(newer.Window.To) {
		t.Errorf("the report does not hold the newest brief, err %v", err)
	}
	// And every act in the order it came, the one taken back too, which
	// no brief holds.
	var acts []istore.Decision
	for line := range strings.Lines(later["decisions.jsonl"]) {
		var d istore.Decision
		if err := json.Unmarshal([]byte(line), &d); err != nil {
			t.Fatalf("a line of the report's decisions.jsonl cannot be read: %v\n%s", err, line)
		}
		acts = append(acts, d)
	}
	if len(acts) != 2 || acts[0].Act != "take_in" || acts[0].Story != "s1" || acts[0].Note != "As in ~/Movies/start.mp4" ||
		acts[1].Act != "undo" || acts[1].Undoes != 1 {
		t.Errorf("the report does not hold the act and its undo:\n%s", later["decisions.jsonl"])
	}
	if !strings.Contains(later["about.json"], `"brief": "`+newer.ID+`"`) {
		t.Errorf("about.json does not name the brief Today shows:\n%s", later["about.json"])
	}
	for name, text := range later {
		for _, part := range strings.Split(name, "/") {
			if !oneWay.MatchString(part) {
				t.Errorf("%s in the report is not written in small letters with hyphens", name)
			}
		}
		if strings.Contains(text, home) {
			t.Errorf("%s names the home folder", name)
		}
	}
}

// unreadable is a disk that cannot read the decision log.
type unreadable struct{ afero.Fs }

func (u unreadable) Open(name string) (afero.File, error) {
	if filepath.Base(name) == "decisions.jsonl" {
		return nil, errors.New("input/output error")
	}
	return u.Fs.Open(name)
}

// A decision log that cannot be read never costs the person their
// report: it is made with the rest, and its log says what is missing.
//
// On the real disk: the report and the app's log are written there.
func TestAReportIsMadeWithoutADecisionLogItCannotRead(t *testing.T) {
	_, read := testLog(t)
	st, err := openStoreIn(unreadable{afero.NewMemMapFs()}, "/app", testClock)
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.data.NewBrief(st.data.Now(), st.data.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	f := &EtherTimes{store: st, reportFolder: func() string { return folder }, showReport: func(string) error { return nil }}
	path, err := f.ReportProblem("It froze.")
	if err != nil {
		t.Fatal(err)
	}
	files := unzipped(t, path)
	if _, ok := files["decisions.jsonl"]; ok {
		t.Error("the report holds a decision log that could not be read")
	}
	if files["what-happened.txt"] != "It froze.\n" || files["briefs/"+b.ID+".json"] == "" {
		t.Errorf("the report lost what the person wrote or the brief, it holds %v", slices.Sorted(maps.Keys(files)))
	}
	if !slices.ContainsFunc(read(), func(line map[string]any) bool {
		return line["level"] == "warn" && line["from"] == "report" && line["error"] == "input/output error"
	}) {
		t.Error("the log does not say the report went without the decision log")
	}
}

// A report carries the pages research read for the last seven briefs
// alone, a week of them, and every brief's when there are fewer.
func TestAReportCarriesTheLastWeeksPages(t *testing.T) {
	t.Parallel()
	briefs := []string{"2026-12-12", "2026-12-13", "2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17", "2026-12-18", "2026-12-19"}
	got := pagesOf(briefs)
	if len(got) != 7 || got["2026-12-12"] || !got["2026-12-13"] || !got["2026-12-19"] {
		t.Errorf("pages of %v, want the last seven briefs", got)
	}
	if got := pagesOf(briefs[:2]); len(got) != 2 {
		t.Errorf("pages of %v, want both briefs", got)
	}
}

// A report carries a brief that is damaged as its bytes were found, as the
// toast about it promises.
//
// On the real disk: the report and the app's log are written there.
func TestAReportCarriesADamagedBrief(t *testing.T) {
	testLog(t)
	st, err := openStoreIn(afero.NewMemMapFs(), "/app", testClock)
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.data.NewBrief(st.data.Now(), st.data.Now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(st.files, "/app/briefs/"+b.ID+"/brief.json", []byte(`{"items":[`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.data.Brief(b.ID); !errors.Is(err, istore.ErrDamaged) {
		t.Fatalf("the brief answered %v, want ErrDamaged", err)
	}
	folder := t.TempDir()
	f := &EtherTimes{store: st, reportFolder: func() string { return folder }, showReport: func(string) error { return nil }}
	path, err := f.ReportProblem("")
	if err != nil {
		t.Fatal(err)
	}
	if got := unzipped(t, path)["briefs/"+b.ID+".json"]; got != `{"items":[` {
		t.Errorf("the report holds %q of it", got)
	}
}
