package stories

import (
	"slices"
	"sync"
	"testing"

	"ethertimes/internal/store"
)

// aHackAndANews is a brief's best news and, under it, a hack that names
// no chain, so it is not put forward yet.
func aHackAndANews() ([]*store.Story, map[string]store.Item) {
	return []*store.Story{
		{ID: "news", Items: []string{"n"}, Score: 5},
		{ID: "hack", Items: []string{"a", "b"}, Score: 4},
	}, map[string]store.Item{
		"n": {ID: "n", Title: "Vitalik proposes one policy for all accounts"},
		"a": {ID: "a", Title: "Exploit drains Black Check", Text: "The contract and its pool."},
		"b": {ID: "b", Text: "Black Check paused."},
	}
}

// first is the ID of the best of ss, by h.
func first(h *Hacks, ss []*store.Story, items map[string]store.Item) string {
	return slices.SortedStableFunc(slices.Values(ss), h.Better(&store.Brief{}, items))[0].ID
}

// Today remembers from one drawing to the next which stories are hacks
// put forward. A story whose words changed since is read again, so a
// hack whose chain only comes to light now stands first at once, and one
// that is none any more goes back down.
func TestARememberedHackIsReadAgainWhenItsWordsChange(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		change func(hack *store.Story, items map[string]store.Item)
	}{
		{"its first item names a chain", func(_ *store.Story, items map[string]store.Item) {
			items["a"] = store.Item{ID: "a", Title: "Exploit drains Black Check", Text: "The contract and its pool on Base."}
		}},
		{"its second item names a chain", func(_ *store.Story, items map[string]store.Item) {
			items["b"] = store.Item{ID: "b", Text: "Black Check lives on Base."}
		}},
		{"it gains an item that names a chain", func(hack *store.Story, items map[string]store.Item) {
			items["c"] = store.Item{ID: "c", Title: "Black Check on Base"}
			hack.Items = append(hack.Items, "c")
		}},
		{"research finds a fact that names a chain", func(hack *store.Story, _ map[string]store.Item) {
			hack.Research = &store.Research{Facts: []store.Fact{{ID: 1, Quote: "Black Check lives on Base.", Page: "https://a.example"}}}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ss, items := aHackAndANews()
			hack, was := ss[1], *ss[1]
			a, b := items["a"], items["b"]
			var h Hacks
			if got := first(&h, ss, items); got != "news" {
				t.Fatalf("%s stands first before anything names a chain", got)
			}
			c.change(hack, items)
			if got := first(&h, ss, items); got != "hack" {
				t.Errorf("%s stands first once something names the hack's chain", got)
			}
			*hack, items["a"], items["b"] = was, a, b
			if got := first(&h, ss, items); got != "news" {
				t.Errorf("%s stands first once nothing names a chain any more", got)
			}
		})
	}
}

// The words of a hack are read once: the next drawing of Today takes
// what was remembered, which here is made to say the opposite so it
// shows.
func TestAHackIsReadOnce(t *testing.T) {
	t.Parallel()
	ss, items := aHackAndANews()
	var h Hacks
	if got := first(&h, ss, items); got != "news" || len(h.seen) != 1 {
		t.Fatalf("%s stands first and %d stories are remembered, want the news and the hack alone", got, len(h.seen))
	}
	seen := h.seen["hack"]
	seen.forward = true
	h.seen["hack"] = seen
	if got := first(&h, ss, items); got != "hack" {
		t.Error("the words of the hack were read again")
	}
}

// What an item is counts as its words do: a listed hack is told by its
// kind and its title, and a change to code is no hack. Undo after
// Research sets what research found aside, and Redo brings it back, so a
// hack whose chain only research named goes down and up with them.
func TestARememberedHackFollowsWhatItsItemsAreAndUndo(t *testing.T) {
	t.Parallel()
	const listed = "Black Check hacked: $404,500 lost on Base"
	hack := store.Item{ID: "a", Title: "Exploit drains Black Check", Text: "The contract and its pool on Base."}
	code, other, title, kind := hack, hack, hack, hack
	code.Code = true
	other.Title = "An exploit course opens its doors"
	other.Text = "Lessons on Base."
	title.Kind, title.Title, title.Text = "event", listed, ""
	kind.Kind, kind.Title, kind.Text = "post", listed, ""
	chainless := title
	chainless.Title = "Black Check hacked: $404,500 lost"
	for _, c := range []struct {
		name     string
		up, down store.Item
	}{
		{"code", hack, code},
		{"the title and the text", hack, other},
		{"the title of a listed hack", title, chainless},
		{"the kind", title, kind},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ss, items := aHackAndANews()
			var h Hacks
			for _, step := range []struct {
				it   store.Item
				want string
			}{{c.up, "hack"}, {c.down, "news"}, {c.up, "hack"}} {
				items["a"] = step.it
				if got := first(&h, ss, items); got != step.want {
					t.Fatalf("%s stands first with %+v, want the %s", got, step.it, step.want)
				}
			}
		})
	}
	t.Run("research set aside", func(t *testing.T) {
		t.Parallel()
		ss, items := aHackAndANews()
		found := &store.Research{Facts: []store.Fact{{ID: 1, Quote: "Black Check lives on Base.", Page: "https://a.example"}}}
		ss[1].Research = found
		var h Hacks
		for _, step := range []struct {
			aside bool
			want  string
		}{{false, "hack"}, {true, "news"}, {false, "hack"}} {
			found.Aside = step.aside
			if got := first(&h, ss, items); got != step.want {
				t.Fatalf("%s stands first with the research aside %v, want the %s", got, step.aside, step.want)
			}
		}
	})
}

// Today is drawn from several goroutines at once, by a key and by each
// story judged.
func TestHacksAreRememberedFromSeveralAtOnce(t *testing.T) {
	t.Parallel()
	ss, items := aHackAndANews()
	items["b"] = store.Item{ID: "b", Text: "Black Check lives on Base."}
	var h Hacks
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				if got := first(&h, ss, items); got != "hack" {
					t.Errorf("%s stands first, want the hack", got)
				}
			}
		})
	}
	wg.Wait()
}
