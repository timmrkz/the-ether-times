package store

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/spf13/afero"
)

// newerFile is ethertimes.json as a newer build wrote it: a field this
// build does not know in the file itself and in a source, its health, a
// search, a tag and a suggestion typed over.
const newerFile = `{
	"version": 1,
	"last_id": 9,
	"later_counts": {"2026-12-24": {"asked": 2, "answered": 1}},
	"sources": [{"id": 3, "kind": "feed", "address": "https://blog.ethereum.org/feed.xml", "state": "active", "added": "2026-12-01T00:00:00Z",
		"later_rank": 7, "spent": {"month": "2026-12", "micros": 5000, "later_calls": 3}, "health": [{"at": "2026-12-23T12:00:00Z", "found": 1, "took": 5, "later_bytes": 4096}]}],
	"searches": [{"key": "yours 4", "words": "client releases", "way": "yours", "added": "2026-12-01T00:00:00Z", "later_told": true}],
	"tags": [{"id": 5, "name": "Aave", "x": "aave", "added": "2026-12-01T00:00:00Z", "later_site": "aave.com"}],
	"suggestions_edited": {"x lido": {"id": 0, "name": "Lido", "x": "lido", "added": "2026-12-01T00:00:00Z", "later_note": "typed"}}
}`

// Going from a pull request's build to an older one and back lost what
// only the newer one kept: the numbers on Searches started over on the
// user's Mac on 24 December 2026, issue 552.
func TestAnOlderBuildWritesBackWhatANewerOneKept(t *testing.T) {
	files := afero.NewMemMapFs()
	if err := afero.WriteFile(files, "/app/ethertimes.json", []byte(newerFile), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(files, "/app", stopped)
	if err != nil {
		t.Fatal(err)
	}
	// The older build changes everything that holds such a field.
	if err := s.Update(func(d *Data) error {
		if len(d.Sources) != 1 || len(d.Searches) != 1 || len(d.Tags) != 1 || len(d.Edited) != 1 {
			t.Fatalf("read %d sources, %d searches, %d tags and %d suggestions, want one of each", len(d.Sources), len(d.Searches), len(d.Tags), len(d.Edited))
		}
		d.LanguageModel = "gemma"
		d.Sources[0].Collected(Collection{At: stopped(), Found: 2, Cost: 7000})
		if _, _, err := d.PauseSearch(*d.Searches[0], true, stopped()); err != nil {
			return err
		}
		if _, _, err := d.EditTag(5, "Aave Labs", "aave", ""); err != nil {
			return err
		}
		return d.EditSuggested("https://x.com/lido", "Lido", TagName, "Lido Finance", stopped())
	}); err != nil {
		t.Fatal(err)
	}
	// A change that fails is put back from memory, with those fields too.
	boom := errors.New("boom")
	if err := s.Update(func(d *Data) error { d.Searches = nil; return boom }); !errors.Is(err, boom) {
		t.Fatalf("got %v, want boom", err)
	}
	if err := s.Update(func(d *Data) error { d.SpeechModel = "parakeet"; return nil }); err != nil {
		t.Fatal(err)
	}

	raw, err := afero.ReadFile(files, "/app/ethertimes.json")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		LanguageModel string          `json:"language_model"`
		SpeechModel   string          `json:"speech_model"`
		Counts        json.RawMessage `json:"later_counts"`
		Sources       []struct {
			Rank  int `json:"later_rank"`
			Spent struct {
				Micros int `json:"micros"`
				Calls  int `json:"later_calls"`
			} `json:"spent"`
			Health []struct {
				Found int `json:"found"`
				Bytes int `json:"later_bytes"`
			} `json:"health"`
		} `json:"sources"`
		Searches []struct {
			Paused bool `json:"paused"`
			Told   bool `json:"later_told"`
		} `json:"searches"`
		Tags []struct {
			Name string `json:"name"`
			Site string `json:"later_site"`
		} `json:"tags"`
		Edited map[string]struct {
			Name string `json:"name"`
			Note string `json:"later_note"`
		} `json:"suggestions_edited"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	var counts map[string]map[string]int
	if err := json.Unmarshal(got.Counts, &counts); err != nil || counts["2026-12-24"]["asked"] != 2 || counts["2026-12-24"]["answered"] != 1 {
		t.Errorf("the file's own newer field came back as %s, %v", got.Counts, err)
	}
	if got.LanguageModel != "gemma" || got.SpeechModel != "parakeet" {
		t.Errorf("the changes were not kept: %q and %q", got.LanguageModel, got.SpeechModel)
	}
	if len(got.Sources) != 1 || got.Sources[0].Rank != 7 {
		t.Errorf("the source came back as %+v, want its later_rank of 7", got.Sources)
	} else if h := got.Sources[0].Health; len(h) != 2 || h[0].Bytes != 4096 || h[1].Found != 2 || h[1].Bytes != 0 {
		t.Errorf("its health came back as %+v, want the first with its later_bytes and the new one without", h)
	}
	if len(got.Sources) == 1 && (got.Sources[0].Spent.Micros != 12_000 || got.Sources[0].Spent.Calls != 3) {
		t.Errorf("what it cost came back as %+v, want both collections added up with its later_calls", got.Sources[0].Spent)
	}
	if len(got.Searches) != 1 || !got.Searches[0].Paused || !got.Searches[0].Told {
		t.Errorf("the search came back as %+v, want it paused with its later_told", got.Searches)
	}
	if len(got.Tags) != 1 || got.Tags[0].Name != "Aave Labs" || got.Tags[0].Site != "aave.com" {
		t.Errorf("the tag came back as %+v, want it renamed with its later_site", got.Tags)
	}
	if e := got.Edited["x lido"]; e.Name != "Lido Finance" || e.Note != "typed" {
		t.Errorf("the suggestion came back as %+v, want it renamed with its later_note", e)
	}
}

// A part added to ethertimes.json without Newer would lose what a newer
// build adds to it, so every one is read and written with a field more.
func TestEveryPartOfTheMainFileKeepsAFieldItDoesNotKnow(t *testing.T) {
	parts := map[string]reflect.Type{}
	var walk func(reflect.Type)
	walk = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Map:
			walk(typ.Elem())
		case reflect.Struct:
			if typ.PkgPath() != reflect.TypeFor[Data]().PkgPath() || parts[typ.Name()] != nil {
				return
			}
			parts[typ.Name()] = typ
			for f := range typ.Fields() {
				walk(f.Type)
			}
		}
	}
	walk(reflect.TypeFor[Data]())
	for _, name := range []string{"Data", "Source", "Collection", "Search", "Tag"} {
		if parts[name] == nil {
			t.Errorf("the walk did not reach %s", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(parts)) {
		v := reflect.New(parts[name])
		if err := json.Unmarshal([]byte(`{"from_a_newer_build": [1, 2]}`), v.Interface()); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		raw, err := json.Marshal(v.Interface())
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var back map[string]json.RawMessage
		if err := json.Unmarshal(raw, &back); err != nil || string(back["from_a_newer_build"]) != "[1,2]" && string(back["from_a_newer_build"]) != "[1, 2]" {
			t.Errorf("%s lost the field of a newer build: %s. It takes Newer", name, raw)
		}
	}
}
