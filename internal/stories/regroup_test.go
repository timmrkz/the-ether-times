package stories

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// near70 puts every text close enough to every other to be in doubt and never
// surely the same news, each on an axis of its own beside a shared one.
func near70() Embed {
	axis := map[string]int{}
	return func(_ context.Context, texts []string) ([][]float32, error) {
		out := make([][]float32, len(texts))
		for i, t := range texts {
			if _, there := axis[t]; !there {
				axis[t] = 1 + len(axis)
			}
			out[i] = make([]float32, 400)
			out[i][0], out[i][axis[t]] = 0.8367, 0.5477
		}
		return out, nil
	}
}

// byEvent settles two posts as one event when their IDs start with one letter.
func byEvent(_ context.Context, _ string, pairs []Pair) (map[[2]string]bool, error) {
	out := map[[2]string]bool{}
	for _, p := range pairs {
		out[p.Key()] = p.A.ID[0] == p.B.ID[0]
	}
	return out, nil
}

// wrongDay is a brief with one story of posts on two events, as an earlier Collect
// made it, told by the first, and a new post on the second event.
func wrongDay(t *testing.T, st *store.Store, change func(s *store.Story, items []store.Item)) string {
	t.Helper()
	its := []store.Item{
		post("audit1", "Auditors sign off the vault of a lending market", day),
		post("audit2", "A lending market has its vault checked by three firms", day.Add(time.Minute)),
		post("pause1", "Exchanges pause deposits for the upgrade on 7 January", day.Add(2*time.Minute)),
		post("pause2", "Withdrawals stop for some hours as the network upgrades", day.Add(3*time.Minute)),
	}
	id := withItems(t, st, day, its...)
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		s := store.Story{ID: "wrong", Headline: Headline(its[0])}
		for _, it := range its {
			s.Items = append(s.Items, it.ID)
		}
		if change != nil {
			change(&s, b.Items)
		}
		b.Stories = append(b.Stories, s)
		b.Items = append(b.Items, post("pause3", "Another exchange halts transfers over the upgrade", day.Add(time.Hour)))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

// regrouped runs grouping over the brief id and gives each story as its items.
func regrouped(t *testing.T, e *Editor, id string) (Result, map[string]string) {
	t.Helper()
	res, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, s := range b.Stories {
		out[s.ID] = strings.Join(s.Items, " ")
	}
	return res, out
}

// A story grouped wrongly comes apart at the next Collect, and the news it had
// swallowed is a story again. It keeps its ID, its state and the event it is told
// by, so one the user rejected for its headline stays rejected with that event
// alone.
func TestAStoryGroupedWronglyComesApart(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change      func(s *store.Story, items []store.Item)
		stays, goes string
	}{
		"untouched": {nil, "audit1 audit2", "pause1 pause2 pause3"},
		"rejected for its headline": {func(s *store.Story, _ []store.Item) { s.State = store.StateReject },
			"audit1 audit2", "pause1 pause2 pause3"},
		"told by its third post": {func(s *store.Story, items []store.Item) { s.Headline = Headline(items[2]) },
			"pause1 pause2 pause3", "audit1 audit2"},
		"queued": {func(s *store.Story, _ []store.Item) { s.State = store.StateQueued },
			"audit1 audit2", "pause1 pause2 pause3"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := openStore(t, day)
			id := wrongDay(t, st, c.change)
			res, got := regrouped(t, &Editor{Store: st, Embed: near70(), Same: byEvent}, id)
			if len(got) != 2 || sorted(got["wrong"]) != c.stays {
				t.Fatalf("stories %v, want %q left in the wrong one", got, c.stays)
			}
			for id, items := range got {
				if id == "wrong" {
					continue
				}
				if sorted(items) != c.goes {
					t.Errorf("the other story holds %q, want %q", items, c.goes)
				}
			}
			for _, m := range res.Moved {
				if m.From != "wrong" || !strings.Contains(got[m.To], m.Item) || strings.Contains(c.stays, m.Item) {
					t.Errorf("%+v moved, want only %q out of the wrong story", m, c.goes)
				}
			}
			b, _ := st.Brief(id)
			for _, s := range b.Stories {
				if first, _, _ := strings.Cut(sorted(strings.Join(s.Items, " ")), " "); !slices.ContainsFunc(b.Items, func(it store.Item) bool {
					return it.ID[0] == first[0] && Headline(it) == s.Headline
				}) {
					t.Errorf("story %s is headed %q, which none of its posts says", s.ID, s.Headline)
				}
			}

			// The next Collect finds everything in its place.
			writeItems(t, st, id, post("other", "Something else entirely", day.Add(2*time.Hour)))
			if res, _ := regrouped(t, &Editor{Store: st, Embed: near70(), Same: byEvent}, id); len(res.Moved) > 0 {
				t.Errorf("%+v moved again", res.Moved)
			}
		})
	}
}

