package stories

import (
	"context"
	"slices"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// Changes to code group only with each other, and a story of them
// alone is not judged until Tim takes it up, as he chose on 17 December
// 2026: across six briefs he took 1 of 152 of them. A post and a release
// that link the same pull request are one story, the news, and judged.
// Tim queues the story of code and the next run judges it.
func TestCodeChangesGroupApartAndWaitForTim(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	pr := "https://github.com/ethereum/go-ethereum/pull/1"
	at := func(i int) time.Time { return now.Add(time.Duration(i) * time.Minute) }
	id := withItems(t, st, now,
		store.Item{ID: "m1", Source: 1, URL: pr, Title: "core: add the new opcode", At: at(1), Kind: "merged", Code: true},
		store.Item{ID: "m2", Source: 1, URL: "https://github.com/ethereum/go-ethereum/pull/2", Title: "core: test the new opcode", Links: []string{pr}, At: at(2), Kind: "merged", Code: true},
		store.Item{ID: "i1", Source: 1, URL: "https://github.com/ethereum/go-ethereum/issues/3", Title: "The new opcode breaks the tracer", Links: []string{"https://github.com/ethereum/go-ethereum/pull/2"}, At: at(3), Kind: "issue", Code: true},
		store.Item{ID: "p1", Source: 2, URL: "https://x.example/p1", Title: "Geth ships the new opcode", Links: []string{pr}, At: at(4), Kind: "post"},
		store.Item{ID: "r1", Source: 1, URL: "https://github.com/ethereum/go-ethereum/releases/tag/v1.17.0", Title: "Geth v1.17.0", Links: []string{pr}, At: at(5), Kind: "release"})
	m := &model{judge: func(string) string { return judgement("protocol", 4) }}
	e := &Editor{Store: st, Model: m.ask}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := st.Brief(id)
	of := map[string][]string{}
	for _, s := range b.Stories {
		got := slices.Clone(s.Items)
		slices.Sort(got)
		of[got[0]] = got
	}
	if len(b.Stories) != 2 || !slices.Equal(of["i1"], []string{"i1", "m1", "m2"}) || !slices.Equal(of["p1"], []string{"p1", "r1"}) {
		t.Fatalf("stories %v, want the code changes in one and the post with the release in another", of)
	}
	if r.Judged != 1 || m.asked["judge"] != 1 {
		t.Errorf("judged %d, asked %d times, want the news alone judged", r.Judged, m.asked["judge"])
	}
	code := func(b store.Brief) store.Story {
		for _, s := range b.Stories {
			if slices.Contains(s.Items, "m1") {
				return s
			}
		}
		t.Fatal("no story holds m1")
		return store.Story{}
	}
	if s := code(b); s.Judged != "" || s.Score != 0 {
		t.Errorf("story of code judged %q with score %d, want it unjudged", s.Judged, s.Score)
	}

	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Stories {
			if slices.Contains(b.Stories[i].Items, "m1") {
				b.Stories[i].State = store.StateQueued
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	b, _ = st.Brief(id)
	if s := code(b); m.asked["judge"] != 2 || s.Score != 4 {
		t.Errorf("after Tim queued it: asked %d times, score %d, want it judged once more with score 4", m.asked["judge"], s.Score)
	}
}

// A story is of code only when every item of it is a change to code.
func TestCodeIsAStoryOfCodeChangesAlone(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{
		"m": {ID: "m", Kind: "merged", Code: true}, "i": {ID: "i", Kind: "issue", Code: true},
		"r": {ID: "r", Kind: "release"}, "p": {ID: "p", Kind: "post"},
	}
	var b store.Brief
	for _, it := range items {
		b.Items = append(b.Items, it)
	}
	for _, c := range []struct {
		items []string
		want  bool
	}{
		{[]string{"m", "i"}, true},
		{[]string{"m"}, true},
		{[]string{"m", "r"}, false},
		{[]string{"r"}, false},
		{[]string{"p", "i"}, false},
		{[]string{"gone"}, false},
		{[]string{"eip"}, false},
		{[]string{"m", "eip"}, false},
		{nil, false},
	} {
		if got := Code(store.Story{Items: c.items}, items); got != c.want {
			t.Errorf("Code of %v = %v, want %v", c.items, got, c.want)
		}
		if got := CodeIn(&b, store.Story{Items: c.items}); got != c.want {
			t.Errorf("CodeIn of %v = %v, want %v", c.items, got, c.want)
		}
	}
}

// A story grouped before code was kept apart, of a change to code and
// a post, takes the news tied to its post and no change to code tied to
// its own: it would chain the two again.
func TestAStoryOfCodeAndNewsTakesNoMoreCode(t *testing.T) {
	t.Parallel()
	m1 := item("m1", "https://github.com/o/r/pull/1", "Add the opcode", "")
	m1.Kind, m1.Code = "merged", true
	p1 := item("p1", "https://x.example/p1", "The opcode ships", "", "https://blog.example/opcode")
	m2 := item("m2", "https://github.com/o/r/pull/2", "Test the opcode", "", "https://github.com/o/r/pull/1")
	m2.Kind, m2.Code = "merged", true
	p2 := item("p2", "https://y.example/p2", "Why the opcode matters", "", "https://blog.example/opcode")
	br := &store.Brief{Items: []store.Item{m1, p1, m2, p2}, Stories: []store.Story{{ID: "s", Items: []string{"m1", "p1"}}}}
	planned(br, nil)
	got := map[string][]string{}
	for _, s := range br.Stories {
		got[s.ID] = s.Items
	}
	if len(br.Stories) != 2 || !slices.Equal(got["s"], []string{"m1", "p1", "p2"}) {
		t.Errorf("stories %v, want s with p2 and m2 a story of its own", got)
	}
}
