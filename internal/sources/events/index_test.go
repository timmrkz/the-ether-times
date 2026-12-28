package events

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ethertimes/internal/sources"
)

// Research asks for a list with the first story that needs it and keeps it
// for the day, 10 MB each, and one that cannot be read is given as it was.
func TestTheListsAreReadOnceADay(t *testing.T) {
	t.Parallel()
	l := serve(t)
	now := recordedAt
	client := sources.Client()
	client.Transport = to{l.Server}
	x := &Index{Client: client, Now: func() time.Time { return now }}
	ctx := context.Background()
	for range 3 {
		if hacks, err := x.Hacks(ctx); err != nil || len(hacks) == 0 {
			t.Fatalf("%d hacks, %v", len(hacks), err)
		}
	}
	if took := l.took(); len(took) != 1 || took[0] != "https://api.llama.fi/hacks" {
		t.Fatalf("three stories asked for %q, want the hacks once", took)
	}
	now = now.Add(Relist)
	l.mu.Lock()
	l.down["/hacks"] = true
	l.mu.Unlock()
	if hacks, err := x.Hacks(ctx); err == nil || len(hacks) == 0 {
		t.Errorf("a list that cannot be read gives %d hacks, %v, want those of before and why", len(hacks), err)
	}
	// The next stories do not each wait for it again.
	for range 3 {
		if hacks, err := x.Hacks(ctx); err != nil || len(hacks) == 0 {
			t.Errorf("right after, it gives %d hacks, %v, want those of before", len(hacks), err)
		}
	}
	now = now.Add(listAgain)
	if _, err := x.Hacks(ctx); err == nil {
		t.Error("it did not ask again later")
	}
	if took := l.took(); len(took) != 2 {
		t.Errorf("a day later it asked for %q, want the hacks twice", took)
	}
}

// held is a client whose one call is answered once release is closed.
type held struct {
	to
	came, release chan struct{}
	calls         atomic.Int32
}

func (h *held) RoundTrip(r *http.Request) (*http.Response, error) {
	h.calls.Add(1)
	close(h.came)
	<-h.release
	return h.to.RoundTrip(r)
}

// Two researches that need a list at once read it once, and one that waits
// for the other ends as soon as it is stopped.
func TestAResearchThatIsStoppedWaitsForNoList(t *testing.T) {
	t.Parallel()
	h := &held{to: to{serve(t).Server}, came: make(chan struct{}), release: make(chan struct{})}
	x := &Index{Client: &http.Client{Transport: h}, Now: func() time.Time { return recordedAt }}
	var wg sync.WaitGroup
	for i := range 3 {
		wg.Go(func() {
			if i > 0 {
				<-h.came
			}
			if hacks, err := x.Hacks(context.Background()); err != nil || len(hacks) == 0 {
				t.Errorf("one of three at once got %d hacks, %v", len(hacks), err)
			}
		})
	}
	<-h.came
	why := errors.New("stopped by hand")
	ctx, stop := context.WithCancelCause(context.Background())
	stop(why)
	if _, err := x.Hacks(ctx); !errors.Is(err, why) {
		t.Errorf("the one stopped heard %v, want %v", err, why)
	}
	close(h.release)
	wg.Wait()
	if n := h.calls.Load(); n != 1 {
		t.Errorf("the list was asked for %d times, want once", n)
	}
}

// With no way to the web it knows nothing, and says so without an error.
func TestAnIndexWithNoClientAsksNobody(t *testing.T) {
	t.Parallel()
	var x Index
	hacks, err := x.Hacks(context.Background())
	_, ok, err2 := x.Project(context.Background(), "Kleros")
	if len(hacks) > 0 || ok || err != nil || err2 != nil {
		t.Errorf("it knows %d hacks and a project %t, %v, %v", len(hacks), ok, err, err2)
	}
}

// A project is found by its whole name alone, and none that two share or
// whose row is not the thing itself.
func TestAProjectIsFoundByItsWholeName(t *testing.T) {
	t.Parallel()
	all, err := ParseListings([]byte(`[
		{"name":"Kleros","slug":"kleros","category":"Services","description":"An arbitration service."},
		{"name":"Titan Locker","slug":"titan-locker","category":"Token Locker","description":"Locks tokens."},
		{"name":"Nest","slug":"nest","category":"Yield","description":"One."},{"name":"Nest","slug":"nest-2","category":"Lending","description":"Two."},
		{"name":"Manta Pacific","slug":"manta","category":"Canonical Bridge","description":"Bridge to Manta."}]`))
	if err != nil {
		t.Fatal(err)
	}
	none := func(string) bool { return false }
	for name, want := range map[string]string{
		"Kleros": "DefiLlama lists the project Kleros in its category Services. It says of itself: An arbitration service.",
		"kleros": "", "Titan": "", "Nest": "", "Manta Pacific": "",
	} {
		x := Index{projects: list[[]Listing]{all: all}}
		l, ok, err := x.Project(context.Background(), name)
		if err != nil || ok != (want != "") || ok && l.Is(none) != want {
			t.Errorf("%s is %t, %q, %v, want %q", name, ok, l.Is(none), err, want)
		}
	}
}

// Of a project's own account the first sentences are used, as many as fit,
// and none that praises it.
func TestAProjectsPraiseIsLeftOut(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ category, text, want string }{
		{"Lending", "It lends. It is the best.", "DefiLlama lists the project A in its category Lending. It says of itself: It lends."},
		{"Lending", "The best there is. It lends. " + strings.Repeat("Word ", 60), "DefiLlama lists the project A in its category Lending. It says of itself: It lends."},
		{"Lending", "The best there is.", "DefiLlama lists the project A in its category Lending."},
		{"Lending", "", "DefiLlama lists the project A in its category Lending."},
		{"", "It lends.", "A says of itself: It lends."},
		{"", "The best there is.", ""},
	} {
		if got := (Listing{Name: "A", Category: c.category, Text: c.text}).Is(func(s string) bool { return strings.Contains(s, "best") }); got != c.want {
			t.Errorf("%q says %q, want %q", c.text, got, c.want)
		}
	}
}