func sorted(ids string) string {
	fields := strings.Fields(ids)
	slices.Sort(fields)
	return strings.Join(fields, " ")
}

// A story the user put together, split or worked on, or that research or Write
// did, keeps every post it has.
func TestAStorySomebodyWorkedOnStaysWhole(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(s *store.Story, items []store.Item){
		"merged":            func(s *store.Story, _ []store.Item) { s.Merged = []string{"another"} },
		"split":             func(s *store.Story, _ []store.Item) { s.Apart = []string{"another"} },
		"noted":             func(s *store.Story, _ []store.Item) { s.Note = "Why now?" },
		"taken in":          func(s *store.Story, _ []store.Item) { s.State = store.StateBrief },
		"done":              func(s *store.Story, _ []store.Item) { s.State = store.StateAccept },
		"done and queued":   func(s *store.Story, _ []store.Item) { s.State, s.Done = store.StateQueued, true },
		"typed":             func(s *store.Story, _ []store.Item) { s.HandEdit = &store.Draft{Headline: "Mine"} },
		"typed on a card":   func(s *store.Story, _ []store.Item) { s.Edits = []store.Edit{{}} },
		"a merge's posts":   func(s *store.Story, _ []store.Item) { s.Came = []string{"pause1"} },
		"a headline chosen": func(s *store.Story, _ []store.Item) { s.Main = "pause1" },
		"drafted":           func(s *store.Story, _ []store.Item) { s.Drafts = []store.Draft{{Headline: "One"}} },
		"researched":        func(s *store.Story, _ []store.Item) { s.Research = &store.Research{} },
		"in research":       func(s *store.Story, _ []store.Item) { s.Began = 1 },
		"parted by the judge": func(s *store.Story, _ []store.Item) {
			s.Parted = []string{"another"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := openStore(t, day)
			id := wrongDay(t, st, change)
			res, got := regrouped(t, &Editor{Store: st, Embed: near70(), Same: byEvent}, id)
			for _, post := range []string{"audit1", "audit2", "pause1", "pause2"} {
				if !strings.Contains(got["wrong"], post) {
					t.Errorf("the story holds %q, without %s", got["wrong"], post)
				}
			}
			if len(res.Moved) > 0 {
				t.Errorf("%+v moved", res.Moved)
			}
		})
	}
}

// Without the meaning of its posts, or with the pairs in doubt unsettled, nothing
// says that a story is wrong, so none comes apart.
func TestNothingComesApartUnmeasured(t *testing.T) {
	t.Parallel()
	failed := errors.New("the model did not start")
	for name, e := range map[string]*Editor{
		"no meaning": {Same: byEvent, Embed: func(context.Context, []string) ([][]float32, error) { return nil, failed }},
		"not settled": {Embed: near70(), Same: func(context.Context, string, []Pair) (map[[2]string]bool, error) {
			return nil, failed
		}},
		"nobody to settle": {Embed: near70()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e.Store = openStore(t, day)
			id := wrongDay(t, e.Store, nil)
			res, got := regrouped(t, e, id)
			if len(res.Moved) > 0 || !strings.HasPrefix(got["wrong"], "audit1 audit2 pause1 pause2") {
				t.Errorf("stories %v, moved %+v, want the story as it was", got, res.Moved)
			}
		})
	}
}

// What only the log says of a story keeps it whole too: an act taken back, whose
// Redo needs its posts, or a link put right, which lies on the item.
func TestAStoryTheLogSaysWasWorkedOnStaysWhole(t *testing.T) {
	t.Parallel()
	for act, whole := range map[string]bool{store.ActSplit: true, store.ActFixLink: true, store.ActConnect: true, store.ActNote: true, store.ActReject: false, store.ActAutoQueue: false} {
		t.Run(act, func(t *testing.T) {
			t.Parallel()
			st := openStore(t, day)
			id := wrongDay(t, st, nil)
			if _, err := st.Decisions().Append(store.Decision{Act: act, Brief: id, Story: "wrong"}); err != nil {
				t.Fatal(err)
			}
			res, _ := regrouped(t, &Editor{Store: st, Embed: near70(), Same: byEvent}, id)
			if got := len(res.Moved) == 0; got != whole {
				t.Errorf("%+v moved, want the story whole %t", res.Moved, whole)
			}
		})
	}
}

