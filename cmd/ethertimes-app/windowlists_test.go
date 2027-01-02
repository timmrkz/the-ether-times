package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/collect"
	"ethertimes/internal/core"
	"ethertimes/internal/lab"
	"ethertimes/internal/memory"
	"ethertimes/internal/quality"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
	"ethertimes/internal/timings"
)

// Every list Go hands the window that api.ts reads as always there,
// filledWhereBuilt, is made where its type is built, empty and never nil,
// because encoding/json writes a nil one as null and the window that
// reads .length of null stops drawing. Each builder is asked for what it
// builds from as little as it is given: no model, no download, no report
// and nothing said.
//
// On the real disk: the engine looks for the models under HOME through
// the disk, so HOME is an empty folder of the test's.
func TestEveryListTheWindowReadsIsMadeWhereItsTypeIsBuilt(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	s := &EtherTimes{store: memoryStore(), keeping: newKeeping()}
	sent := []any{s.Models(), s.ReportDraft(), Dictation{Said: copySaid(nil)}, (&atWork{}).copied(), s.Setup()}
	licences, err := s.Licences()
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	searches, err := s.Searches()
	if err != nil {
		t.Fatal(err)
	}
	tags, err := s.Tags()
	if err != nil {
		t.Fatal(err)
	}
	deck, err := s.Memory()
	if err != nil {
		t.Fatal(err)
	}
	s.memory = &memory.Memory{Store: s.store.data}
	dealt, err := s.Memory()
	if err != nil {
		t.Fatal(err)
	}
	learnt, err := s.MemoryLearnt()
	if err != nil {
		t.Fatal(err)
	}
	// A paste of links on Tags that added none.
	pasted, err := s.AddTags("https://x.com/home https://x.com/i")
	if err != nil {
		t.Fatal(err)
	}
	// Before the first run is timed.
	performance, err := s.Performance(7)
	if err != nil {
		t.Fatal(err)
	}
	// Before the first brief went out.
	counted, err := s.BriefQuality(7)
	if err != nil {
		t.Fatal(err)
	}
	aRun := timings.New("a", time.Time{})
	if err := aRun.Read(strings.NewReader(`{"run":"a","span":"1","name":"write","began":"2026-12-25T12:00:00Z","ms":4,"end":"done","app_mb":900}` + "\n")); err != nil {
		t.Fatal(err)
	}
	sent = append(sent, aRun.Page())
	// A build without tests, and one whose test drafted one story of two.
	sent = append(sent, s.Laboratory())
	aLaboratory(t, s, answersAnything)
	s.StartLaboratory()
	s.laboratory.runs.Wait()
	sent = append(sent, s.Laboratory())
	// Words hidden in real news, of Wikinews, from a memory that knows none.
	news, err := os.ReadFile("../../internal/core/testdata/wikinews.txt")
	if err != nil {
		t.Fatal(err)
	}
	articles := map[string]core.Text{}
	for i, article := range strings.Split(string(news), "\n\n") {
		articles[strconv.Itoa(i)] = strings.Split(article, "\n")
	}
	sent = append(sent, lab.Hide(t.Context(), articles, func(context.Context, []core.Text, int) lab.Expects { return knowsNothing{} }))
	sent = append(sent, licences, page, searches, tags, deck, dealt, learnt, pasted, performance, counted)
	// A dashboard's row, with its map before the first walk.
	s.kinds = collect.Readers(http.DefaultClient)
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources, &istore.Source{ID: d.NewID(), Kind: istore.KindData, Address: "https://defillama.com", State: istore.Active})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	dashboards, err := s.Sources()
	if err != nil {
		t.Fatal(err)
	}
	sent = append(sent, dashboards)
	s.review = &review.Review{Store: s.store.data}
	// Light of Memory, before any brief has a story.
	lights, err := s.LightStories()
	if err != nil {
		t.Fatal(err)
	}
	if lights == nil {
		t.Error("LightStories gives null where it has none")
	}
	empty, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.store.data.OpenBrief(s.store.data.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
		// b was researched once and read no page, so its research line
		// and its run are built with nothing in them. a has a draft with
		// no number marked, and Tim's words on a card of their own.
		b.Stories = []istore.Story{{ID: "a", Drafts: []istore.Draft{{Headline: "Fork set", Blurb: "The date is set."}}, HandEdit: &istore.Draft{Headline: "Mine", Blurb: "As I typed it."}}, {ID: "b", Research: &istore.Research{Runs: 1}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	story, err := s.Story("a")
	if err != nil {
		t.Fatal(err)
	}
	researched, err := s.Story("b")
	if err != nil {
		t.Fatal(err)
	}
	preview, err := s.review.Preview(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	sent = append(sent, empty, story, researched, preview)
	// A story told by its light.
	if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
		b.Items = []istore.Item{{ID: "i", URL: "https://news.example/fork", Text: "Vaultco opened its Gateway bridge to everyone on Monday."}}
		for i := range 40 {
			b.Items = append(b.Items, istore.Item{ID: fmt.Sprintf("o%d", i), URL: fmt.Sprintf("https://news.example/%d", i), Text: fmt.Sprintf("Other%d says word%d.", i, i)})
		}
		b.Stories[0].Items = []string{"i"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	shone, err := (&memory.Lenses{}).Shine(t.Context(), s.store.data, b.ID, "a")
	if err != nil {
		t.Fatal(err)
	}
	sent = append(sent, shone)
	// Once the brief went out, its thread on X, with no post in it yet.
	if err := s.store.data.UpdateBrief(b.ID, func(b *istore.Brief) error {
		b.Step = istore.StepSent
		b.Threads = []istore.Thread{{Network: istore.PaidX}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	threaded, err := s.review.Preview(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(threaded.Threads) != 1 {
		t.Fatalf("the preview of a brief that went out shows %d threads, not its one", len(threaded.Threads))
	}
	sent = append(sent, threaded)
	// The calendar beside the date lists every brief.
	days, err := s.Days()
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 {
		t.Fatalf("Days listed %d briefs, not the one there is", len(days))
	}
	sent = append(sent, days)
	// How good a brief is that went out with no story in it.
	sent = append(sent, quality.PageOf([]quality.Brief{quality.Of(&istore.Brief{ID: "bare", Step: istore.StepSent}, nil)}, nil, 1))
	// What adding said, of one source and of a paste of several.
	one, err := s.AddSources("https://x.com/one", false)
	if err != nil {
		t.Fatal(err)
	}
	several, err := s.AddSources("https://x.com/one https://x.com/home", false)
	if err != nil {
		t.Fatal(err)
	}
	sent = append(sent, one, several)

	seen, null := map[string]bool{}, map[string]bool{}
	for _, v := range sent {
		listsIn(reflect.ValueOf(v), seen, null)
	}
	for _, key := range slices.Sorted(func(yield func(string) bool) {
		for key := range filledWhereBuilt {
			if !yield(key) {
				return
			}
		}
	}) {
		switch {
		case !seen[key]:
			t.Errorf("%s was never built here, so nothing shows it is made", key)
		case null[key]:
			t.Errorf("%s is sent as null", key)
		}
	}
}

// listsIn walks v the way encoding/json writes it, and for every field of
// filledWhereBuilt it meets says it was seen, and whether it was nil.
func listsIn(v reflect.Value, seen, null map[string]bool) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if !v.IsNil() {
			listsIn(v.Elem(), seen, null)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			listsIn(v.Index(i), seen, null)
		}
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			listsIn(it.Value(), seen, null)
		}
	case reflect.Struct:
		fieldsIn(v, v.Type().String(), seen, null)
	}
}

// fieldsIn walks the fields of a struct, those of a struct it embeds as
// its own, the way encoding/json and the channel test name them.
func fieldsIn(v reflect.Value, owner string, seen, null map[string]bool) {
	for i := range v.NumField() {
		f := v.Type().Field(i)
		tag := f.Tag.Get("json")
		if !f.IsExported() || tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		field := v.Field(i)
		if f.Anonymous && name == "" {
			inner := field
			for inner.Kind() == reflect.Pointer && !inner.IsNil() {
				inner = inner.Elem()
			}
			if inner.Kind() == reflect.Struct {
				fieldsIn(inner, owner, seen, null)
				continue
			}
		}
		if name == "" {
			name = f.Name
		}
		if key := owner + "." + name; filledWhereBuilt[key] {
			seen[key] = true
			if (field.Kind() == reflect.Slice || field.Kind() == reflect.Map || field.Kind() == reflect.Pointer) && field.IsNil() {
				null[key] = true
			}
		}
		listsIn(field, seen, null)
	}
}

// knowsNothing is a memory that expects nothing anywhere.
type knowsNothing struct{}

func (knowsNothing) Expect([]string, int, int) []core.Guess { return nil }
func (knowsNothing) Alike(string, int) []core.Guess         { return nil }
