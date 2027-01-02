package store

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
)

func texts(t *testing.T, s *Store, brief string) []Text {
	t.Helper()
	got, err := s.Texts(brief)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Every text stays as its source gave it, over a restart too: read again it is
// kept once, and where it says something else both readings are.
func TestEveryTextIsKeptWhole(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("Ethereum ships <b>Glamsterdam</b> & more.\n", 4000)
	item := Item{ID: "feed:1", Kind: "article", URL: "https://a.example/1", Title: "A title", Author: "Ana", Text: "Ethereum ships…", Uncut: long, At: c.now(),
		Links: []string{"https://b.example/", "https://c.example/"}, Linked: []Linked{{URL: "https://b.example/", Title: "B", Text: "Its card"}, {URL: "https://c.example/", Text: "Read by the collection", Followed: true}}}
	first := append(TextsOf(item, c.now()), TextOfPage(Linked{URL: "https://c.example/", Title: "C", Text: "The start…", Uncut: "The start and the end"}, c.now()))
	if err := s.AddTexts(b.ID, first); err != nil {
		t.Fatal(err)
	}
	s, err = Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	teaser := TextOfPage(Linked{URL: "https://c.example/", Title: "C", Text: "Subscribe"}, c.now().Add(time.Hour))
	if err := s.AddTexts(b.ID, append(first, teaser, teaser)); err != nil {
		t.Fatal(err)
	}
	got := texts(t, s, b.ID)
	said := []string{}
	for _, x := range got {
		said = append(said, x.Kind+" "+x.Of+" "+x.Text)
	}
	if want := []string{"article feed:1 " + long, "card https://b.example/ Its card", "page https://c.example/ The start and the end", "page https://c.example/ Subscribe"}; !slices.Equal(said, want) {
		t.Errorf("kept %d texts, %.300q, want %.300q", len(got), said, want)
	}
	if a := got[0]; a.By != "Ana" || a.Title != "A title" || a.Link != "https://a.example/1" || len(a.Links) != 2 || !a.Day.Equal(item.At) {
		t.Errorf("the article is kept as %+.200v", a)
	}
	raw, err := afero.ReadFile(files, "/app/briefs/"+b.ID+"/"+BriefFile)
	if err != nil || bytes.Contains(raw, []byte("Glamsterdam")) {
		t.Errorf("brief.json holds the whole text too, %v", err)
	}
}

// A Mac that loses power in the middle of a write costs what was being written,
// and neither what was kept before it nor what is kept after.
func TestATextCutShortCostsNoOther(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	add := func(of string) {
		t.Helper()
		if err := s.AddTexts(b.ID, []Text{{Of: of, Kind: TextPage, Text: strings.Repeat(of+" says so. ", 50)}}); err != nil {
			t.Fatal(err)
		}
	}
	path := "/app/briefs/" + b.ID + "/" + TextsFile
	add("one")
	add("two")
	raw, err := afero.ReadFile(files, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(files, path, raw[:len(raw)-7], 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(files, "/app", c.now); err != nil {
		t.Fatal(err)
	}
	add("three")
	add("two")
	of := []string{}
	for _, x := range texts(t, s, b.ID) {
		of = append(of, x.Of)
	}
	if !slices.Equal(of, []string{"one", "three", "two"}) {
		t.Errorf("the texts kept are %v, want the one cut short to be kept again and every other once", of)
	}
}

// full is a disk with no room left in the middle of a write.
type full struct {
	afero.Fs
	is *bool
}

type halfWritten struct {
	afero.File
	is *bool
}

func (f full) OpenFile(name string, flag int, perm os.FileMode) (afero.File, error) {
	file, err := f.Fs.OpenFile(name, flag, perm)
	return halfWritten{file, f.is}, err
}

func (f halfWritten) Write(p []byte) (int, error) {
	if !*f.is {
		return f.File.Write(p)
	}
	n, _ := f.File.Write(p[:len(p)/2])
	return n, errors.New("no space left on device")
}

// A disk that is full leaves the texts as they were, and says so, so the
// collection keeps what it read for its next write.
func TestAFullDiskLeavesTheTextsAsTheyWere(t *testing.T) {
	t.Parallel()
	_, files, c := open(t)
	is := false
	s, err := Open(full{files, &is}, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	one, two := Text{Of: "one", Kind: TextPage, Text: "One"}, Text{Of: "two", Kind: TextPage, Text: "Two"}
	if err := s.AddTexts(b.ID, []Text{one}); err != nil {
		t.Fatal(err)
	}
	path := "/app/briefs/" + b.ID + "/" + TextsFile
	before, _ := afero.ReadFile(files, path)
	is = true
	if err := s.AddTexts(b.ID, []Text{two}); err == nil {
		t.Error("a write that failed said nothing")
	}
	if after, _ := afero.ReadFile(files, path); !bytes.Equal(before, after) {
		t.Errorf("the file went from %d to %d bytes", len(before), len(after))
	}
	is = false
	if err := s.AddTexts(b.ID, []Text{two}); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, s, b.ID); len(got) != 2 || got[1].Text != "Two" {
		t.Errorf("kept %+v", got)
	}
}

// What Forget takes out of a brief of before the app kept whole texts is among
// them first, and never in place of a whole one.
func TestForgetLosesNoWords(t *testing.T) {
	s, _, c := open(t)
	day := c.now()
	old := oldBrief(t, s, day, day.Add(time.Hour), true)
	_ = oldBrief(t, s, day.Add(61*24*time.Hour), day.Add(61*24*time.Hour), false)
	if err := s.AddTexts(old, []Text{{Of: "b", Kind: "post", Text: "What they wrote, and all the rest of it"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Forget(day.Add(24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if b := itemOf(t, s, old, "b"); !b.Forgotten() {
		t.Fatalf("Forget left %+v", b)
	}
	said := map[string]string{}
	for _, x := range texts(t, s, old) {
		said[x.Kind+" "+x.Of] += x.Text
	}
	for of, want := range map[string]string{"post b": "What they wrote, and all the rest of it", "finding c": "What they wrote", "post d": "What they wrote", "card https://example.com": "What the page says"} {
		if said[of] != want {
			t.Errorf("of %s the texts say %q, want %q", of, said[of], want)
		}
	}
}

// A page is not lost for the card of its link or for the start of it a Collect kept,
// nor for what another story read of it, and a file of pages that cannot be read
// stays where it is.
func TestForgetLosesNoPage(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	day := c.now()
	old := oldBrief(t, s, day, day.Add(time.Hour), true)
	_ = oldBrief(t, s, day.Add(61*24*time.Hour), day.Add(61*24*time.Hour), false)
	const link = "https://example.com"
	for story, text := range map[string]string{"s2": "All the page says, to its end", "s3": "Read more with an account", "s4": "All the page says"} {
		if err := s.AddPages(old, story, []ResearchPage{{Link: link, Text: text, At: day}}); err != nil {
			t.Fatal(err)
		}
	}
	damaged := "/app/briefs/" + old + "/" + PagesDir + "/s5.json"
	if err := afero.WriteFile(files, damaged, []byte(`[{"link":"https://b.example","text":"Cut sh`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Forget(day.Add(24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, x := range texts(t, s, old) {
		if x.Kind == TextPage && x.Of == link {
			said = append(said, x.Text)
		}
	}
	for _, want := range []string{"All the page says, to its end", "Read more with an account"} {
		if !slices.Contains(said, want) {
			t.Errorf("of the page the texts say %q, and not %q", said, want)
		}
	}
	if left, _ := afero.Exists(files, damaged); !left {
		t.Error("a file of pages that could not be read is gone")
	}
	if left := s.Pages(old, "s2"); len(left) != 0 {
		t.Errorf("the pages stay in their file too: %+v", left)
	}
}

// BenchmarkAddTexts keeps what a round of a Collect reads: 100 articles of
// 9,000 letters.
func BenchmarkAddTexts(b *testing.B) {
	s, files, c := open(b)
	brief, err := s.OpenBrief(c.now())
	if err != nil {
		b.Fatal(err)
	}
	words := strings.Fields("Ethereum validators vote on the next upgrade while the fee market moves and rollups post more blobs than before because users bridge funds")
	var round []Text
	for i := range 100 {
		var text strings.Builder
		for j := 0; text.Len() < 9000; j++ {
			text.WriteString(words[(i*7+j*j)%len(words)] + " ")
		}
		round = append(round, Text{Of: string(rune('a'+i%26)) + text.String()[:20], Kind: "article", Text: text.String()})
	}
	for b.Loop() {
		b.StopTimer()
		_ = files.Remove("/app/briefs/" + brief.ID + "/" + TextsFile)
		s.had = nil
		b.StartTimer()
		if err := s.AddTexts(brief.ID, round); err != nil {
			b.Fatal(err)
		}
	}
}

// Whatever stands in the file, what is read of it has a name, and nothing
// stops the app.
func FuzzUnpackTexts(f *testing.F) {
	s, files, c := open(f)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		f.Fatal(err)
	}
	for _, of := range []string{"one", "two"} {
		if err := s.AddTexts(b.ID, []Text{{Of: of, Kind: TextPage, Text: "Its words"}}); err != nil {
			f.Fatal(err)
		}
	}
	raw, _ := afero.ReadFile(files, "/app/briefs/"+b.ID+"/"+TextsFile)
	f.Add(raw)
	f.Add(raw[:len(raw)-3])
	f.Add(append(slices.Clone(raw[5:]), raw...))
	f.Fuzz(func(t *testing.T, doc []byte) {
		got, _ := unpackTexts(doc)
		for _, x := range got {
			if x.Of == "" {
				t.Fatalf("a text of nothing: %+v", x)
			}
		}
	})
}
