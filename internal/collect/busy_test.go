package collect

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// twoNew is a source with two new posts each time it is read, of the
// length of a post a forum or a feed gives.
type twoNew struct{}

func (twoNew) Read(_ context.Context, req sources.Request) (sources.Result, error) {
	text := strings.Repeat("words of a post that tells the news at some length ", 50)
	out := make([]store.Item, 0, 2)
	for i := range 2 {
		it := item(fmt.Sprintf("%s-%d", req.Source.Address, i), start.Add(-time.Duration(i)*time.Minute))
		it.Text = text
		out = append(out, it)
	}
	return sources.Result{Cursor: "c", Items: out}, nil
}

// busyBrief opens a store in memory whose open brief holds n items of
// about 2.6 KB each, a brief of 800 items being about the 2.4 MB of
// Tim's of 18 December 2026, and adds sources of twoNew to it.
func busyBrief(tb testing.TB, files afero.Fs, n, sourcesOf int) *Collector {
	tb.Helper()
	c := &clock{at: start}
	st, err := store.Open(files, "/app", c.now)
	if err != nil {
		tb.Fatal(err)
	}
	b, err := st.NewBrief(start.Add(-time.Hour), start.Add(-25*time.Hour))
	if err != nil {
		tb.Fatal(err)
	}
	text := strings.Repeat("words of an earlier post that tells the news at length ", 45)
	err = st.UpdateBrief(b.ID, func(b *store.Brief) error {
		for i := range n {
			it := item(fmt.Sprintf("earlier-%d", i), start.Add(-time.Duration(i)*time.Minute))
			it.Text = text
			b.Items = append(b.Items, it)
		}
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	err = st.Update(func(d *store.Data) error {
		for i := range sourcesOf {
			d.Sources = append(d.Sources, &store.Source{ID: d.NewID(), Kind: store.KindFeed, Address: fmt.Sprint("s", i), State: store.Active, Added: start.Add(-48 * time.Hour)})
		}
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	return &Collector{Store: st, Kinds: map[store.SourceKind]Kind{store.KindFeed: {Reader: twoNew{}}}}
}

// What a Collect of 150 sources costs the app itself on a brief of 800
// items, each source giving two new posts, in memory: issue 230 measured
// 1.35 to 1.40 s of writes for it, the brief written whole once a
// source. The network is not in it.
func BenchmarkACollectionIntoABusyBrief(b *testing.B) {
	for b.Loop() {
		b.StopTimer()
		col := busyBrief(b, afero.NewMemMapFs(), 800, 150)
		b.StartTimer()
		if res, err := col.Collect(context.Background(), nil); err != nil || res.Found != 300 {
			b.Fatalf("found %d, %v", res.Found, err)
		}
	}
}

// briefDisk is a disk in memory that counts the times a brief file is
// replaced, and refuses it while fail is set, and a map while noMaps is.
type briefDisk struct {
	afero.Fs
	fail, noMaps atomic.Bool
	writes       atomic.Int64
}

func (f *briefDisk) Rename(from, to string) error {
	if strings.Contains(to, "/"+store.MapsDir+"/") && f.noMaps.Load() {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.New("the disk is full")}
	}
	if strings.HasSuffix(to, store.BriefFile) {
		if f.fail.Load() {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.New("the disk is full")}
		}
		f.writes.Add(1)
	}
	return f.Fs.Rename(from, to)
}

// A Collect writes the brief once, whatever the number of sources that
// gave something, issue 230: it was written whole for each of them.
func TestACollectionWritesTheBriefOnce(t *testing.T) {
	files := &briefDisk{Fs: afero.NewMemMapFs()}
	col := busyBrief(t, files, 10, 20)
	files.writes.Store(0)
	res, err := col.Collect(context.Background(), nil)
	if err != nil || res.Found != 40 {
		t.Fatalf("found %d, %v, want 2 from each of 20 sources", res.Found, err)
	}
	if got := files.writes.Load(); got != 1 {
		t.Errorf("the brief was written %d times, want once", got)
	}
	if got := len(items(t, col.Store, res.Brief)); got != 50 {
		t.Errorf("the brief holds %d items, want the 10 it had and the 40 new", got)
	}
	col.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if s.Cursor != "c" || len(s.Health) != 1 || s.Health[0].Found != 2 {
				t.Errorf("%s kept cursor %q and health %+v, want c and 2 found", s.Address, s.Cursor, s.Health)
			}
		}
	})
}

// A source's cursor is kept only once its items are in the brief: a
// brief that could not be written leaves every cursor where it was, so
// the next Collect gives the same items again rather than lose them.
func TestACursorIsKeptOnlyWithItsItems(t *testing.T) {
	files := &briefDisk{Fs: afero.NewMemMapFs()}
	col := busyBrief(t, files, 0, 3)
	files.fail.Store(true)
	if _, err := col.Collect(context.Background(), nil); err == nil {
		t.Fatal("a Collect whose brief could not be written said nothing")
	}
	col.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if s.Cursor != "" {
				t.Errorf("%s kept cursor %q with its items not written", s.Address, s.Cursor)
			}
		}
	})
	files.fail.Store(false)
	res, err := col.Collect(context.Background(), nil)
	if err != nil || res.Found != 6 {
		t.Fatalf("found %d, %v, want the 6 the first Collect could not keep", res.Found, err)
	}
	col.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if s.Cursor != "c" {
				t.Errorf("%s kept cursor %q, want c", s.Address, s.Cursor)
			}
		}
	})
}

