package store

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// The pages research read for a story are kept with those it read
// before, a page read again in place of its older copy, and are given
// back for Report a Problem as they are on disk, after the app opens
// again too.
func TestResearchKeepsThePagesItRead(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	at := c.now()
	first := []ResearchPage{
		{Link: "https://a.example/post", Title: "A post", Text: "The first words", At: at},
		{Link: "https://b.example/", Title: "B", Text: "B's words", Links: []string{"https://b.example/more"}, At: at},
	}
	if err := s.AddPages(b.ID, "s1", first); err != nil {
		t.Fatal(err)
	}
	again := []ResearchPage{{Link: "https://a.example/post", Title: "A post", Text: "The words now", At: at.Add(time.Minute)}, {Link: "https://c.example/", Text: "C", At: at}}
	if err := s.AddPages(b.ID, "s1", again); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPages(b.ID, "s2", nil); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.PagesBytes(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("kept pages for %d stories, want only s1: %v", len(got), got)
	}
	var pages []ResearchPage
	if err := json.Unmarshal(got["s1"], &pages); err != nil {
		t.Fatal(err)
	}
	links := []string{}
	for _, p := range pages {
		links = append(links, p.Link)
	}
	if len(pages) != 3 || pages[0].Text != "The words now" || pages[1].Links[0] != "https://b.example/more" || pages[2].Link != "https://c.example/" {
		t.Errorf("kept %v, want the page read again in its place and the new one last: %+v", links, pages)
	}
	if back := reopened.Pages(b.ID, "s1"); !reflect.DeepEqual(back, pages) || reopened.Pages(b.ID, "s2") != nil || reopened.Pages(b.ID, "../s1") != nil {
		t.Errorf("the next run is given %+v, want the pages kept for its story alone", back)
	}
}

// A story's name never leads out of the brief's folder of pages.
func TestPagesStayInTheirBrief(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	for _, story := range []string{"", "../brief", "a/b", `a\b`, ".hidden"} {
		if err := s.AddPages(b.ID, story, []ResearchPage{{Link: "https://a.example/"}}); err == nil {
			t.Errorf("pages kept for the story %q", story)
		}
	}
	if ok, _ := afero.DirExists(files, "/app/briefs/"+b.ID+"/"+PagesDir); ok {
		t.Error("a folder of pages was made for no story")
	}
}

