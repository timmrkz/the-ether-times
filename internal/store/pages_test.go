package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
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
}

// A story queued goes into the next brief with the pages research read for
// it, which its next run looks through, and the brief it was in keeps them for
// a report. One that stays behind takes none along.
func TestAQueuedStoryTakesItsPagesAlong(t *testing.T) {
	t.Parallel()
	s, _, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrief(b.ID, func(b *Brief) error {
		b.Stories = []Story{{ID: "waits", State: StateQueued}, {ID: "bare", State: StateQueued}, {ID: "sent", State: StateBrief}}
		b.Step = StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, story := range []string{"waits", "sent"} {
		if err := s.AddPages(b.ID, story, []ResearchPage{{Link: "https://a.example/" + story, Text: "Their words", At: c.now()}}); err != nil {
			t.Fatal(err)
		}
	}
	next, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == b.ID || len(next.Stories) != 2 {
		t.Fatalf("the next brief is %s with %d stories, want a new one with the two queued", next.ID, len(next.Stories))
	}
	for _, c := range []struct {
		brief, story string
		pages        int
	}{{next.ID, "waits", 1}, {next.ID, "bare", 0}, {next.ID, "sent", 0}, {b.ID, "waits", 1}, {b.ID, "sent", 1}} {
		got, err := s.Pages(c.brief, c.story)
		if err != nil || len(got) != c.pages {
			t.Fatalf("%s holds %d pages of %s, %v, want %d", c.brief, len(got), c.story, err, c.pages)
		}
		if c.pages > 0 && (got[0].Link != "https://a.example/"+c.story || got[0].Text != "Their words") {
			t.Errorf("%s holds %+v of %s, want the page as it was read", c.brief, got[0], c.story)
		}
	}
}

// noPages is a disk that keeps no file of pages in the brief of.
type noPages struct {
	afero.Fs
	of string
}

func (n noPages) MkdirAll(path string, perm os.FileMode) error {
	if strings.HasSuffix(path, n.of+"/"+PagesDir) {
		return errors.New("no space left on device")
	}
	return n.Fs.MkdirAll(path, perm)
}

// A story whose pages cannot be written goes into the next brief without
// them: the brief starts, and the work running on the story finds it there.
func TestAStoryIsCarriedWithoutPagesThatCannotBeWritten(t *testing.T) {
	t.Parallel()
	first, files, c := open(t)
	b, err := first.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := first.UpdateBrief(b.ID, func(b *Brief) error {
		b.Stories, b.Step = []Story{{ID: "waits", State: StateQueued}}, StepSent
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := first.AddPages(b.ID, "waits", []ResearchPage{{Link: "https://a.example/", Text: "Their words", At: c.now()}}); err != nil {
		t.Fatal(err)
	}
	s, err := Open(noPages{files, b.ID + "-2"}, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	next, err := s.OpenBrief(c.now())
	if err != nil || next.ID != b.ID+"-2" || len(next.Stories) != 1 {
		t.Fatalf("the next brief is %s with %d stories, %v, want %s-2 with the one queued", next.ID, len(next.Stories), err, b.ID)
	}
	if got, err := s.Pages(next.ID, "waits"); err != nil || len(got) != 0 {
		t.Errorf("the next brief holds %d pages, %v, want none on this disk", len(got), err)
	}
	if got := s.Home(b.ID, "waits"); got != next.ID {
		t.Errorf("the story's work goes to %s, want %s", got, next.ID)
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
