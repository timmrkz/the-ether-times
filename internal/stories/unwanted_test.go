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

// The user's note comes before what research found: a bridge it calls wrong
// is not given to the drafts, and the story keeps it. A note that says no to
// nothing asks the model nothing, and what the model gives as the note's
// words has to be in the note and refuse something.
func TestTheNoteTakesABridgeOutOfTheDrafts(t *testing.T) {
	t.Parallel()
	const note = "The link between the customers and AI is wrong. Leave it out."
	burn, move := store.Bridge{Words: "Eigen Labs turns to AI and ends inflation.", Page: "https://a.example/1"}, store.Bridge{Words: "Eigen Labs closes EigenDA, so six customers move.", Page: "https://a.example/2"}
	for name, c := range map[string]struct {
		note, answer string
		asks         int
		want         []store.Bridge
	}{
		"a bridge called wrong":          {note, `{"order":"leave it out","out":[2]}`, 1, []store.Bridge{burn}},
		"both":                           {note, `{"order":"is wrong","out":[1,2]}`, 1, nil},
		"none":                           {note, `{"order":"","out":[1,2]}`, 1, []store.Bridge{burn, move}},
		"words the note does not have":   {note, `{"order":"remove the customers","out":[2]}`, 1, []store.Bridge{burn, move}},
		"words that refuse nothing":      {note, `{"order":"the customers","out":[2]}`, 1, []store.Bridge{burn, move}},
		"a place there is none at":       {note, `{"order":"leave it out","out":[-1,0,9]}`, 1, []store.Bridge{burn, move}},
		"an answer that does not fit":    {note, `leave it out`, tries, []store.Bridge{burn, move}},
		"a note that says no to nothing": {"Shorter please, and say what EigenDA is.", "", 0, []store.Bridge{burn, move}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			asks := 0
			e := &Editor{Model: func(_ context.Context, a Ask) (string, error) {
				asks++
				if !strings.Contains(a.User, c.note) || !strings.Contains(a.User, "\n2. "+move.Words+"\n") {
					t.Errorf("the ask holds not the note and each bridge:\n%s", a.User)
				}
				return c.answer, nil
			}}
			s := store.Story{Research: &store.Research{Bridges: []store.Bridge{burn, move}}}
			var r Result
			got, err := e.wanted(t.Context(), s, c.note, false, &r)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Research.Bridges, c.want) || r.Unwanted != 2-len(c.want) || asks != c.asks {
				t.Errorf("the drafts get %+v, %d kept out after %d asks, want %+v after %d", got.Research.Bridges, r.Unwanted, asks, c.want, c.asks)
			}
			if len(s.Research.Bridges) != 2 {
				t.Error("the story lost a bridge")
			}
		})
	}

	broken := errors.New("the model is gone")
	e := &Editor{Model: func(context.Context, Ask) (string, error) { return "", broken }}
	if _, err := e.wanted(t.Context(), store.Story{Research: &store.Research{Bridges: []store.Bridge{burn}}}, note, false, &Result{}); !errors.Is(err, broken) {
		t.Errorf("a model that fails gives %v, want its error", err)
	}
}

// Write asks it before the drafts, and they are asked for none of what the
// note refuses.
func TestWriteDraftsWithoutTheBridgeTheNoteRefuses(t *testing.T) {
	t.Parallel()
	const bridge = "Eigen Labs closes EigenDA, so six customers move."
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id, story := withItems(t, st, now, item("a", "https://a.example/1", "EigenDA closes", "")), "s1"
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories = append(b.Stories, store.Story{ID: story, Items: []string{"a"}, Research: &store.Research{Facts: []store.Fact{{ID: 1, Quote: "It closes.", Page: "https://a.example/1"}}, Bridges: []store.Bridge{{Words: bridge, Page: "https://a.example/1"}}}})
		b.Order = append(b.Order, story)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var drafting string
	e := &Editor{Store: st, Model: func(_ context.Context, a Ask) (string, error) {
		if a.System == unwantedSystem {
			return `{"order":"not true","out":[1]}`, nil
		}
		drafting = a.User
		return "", errors.New("enough")
	}}
	if _, _, _, err := e.Redraft(t.Context(), id, story, "That is not true."); err == nil || drafting == "" {
		t.Fatalf("asked for no draft, %v", err)
	}
	if strings.Contains(drafting, bridge) || !strings.Contains(drafting, plainRule) {
		t.Errorf("the drafts are asked for the bridge the note refuses:\n%s", drafting)
	}
}

// Whatever the model answers, only bridges there are go, and only for words
// the note has.
func FuzzUnwanted(f *testing.F) {
	f.Add(`{"order":"leave it out","out":[2]}`, "Leave it out.")
	f.Add(`{"order":"","out":[-1,99]}`, "")
	f.Add("null", "no")
	f.Fuzz(func(t *testing.T, answer, note string) {
		out, err := parseUnwanted(answer, note)
		if (err != nil || len(Words(note)) == 0) && len(out) > 0 {
			t.Fatalf("%q takes away %v for the note %q, %v", answer, out, note, err)
		}
	})
}
