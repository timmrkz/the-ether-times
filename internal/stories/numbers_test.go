package stories

import (
	"context"
	"strings"
	"testing"
	"time"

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
		finding("year", "protocol-volume/pancake", "Weekly volume on PancakeSwap at its lowest in a year", 2.56, "protocol"),
		finding("leader", "credentials//0x02", "0x02 passes 0x01 to lead ETH staked", 2, "protocol"),
		finding("newcomer", "projects/layer2/X Layer", "X Layer enters the top 10 of value secured by layer 2s", 1.5, "layer2"),
		finding("drift", "project-activity/mantle", "Weekly operations on Mantle up 6 % in a week", 0.11, "layer2"),
		// Two findings of one place are one story: the one that stands
		// out most scores it, the newest names its section.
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
		"Weekly volume on PancakeSwap at its lowest in a year":   {"protocol", 4},
		"0x02 passes 0x01 to lead ETH staked":                    {"protocol", 4},
		"X Layer enters the top 10 of value secured by layer 2s": {"layer2", 3},
		"Weekly operations on Mantle up 6 % in a week":           {"layer2", 1},
		"Weekly fees paid by users of Base up 117 % in a week":   {"layer2", 3},
		"Stablecoins on Arbitrum One down 2 % in a week":         {"defi", 1},
		"Fork date set": {"governance", 5},
	}
	if len(b.Stories) != len(want) {
		t.Fatalf("%d stories, want %d", len(b.Stories), len(want))
	}
	for _, s := range b.Stories {
		w, ok := want[s.Headline]
		if !ok || s.Section != w.section || s.Score != w.score || s.Judged == "" {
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

// at is it at the time t.
func at(it store.Item, t time.Time) store.Item {
	it.At = t
	return it
}