// A story the user rejected with a post they bookmarked in it keeps both the post
// that headed it, which they turned down, and the one they marked.
func TestARejectedStoryKeepsItsHeadlineBesideABookmark(t *testing.T) {
	t.Parallel()
	st := openStore(t, day)
	id := wrongDay(t, st, func(s *store.Story, items []store.Item) {
		s.State, items[3].ByBookmark = store.StateReject, true
	})
	_, got := regrouped(t, &Editor{Store: st, Embed: near70(), Same: byEvent}, id)
	if !strings.Contains(got["wrong"], "audit1") || !strings.Contains(got["wrong"], "pause2") {
		t.Errorf("the rejected story holds %q, want its headline's post and the bookmarked one", got["wrong"])
	}
}

// Past news and a story with a post nothing measured are never opened, nor is one
// that was not when its pairs were settled.
func TestWhatIsNotOpened(t *testing.T) {
	t.Parallel()
	points := map[string][]float32{"a": {1}, "b": {1}}
	brief := func(began time.Time) *store.Brief {
		b := &store.Brief{Window: store.Window{From: day.Add(-24 * time.Hour), To: day}, Items: []store.Item{post("a", "One", began), post("b", "Two", began)}}
		b.Stories = []store.Story{{ID: "s", Headline: "One", Items: []string{"a", "b"}}}
		return b
	}
	b := brief(day.Add(-time.Hour))
	if open := opened(b, points, nil); !slices.Equal(open["s"], []string{"a"}) {
		t.Fatalf("opened %v, want the story by the post that heads it", open)
	}
	if open := opened(brief(day.AddDate(0, 0, -30)), points, nil); len(open) > 0 {
		t.Errorf("past news opened: %v", open)
	}
	if open := opened(b, map[string][]float32{"a": {1}}, nil); len(open) > 0 {
		t.Errorf("opened with a post unmeasured: %v", open)
	}
	if open := stillOpen(b, points, nil); len(open) > 0 {
		t.Errorf("opened though its pairs were not settled: %v", open)
	}
}

// Two stories the user acted on are never joined, and the posts of the one stay
// with it, however closely the other ties to them.
func TestAStoryGroupedAgainKeepsItsPostsBesideAnotherActedOn(t *testing.T) {
	t.Parallel()
	b := &store.Brief{Items: []store.Item{post("audit1", "One", day), post("audit2", "Two", day.Add(time.Minute)), post("audit3", "Three", day.Add(2*time.Minute))}}
	b.Stories = []store.Story{
		{ID: "noted", Items: []string{"audit1"}, Headline: "One", Note: "Mine"},
		{ID: "rejected", Items: []string{"audit2", "audit3"}, Headline: "Two", State: store.StateReject},
	}
	near := func(int, int) float32 { return 0.95 }
	g := planAgain(b, nil, near, opened(b, map[string][]float32{"audit2": {1}, "audit3": {1}}, nil))
	takeOut(b, g.Moved)
	Apply(b, g.Joinings)
	for _, j := range g.Joins {
		Join(b, j.Into, j.Story, nil)
	}
	seen := map[string]int{}
	for _, s := range b.Stories {
		for _, id := range s.Items {
			seen[id]++
		}
	}
	if len(b.Stories) != 2 || len(seen) != 3 || seen["audit1"]+seen["audit2"]+seen["audit3"] != 3 || b.Stories[1].Items[0] != "audit2" {
		t.Errorf("stories %+v, want both, each post once", b.Stories)
	}
}

// A story that joins another takes its posts along: none of them left it for a
// story of its own, and the log says so.
func TestAStoryThatJoinsAnotherTakesItsPostsAlong(t *testing.T) {
	t.Parallel()
	b, points := &store.Brief{}, map[string][]float32{}
	for i, id := range []string{"a", "b", "c", "d"} {
		b.Items = append(b.Items, post(id, "News "+id, day.Add(time.Duration(i)*time.Minute)))
		points[id] = []float32{1}
	}
	b.Stories = []store.Story{{ID: "one", Items: []string{"a", "b"}, Headline: "News a"}, {ID: "two", Items: []string{"c", "d"}, Headline: "News c"}}
	g := planAgain(b, nil, func(int, int) float32 { return 0.95 }, opened(b, points, nil))
	if len(g.Joins) != 1 || len(g.Joinings) > 0 || len(g.Moved) > 0 {
		t.Errorf("planned %+v, want one story joined to the other with nothing moved", g)
	}
}
