package collect

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// whole is a health of whole reads that took each of ds.
func whole(ds ...time.Duration) []store.Collection {
	var out []store.Collection
	for _, d := range ds {
		out = append(out, store.Collection{At: start.Add(-24 * time.Hour), Took: d})
	}
	return out
}

// silent is a site that answers nothing until nobody waits for it.
type silent struct{}

func (silent) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

// A site that hangs holds a Collect no longer than the others need: once
// they are read it is given up, says so, and the next Collect asks it for
// the same time again and waits for it, so nothing it published is lost.
// The user's Collects of 24 December 2026 waited 17 s more for one forum,
// twice.
func TestASiteThatHangsIsGivenUpAndAskedAgainNextTime(t *testing.T) {
	st, c := open(t)
	ids := add(t, st, store.KindFeed, "https://hangs.example/feed", "https://quick.example/feed")
	if err := st.Update(func(d *store.Data) error {
		d.Source(ids[0]).Health = whole(time.Second, time.Second, 900*time.Millisecond)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	hangs := true
	var since []time.Time
	r := reader(func(ctx context.Context, req sources.Request) (sources.Result, error) {
		if req.Source.ID != ids[0] {
			c.move(12 * time.Second)
			return sources.Result{Items: []store.Item{item("quick", start)}}, nil
		}
		since = append(since, req.Since)
		if hangs {
			<-ctx.Done()
			// A reader may keep what it had when it was cut short, and
			// say how far it came.
			_, err := sources.Fetch(ctx, &http.Client{Transport: silent{}}, sources.Call{Address: "https://hangs.example/feed"})
			return sources.Result{Cursor: "half", Items: []store.Item{item("half", start)}, By: "feed"}, err
		}
		return sources.Result{Cursor: "all", Items: []store.Item{item("half", start), item("rest", start.Add(-time.Hour))}}, nil
	})
	col := &Collector{Store: st, Parallel: 2, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: r}},
		Wait: func(ctx context.Context, d time.Duration) error { c.move(d); return ctx.Err() }}
	var last []Outcome
	res, err := col.Collect(context.Background(), func(p Progress) { last = append(last, p.Last) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Found != 1 || res.Failed != 1 || res.Stopped {
		t.Errorf("%+v: want what the quick source gave alone, and one source failed", res)
	}
	h := source(st, ids[0])
	if got := h.Health[len(h.Health)-1]; !got.Hung || got.Error != errHung.Error()+": hangs.example could not be reached in time: it took no connection" || h.Cursor != "" || !h.ReadTo.IsZero() {
		t.Errorf("the source given up says %+v, cursor %q, read to %v, want it hung and nothing kept of it", got, h.Cursor, h.ReadTo)
	}
	if !slices.ContainsFunc(last, func(o Outcome) bool { return o.Source == ids[0] && o.Hung && o.Tries == 1 && o.By == "feed" }) {
		t.Errorf("told %+v, want the source given up once and not asked again in this Collect", last)
	}
	hangs = false
	c.move(time.Hour)
	if res, err = col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(since) != 2 || since[1].After(since[0]) || res.Found != 2 {
		t.Errorf("asked from %v and found %d, want the same time asked again and both its items found", since, res.Found)
	}
}

// Only what hangs is given up, and only once nothing else is left to
// wait for.
func TestWhatIsWaitedFor(t *testing.T) {
	past := whole(time.Second, time.Second, time.Second)
	gaveUp := store.Collection{Error: errHung.Error(), Hung: true, Took: 9 * time.Second}
	hung := append(slices.Clone(past), gaveUp)
	failed := slices.Repeat([]store.Collection{{Error: "no connection", Took: 30 * time.Second}}, store.KeptCollections)
	for name, c := range map[string]struct {
		health []store.Collection
		kind   Kind
		took   time.Duration
		// waits says another source is not done yet, and beside another
		// is being read, which hangs only after 20 s.
		waits, beside bool
		// again says it was busy and is asked again in this Collect.
		again bool
		want  bool
	}{
		"longer than ever, twice over":     {health: past, took: 2 * time.Second, want: true},
		"a little longer than ever":        {health: past, took: 1900 * time.Millisecond},
		"another is not read yet":          {health: past, took: time.Minute, waits: true},
		"another is read and slow as ever": {health: past, took: 5 * time.Second, beside: true},
		"two that hang":                    {health: past, took: 20 * time.Second, beside: true, want: true},
		"too new to say":                   {health: past[:2], took: time.Minute},
		"a failed read says no time":       {health: append(slices.Clone(past[:2]), store.Collection{Error: "404", Took: time.Second}), took: time.Minute},
		"given up last time":               {health: hung, took: time.Minute},
		"read whole since":                 {health: append(slices.Clone(hung), past[0]), took: 2 * time.Second, want: true},
		"a history filled in its room":     {health: []store.Collection{past[0], past[0], {Took: 20 * time.Second, Filled: 19 * time.Second}}, took: 2 * time.Second, want: true},
		"ten failed reads":                 {health: failed, took: time.Second, want: true},
		"dead, and others take longer":     {health: failed, took: 900 * time.Millisecond},
		"dead, and given up last time":     {health: append(slices.Clone(failed[1:]), gaveUp), took: time.Second, want: true},
		"given up ten times":               {health: slices.Repeat([]store.Collection{gaveUp}, store.KeptCollections), took: time.Minute},
		"too new to be dead":               {health: failed[:2], took: time.Minute},
		"one whole read of ten":            {health: append(slices.Clone(failed[1:]), past[0]), took: time.Minute},
		"dead and paid":                    {health: failed, kind: Kind{Paid: "x"}, took: time.Minute},
		"asked again":                      {health: past, took: time.Minute, again: true},
		"a paid kind":                      {health: past, kind: Kind{Paid: "x"}, took: time.Minute},
		"a site walked":                    {health: past, kind: Kind{Walks: true}, took: time.Minute},
	} {
		st, clk := open(t)
		slow := store.Source{ID: 2, Health: whole(10*time.Second, 10*time.Second, 10*time.Second)}
		src, quick := store.Source{ID: 1, Health: c.health}, store.Source{ID: 3, Health: past}
		round := []store.Source{src, quick}
		if c.waits || c.beside {
			round = append(round, slow)
		}
		try := 0
		if c.again {
			try = 1
		}
		p := newPatience(&Collector{Store: st}, round, try)
		ctx, stop := p.begin(context.Background(), src, c.kind)
		var other context.Context
		if c.beside {
			o, stopOther := p.begin(context.Background(), slow, Kind{})
			other = o
			defer stopOther()
		}
		_, read := p.begin(context.Background(), quick, Kind{})
		clk.move(c.took)
		read()
		p.done(context.Background())
		if got := errors.Is(context.Cause(ctx), errHung); got != c.want {
			t.Errorf("%s: given up is %v, want %v", name, got, c.want)
		}
		if other != nil && errors.Is(context.Cause(other), errHung) != c.want {
			t.Errorf("%s: the other source was %v, want the two given up together or not at all", name, context.Cause(other))
		}
		stop()
	}
	// Beside nothing whose time is known, a dead source is waited for: it may
	// be the only one there is.
	st, _ := open(t)
	alone := store.Source{ID: 1, Health: failed}
	ctx, stop := newPatience(&Collector{Store: st}, []store.Source{alone}, 0).begin(context.Background(), alone, Kind{})
	defer stop()
	if context.Cause(ctx) != nil {
		t.Errorf("a dead source alone in its round was given up on: %v", context.Cause(ctx))
	}
}

// A dead source keeps no time free for the others either. On 29 December 2026
// one forum's reads of 30 s gave Kraken a room of 24 s to fill, 7 and 13 s
// longer than any other source of the two Collects had to be read.
func TestAFailedReadGivesNobodyRoom(t *testing.T) {
	failed := slices.Repeat([]store.Collection{{Error: "no connection", Took: 30 * time.Second}}, store.KeptCollections)
	round := []store.Source{
		{ID: 1, Address: "https://dead.example", Health: failed},
		{ID: 2, Address: "https://www.kraken.com", Health: whole(time.Second, time.Second, time.Second)},
		{ID: 3, Address: "https://ethresear.ch", Health: append(whole(4*time.Second, 4*time.Second, 4*time.Second), failed[:6]...)},
	}
	if r := rooms(round); r[2] != 4*time.Second {
		t.Errorf("the room beside a dead source is %s, want the 4 s of the slowest one read whole", r[2])
	}
}
