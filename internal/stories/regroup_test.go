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
		"in the brief for a bookmark": {func(s *store.Story, items []store.Item) { items[3].Bookmarked = true },
			"pause1 pause2 pause3", "audit1 audit2"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			st := openStore(t, day)
			id := wrongDay(t, st, c.change)
			res, got := regrouped(t, &Editor{Store: st, Embed: near70(), Same: byEvent}, id)
			if len(got) != 2 || sorted(got["wrong"]) != c.stays {
				t.Fatalf("stories %v, want %q left in the wrong one", got, c.stays)
			}
			delete(got, "wrong")
			for _, items := range got {
				if sorted(items) != c.goes {
					t.Errorf("the other story holds %q, want %q", items, c.goes)
				}
			}
			for _, m := range res.Moved {
				if m.From != "wrong" || strings.Contains(c.stays, m.Item) {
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
		"taken in":          func(s *store.Story, _ []store.Item) { s.State = store.StateAccept },
		"done":              func(s *store.Story, _ []store.Item) { s.Done = true },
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
