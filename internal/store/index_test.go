package store

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// openings is a file system that notes each file opened to be read.
type openings struct {
	afero.Fs
	names []string
}

func (o *openings) Open(name string) (afero.File, error) {
	o.names = append(o.names, filepath.ToSlash(name))
	return o.Fs.Open(name)
}

// whole is the briefs read whole since it was asked last, by their ID.
func (o *openings) whole() []string {
	var ids []string
	for _, n := range o.names {
		if filepath.Base(n) == BriefFile {
			ids = append(ids, filepath.Base(filepath.Dir(n)))
		}
	}
	o.names = nil
	return ids
}

// fullBrief gives b a bit of everything an index says something about.
func fullBrief(b *Brief) error {
	at := start.UTC()
	b.Window = Window{From: at.Add(-24 * time.Hour), To: at}
	b.Items = []Item{
		{ID: "x:1", Source: 7, At: at.Add(-3 * time.Hour), Kind: "post", Title: "A post", Text: "its words"},
		{ID: "x:2", Source: 7, At: at.Add(-2 * time.Hour), Kind: "post", Title: "Another", Text: "its words"},
		{ID: "d:1", Source: 9, At: at.Add(-time.Hour), Kind: "finding", Place: "list/Base", Measure: MeasureWeek, Moved: 0.25, Title: "Base is up"},
		{ID: "d:2", Source: 9, At: at.Add(-time.Hour), Kind: "finding", Place: "chart/fees", Title: "Fees up 31 % in a week"},
	}
	b.Stories = []Story{
		{ID: "a", Items: []string{"x:1", "x:2"}, Score: 5, Headline: "A story"},
		{ID: "b", Items: []string{"d:1"}, Score: WeakScore, Headline: "A weak one"},
		{ID: "c", Items: []string{"d:2"}, Aside: true, Headline: "One set aside"},
	}
	b.Order = []string{"a", "b"}
	b.Step, b.SendAt, b.Sent = StepSent, at, &Email{Tags: []string{"base"}}
	return nil
}

// counted is everything the counts say of the briefs of s.
func counted(t *testing.T, s *Store, since time.Time, except string) []any {
	t.Helper()
	sent, err1 := s.Sent()
	bars, err2 := s.Bars(since)
	places, err3 := s.PlaceCounts(since)
	ids, err4 := s.ItemIDs(since)
	ran, err5 := s.RanItems(except, since)
	tagged, err6 := s.Tagged(since, except)
	sources, err7 := s.SourceCounts(since)
	judged, err8 := s.Judged(since)
	where, err9 := s.RanPlaces("", 9)
	out, err10 := s.OutBefore("9999-12-31")
	words, _, err11 := s.toForget(since.Add(1000 * time.Hour))
	for _, err := range []error{err1, err2, err3, err4, err5, err6, err7, err8, err9, err10, err11} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return []any{sent, bars, places, ids, ran, tagged, sources, judged, where, out, words}
}

