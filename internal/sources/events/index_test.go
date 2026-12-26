package events

import (
	"context"
	"strings"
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
	if took := l.took(); len(took) != 1 {
		t.Errorf("a day later it asked for %q, want the hacks once", took)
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
	for name, want := range map[string]string{
		"Kleros": "DefiLlama lists Kleros under Services. It says of itself: An arbitration service.",
		"kleros": "", "Titan": "", "Nest": "", "Manta Pacific": "",
	} {
		x := Index{projects: list[[]Listing]{all: all}}
		l, ok, err := x.Project(context.Background(), name)
		if err != nil || ok != (want != "") || ok && l.Is() != want {
			t.Errorf("%s is %t, %q, %v, want %q", name, ok, l.Is(), err, want)
		}
	}
}

// A project's account of itself is cut at a sentence, or at a word.
func TestAProjectsAccountIsCutShort(t *testing.T) {
	t.Parallel()
	whole := "It lends. " + strings.Repeat("Word ", 60)
	if got := (Listing{Name: "A", Category: "Lending", Text: whole}).Is(); got != "DefiLlama lists A under Lending. It says of itself: It lends." {
		t.Errorf("it says %q", got)
	}
	if got := (Listing{Name: "A", Text: strings.Repeat("Word ", 60)}).Is(); !strings.HasSuffix(got, "Word…") || len(got) > 260 {
		t.Errorf("it says %q", got)
	}
	if got := (Listing{Name: "A", Category: "Lending"}).Is(); got != "" {
		t.Errorf("with no account it says %q", got)
	}
}
