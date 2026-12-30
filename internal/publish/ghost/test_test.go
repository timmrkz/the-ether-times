package ghost

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/publish"
)

// A test goes the way the brief does, to the one subscriber alone: the one
// in Settings, or while there is none the one whose token it is. The post
// of the test before goes with the next, and none is ever on the site. Its
// subject differs from the brief's in plain words, see testMark.
func TestATestGoesToOneSubscriberAlone(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	set := "reader@example.org"
	p.Service.(*Ghost).TestTo = func() string { return set }
	for i, want := range []string{"reader@example.org", "editor@example.org"} {
		sent, err := p.Test(t.Context(), id)
		if err != nil || sent.To != want || sent.ID == "" {
			t.Fatalf("a test for %q went to %+v, %v", set, sent, err)
		}
		if len(f.tests) != i+1 || f.tests[i] != want+": Test of Thursday's brief · No. 1 · 24 December" || f.sends != 0 {
			t.Fatalf("tests %q and %d emails to everybody", f.tests, f.sends)
		}
		if got := f.posts[sent.ID]; f.held() != 1 || got["status"] != "sent" || got["email_only"] != true || !strings.Contains(got["html"].(string), "Fork date set") {
			t.Errorf("the site holds %d posts, the test's %v", f.held(), got)
		}
		set = ""
	}
}

// Ghost emails everybody when a post names no one. A test it did not keep
// for the one subscriber is never sent, and its post is removed, so it does
// not go out later either.
func TestATestNeverGoesToEverybody(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	f.forgets = true
	if _, err := p.Test(t.Context(), id); err == nil || !strings.Contains(err.Error(), "for one subscriber alone") {
		t.Errorf("a test for everybody answered %v", err)
	}
	if len(f.tests) != 0 || f.sends != 0 || f.held() != 0 {
		t.Errorf("tests %q, %d emails, %d posts left", f.tests, f.sends, f.held())
	}
	// One that forgets it only as it publishes is told again.
	f = newSite()
	p, id = publisher(t, f)
	f.resets = true
	if _, err := p.Test(t.Context(), id); err != nil || len(f.tests) != 1 {
		t.Errorf("a site that asks again whom it is for sent %q, %v", f.tests, err)
	}
}

// A test Ghost refused on the way leaves nothing that could go out later.
func TestATestThatFailedLeavesNothing(t *testing.T) {
	t.Parallel()
	for _, call := range []string{"hold", "send"} {
		f := newSite()
		p, id := publisher(t, f)
		f.refuse[call] = http.StatusUnprocessableEntity
		if _, err := p.Test(t.Context(), id); err == nil || !strings.Contains(err.Error(), "Refused by the test") {
			t.Errorf("a test refused at %s answered %v", call, err)
		}
		if len(f.tests) != 0 || f.held() != 0 {
			t.Errorf("refused at %s, tests %q went and %d posts are left", call, f.tests, f.held())
		}
	}
}

// Only the posts of tests are removed for a new one, and one that Ghost
// does not remove is told of and stops no test.
func TestATestRemovesNoOtherPost(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	if _, err := p.Draft(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	// One of the user's own, whose address begins as a test's does.
	f.posts[second] = map[string]any{"id": second, "slug": "test-of-brief-writing", "status": "published", "updated_at": "rev-1"}
	f.next = 102
	if _, err := p.Test(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	var kept error
	p.Service.(*Ghost).Kept = func(err error) { kept = err }
	f.refuse["DELETE posts"] = http.StatusInternalServerError
	if _, err := p.Test(t.Context(), id); err != nil || kept == nil {
		t.Errorf("a test beside a post that stays answered %v, and told of %v", err, kept)
	}
	if f.posts[first] == nil || f.posts[second] == nil {
		t.Error("the draft of the brief or a post of the user's is gone")
	}
}

// A test that would reach nobody says why, and no test is sent. The log
// gets these words, so none names the address.
func TestATestThatWouldReachNobodySaysWhy(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		to     string
		change func(m map[string]any)
		want   string
	}{
		"no subscriber":     {"stranger@example.org", nil, "does not subscribe to your site"},
		"refused before":    {"reader@example.org", func(m map[string]any) { m["email_suppression"] = map[string]any{"suppressed": true} }, "press Re-enable"},
		"another letter's":  {"reader@example.org", func(m map[string]any) { m["newsletters"] = []any{map[string]any{"id": "other"}} }, "switch the newsletter on"},
		"a quote in it":     {"o'reader@example.org", nil, "has a quote in it"},
		"the profile's own": {"", func(m map[string]any) { m["newsletters"] = nil }, "The address of your profile in Ghost"},
	} {
		f := newSite()
		p, id := publisher(t, f)
		p.Service.(*Ghost).TestTo = func() string { return tt.to }
		if tt.change != nil {
			tt.change(f.members["reader@example.org"])
			tt.change(f.members["editor@example.org"])
		}
		_, err := p.Test(t.Context(), id)
		if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "example.org") {
			t.Errorf("%s: %v, want %q", name, err, tt.want)
		}
		if len(f.tests) != 0 || slices.Contains(f.calls, "POST posts") {
			t.Errorf("%s: tests %q after %q", name, f.tests, f.calls)
		}
	}
}

// What became of a test is what Ghost heard and no more: nothing yet, an
// inbox that wants it again later, one that took it and one that never
// will, with its words.
func TestWhatBecameOfATest(t *testing.T) {
	t.Parallel()
	failure := func(severity, message string) any {
		return map[string]any{"severity": severity, "message": message}
	}
	for name, tt := range map[string]struct {
		email    map[string]any
		failures []any
		want     publish.Arrival
	}{
		"nothing heard": {map[string]any{"status": "submitted"}, nil, publish.Arrival{Status: publish.ArrivalUnderway}},
		"later": {map[string]any{"status": "submitted"}, []any{failure("temporary", "4.7.1 Greylisted")},
			publish.Arrival{Status: publish.ArrivalUnderway, Why: "4.7.1 Greylisted"}},
		"delivered after a wait": {map[string]any{"status": "submitted", "delivered_count": 1}, []any{failure("temporary", "4.7.1 Greylisted")},
			publish.Arrival{Status: publish.ArrivalDelivered}},
		"refused": {map[string]any{"status": "submitted"}, []any{failure("temporary", "4.7.1 Greylisted"), failure("permanent", "5.7.1 Rejected\nfor a link")},
			publish.Arrival{Status: publish.ArrivalRefused, Why: "5.7.1 Rejected for a link"}},
		"not sent": {map[string]any{"status": "failed", "error": "Mailgun is down"}, nil, publish.Arrival{Status: publish.ArrivalRefused, Why: "Mailgun is down"}},
		"no email": {nil, nil, publish.Arrival{Status: publish.ArrivalRefused, Why: "Ghost made no email of it"}},
	} {
		f := newSite()
		p, id := publisher(t, f)
		sent, err := p.Test(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		f.failures = tt.failures
		if tt.email == nil {
			f.set(sent.ID, "email", nil)
		} else {
			tt.email["id"] = first
			f.set(sent.ID, "email", tt.email)
		}
		if got, err := p.Service.Tested(t.Context(), sent.ID); err != nil || got != tt.want {
			t.Errorf("%s: %+v, %v, want %+v", name, got, err, tt.want)
		}
	}
}

// The test before is gone once the next was sent, and says so.
func TestTheTestBeforeIsGone(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	before, err := p.Test(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Test(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Service.Tested(t.Context(), before.ID); !errors.Is(err, publish.ErrGone) {
		t.Errorf("the test before answered %v", err)
	}
}
