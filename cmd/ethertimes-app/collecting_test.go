package main

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
)

// held is a source that reads only once let: it says when it is asked,
// then waits for its answer or for the collection to stop.
type held struct {
	asked chan struct{}
	let   chan struct{}
}

func (h held) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	h.asked <- struct{}{}
	select {
	case <-h.let:
		return sources.Result{Items: []istore.Item{{ID: "feed:1", Title: "A post", Links: []string{"https://example.org/1"}, At: req.Since}}}, nil
	case <-ctx.Done():
		return sources.Result{}, ctx.Err()
	}
}

// collectingWith is the app with one feed and a collection that reads
// it through r, and every state the window was told.
func collectingWith(t *testing.T, r sources.Reader) (*EtherTimes, *[]Collecting, *sync.Mutex) {
	t.Helper()
	s := &EtherTimes{store: memoryStore()}
	err := s.store.data.Update(func(d *istore.Data) error {
		d.Sources = append(d.Sources, &istore.Source{ID: d.NewID(), Kind: istore.KindFeed, Address: "https://example.org/feed", State: istore.Active})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.collecting.collector = func() *collect.Collector {
		return &collect.Collector{Store: s.store.data, Keys: s.store.keys, Kinds: map[istore.SourceKind]collect.Kind{istore.KindFeed: {Reader: r}}}
	}
	var mu sync.Mutex
	var heard []Collecting
	s.collecting.told = func(c Collecting) {
		mu.Lock()
		heard = append(heard, c)
		mu.Unlock()
	}
	return s, &heard, &mu
}

// Collect shows at once that it runs, a second press while it runs starts
// nothing, and once it ends Today and Sources hear how it ended.
func TestCollectSaysAtOnceThatItRunsAndHowItEnded(t *testing.T) {
	h := held{asked: make(chan struct{}), let: make(chan struct{})}
	s, heard, mu := collectingWith(t, h)
	if got := s.Collect(); !got.Running {
		t.Fatalf("Collect said %+v, want running", got)
	}
	<-h.asked
	if got := s.Collect(); !got.Running {
		t.Fatalf("Collect pressed again said %+v", got)
	}
	close(h.let)
	<-s.collecting.wait()
	got := s.Collection()
	if got.Running || got.Last == nil || got.Last.Found != 1 || got.Last.Sources != 1 || got.Last.Stopped || got.Last.Error != "" {
		t.Fatalf("after the collection it says %+v, last %+v", got, got.Last)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*heard) < 2 || !(*heard)[0].Running || (*heard)[len(*heard)-1].Running {
		t.Fatalf("the window was told %+v", *heard)
	}
	starts := slices.IndexFunc((*heard)[1:], func(c Collecting) bool { return c.Running && c.Done == 0 && c.Total == 0 })
	if starts >= 0 {
		t.Fatalf("a second collection was started: %+v", *heard)
	}
}

// Stop says Stopping the moment it is pressed, and the collection ends as
// stopped, which Today offers to carry on.
func TestStopSaysStoppingAtOnce(t *testing.T) {
	h := held{asked: make(chan struct{}), let: make(chan struct{})}
	s, _, _ := collectingWith(t, h)
	s.Collect()
	<-h.asked
	if got := s.StopCollecting(); !got.Running || !got.Stopping {
		t.Fatalf("Stop said %+v, want stopping", got)
	}
	<-s.collecting.wait()
	if got := s.Collection(); got.Running || got.Last == nil || !got.Last.Stopped {
		t.Fatalf("after Stop it says %+v", got)
	}
	if got := s.StopCollecting(); got.Running || got.Stopping {
		t.Fatalf("Stop with nothing running said %+v", got)
	}
}

// A collection that panics ends with its reason, and the next one runs.
func TestACollectionThatPanicsEndsWithItsReason(t *testing.T) {
	s, _, _ := collectingWith(t, nil)
	good := s.collecting.collector
	s.collecting.collector = func() *collect.Collector { panic(errors.New("no store")) }
	s.Collect()
	<-s.collecting.wait()
	if got := s.Collection(); got.Running || got.Last == nil || got.Last.Error == "" {
		t.Fatalf("after a panic it says %+v", got)
	}
	h := held{asked: make(chan struct{}, 1), let: make(chan struct{})}
	close(h.let)
	s.collecting.collector = func() *collect.Collector {
		c := good()
		c.Kinds = map[istore.SourceKind]collect.Kind{istore.KindFeed: {Reader: h}}
		return c
	}
	s.Collect()
	<-s.collecting.wait()
	if got := s.Collection(); got.Last == nil || got.Last.Error != "" || got.Last.Found != 1 {
		t.Fatalf("the collection after a panic says %+v", got.Last)
	}
}

// Collect, Stop and Collection pressed from several places at once, while
// a collection runs and reports, leave one collection that ends.
func TestCollectingFromSeveralAtOnce(t *testing.T) {
	h := held{asked: make(chan struct{}, 64), let: make(chan struct{})}
	close(h.let)
	s, _, _ := collectingWith(t, h)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s.Collect()
			s.Collection()
			s.StopCollecting()
			s.Collect()
		})
	}
	wg.Wait()
	<-s.collecting.wait()
	if got := s.Collection(); got.Running || got.Stopping || got.Last == nil {
		t.Fatalf("after it all it says %+v", got)
	}
}
