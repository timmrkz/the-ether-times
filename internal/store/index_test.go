package store

import (
	"bytes"
	"encoding/json"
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

// fullBrief gives b something of everything an index reads. Its scores
// are numbers and not WeakScore, so a change to that rule changes what an
// index says of it.
func fullBrief(b *Brief) error {
	at := start.UTC()
	b.Window = Window{From: at.Add(-24 * time.Hour), To: at}
	b.Items = []Item{
		{ID: "x:1", Source: 7, At: at.Add(-3 * time.Hour), Kind: "post", Title: "A post", Text: "its words"},
		{ID: "x:2", Source: 7, At: at.Add(-2 * time.Hour), Kind: "post", Title: "Another", Text: "its words"},
		{ID: "d:1", Source: 9, At: at.Add(-time.Hour), Kind: "finding", Place: "list/Base", Measure: MeasureWeek, Moved: 0.25, Title: "Base is up"},
		{ID: "d:2", Source: 9, At: at.Add(-time.Hour), Kind: "finding", Place: "chart/fees", Title: "Fees up 31 % in a week"},
		{ID: "d:3", Source: 9, At: at.Add(-time.Hour), Kind: "finding", Place: "share/fees", Stands: 1, Title: "Base's share of the top 10"},
	}
	b.Stories = []Story{
		{ID: "a", Items: []string{"x:1", "x:2"}, Score: 2, Headline: "The lowest score that is not weak", Merged: []string{"f"},
			Drafts: []Draft{{Headline: "Our own headline", Blurb: "Our own blurb."}}, Research: &Research{Continues: []Continued{{Story: "earlier"}}, Questions: []Question{{ID: 1, Held: []Sentence{{Words: "its words", Page: "p", Day: at.Add(-time.Hour)}}}}}},
		{ID: "b", Items: []string{"d:1"}, Score: 1, Headline: "A weak one"},
		{ID: "c", Items: []string{"d:2"}, Aside: true, Headline: "One set aside"},
		{ID: "d", Items: []string{"d:3"}, Score: 4, Elsewhere: true, Headline: "One of another chain"},
		{ID: "e", Items: []string{"x:2"}, Headline: "One not judged"},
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
	words, _, _, _, err11 := s.toForget(since.Add(1000 * time.Hour))
	days, err12 := s.BriefDays()
	for _, err := range []error{err1, err2, err3, err4, err5, err6, err7, err8, err9, err10, err11, err12} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return []any{sent, bars, places, ids, ran, tagged, sources, judged, where, out, words, days}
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
		err = s.UpdateBrief(b.ID, func(b *Brief) error {
			err := fullBrief(b)
			b.Sent.Tags = append(b.Sent.Tags, "only in "+b.ID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// As a build that kept none left them.
	indexes, err := afero.Glob(files, "/app/briefs/*/"+IndexFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, at := range indexes {
		if err := files.Remove(at); err != nil {
			t.Fatal(err)
		}
	}
	since := start.Add(-72 * time.Hour)
	// One of the briefs leaves itself out, as one that goes out again does.
	const except = "2026-12-09-2"
	want := counted(t, s, since, except)

	reads := &openings{Fs: files}
	for _, launch := range []struct {
		when string
		read int
	}{{"the first launch of a build that keeps an index", 3}, {"every launch after it", 0}} {
		again, err := Open(reads, "/app", c.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := counted(t, again, since, except); !reflect.DeepEqual(got, want) {
			t.Errorf("%s counts\n%+v, want\n%+v", launch.when, got, want)
		}
		if read := reads.whole(); len(read) != launch.read {
			t.Errorf("%s read %v whole, want %d", launch.when, read, launch.read)
		}
	}
}

// An index is believed only for the brief it was made from: a brief
// written since, as an older build does without touching the index, and a
// file that is damaged or of a build that works it out another way, is read whole again.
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
		}, []string{"d:1", "d:2", "d:3", "x:1", "x:9"}},
		{"the brief written since in the same moment", func(t *testing.T, files afero.Fs, brief, _ string) {
			was, err := files.Stat(brief)
			if err != nil {
				t.Fatal(err)
			}
			at := was.ModTime()
			raw, err := afero.ReadFile(files, brief)
			if err != nil {
				t.Fatal(err)
			}
			raw = bytes.Replace(raw, []byte(`"x:2"`), []byte(`"x:20"`), 1)
			if err := afero.WriteFile(files, brief, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			// The same time, so only its size tells.
			if err := files.Chtimes(brief, at, at); err != nil {
				t.Fatal(err)
			}
		}, []string{"d:1", "d:2", "d:3", "x:1", "x:20"}},
		{"cut short", func(t *testing.T, files afero.Fs, _, index string) {
			if err := afero.WriteFile(files, index, []byte(`{"way":"`+indexWay+`","index":{"items":[{"id":"no`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, []string{"d:1", "d:2", "d:3", "x:1", "x:2"}},
		{"of a build that works it out another way", func(t *testing.T, files afero.Fs, _, index string) {
			raw, err := afero.ReadFile(files, index)
			if err != nil {
				t.Fatal(err)
			}
			var f indexFile
			if err := json.Unmarshal(raw, &f); err != nil {
				t.Fatal(err)
			}
			f.Way, f.Index.Items = "another", nil
			if raw, err = json.Marshal(f); err != nil {
				t.Fatal(err)
			}
			if err := afero.WriteFile(files, index, raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}, []string{"d:1", "d:2", "d:3", "x:1", "x:2"}},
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
// for nothing more than it did. Only a brief that gets further on its way
// out writes one, which it is counted by should it be damaged.
func TestAnActWritesNoIndex(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow))
	if err != nil {
		t.Fatal(err)
	}
	at := "/app/briefs/" + b.ID + "/" + IndexFile
	for _, step := range []struct {
		does   string
		act    func(*Brief) error
		writes bool
	}{
		{"an act on a brief that is open", func(b *Brief) error { err := fullBrief(b); b.Step, b.Link = "", ""; return err }, false},
		{"going out", func(b *Brief) error { b.Step = StepSending; return nil }, true},
		{"an act after it", func(b *Brief) error { b.Stories[0].Note = "Say why"; return nil }, false},
		{"having gone out", func(b *Brief) error { b.Step = StepSent; return nil }, true},
	} {
		if err := s.UpdateBrief(b.ID, step.act); err != nil {
			t.Fatal(err)
		}
		if ok, _ := afero.Exists(files, at); ok != step.writes {
			t.Errorf("%s wrote an index: %v, want %v", step.does, ok, step.writes)
		}
		_ = files.Remove(at)
	}
}

// What an index says of these briefs is index_example.json, and its sum is
// the way every file names, see indexWay. So a change to what an index
// says has to change the example, and with it the files of an earlier
// build are made again. An index holds no word of an item either.
func TestTheExampleIsWhatAnIndexSays(t *testing.T) {
	t.Parallel()
	out, open := Brief{}, Brief{}
	for _, b := range []*Brief{&out, &open} {
		if err := fullBrief(b); err != nil {
			t.Fatal(err)
		}
	}
	open.Step, open.Items, open.Stories = "", open.Items[:1], open.Stories[:1]
	got, err := json.MarshalIndent([]*briefIndex{indexed(&out), indexed(&open)}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.TrimSpace(indexExample)) {
		t.Errorf("an index says something else of the same briefs. Put this into index_example.json:\n%s", got)
	}
	for _, words := range []string{"its words", "A post", "Base is up", "A weak one"} {
		if bytes.Contains(got, []byte(words)) {
			t.Errorf("an index holds the words %q", words)
		}
	}
	// A field the briefs leave empty is one the example cannot watch.
	for _, of := range []reflect.Type{reflect.TypeFor[briefIndex](), reflect.TypeFor[itemRef](), reflect.TypeFor[judgedRef](), reflect.TypeFor[Told]()} {
		for i := range of.NumField() {
			name, _, _ := strings.Cut(of.Field(i).Tag.Get("json"), ",")
			if name != "-" && !bytes.Contains(got, []byte(`"`+name+`":`)) {
				t.Errorf("no brief of the example has a %s.%s", of.Name(), of.Field(i).Name)
			}
		}
	}
}
