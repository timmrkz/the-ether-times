package collect

import (
	"testing"
	"time"

	"ethertimes/internal/store"
)

// A source's room is how long the slowest source on another host
// usually takes, the median of its times kept, so one slow read does not
// widen it and a time it was skipped is no time, less what the other
// sources on its own host usually take, since their calls are paced
// together.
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
	round[2].Health = took(9 * time.Second)
	if r := rooms(round); r[2] != 0 {
		t.Errorf("beside 9 s on its host, the room is %s", r[2])
	}
	if r := rooms(round[4:]); r[5] != 0 {
		t.Errorf("with no time kept, the room is %s", r[5])
	}
}
