package collect

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// The counts past which a count of this mean and spread goes less than
// once in a thousand, worked out apart from the code, from the Poisson
// and negative binomial sums.
func TestQuantile(t *testing.T) {
	const thousand = 1.0 / 1000
	for _, c := range []struct {
		mean, spread float64
		want         int
	}{
		{0, 1, 0},
		{1, 1, 5},
		{3, 1, 10},
		{4, 1, 11},
		{30, 1, 48},
		{1, 3, 13},
		{4, 3, 22},
		{30, 3, 66},
		// So large the first chance rounds to nothing: 1000 and 3.09
		// times its root.
		{1000, 1, 1098},
	} {
		if got := quantile(c.mean, c.spread, thousand); got != c.want {
			t.Errorf("quantile(%v, %v) = %d, want %d", c.mean, c.spread, got, c.want)
		}
	}
	// Once in a thousand Collects of 150 sources.
	if got := quantile(1, 1, thousand/150); got != 8 {
		t.Errorf("quantile(1, 1) for 150 sources = %d, want 8", got)
	}
}

// daily is a history of a read a day, each giving found, the last at
// last.
func daily(last time.Time, found ...int) []store.Collection {
	var out []store.Collection
	for i, n := range found {
		out = append(out, store.Collection{At: last.Add(time.Duration(i-len(found)+1) * 24 * time.Hour), Found: n})
	}
	return out
}

func ones(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = 1
	}
	return out
}

func TestTheCutOffComesFromWhatASourceUsuallyGives(t *testing.T) {
	now := start
	day := 24 * time.Hour
	steady := store.Source{Health: daily(now.Add(-day), ones(10)...)}
	cut := steady
	cut.Health = append(slices.Clone(steady.Health[1:]), store.Collection{At: now.Add(-day / 2), Found: 20, Cut: 30})
	quiet := store.Source{Health: daily(now.Add(-3*day), ones(10)...)}
	two := store.Source{Health: daily(now.Add(-day), 2, 2, 2, 2, 2, 2)}
	// A busy and a quiet source, each steady: the kind gives 15.5 a day
	// and varies no more than chance, though its sources differ.
	busy := store.Source{Health: daily(now.Add(-day), 30, 30, 30, 30, 30, 30, 30, 30, 30, 30)}
	mixed := historyOf(busy)
	mixed.join(historyOf(steady))
	for _, c := range []struct {
		name   string
		s      store.Source
		kind   history
		from   time.Time
		fewest int
		due    int
		want   int
	}{
		{"a source that gives one a day, a day later", steady, historyOf(steady), now.Add(-day), 0, 1, 5},
		{"one of 150 sources", steady, historyOf(steady), now.Add(-day), 0, 150, 8},
		{"three days later, in a window of three", quiet, historyOf(quiet), now.Add(-3 * day), 0, 1, 10},
		{"three days later, in a window of one", quiet, historyOf(quiet), now.Add(-day), 0, 1, 5},
		// Read half a day ago, so a mean of a half: 4, not the 20 it gave.
		{"a read that was cut is no usual", cut, historyOf(cut), now.Add(-day), 0, 1, 4},
		{"a new source is held to its kind", store.Source{}, historyOf(two), now.Add(-day), 0, 1, 8},
		{"a kind's spread is its sources' own", store.Source{}, mixed, now.Add(-day), 0, 1, 29},
		{"never below what the API sells", steady, historyOf(steady), now.Add(-day), 12, 1, 12},
		{"a kind with no history has none", store.Source{}, history{}, now.Add(-day), 0, 1, 0},
	} {
		if got := cutoff(c.s, c.kind, c.from, now, c.fewest, c.due); got != c.want {
			t.Errorf("%s: cut-off %d, want %d", c.name, got, c.want)
		}
	}
}

// Of what a read gave, the newest new items are kept and an item the
// collection has already stays for the writer to drop.
func TestTrimKeepsTheNewest(t *testing.T) {
	at := func(m int) time.Time { return start.Add(time.Duration(m) * time.Minute) }
	res := sources.Result{Items: []store.Item{item("a", at(1)), item("b", at(2)), item("c", at(3)), item("d", at(4)), item("e", at(5))}}
	ids := func() []string {
		var out []string
		for _, it := range res.Items {
			out = append(out, it.ID)
		}
		return out
	}
	cut, kept := trim(&res, 2, time.Time{}, func(id string) bool { return id == "d" })
	if got := ids(); cut != 2 || !kept.Equal(at(3)) || !slices.Equal(got, []string{"c", "d", "e"}) {
		t.Errorf("left out %d, the oldest kept from %v, kept %v: want 2 left out, from c, c and e new and d had", cut, kept, got)
	}
	if cut, _ := trim(&res, 0, time.Time{}, func(string) bool { return false }); cut != 0 || len(res.Items) != 3 {
		t.Errorf("no cut-off left something out")
	}
	// What an earlier cut left out, given again, stays out and is not
	// counted again.
	res.Items = append(res.Items, item("b", at(2)), item("f", at(6)))
	if cut, _ := trim(&res, 5, at(3), func(string) bool { return false }); cut != 0 || !slices.Equal(ids(), []string{"d", "e", "f"}) {
		t.Errorf("left out %d, kept %v: want b and c left out again, uncounted, and d, e and f", cut, ids())
	}
}