// A walk's map is kept only with the findings it walked to: a brief
// that cannot be written leaves the map as it was, so the places are
// walked again rather than taken for visited with their findings lost.
func TestAWalksMapIsKeptOnlyWithItsFindings(t *testing.T) {
	files := &briefDisk{Fs: afero.NewMemMapFs()}
	col := busyBrief(t, files, 0, 0)
	ids := add(t, col.Store, store.KindData, "https://defillama.com")
	col.Kinds = map[store.SourceKind]Kind{store.KindData: {Walks: true, Reader: reader(func(_ context.Context, req sources.Request) (sources.Result, error) {
		return sources.Result{Items: []store.Item{item("finding", start)}, Map: &store.Map{Mapped: 7}}, nil
	})}}
	files.fail.Store(true)
	if _, err := col.Collect(context.Background(), nil); err == nil {
		t.Fatal("a Collect whose brief could not be written said nothing")
	}
	if m, err := col.Store.Map(ids[0]); err != nil || m.Mapped == 7 {
		t.Errorf("the map is %+v, %v, kept without its finding", m, err)
	}
	files.fail.Store(false)
	res, err := col.Collect(context.Background(), nil)
	if err != nil || res.Found != 1 {
		t.Fatalf("found %d, %v, want the finding again", res.Found, err)
	}
	if m, err := col.Store.Map(ids[0]); err != nil || m.Mapped != 7 {
		t.Errorf("the map is %+v, %v, want it kept with its finding", m, err)
	}
}

// A walk whose map could not be written counts as not read: its cursor
// and ReadTo stay, so the next Collect asks it from as far back again.
func TestAWalkWhoseMapIsLostIsReadAgain(t *testing.T) {
	files := &briefDisk{Fs: afero.NewMemMapFs()}
	col := busyBrief(t, files, 0, 0)
	id := add(t, col.Store, store.KindData, "https://defillama.com")[0]
	col.Kinds = map[store.SourceKind]Kind{store.KindData: {Walks: true, Reader: reader(func(context.Context, sources.Request) (sources.Result, error) {
		return sources.Result{Cursor: "c", Map: &store.Map{Mapped: 7}}, nil
	})}}
	files.noMaps.Store(true)
	if _, err := col.Collect(context.Background(), nil); err == nil {
		t.Fatal("a Collect whose map could not be written said nothing")
	}
	col.Store.Read(func(d *store.Data) {
		if s := d.Source(id); s.Cursor != "" || !s.ReadTo.IsZero() {
			t.Errorf("it kept cursor %q and counts as read to %v, with its map lost", s.Cursor, s.ReadTo)
		}
	})
	files.noMaps.Store(false)
	if _, err := col.Collect(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	col.Store.Read(func(d *store.Data) {
		if s := d.Source(id); s.Cursor != "c" || !s.ReadTo.Equal(start) {
			t.Errorf("it kept cursor %q and counts as read to %v, want c and %v", s.Cursor, s.ReadTo, start)
		}
	})
}

// A brief that went out while the sources were read, Publish pressed
// during a Collect, takes none of what was read, since nothing groups a
// brief that went out, and keeps no cursor, so the next Collect reads
// it again into the next brief.
func TestWhatIsReadWhileTheBriefGoesOutGoesIntoTheNext(t *testing.T) {
	col := busyBrief(t, afero.NewMemMapFs(), 0, 2)
	first := true
	col.Kinds[store.KindFeed] = Kind{Reader: reader(func(ctx context.Context, req sources.Request) (sources.Result, error) {
		if first {
			first = false
			b, _, err := col.Store.BriefToCollect(start)
			if err != nil {
				return sources.Result{}, err
			}
			if err := col.Store.UpdateBrief(b.ID, func(b *store.Brief) error { b.Step = store.StepSent; return nil }); err != nil {
				return sources.Result{}, err
			}
		}
		return twoNew{}.Read(ctx, req)
	})}
	col.Parallel = 1
	res, err := col.Collect(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := items(t, col.Store, res.Brief); len(got) != 0 {
		t.Errorf("the brief that went out took %d items, want none", len(got))
	}
	col.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			if s.Cursor != "" || !s.ReadTo.IsZero() {
				t.Errorf("%s kept cursor %q and counts as read to %v for items no brief kept", s.Address, s.Cursor, s.ReadTo)
			}
		}
	})
	next, err := col.Collect(context.Background(), nil)
	if err != nil || next.Brief == res.Brief || next.Found != 4 {
		t.Fatalf("the next Collect found %d into %s, %v, want the 4 again into a new brief", next.Found, next.Brief, err)
	}
	if got := items(t, col.Store, next.Brief); len(got) != 4 {
		t.Errorf("the next brief holds %d items, want 4", len(got))
	}
}