// A file of pages that cannot be read is no file: the next pages start
// it again, and a report leaves one too big out.
func TestABrokenFileOfPagesStartsAgain(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	dir := "/app/briefs/" + b.ID + "/" + PagesDir + "/"
	if err := afero.WriteFile(files, dir+"s1.json", []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(files, dir+"s2.json", make([]byte, pagesMostBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.AddPages(b.ID, "s1", []ResearchPage{{Link: "https://a.example/"}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.PagesBytes(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	var pages []ResearchPage
	if err := json.Unmarshal(got["s1"], &pages); err != nil || len(pages) != 1 {
		t.Errorf("s1 is %s, want the one new page: %v", got["s1"], err)
	}
	if _, ok := got["s2"]; ok {
		t.Error("a report holds a file of pages past the most a story's file is")
	}
}

// Sixty days on, the pages research read go with the words of the
// brief's items, for every story, run or not, and a younger brief keeps
// its pages.
func TestForgetTakesThePagesResearchRead(t *testing.T) {
	s, files, c := open(t)
	day := c.now()
	gone := oldBrief(t, s, day, day.Add(time.Hour), true)
	young := oldBrief(t, s, day.Add(50*24*time.Hour), day.Add(50*24*time.Hour), true)
	_ = oldBrief(t, s, day.Add(61*24*time.Hour), day.Add(61*24*time.Hour), false)
	for _, id := range []string{gone, young} {
		for _, story := range []string{"s1", "s2"} {
			if err := s.AddPages(id, story, []ResearchPage{{Link: "https://a.example/", Text: "Their words", At: day}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := s.Forget(day.Add(61 * 24 * time.Hour).Add(-60 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if ok, _ := afero.DirExists(files, "/app/briefs/"+gone+"/"+PagesDir); ok {
		t.Error("an old brief kept the pages research read")
	}
	kept, err := s.PagesBytes(young)
	if err != nil || len(kept) != 2 {
		t.Errorf("a brief 50 days old kept pages for %d stories, want 2: %v", len(kept), err)
	}
	// Pages kept in a brief whose items have no words left, emptied by
	// an older build, go too.
	if err := s.AddPages(gone, "s1", []ResearchPage{{Link: "https://a.example/", Text: "Their words", At: day}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Forget(day.Add(61 * 24 * time.Hour).Add(-60 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if ok, _ := afero.DirExists(files, "/app/briefs/"+gone+"/"+PagesDir); ok {
		t.Error("a brief with no words left kept the pages research read")
	}
}

// BenchmarkAddPages keeps the last of a run's four turns of four pages
// on a story that holds twelve already, each page as long as the reader
// gives one with the 40 links research shows.
func BenchmarkAddPages(b *testing.B) {
	s, _, c := open(b)
	brief, err := s.OpenBrief(c.now())
	if err != nil {
		b.Fatal(err)
	}
	page := func(i int) ResearchPage {
		links := make([]string, 40)
		for j := range links {
			links[j] = fmt.Sprintf("https://site%d.example/a/long/path/to/page-%d", i, j)
		}
		return ResearchPage{Link: fmt.Sprintf("https://site%d.example/", i), Title: "A page", Text: strings.Repeat("word ", 600), Links: links, At: c.now()}
	}
	var before, turn []ResearchPage
	for i := range 12 {
		before = append(before, page(i))
	}
	for i := range 4 {
		turn = append(turn, page(12+i))
	}
	for b.Loop() {
		b.StopTimer()
		if err := s.removePages(brief.ID); err != nil {
			b.Fatal(err)
		}
		if err := s.AddPages(brief.ID, "s1", before); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		if err := s.AddPages(brief.ID, "s1", turn); err != nil {
			b.Fatal(err)
		}
	}
}

// What the Laboratory's tests gave quotes the pages they read, so it goes
// once it is as old as those words may be.
func TestForgetTakesWhatTheLaboratoryGave(t *testing.T) {
	s, files, _ := open(t)
	if err := s.KeepLab([]byte(`{"build":"b"}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.KeepLabFile("page-1", []byte(`[{"link":"https://a.example"}]`)); err != nil {
		t.Fatal(err)
	}
	written := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, name := range []string{LabName, LabFilesName + "/page-1.json"} {
		if err := files.Chtimes("/app/"+name, written, written); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		before time.Time
		want   string
	}{{written, `{"build":"b"}`}, {written.Add(time.Second), ""}} {
		if _, err := s.Forget(c.before); err != nil {
			t.Fatal(err)
		}
		if got, err := s.Lab(); err != nil || string(got) != c.want {
			t.Errorf("before %s the file is %q, %v, want %q", c.before, got, err, c.want)
		}
		if got, err := s.LabFile("page-1"); err != nil || (len(got) > 0) != (c.want != "") {
			t.Errorf("before %s the pages of its test are %q, %v", c.before, got, err)
		}
	}
}

// A run stopped in its first case leaves pages and no file of what came of it, and
// they go all the same.
func TestForgetTakesPagesTheLaboratoryLeftAlone(t *testing.T) {
	s, files, _ := open(t)
	written := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for name, at := range map[string]time.Time{"old": written, "new": written.Add(time.Hour)} {
		if err := s.KeepLabFile(name, []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
		if err := files.Chtimes("/app/"+LabFilesName+"/"+name+".json", at, at); err != nil {
			t.Fatal(err)
		}
	}
	if since, err := s.LabFiles(written.Add(time.Minute)); err != nil || !slices.Equal(since, []string{"new"}) {
		t.Errorf("written since are %q, %v, want the new one", since, err)
	}
	if _, err := s.Forget(written.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if left, err := s.LabFiles(time.Time{}); err != nil || !slices.Equal(left, []string{"new"}) {
		t.Errorf("left are %q, %v, want the new one", left, err)
	}
}

// A story carried into the next brief leaves the pages of its first days where
// they were read, so they are given from every brief, a page read twice as it
// was read last.
func TestAStorysPagesAreFoundInEveryBrief(t *testing.T) {
	t.Parallel()
	s, _, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.OpenBrief(c.now().AddDate(0, 0, 1))
	if err != nil || next.ID == b.ID {
		t.Fatalf("the next day's brief is %q after %q, %v", next.ID, b.ID, err)
	}
	for id, pages := range map[string][]ResearchPage{
		b.ID:    {{Link: "https://a.example/", Text: "The first words"}, {Link: "https://b.example/", Text: "B"}},
		next.ID: {{Link: "https://a.example/", Text: "The words now"}},
	} {
		if err := s.AddPages(id, "s1", pages); err != nil {
			t.Fatal(err)
		}
	}
	got := s.PagesOf("s1")
	if len(got) != 2 || got[0].Text != "The words now" || got[1].Text != "B" {
		t.Errorf("the pages of the story are %+v", got)
	}
	if got := s.PagesOf("s2"); len(got) != 0 {
		t.Errorf("a story nobody researched has the pages %+v", got)
	}
}
