package stories

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// finding is a dashboard's number about place, standing out by stands,
// in section.
func finding(id, place, title string, stands float64, section string) store.Item {
	return store.Item{ID: id, Kind: "finding", Place: place, URL: "https://defillama.com/protocol/" + id, Title: title,
		Text: title + ".", At: day, Stands: stands, Section: section}
}

// A data story is scored by how strongly its numbers stand out, never
// asked of the model, as Tim chose on 16 December 2026, so Collect
// spends no second of the model on it. News is judged as before.
func TestADataStoryIsScoredByItsNumbersNotByTheModel(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 16, 21, 0, 0, 0, time.UTC)
	st := openStore(t, now)
	id := withItems(t, st, now,
		finding("year", "protocol-volume/pancake", "Weekly volume on PancakeSwap at its highest in a year", 2.56, "protocol"),
		finding("leader", "credentials//0x02", "0x02 passes 0x01 to lead ETH staked", 2, "protocol"),
		finding("newcomer", "projects/layer2/X Layer", "X Layer enters the top 10 of value secured by layer 2s", 1.5, "layer2"),
		finding("drift", "project-activity/mantle", "Weekly operations on Mantle up 6 % in a week", 0.11, "layer2"),
		// Two findings of one place are one story: the one that stands
		// out most scores it, the newest names its section and heads
		// it, see followFinding.
		finding("base-old", "fees/base", "Weekly fees paid by users of Base up 117 % in a week", 1.82, "defi"),
		at(finding("base", "fees/base", "Weekly fees paid by users of Base up 20 % in a week", 0.4, "layer2"), day.Add(time.Hour)),
		// A finding of an older build stands at nothing and names no
		// section.
		finding("old", "stables_mcap/arbitrum", "Stablecoins on Arbitrum One down 2 % in a week", 0, ""),
		item("news", "https://blog.example/fork", "Fork date set", ""))
	m := &model{judge: func(user string) string {
		if strings.Contains(user, "finding") || strings.Contains(user, "dashboard") {
			t.Errorf("the model was asked of a number:\n%s", user)
		}
		return judgement("governance", 5)
	}}
	e := &Editor{Store: st, Model: m.ask}
	// One left out as another chain's while a post headed it is a
	// dashboard's number now, and those are Ethereum's.
	if _, err := e.group(context.Background(), id, &Result{}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		for i := range b.Stories {
			if b.Stories[i].Items[0] == "drift" {
				b.Stories[i].Elsewhere, b.Stories[i].Unlisted = true, true
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Judged != 1 || r.Numbered != 6 || m.asked["judge"] != 1 {
		t.Errorf("judged %d, scored by their numbers %d, the model asked %d times, want 1, 6 and 1", r.Judged, r.Numbered, m.asked["judge"])
	}
	b, _ := st.Brief(id)
	want := map[string]struct {
		section string
		score   int
	}{
		"Weekly volume on PancakeSwap at its highest in a year":  {"protocol", 4},
		"0x02 passes 0x01 to lead ETH staked":                    {"protocol", 4},
		"X Layer enters the top 10 of value secured by layer 2s": {"layer2", 3},
		"Weekly operations on Mantle up 6 % in a week":           {"layer2", 1},
		"Weekly fees paid by users of Base up 20 % in a week":    {"layer2", 3},
		"Stablecoins on Arbitrum One down 2 % in a week":         {"defi", 1},
		"Fork date set": {"governance", 5},
	}
	if len(b.Stories) != len(want) {
		t.Fatalf("%d stories, want %d", len(b.Stories), len(want))
	}
	for _, s := range b.Stories {
		w, ok := want[s.Headline]
		if !ok || s.Section != w.section || s.Score != w.score || s.Judged == "" || s.Elsewhere || s.Unlisted {
			t.Errorf("%q: section %q, score %d, judged %q, want %q and %d, judged", s.Headline, s.Section, s.Score, s.Judged, w.section, w.score)
		}
	}

	// Scored, a story of numbers is not scored again, nor judged.
	again, err := e.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if again.Numbered != 0 || m.asked["judge"] != 1 {
		t.Errorf("a second run scored %d and asked the model %d times, want none and still 1", again.Numbered, m.asked["judge"])
	}
}

// A new number of a place a brief held lately is no news: it is scored
// the least, so it waits at the foot and is never queued by itself, as
// Tim asked on 19 December 2026 when Aligned came back the day after it
// ran. A brief that did not go out counts as one that did, since what
// was in the brief on its day is what matters, and a place in a brief
// further back than store.PlaceRests briefs is news again.
func TestANumberOfAPlaceABriefRanIsScoredTheLeast(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	brief := func(it store.Item, out bool) {
		t.Helper()
		b, err := st.OpenBrief(now)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
			*b = sentBrief(b.ID, it)
			b.Window.To = now
			if !out {
				b.Link = ""
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		now = now.Add(24 * time.Hour)
	}
	brief(finding("long-ago", "fees/zora", "Weekly fees on Zora up 300 % in a week", 3, "layer2"), true)
	for range store.PlaceRests - 2 {
		brief(item("filler", "https://blog.example/"+now.Format("0102"), "Something else", ""), true)
	}
	brief(finding("aligned", "provers-week//Aligned", "Aligned proves 437 % more blocks in a week", 2.5, "protocol"), true)
	brief(finding("bob", "fees/bob", "Weekly fees on BOB down 83 % in a week", 2.5, "layer2"), false)
	id := withItems(t, st, now,
		finding("aligned-2", "provers-week//Aligned", "Aligned proves 40 % more blocks in a week", 2.5, "protocol"),
		finding("bob-2", "fees/bob", "Weekly fees on BOB down 80 % in a week", 2.5, "layer2"),
		finding("zora-2", "fees/zora", "Weekly fees on Zora up 200 % in a week", 2.5, "layer2"))
	e := &Editor{Store: st, Model: (&model{}).ask}
	if _, err := e.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	// BOB was in the brief left behind, so its new number is no news.
	b, _ := st.Brief(id)
	want := map[string]int{"aligned-2": 1, "bob-2": 1, "zora-2": 4}
	if len(b.Stories) != len(want) {
		t.Fatalf("%d stories, want %d", len(b.Stories), len(want))
	}
	for _, s := range b.Stories {
		for item, score := range want {
			if slices.Contains(s.Items, item) && s.Score != score {
				t.Errorf("the story of %s scored %d, want %d", item, s.Score, score)
			}
		}
	}
}

// at is it at the time t.
func at(it store.Item, t time.Time) store.Item {
	it.At = t
	return it
}