// Once the app has read a brief whole for its counts, the app opened
// again reads its index and no brief whole, and counts the same. Issue
// 402: the first Collect after each launch read every brief whole.
func TestAfterALaunchTheCountsReadNoBriefWhole(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	for range 3 {
		b, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateBrief(b.ID, fullBrief); err != nil {
			t.Fatal(err)
		}
	}
	since := start.Add(-72 * time.Hour)
	want := counted(t, s, since, "none")

	reads := &openings{Fs: files}
	for _, launch := range []struct {
		when string
		read int
	}{{"the first launch of a build that keeps an index", 3}, {"every launch after it", 0}} {
		again, err := Open(reads, "/app", c.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := counted(t, again, since, "none"); !reflect.DeepEqual(got, want) {
			t.Errorf("%s counts\n%+v, want\n%+v", launch.when, got, want)
		}
		if read := reads.whole(); len(read) != launch.read {
			t.Errorf("%s read %v whole, want %d", launch.when, read, launch.read)
		}
	}
}

// An index is believed only for the brief it was made from: a brief
// written since, as an older build does without touching the index, and a
// file that is damaged or of another version, is read whole again.
func TestAnIndexIsBelievedOnlyForItsOwnBrief(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		do   func(t *testing.T, files afero.Fs, brief, index string)
		want []string
	}{
		{"the brief written since", func(t *testing.T, files afero.Fs, brief, _ string) {
			raw, err := afero.ReadFile(files, brief)
			if err != nil {
				t.Fatal(err)
			}
			raw = bytes.Replace(raw, []byte(`"x:2"`), []byte(`"x:9"`), 1)
			if err := afero.WriteFile(files, brief, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			// The same size, so only its time tells.
			if err := files.Chtimes(brief, start.Add(time.Hour), start.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		}, []string{"d:1", "d:2", "x:1", "x:9"}},
		{"cut short", func(t *testing.T, files afero.Fs, _, index string) {
			if err := afero.WriteFile(files, index, []byte(`{"version":1,"index":{"items":[{"id":"no`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, []string{"d:1", "d:2", "x:1", "x:2"}},
		{"of another version", func(t *testing.T, files afero.Fs, _, index string) {
			raw, err := afero.ReadFile(files, index)
			if err != nil {
				t.Fatal(err)
			}
			var f indexFile
			if err := json.Unmarshal(raw, &f); err != nil {
				t.Fatal(err)
			}
			f.Version, f.Index.Items = indexVersion+1, nil
			if raw, err = json.Marshal(f); err != nil {
				t.Fatal(err)
			}
			if err := afero.WriteFile(files, index, raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}, []string{"d:1", "d:2", "x:1", "x:2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, files, c := open(t)
			b, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow))
			if err != nil {
				t.Fatal(err)
			}
			if err := s.UpdateBrief(b.ID, fullBrief); err != nil {
				t.Fatal(err)
			}
			ids := func() []string {
				again, err := Open(files, "/app", c.now)
				if err != nil {
					t.Fatal(err)
				}
				seen, err := again.ItemIDs(start.Add(-72 * time.Hour))
				if err != nil {
					t.Fatal(err)
				}
				var out []string
				for id := range seen {
					out = append(out, id)
				}
				slices.Sort(out)
				return out
			}
			ids()
			dir := "/app/briefs/" + b.ID + "/"
			if ok, _ := afero.Exists(files, dir+IndexFile); !ok {
				t.Fatal("the first launch left no index beside the brief")
			}
			tc.do(t, files, dir+BriefFile, dir+IndexFile)
			// Twice, since the first writes an index of its own.
			for range 2 {
				if got := ids(); !slices.Equal(got, tc.want) {
					t.Errorf("the items are %v, want %v", got, tc.want)
				}
			}
		})
	}
}

// An act on Today writes its brief and no index, so a key pressed pays
// for nothing more than it did.
func TestAnActWritesNoIndex(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrief(b.ID, fullBrief); err != nil {
		t.Fatal(err)
	}
	if ok, _ := afero.Exists(files, "/app/briefs/"+b.ID+"/"+IndexFile); ok {
		t.Error("writing a brief wrote its index too")
	}
}

// The files an earlier build left are believed as long as the version is
// the same, so what an index says of a brief cannot change under one
// version. The brief here has something of everything an index reads, and
// testdata/index.json is what version indexVersion says of it. It holds no
// word of an item either.
//
// On the real disk: the file read is the test's own fixture.
func TestWhatAnIndexSaysHasAVersion(t *testing.T) {
	t.Parallel()
	b := Brief{ID: "2026-12-09"}
	if err := fullBrief(&b); err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(indexFile{Version: indexVersion, Index: indexed(&b)}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != strings.TrimSpace(string(want)) {
		t.Errorf("an index says something else of the same brief. Raise indexVersion, so the files of an earlier build are made again, and put this into testdata/index.json:\n%s", got)
	}
	if strings.Contains(string(got), "its words") {
		t.Error("an index holds the words of an item")
	}
}
