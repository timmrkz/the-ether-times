package substack

import (
	"context"
	_ "embed"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// doc is a publication's feed, written in the shape Substack's feed
// has, since substack.com cannot be reached from where it was made.
//
//go:embed testdata/feed.xml
var doc []byte

// served is the feed on a server of its own.
func served(t *testing.T) Feed {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/feed" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(doc)
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return Feed{Client: srv.Client(), Host: func() string { return u.Host }}
}

// The brief is found by its subject, however its spaces and case came
// back, sent after the email was copied, and an earlier brief, or a
// title not on the feed, is no find.
func TestABriefIsFoundOnTheFeedByItsSubject(t *testing.T) {
	t.Parallel()
	f := served(t)
	ctx := context.Background()
	copied := time.Date(2026, 12, 17, 11, 58, 0, 0, time.UTC)
	link, at, err := f.Find(ctx, "thursday's brief  · No. 7 · 17 December", copied)
	if err != nil {
		t.Fatal(err)
	}
	if link != "https://theethertimes.substack.com/p/thursdays-brief-no-7-17-december" || !at.Equal(time.Date(2026, 12, 17, 12, 2, 0, 0, time.UTC)) {
		t.Errorf("found %q at %v", link, at)
	}
	for _, missing := range []struct {
		subject string
		since   time.Time
	}{
		{"Wednesday's brief · No. 6 · 16 December", copied},
		{"Friday's brief · No. 8 · 18 December", copied.Add(-48 * time.Hour)},
	} {
		if link, _, err := f.Find(ctx, missing.subject, missing.since); err != nil || link != "" {
			t.Errorf("%q gave %q, %v, want no find", missing.subject, link, err)
		}
	}
}

// With no address in Settings nothing is asked.
func TestNoAddressAsksNothing(t *testing.T) {
	t.Parallel()
	f := Feed{Client: http.DefaultClient, Host: func() string { return "" }}
	if _, _, err := f.Find(context.Background(), "a", time.Time{}); !errors.Is(err, ErrNoAddress) {
		t.Errorf("no address gave %v", err)
	}
	if got := NewPost("theethertimes.substack.com"); got != "https://theethertimes.substack.com/publish/post?type=newsletter" {
		t.Errorf("a new post opens %q", got)
	}
}
