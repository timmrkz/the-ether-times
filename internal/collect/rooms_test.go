package collect

import (
	"context"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A source's room is how long the slowest source on another host
// usually takes, the lower median of its times kept, so one slow read
// does not widen it and a time it was skipped is no time, less what the
// other sources on its own host usually take, since their calls are
// paced together. A source with fewer than three times kept counts for
// nothing yet, so a long first read does not widen the rest.
func TestTheRoomIsTheSlowestSourceElsewhere(t *testing.T) {
	took := func(ds ...time.Duration) []store.Collection {
		var out []store.Collection
		for _, d := range ds {
			out = append(out, store.Collection{Took: d})
		}
		return out
	}
	round := []store.Source{
		{ID: 1, Address: "https://www.coinbase.com", Health: took(5*time.Second, 6*time.Second, 171*time.Second)},
		{ID: 2, Address: "https://www.kraken.com", Health: took(time.Second, time.Second, 2*time.Second)},
		{ID: 3, Address: "https://www.kraken.com/prices", Health: took(2*time.Second, 3*time.Second, 4*time.Second)},
		{ID: 4, Address: "https://ethresear.ch", Health: append(took(time.Second), store.Collection{Skipped: "no key", Took: time.Hour}, store.Collection{Skipped: "no key", Took: time.Hour})},
		{ID: 5, Address: "https://blog.ethereum.org"},
	}
	got := rooms(round)
	want := map[int64]time.Duration{1: 3 * time.Second, 2: 3 * time.Second, 3: 5 * time.Second, 4: 6 * time.Second, 5: 6 * time.Second}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("source %d's room is %s, want %s", id, got[id], w)
		}
	}
	// A host busier than the slowest source elsewhere leaves no room.
	round[2].Health = took(9*time.Second, 9*time.Second, 9*time.Second)
	if r := rooms(round); r[2] != 0 {
		t.Errorf("beside 9 s on its host, the room is %s", r[2])
	}
	// One long first read, or two, widen nobody's room, and of four
	// times the lower middle one counts.
	round[2].Health = took(80 * time.Second)
	if r := rooms(round); r[1] != time.Second {
		t.Errorf("beside a first read of 80 s elsewhere, the room is %s", r[1])
	}
	round[2].Health = took(80*time.Second, 2*time.Second)
	if r := rooms(round); r[1] != time.Second {
		t.Errorf("beside two reads elsewhere, the room is %s", r[1])
	}
	round[2].Health = took(2*time.Second, 4*time.Second, 80*time.Second, 80*time.Second)
	if r := rooms(round); r[1] != 4*time.Second {
		t.Errorf("beside 2, 4, 80 and 80 s elsewhere, the room is %s", r[1])
	}
	if r := rooms(round[4:]); r[5] != 0 {
		t.Errorf("with no time kept, the room is %s", r[5])
	}
}

// What a source filled its room with is no reason for another to have
// more. On 20 and 21 December 2026 Coinbase, Kraken and Binance read
// their histories in each other's time, so every Collect took the 20 s
// the first long read had set, though what each had to read took a few
// seconds. Here three exchanges with a history that never ends start
// from such times, and a Collect comes down to what the slowest source
// has to take.
func TestSourcesThatFillGiveEachOtherNoTime(t *testing.T) {
	must := map[int64]time.Duration{1: 3 * time.Second, 2: time.Second, 3: 2 * time.Second, 4: 5 * time.Second}
	round := []store.Source{
		{ID: 1, Address: "https://www.coinbase.com"},
		{ID: 2, Address: "https://www.kraken.com"},
		{ID: 3, Address: "https://www.binance.com"},
		{ID: 4, Address: "https://blog.ethereum.org"},
	}
	for i := range round[:3] {
		for range 3 {
			round[i].Health = append(round[i].Health, store.Collection{Took: 20 * time.Second, Filled: 20*time.Second - must[round[i].ID]})
		}
	}
	for range 3 {
		round[3].Health = append(round[3].Health, store.Collection{Took: must[4]})
	}
	for n := range 5 {
		room := rooms(round)
		var longest time.Duration
		for i, s := range round {
			c := store.Collection{Took: must[s.ID]}
			if s.ID != 4 {
				c.Filled = max(0, room[s.ID]-must[s.ID])
				c.Took += c.Filled
			}
			longest = max(longest, c.Took)
			round[i].Collected(c)
		}
		if longest != must[4] {
			t.Fatalf("Collect %d took %s, want %s, what the slowest source has to take", n+1, longest, must[4])
		}
	}
}

// Every reader is handed its room, whatever its kind, and what it filled
// it with is kept in the source's health, where the next room is worked
// out from.
func TestWhatASourceFilledIsKept(t *testing.T) {
	st, c := open(t)
	ids := add(t, st, store.KindFeed, "https://slow.example/feed", "https://fills.example/feed")
	if err := st.Update(func(d *store.Data) error {
		for range 3 {
			d.Source(ids[0]).Collected(store.Collection{At: start, Took: 4 * time.Second})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	pieces := 0
	col := &Collector{Store: st, Parallel: 1, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		if req.Source.ID == ids[1] {
			c.move(time.Second)
			req.Room.Fill(func() {
				for req.Room.Take() {
					pieces++
					c.move(time.Second)
				}
			})
		}
		return sources.Result{}, nil
	})}}}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	h := source(st, ids[1]).Health
	if pieces != 3 || len(h) != 1 || h[0].Took != 4*time.Second || h[0].Filled != 3*time.Second {
		t.Errorf("%d pieces and health %+v: want 3 pieces of a second after the one it had to take", pieces, h)
	}
	if h := source(st, ids[0]).Health; h[len(h)-1].Filled != 0 {
		t.Errorf("a source that filled nothing says %+v", h[len(h)-1])
	}
}