// A source that usually gives one item a day and suddenly gives 40 is
// cut to the 5 newest, its reader told so before it reads, and its row
// on Sources says what was left out. Tim asked for it on 19 December
// 2026.
func TestABurstIsCutToTheNewest(t *testing.T) {
	st, c := open(t)
	id := add(t, st, store.KindFeed, "https://example.org/feed")[0]
	_ = st.Update(func(d *store.Data) error {
		d.Sources[0].Health = daily(c.now().Add(-24*time.Hour), ones(10)...)
		return nil
	})
	var told int
	at := c.now()
	burst := reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		told = req.Most
		var out []store.Item
		for i := range 40 {
			out = append(out, item(fmt.Sprintf("p%02d", i), at.Add(time.Duration(i-40)*time.Minute)))
		}
		return sources.Result{Items: out}, nil
	})
	col := &Collector{Store: st, Keys: keyring{}, Kinds: Kinds{store.KindFeed: {Reader: burst}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items(t, st, res.Brief) {
		got = append(got, it.ID)
	}
	if told != 5 || !slices.Equal(got, []string{"p35", "p36", "p37", "p38", "p39"}) {
		t.Fatalf("the reader was told %d, the brief has %v: want 5 and the five newest", told, got)
	}
	s := source(st, id)
	last := s.Health[len(s.Health)-1]
	if _, words, why := s.HealthAt(c.now()); last.Cut != 35 || last.Found != 5 || words != "Cut" || why == "" {
		t.Errorf("health %+v says %q, %q: want 5 found, 35 cut, and Cut with why", last, words, why)
	}
	// An hour later the feed gives its window again and one new item:
	// only the new one comes in, and nothing is cut again.
	c.move(time.Hour)
	again := reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		res, _ := burst.Read(context.Background(), req)
		res.Items = append(res.Items, item("new", c.now().Add(-time.Minute)))
		return res, nil
	})
	col.Kinds = Kinds{store.KindFeed: {Reader: again}}
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	got = nil
	for _, it := range items(t, st, res.Brief) {
		got = append(got, it.ID)
	}
	s = source(st, id)
	last = s.Health[len(s.Health)-1]
	if !slices.Equal(got, []string{"p35", "p36", "p37", "p38", "p39", "new"}) || last.Found != 1 || last.Cut != 0 {
		t.Errorf("the brief has %v, the read %+v: want only the new item in, nothing cut", got, last)
	}
}

// A kind that keeps its few strongest items keeps them: the cut-off is
// not laid over Most, whose items come strongest first, not newest.
func TestAKindThatKeepsItsStrongestIsNotCut(t *testing.T) {
	st, c := open(t)
	add(t, st, store.KindData, "https://example.org/dashboard")
	_ = st.Update(func(d *store.Data) error {
		d.Sources[0].Health = daily(c.now().Add(-24*time.Hour), ones(10)...)
		return nil
	})
	strongest := reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		var out []store.Item
		for i := range 8 {
			out = append(out, item(fmt.Sprintf("s%d", i+1), c.now().Add(time.Duration(i-8)*time.Minute)))
		}
		return sources.Result{Items: out}, nil
	})
	col := &Collector{Store: st, Keys: keyring{}, Kinds: Kinds{store.KindData: {Reader: strongest, Most: 3}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range items(t, st, res.Brief) {
		got = append(got, it.ID)
	}
	if !slices.Equal(got, []string{"s1", "s2", "s3"}) {
		t.Errorf("the brief has %v, want the three strongest, s1 to s3", got)
	}
}

// A collection spends no more of a paid API in a day than the month's
// money left, shared over the days left of it: on 10 December, 22 days
// with this one, a month of $22 has $1 a day. The third account waits,
// saying why, and the month has spent exactly the day's dollar.
func TestACollectionKeepsToTheDaysShare(t *testing.T) {
	st, c := open(t)
	_ = st.Update(func(d *store.Data) error { return d.SetSetting(store.XBudget, []byte("22"), c.now()) })
	ids := add(t, st, store.KindX, "https://x.com/a", "https://x.com/b", "https://x.com/c")
	const each = store.Micros / 2
	half := reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		got := req.Budget.Hold(each)
		if got < each {
			req.Budget.Spend(got, 0)
			return sources.Result{}, store.ErrOverBudget
		}
		req.Budget.Spend(got, got)
		return sources.Result{Items: []store.Item{item(req.Source.Address, start)}}, nil
	})
	col := &Collector{Store: st, Keys: keyring{keys.X: "t"}, Parallel: 1, PerHost: 1,
		Kinds: Kinds{store.KindX: {Key: keys.X, Paid: store.PaidX, Reader: half}}}
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var spent, today int64
	st.Read(func(d *store.Data) { spent, today = d.SpentIn(store.PaidX, c.now()), d.SpentOn(store.PaidX, c.now()) })
	if res.Found != 2 || spent != store.Micros || today != store.Micros {
		t.Errorf("found %d, spent %d, %d today: want 2 accounts read for the day's dollar", res.Found, spent, today)
	}
	waiting := 0
	for _, id := range ids {
		if _, _, why := source(st, id).HealthAt(c.now()); why == PaceSpent {
			waiting++
		}
	}
	if waiting != 1 || res.Failed != 0 {
		t.Errorf("%d accounts wait for tomorrow, %d failed: want 1 waiting and none failed", waiting, res.Failed)
	}
}

// What the cut-off adds to a collection: the usual of every kind, then a
// cut-off for each source, for 300 sources with full histories.
func BenchmarkCutOffs(b *testing.B) {
	var all []*store.Source
	for i := range 300 {
		h := daily(start.Add(-24*time.Hour), 1, 0, 2, 1, 3, 0, 1, 1, 2, i%5)
		all = append(all, &store.Source{Kind: store.KindFeed, Health: h})
	}
	for b.Loop() {
		usual := usuals(all)
		for _, s := range all {
			cutoff(*s, usual[s.Kind], start.Add(-24*time.Hour), start, 0, len(all))
		}
	}
}
