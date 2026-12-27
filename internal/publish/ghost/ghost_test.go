package ghost

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/brief"
	"ethertimes/internal/publish"
	"ethertimes/internal/store"
)

var now = time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)

const (
	keyID  = "6489fa3b2c1d4e5f60718293"
	secret = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	good   = keyID + ":" + secret
)

// site is a Ghost site as Ghost's own code runs one, v6.85.1, in memory:
// a post saved with its one email or not at all, a change of a post
// changed since refused, an email only for a call that names an active
// newsletter. It counts every email it would send. A call named in lose
// is taken and its answer lost, once, as a dropped connection loses it,
// and one named in refuse fails before it is taken.
type site struct {
	mu    sync.Mutex
	posts map[string]map[string]any
	next  int
	sends int
	// tests are the emails of posts that are never on the site, each with
	// whom it went to. members are who there is, by the address.
	tests   []string
	members map[string]map[string]any
	// forgets has the site keep every post for everybody, whatever a call
	// asks for, and resets has it take whom a test is for from the call that
	// publishes it alone. failures are what the inboxes said of its emails.
	forgets, resets bool

	failures []any
	lose     map[string]bool
	refuse   map[string]int
	// outages are when Ghost goes down, by the call it happens at, once,
	// and down is how many more calls it answers as it does then.
	outages map[string]outage
	down    int
	// slow is how many more sends Ghost is too slow for: what stands before
	// it answers 504, and the send lands before the call that comes lands
	// calls later, never for 0, or as land is called. strays is a call
	// answered 404 once by a page that is not Ghost's.
	slow, lands int
	late        []func()
	strays      string
	// deleted is a call before which every post was deleted in Ghost.
	deleted string
	// segments are who each email went to.
	segments []string
	// between is what somebody does in Ghost between the app's look at a
	// post and its change, once.
	between func(posts map[string]map[string]any)
	calls   []string
}

// outage is Ghost gone down at a call, which it took or not, for that call
// and as many after it.
type outage struct {
	took  bool
	after int
}

// land has every send that is still on its way arrive.
func (f *site) land() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.landed()
}

func (f *site) landed() {
	for _, send := range f.late {
		send()
	}
	f.late = nil
}

func newSite() *site {
	return &site{posts: map[string]map[string]any{}, next: 100, lose: map[string]bool{}, refuse: map[string]int{}, members: map[string]map[string]any{
		"editor@example.org": member(1), "reader@example.org": member(2), "another@example.org": member(3),
	}}
}

// member is a subscriber to the brief.
func member(n int) map[string]any {
	return map[string]any{"id": fmt.Sprintf("%024x", n), "newsletters": []any{map[string]any{"id": "letter"}}, "email_suppression": map[string]any{"suppressed": false}}
}

func said(w http.ResponseWriter, status int, message string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"errors": []any{map[string]any{"message": message, "context": nil}}})
}

// signed says whether the call carries a pass Ghost takes: HS256, the
// key's ID in its head, for the Admin API, and no older than 5 minutes.
func signed(r *http.Request) bool {
	parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Ghost "), ".")
	if len(parts) != 3 {
		return false
	}
	raw, _ := hex.DecodeString(secret)
	mac := hmac.New(sha256.New, raw)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if parts[2] != base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) {
		return false
	}
	var head struct{ Alg, Kid string }
	var claims struct {
		Iat, Exp int64
		Aud      string
	}
	h, _ := base64.RawURLEncoding.DecodeString(parts[0])
	c, _ := base64.RawURLEncoding.DecodeString(parts[1])
	return json.Unmarshal(h, &head) == nil && json.Unmarshal(c, &claims) == nil &&
		head.Alg == "HS256" && head.Kid == keyID && claims.Aud == "/admin/" &&
		claims.Iat == now.Unix() && claims.Exp > now.Unix() && claims.Exp <= now.Add(5*time.Minute).Unix()
}

func (f *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !signed(r) {
		said(w, http.StatusUnauthorized, "Invalid token")
		return
	}
	path, ok := strings.CutPrefix(r.URL.Path, "/ghost/api/admin/")
	if !ok || !strings.HasSuffix(path, "/") {
		// Ghost sends a path with no slash at its end on to one with it.
		http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
		return
	}
	path = strings.TrimSuffix(path, "/")
	q := r.URL.Query()
	var in struct {
		Posts []map[string]any `json:"posts"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	call := r.Method + " " + strings.Split(path, "/")[0]
	if q.Get("newsletter") != "" {
		call = "send"
		if f.posts[strings.TrimPrefix(path, "posts/")]["email_only"] == true && in.Posts[0]["status"] == "scheduled" {
			call = "hold"
		}
	}
	f.calls = append(f.calls, call)
	if len(f.late) > 0 && f.lands > 0 {
		if f.lands--; f.lands == 0 {
			f.landed()
		}
	}
	if call == "send" && f.slow > 0 {
		f.slow--
		p := f.posts[strings.TrimPrefix(path, "posts/")]
		f.late = append(f.late, func() {
			f.put(httptest.NewRecorder(), p, in.Posts[0], q)
			delete(p, "failed")
		})
		w.WriteHeader(http.StatusGatewayTimeout)
		return
	}
	if f.strays == call {
		f.strays = ""
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<!DOCTYPE html><title>Not found</title>"))
		return
	}
	if at, ok := f.outages[call]; ok && f.down == 0 {
		delete(f.outages, call)
		f.down = at.after
		if !at.took {
			f.down++
		} else {
			f.lose[call] = true
		}
	}
	if f.down > 0 && !f.lose[call] {
		// The page Ghost gives while it starts, before it looks at a call.
		f.down--
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("<!DOCTYPE html><title>We'll be right back.</title>"))
		return
	}
	if f.deleted == call {
		f.deleted = ""
		clear(f.posts)
	}
	if status := f.refuse[call]; status != 0 {
		delete(f.refuse, call)
		said(w, status, "Refused by the test.")
		return
	}
	answer := func(v any) {
		if f.lose[call] {
			delete(f.lose, call)
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(v)
	}
	one := func(p map[string]any) { answer(map[string]any{"posts": []any{p}}) }
	switch {
	case r.Method == http.MethodGet && path == "users/me":
		answer(map[string]any{"users": []any{map[string]any{"email": "editor@example.org"}}})
	case r.Method == http.MethodGet && path == "newsletters":
		answer(map[string]any{"newsletters": []any{map[string]any{"id": "letter", "slug": "default-newsletter"}}})
	case r.Method == http.MethodPost && path == "posts":
		f.next++
		id := fmt.Sprintf("%024x", f.next)
		p := in.Posts[0]
		p["id"], p["updated_at"], p["published_at"], p["email"] = id, "rev-1", nil, nil
		p["url"] = "https://times.ghost.io/404/"
		f.posts[id] = p
		one(p)
	case r.Method == http.MethodGet && path == "posts":
		list := []any{}
		for _, p := range f.posts {
			slug, _ := p["slug"].(string)
			if q.Get("filter") == fmt.Sprintf("slug:'%s'", slug) ||
				q.Get("filter") == "slug:~^'test-of-brief-'+status:[draft,scheduled,sent]" && strings.HasPrefix(slug, "test-of-brief-") {
				list = append(list, p)
			}
		}
		answer(map[string]any{"posts": list})
	case r.Method == http.MethodGet && path == "members":
		list := []any{}
		for email, m := range f.members {
			if q.Get("filter") == "email:'"+email+"'" {
				list = append(list, m)
			}
		}
		answer(map[string]any{"members": list})
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/recipient-failures"):
		answer(map[string]any{"failures": f.failures})
	case strings.HasPrefix(path, "posts/"):
		id := strings.TrimPrefix(path, "posts/")
		p := f.posts[id]
		if p == nil {
			said(w, http.StatusNotFound, "Resource not found error, cannot read post.")
			return
		}
		switch r.Method {
		case http.MethodDelete:
			delete(f.posts, id)
			w.WriteHeader(http.StatusNoContent)
		case http.MethodPut:
			f.put(w, p, in.Posts[0], q)
			if p["failed"] == nil {
				one(p)
			}
			delete(p, "failed")
		default:
			raw, _ := json.Marshal(p)
			var as map[string]any
			_ = json.Unmarshal(raw, &as)
			if f.between != nil {
				f.between(f.posts)
				f.between = nil
			}
			one(as)
		}
	default:
		said(w, http.StatusNotFound, "Resource not found")
	}
}

// put changes p to in as Ghost does.
func (f *site) put(w http.ResponseWriter, p, in map[string]any, q url.Values) {
	if in["updated_at"] != p["updated_at"] {
		p["failed"] = true
		said(w, http.StatusConflict, "Saving failed! Someone else is editing this post.")
		return
	}
	was := p["status"]
	for k, v := range in {
		p[k] = v
	}
	p["updated_at"] = p["updated_at"].(string) + "+"
	if p["status"] == "published" && p["published_at"] == nil {
		p["published_at"] = now.Format("2006-01-02T15:04:05.000Z")
	}
	if p["status"] == "published" {
		p["url"] = "https://times.ghost.io/" + p["slug"].(string) + "/"
	}
	if p["email_only"] == true {
		f.putTest(p, q)
		return
	}
	if q.Get("newsletter") == "default-newsletter" && was == "draft" && p["status"] != "draft" {
		f.sends++
		f.segments = append(f.segments, q.Get("email_segment"))
		if p["status"] == "published" {
			p["email"] = map[string]any{"status": "pending", "submitted_at": now.Format(time.RFC3339)}
		}
	}
}

// putTest is put for a post that is never on the site: it keeps whom it is
// for as it is first given a newsletter, everybody when no one is named,
// and is emailed to them as it is published.
func (f *site) putTest(p map[string]any, q url.Values) {
	if q.Get("newsletter") == "default-newsletter" && p["newsletter"] == nil {
		p["newsletter"], p["email_segment"] = true, "all"
		if to := q.Get("email_segment"); to != "" && !f.forgets {
			p["email_segment"] = to
		}
	}
	if p["status"] != "published" || p["newsletter"] == nil {
		return
	}
	if f.resets {
		p["email_segment"] = "all"
		if to := q.Get("email_segment"); to != "" {
			p["email_segment"] = to
		}
	}
	p["status"], p["email"] = "sent", map[string]any{"id": first, "status": "submitted", "delivered_count": 0}
	for email, m := range f.members {
		if p["email_segment"] == "all" || p["email_segment"] == "id:'"+m["id"].(string)+"'" {
			f.tests = append(f.tests, email+": "+p["title"].(string))
		}
	}
}

// held is how many posts the site holds.
func (f *site) held() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.posts)
}

// set changes the post id, as somebody does in Ghost.
func (f *site) set(id, key string, value any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.posts[id][key] = value
}

// first and second are the IDs of the first two posts the site makes.
const (
	first  = "000000000000000000000065"
	second = "000000000000000000000066"
)

// publisher is a store with a brief of one drafted story, and a
// publisher that sends it through the site.
func publisher(t *testing.T, f *site) (*publish.Publisher, string) {
	t.Helper()
	return publisherAt(t, f, func() time.Time { return now })
}

// publisherAt is publisher with a clock the test moves.
func publisherAt(t *testing.T, f *site, clock func() time.Time) (*publish.Publisher, string) {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", clock)
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.OpenBrief(now)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateBrief(b.ID, func(b *store.Brief) error {
		b.Items = []store.Item{{ID: "i", Source: 1, URL: "https://blog.example.org/fork", Kind: "article"}}
		b.Stories = []store.Story{{ID: "s", Items: []string{"i"}, Section: "protocol", State: store.StateAccept,
			Drafts: []store.Draft{{Headline: "Fork date set", Blurb: "Client teams agreed on the date of the fork in today's call."}}}}
		b.Order = []string{"s"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return &publish.Publisher{Store: st, Service: ghostOf(t, f)}, b.ID
}

func ghostOf(t *testing.T, h http.Handler) *Ghost {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Ghost{Client: srv.Client(), Base: srv.URL, Key: func() (string, error) { return good, nil }, Now: func() time.Time { return now }}
}

// The brief goes on the site and to every subscriber in one press, as the
// one card of HTML it was made as, at an address of its day. It is Sending
// until Ghost handed every email over, and Sent then.
func TestPublishPutsTheBriefOnTheSiteAndEmailsEverybody(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	b, err := p.Send(t.Context(), id, time.Time{}, "")
	if err != nil || b.Step != store.StepSending || b.Link != "https://times.ghost.io/brief-2026-12-24/" {
		t.Fatalf("brief %q %q, err %v", b.Step, b.Link, err)
	}
	if f.sends != 1 || f.segments[0] != "all" || f.held() != 1 {
		t.Fatalf("%d emails to %q, %d posts", f.sends, f.segments, f.held())
	}
	sent := f.posts[first]
	// Ghost's website never breaks a line in a table, so the email's
	// column stays here. The rule before it takes away the gap Ghost
	// leaves over the first headline of the email.
	want := "<!--kg-card-begin: html-->\n<style>.body:first-of-type .post-content-row>td{padding-top:20px!important}</style>\n" + brief.Bare(b.Sent.HTML) + "\n<!--kg-card-end: html-->"
	if strings.Contains(want, "<table") {
		t.Errorf("the page on Ghost would be cut off in a table: %q", want)
	}
	if sent["html"] != want || sent["title"] != b.Sent.Subject || sent["visibility"] != "public" || !strings.Contains(b.Sent.HTML, "Fork date set") {
		t.Errorf("Ghost holds %q, %q for %v", sent["title"], sent["html"], sent["visibility"])
	}
	f.set(first, "email", map[string]any{"status": "submitted", "submitted_at": now.Format(time.RFC3339)})
	if b, err = p.Settle(t.Context(), id); err != nil || b.Step != store.StepSent || !b.SendAt.Equal(now) {
		t.Errorf("once Ghost sent it the brief is %q at %v, err %v", b.Step, b.SendAt, err)
	}
}

// A retry sends nothing twice: a draft whose answer was lost is found
// again, not made again, and a send whose answer was lost is read, not
// sent again.
func TestARetrySendsNothingTwice(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	ctx := t.Context()

	f.lose["POST posts"] = true
	if _, err := p.Draft(ctx, id); err == nil {
		t.Fatal("a draft whose answer was lost said it was made")
	}
	if b, _ := p.Store.Brief(id); b.Step != store.StepCreating || b.Out() {
		t.Errorf("after the lost answer the brief says %q", b.Step)
	}
	b, err := p.Draft(ctx, id)
	if err != nil || b.Post != first || b.Step != store.StepDraft || f.held() != 1 {
		t.Fatalf("brief %q %q, err %v, %d posts in Ghost", b.Post, b.Step, err, f.held())
	}

	f.outages = map[string]outage{"send": {took: true, after: 1}}
	if _, err := p.Send(ctx, id, time.Time{}, ""); err == nil || !strings.Contains(err.Error(), "not known yet") {
		t.Fatalf("a send whose answer was lost, and Ghost down after it, says %v", err)
	}
	if b, _ := p.Store.Brief(id); b.Step != store.StepSending || !b.Out() {
		t.Errorf("after the lost answer the brief says %q", b.Step)
	}
	if all, _ := p.Store.Decisions().All(); len(all) != 0 {
		t.Fatalf("a send not known to have gone is in the log: %+v", all)
	}
	// Pressed twice more, it is found on its way and nothing is sent.
	for range 2 {
		if b, err = p.Send(ctx, id, time.Time{}, ""); err != nil || !b.Out() || b.Link == "" {
			t.Fatalf("brief %q %q, err %v", b.Step, b.Link, err)
		}
	}
	all, _ := p.Store.Decisions().All()
	if f.sends != 1 || len(all) != 1 || all[0].Act != store.ActPublish || !strings.Contains(string(all[0].After), "Fork date set") {
		t.Errorf("Ghost sent %d emails, and the log says %+v", f.sends, all)
	}
	if _, err := p.Draft(ctx, id); !errors.Is(err, publish.ErrOut) {
		t.Errorf("a brief that is out was drafted again: %v", err)
	}
}

// Ghost down for a moment, at any call of Publish, whether it took that
// call or not, holds the brief up and nothing more: Publish finds out by
// itself what became of it, and every reader gets one email. On 27 December
// 2026 Ghost answered the first call with 503, and Publish gave up with
// that number and not a word on whether the brief went out.
func TestPublishOutlastsAnOutageAndSendsOnce(t *testing.T) {
	t.Parallel()
	calls := map[string][]string{
		"the first press":   {"POST posts", "GET newsletters", "GET posts", "send"},
		"with a draft made": {"PUT posts", "GET newsletters", "GET posts", "send"},
	}
	for press, calls := range calls {
		for _, call := range calls {
			for _, took := range []bool{false, true} {
				for _, after := range []int{0, 1, 2, 5} {
					t.Run(fmt.Sprintf("%s, down at %s, taken %v, and for %d more", press, call, took, after), func(t *testing.T) {
						t.Parallel()
						f := newSite()
						p, id := publisher(t, f)
						if press != "the first press" {
							if _, err := p.Draft(t.Context(), id); err != nil {
								t.Fatal(err)
							}
						}
						f.outages = map[string]outage{call: {took, after}}
						p.After = atOnce
						failed := 0
						p.Trying = func(n int, _ error) { failed = n }
						b, err := p.Send(t.Context(), id, time.Time{}, "")
						if err != nil || !b.Out() || b.Link != "https://times.ghost.io/brief-2026-12-24/" {
							t.Fatalf("after %d failed tries the brief is %q on %q, err %v", failed, b.Step, b.Link, err)
						}
						if len(f.outages) != 0 || f.down != 0 {
							t.Fatalf("Ghost was not down as long as asked: %v, %d more calls", f.outages, f.down)
						}
						if call == "send" && took && after == 0 && failed != 0 {
							t.Errorf("Ghost has the brief and says so at once, and Publish tried again")
						}
						all, _ := p.Store.Decisions().All()
						if f.sends != 1 || f.held() != 1 || len(all) != 1 {
							t.Errorf("%d emails, %d posts, %d lines in the log, want one of each", f.sends, f.held(), len(all))
						}
					})
				}
			}
		}
	}
}

// atOnce is a wait that is over as it begins.
func atOnce(time.Duration) <-chan time.Time {
	over := make(chan time.Time)
	close(over)
	return over
}

// Ghost down for longer than Publish waits ends it, with whether the brief
// went out: surely not before Ghost was asked to send it, and not known
// after. A press once Ghost is back sends it, or finds it sent, once.
func TestPublishSaysWhatBecameOfTheBriefWhenGhostStaysDown(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		call string
		took bool
		want string
	}{
		"before the send":          {"POST posts", false, "sent nothing, so nobody got an email from it. Press Publish again"},
		"just before the send":     {"GET newsletters", false, "sent nothing, so nobody got an email from it. Press Publish again"},
		"at the send, not taken":   {"send", false, "not known yet"},
		"at the send, and took it": {"send", true, "not known yet"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newSite()
			p, id := publisher(t, f)
			f.outages = map[string]outage{tt.call: {tt.took, 1000}}
			var waited time.Duration
			p.After = func(d time.Duration) <-chan time.Time { waited += d; return atOnce(d) }
			_, err := p.Send(t.Context(), id, time.Time{}, "")
			if !errors.Is(err, publish.ErrAway) || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), "answered 50") {
				t.Fatalf("Publish says %v, want %q", err, tt.want)
			}
			if waited != 90*time.Second {
				t.Errorf("Publish waited %s in all, want 1m30s", waited)
			}
			f.mu.Lock()
			f.down = 0
			f.mu.Unlock()
			b, err := p.Send(t.Context(), id, time.Time{}, "")
			if err != nil || !b.Out() || f.sends != 1 || f.held() != 1 {
				t.Errorf("pressed again the brief is %q, err %v, %d emails, %d posts", b.Step, err, f.sends, f.held())
			}
		})
	}
}

// Calls that are never answered take their time too, and the brief takes no
// act meanwhile, so Publish ends after two minutes however few tries fit.
func TestPublishDoesNotTryForLongerThanItSays(t *testing.T) {
	t.Parallel()
	f := newSite()
	clock := now
	p, id := publisherAt(t, f, func() time.Time { return clock })
	f.outages = map[string]outage{"POST posts": {after: 1000}}
	tries := 0
	p.Trying = func(int, error) { tries++; clock = clock.Add(57 * time.Second) }
	p.After = func(d time.Duration) <-chan time.Time { clock = clock.Add(d); return atOnce(d) }
	if _, err := p.Send(t.Context(), id, time.Time{}, ""); !errors.Is(err, publish.ErrAway) || tries != 2 {
		t.Errorf("Publish tried again %d times, want 2, and says %v", tries, err)
	}
}

// A Mac put to sleep while Publish waits to try again sends nothing as it
// wakes: the user pressed Publish last night, and is asked again.
func TestAMacThatSleptThroughAWaitSendsNothing(t *testing.T) {
	t.Parallel()
	f := newSite()
	clock := now
	p, id := publisherAt(t, f, func() time.Time { return clock })
	f.outages = map[string]outage{"POST posts": {}}
	p.After = func(d time.Duration) <-chan time.Time { clock = clock.Add(9 * time.Hour); return atOnce(d) }
	_, err := p.Send(t.Context(), id, time.Time{}, "")
	if err == nil || !strings.Contains(err.Error(), "sent nothing, so nobody got an email") {
		t.Errorf("Publish says %v", err)
	}
	if b, _ := p.Store.Brief(id); b.Out() || f.sends != 0 {
		t.Errorf("nine hours later the brief is %q, %d emails", b.Step, f.sends)
	}
}

// A send that lands after it was given up on, before any of the calls
// Publish makes next, still sends one email of one post, also when a page
// that is not Ghost's says one of those calls that nothing is there.
func TestASendThatLandsLateIsSentOnce(t *testing.T) {
	t.Parallel()
	for _, strays := range []string{"", "GET posts", "PUT posts", "send"} {
		for lands := 1; lands <= 6; lands++ {
			t.Run(fmt.Sprintf("before call %d after it, 404 at %q", lands, strays), func(t *testing.T) {
				t.Parallel()
				f := newSite()
				clock := now
				p, id := publisherAt(t, f, func() time.Time { return clock })
				p.After = atOnce
				f.slow, f.lands = 1, lands
				if strays != "" {
					// From the first try on, so it falls on the calls after it.
					p.Trying = func(int, error) {
						f.mu.Lock()
						defer f.mu.Unlock()
						f.strays = strays
					}
				}
				_, err := p.Send(t.Context(), id, time.Time{}, "")
				if err != nil && strings.Contains(err.Error(), "nobody got") {
					t.Errorf("the send may still land, and Publish says %v", err)
				}
				f.land()
				clock = clock.Add(time.Hour)
				b, serr := p.Settle(t.Context(), id)
				if serr != nil || !b.Out() || !b.Asked.IsZero() || f.sends != 1 || f.held() != 1 {
					t.Errorf("Publish said %v, then the brief is %q, %v, %d emails, %d posts", err, b.Step, serr, f.sends, f.held())
				}
				if all, _ := p.Store.Decisions().All(); len(all) != 1 {
					t.Errorf("%d lines in the log", len(all))
				}
			})
		}
	}
}

// A second ask that Ghost refuses says nothing of the first, which may
// still land, so the brief is not open again yet.
func TestARefusalAfterASendWithNoAnswer(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	f.slow = 1
	p.After = func(d time.Duration) <-chan time.Time {
		f.refuse["send"] = http.StatusUnprocessableEntity
		return atOnce(d)
	}
	_, err := p.Send(t.Context(), id, time.Time{}, "")
	if err == nil || !strings.Contains(err.Error(), "Refused by the test") || !strings.Contains(err.Error(), "not known yet") {
		t.Errorf("Publish says %v", err)
	}
	if b, _ := p.Store.Brief(id); b.Step != store.StepSending {
		t.Errorf("the brief is %q, and the first send may still land", b.Step)
	}
}

// Ghost says that a draft it has is gone, once, and no second post is made
// beside it.
func TestADraftGhostHasAndHasNotIsMadeOnce(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	if _, err := p.Draft(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	p.After = atOnce
	f.refuse["GET posts"] = http.StatusNotFound
	if b, err := p.Send(t.Context(), id, time.Time{}, ""); err != nil || !b.Out() || f.sends != 1 || f.held() != 1 {
		t.Errorf("the brief is %q, err %v, %d emails, %d posts", b.Step, err, f.sends, f.held())
	}
}

// Publish lets others ask Ghost while it waits, and a look then that finds
// the brief sent ends it well.
func TestALookWhilePublishWaits(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	f.slow = 1
	p.After = func(d time.Duration) <-chan time.Time {
		f.land()
		f.set(first, "email", map[string]any{"status": "submitted"})
		if b, err := p.Settle(t.Context(), id); err != nil || b.Step != store.StepSent {
			t.Errorf("the look says %q, err %v", b.Step, err)
		}
		return atOnce(d)
	}
	if b, err := p.Send(t.Context(), id, time.Time{}, ""); err != nil || b.Step != store.StepSent || f.sends != 1 {
		t.Errorf("the brief is %q, err %v, %d emails", b.Step, err, f.sends)
	}
}

// A draft whose answer was lost, sent by hand in Ghost before Publish is
// pressed again, is found out, and no second post is made and sent beside
// it. Before, only a draft was looked for, and every reader would have got
// the brief twice.
func TestADraftSentByHandAfterItsAnswerWasLost(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	f.lose["POST posts"] = true
	if _, err := p.Send(t.Context(), id, time.Time{}, ""); err == nil {
		t.Fatal("a draft whose answer was lost said it was made")
	}
	f.set(first, "status", "published")
	f.set(first, "published_at", now.Format("2006-01-02T15:04:05.000Z"))
	f.set(first, "email", map[string]any{"status": "submitted"})
	b, err := p.Send(t.Context(), id, time.Time{}, "")
	if err != nil || b.Step != store.StepSent || f.sends != 0 || f.held() != 1 {
		t.Errorf("the brief is %q, err %v, %d more emails, %d posts", b.Step, err, f.sends, f.held())
	}
}

// A send Ghost never took, as one over the plan's subscribers, leaves the
// brief open with Ghost's words, and the next press sends it once, at the
// time set.
func TestASendGhostRefusedIsSentOnce(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	at := now.Add(time.Hour)
	p.After = func(time.Duration) <-chan time.Time {
		t.Error("a send Ghost refused was tried again")
		return atOnce(0)
	}
	f.refuse["send"] = http.StatusUnprocessableEntity
	if _, err := p.Send(t.Context(), id, at, ""); err == nil || !strings.Contains(err.Error(), "Refused by the test") {
		t.Fatalf("a refused send answered %v", err)
	}
	if b, _ := p.Store.Brief(id); b.Step != store.StepDraft || b.Out() {
		t.Errorf("after a refused send the brief says %q", b.Step)
	}
	b, err := p.Send(t.Context(), id, at, "")
	if err != nil || b.Step != store.StepScheduled || f.sends != 1 || !b.SendAt.Equal(at) || b.Link != "" {
		t.Errorf("brief %q at %v on %q, err %v, %d emails", b.Step, b.SendAt, b.Link, err, f.sends)
	}
	if got := f.posts[first]; got["status"] != "scheduled" || got["published_at"] != "2026-12-24T10:00:00.000Z" {
		t.Errorf("Ghost holds it %v for %v", got["status"], got["published_at"])
	}
}

// A brief set for a time Ghost calls too soon waits until the first one
// Ghost takes, and never goes out before the time the user confirmed.
func TestASetTimeIsNeverEarly(t *testing.T) {
	t.Parallel()
	for ahead, want := range map[time.Duration]string{
		time.Second:      "2026-12-24T09:03:00.000Z",
		90 * time.Second: "2026-12-24T09:03:00.000Z",
		3 * time.Minute:  "2026-12-24T09:03:00.000Z",
		4 * time.Minute:  "2026-12-24T09:04:00.000Z",
	} {
		f := newSite()
		p, id := publisher(t, f)
		b, err := p.Send(t.Context(), id, now.Add(ahead), "")
		if err != nil || b.Step != store.StepScheduled {
			t.Errorf("%s ahead the brief is %q, err %v", ahead, b.Step, err)
		}
		if got := f.posts[first]; got["status"] != "scheduled" || got["published_at"] != want {
			t.Errorf("%s ahead Ghost holds it %v for %v, want %s", ahead, got["status"], got["published_at"], want)
		}
	}
}

// A send Ghost gave no answer to may still land after every try is over, so
// the brief is not said to be with nobody, nor open again, before it can
// land no more. Then Settle says what became of it.
func TestASendGhostTookLateIsFoundOut(t *testing.T) {
	t.Parallel()
	for name, lands := range map[string]bool{"it lands": true, "it never lands": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newSite()
			clock := now
			p, id := publisherAt(t, f, func() time.Time { return clock })
			p.After = atOnce
			f.slow = 100
			if _, err := p.Send(t.Context(), id, time.Time{}, ""); err == nil || !strings.Contains(err.Error(), "not known yet") {
				t.Fatalf("a send with no answer says %v", err)
			}
			clock = clock.Add(time.Minute)
			if b, err := p.Settle(t.Context(), id); err != nil || b.Step != store.StepSending {
				t.Fatalf("a minute later the brief is %q, err %v", b.Step, err)
			}
			if lands {
				f.land()
			}
			clock = clock.Add(time.Minute)
			b, err := p.Settle(t.Context(), id)
			all, _ := p.Store.Decisions().All()
			if !lands {
				if !errors.Is(err, publish.ErrNeverArrived) || b.Step != store.StepDraft || !b.Asked.IsZero() || f.sends != 0 || len(all) != 0 {
					t.Errorf("the brief is %q, err %v, %d emails, and the log says %+v", b.Step, err, f.sends, all)
				}
				return
			}
			if err != nil || !b.Out() || b.Link != "https://times.ghost.io/brief-2026-12-24/" || b.Sent == nil || !b.Asked.IsZero() {
				t.Errorf("the brief is %q on %q, err %v", b.Step, b.Link, err)
			}
			if f.sends != 1 || f.held() != 1 || len(all) != 1 || all[0].Act != store.ActPublish {
				t.Errorf("%d emails, %d posts, and the log says %+v", f.sends, f.held(), all)
			}
		})
	}
}

// What somebody did to the draft in Ghost since is never written over
// and never sent a second time.
func TestAPostChangedInGhost(t *testing.T) {
	t.Parallel()
	published := func(p map[string]any) {
		p["status"], p["published_at"] = "published", now.Format(time.RFC3339)
		p["email"] = map[string]any{"status": "submitted"}
	}
	for name, tt := range map[string]struct {
		change func(p map[string]any)
		// between says the change comes between the app's look and its own.
		between bool
		// want is what Publish says, "" for a brief it finds sent.
		want string
	}{
		"published by hand": {published, false, ""},
		"published by hand, then taken off the site": {func(p map[string]any) {
			published(p)
			p["status"] = "draft"
		}, false, ""},
		"published by hand with no email": {func(p map[string]any) {
			published(p)
			p["email"] = nil
		}, false, "published or scheduled already"},
		"edited while the app sends": {func(p map[string]any) { p["updated_at"] = "theirs" }, true, "Someone else is editing"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newSite()
			p, id := publisher(t, f)
			if _, err := p.Draft(t.Context(), id); err != nil {
				t.Fatal(err)
			}
			change := func(posts map[string]map[string]any) { tt.change(posts[first]) }
			if tt.between {
				f.between = change
			} else {
				change(f.posts)
			}
			_, err := p.Send(t.Context(), id, time.Time{}, "")
			if (err == nil) != (tt.want == "") || err != nil && !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Publish answered %v, want %q", err, tt.want)
			}
			if b, _ := p.Store.Brief(id); (b.Step == store.StepSent) != (tt.want == "") || b.Out() != (tt.want == "") || f.sends != 0 || f.held() != 1 {
				t.Errorf("the brief is %q, %d emails, %d posts", b.Step, f.sends, f.held())
			}
		})
	}
}

// A draft deleted in Ghost, or one of Kit's, whose service was here
// before Ghost, is made again, and the brief goes out once.
func TestADraftGhostDoesNotHaveIsMadeAgain(t *testing.T) {
	t.Parallel()
	for _, had := range []string{first, "24071"} {
		t.Run(had, func(t *testing.T) {
			t.Parallel()
			f := newSite()
			p, id := publisher(t, f)
			if err := p.Store.UpdateBrief(id, func(b *store.Brief) error { b.Post, b.Step = had, store.StepDraft; return nil }); err != nil {
				t.Fatal(err)
			}
			f.next = 101
			b, err := p.Send(t.Context(), id, time.Time{}, "")
			if err != nil || b.Post != second || !b.Out() || f.sends != 1 || f.held() != 1 {
				t.Errorf("the brief is %q on %q, err %v, %d emails, %d posts", b.Step, b.Post, err, f.sends, f.held())
			}
		})
	}
}

// A brief asked to go out that Ghost has no post of, deleted there since
// or sent through Kit, may have reached readers, so it is never made
// again, and nothing of it changes.
func TestASendGhostDoesNotHaveIsNotMadeAgain(t *testing.T) {
	t.Parallel()
	for _, had := range []string{first, "24071"} {
		t.Run(had, func(t *testing.T) {
			t.Parallel()
			f := newSite()
			p, id := publisher(t, f)
			if err := p.Store.UpdateBrief(id, func(b *store.Brief) error {
				b.Post, b.Step, b.SendAt = had, store.StepSending, now.Add(-time.Hour)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := p.Send(t.Context(), id, time.Time{}, ""); !errors.Is(err, publish.ErrGone) {
				t.Errorf("Publish answered %v", err)
			}
			_, _ = p.Settle(t.Context(), id)
			if b, _ := p.Store.Brief(id); b.Step != store.StepSending || b.Post != had || f.sends != 0 || f.held() != 0 {
				t.Errorf("the brief is %q on %q, %d emails, %d posts", b.Step, b.Post, f.sends, f.held())
			}
		})
	}
}

// A failure with no word of Ghost's comes from what stands before it and
// may pass, and one in Ghost's own words is Ghost's answer. That a post is
// gone is Ghost's to say too, never a page's.
func TestWhoseAnswerItIs(t *testing.T) {
	t.Parallel()
	const page, words = "<!DOCTYPE html>", `{"errors":[{"message":"It went wrong."}]}`
	for _, tt := range []struct {
		status     int
		said       string
		away, gone bool
	}{
		{500, words, false, false}, {500, page, true, false}, {502, "", true, false}, {503, page, true, false},
		{503, words, true, false}, {504, page, true, false}, {522, page, true, false}, {524, "", true, false},
		{404, page, false, false}, {404, words, false, true}, {422, words, false, false}, {429, page, false, false},
	} {
		err := parse(tt.status, []byte(tt.said), nil)
		if err == nil || errors.Is(err, publish.ErrAway) != tt.away || errors.Is(err, errNoPost) != tt.gone {
			t.Errorf("%d with %q is %v, away %v, gone %v", tt.status, tt.said, err, tt.away, tt.gone)
		}
	}
}

// A refusal by what the site may do says so in Ghost's words, not that
// the token is wrong: both are a 403.
func TestARefusalOfTheSiteIsNotTheTokens(t *testing.T) {
	t.Parallel()
	err := parse(http.StatusForbidden, []byte(`{"errors":[{"message":"Host Limit error, cannot edit post.","context":"Email sending is temporarily disabled because your account is currently in review.","type":"HostLimitError"}]}`), nil)
	if err == nil || !strings.Contains(err.Error(), "currently in review") || strings.Contains(err.Error(), "token") {
		t.Errorf("a site in review answered %v", err)
	}
}

// How a post stands is said by its email once it has one, whatever became
// of the post since.
func TestHowAPostStands(t *testing.T) {
	t.Parallel()
	at := "2026-12-24T09:00:00.000Z"
	for _, tt := range []struct{ name, post, status, link string }{
		{"a draft", `{"status":"draft","url":"https://a.b/404/"}`, publish.StatusDraft, ""},
		{"a schedule taken back", `{"status":"draft","published_at":"` + at + `"}`, publish.StatusDraft, ""},
		{"scheduled", `{"status":"scheduled","published_at":"` + at + `","url":"https://a.b/p/"}`, publish.StatusScheduled, ""},
		{"on its way", `{"status":"published","published_at":"` + at + `","url":"https://a.b/p/","email":{"status":"submitting"}}`, publish.StatusSending, "https://a.b/p/"},
		{"sent", `{"status":"published","published_at":"` + at + `","url":"https://a.b/p/","email":{"status":"submitted"}}`, publish.StatusCompleted, "https://a.b/p/"},
		{"stopped", `{"status":"published","published_at":"` + at + `","url":"https://a.b/p/","email":{"status":"failed"}}`, publish.StatusAborted, "https://a.b/p/"},
		{"sent and unpublished", `{"status":"draft","published_at":null,"email":{"status":"submitted","submitted_at":"` + at + `"}}`, publish.StatusCompleted, ""},
		{"published with no email", `{"status":"published","published_at":"` + at + `","url":"https://a.b/p/"}`, publish.StatusAborted, "https://a.b/p/"},
	} {
		var p post
		if err := json.Unmarshal([]byte(tt.post), &p); err != nil {
			t.Fatal(err)
		}
		got := stateOf(p)
		if got.Status != tt.status || got.Link != tt.link || got.SendAt.Equal(now) == (tt.status == publish.StatusDraft) {
			t.Errorf("%s is %+v, want %q on %q", tt.name, got, tt.status, tt.link)
		}
	}
}

// A token that is not Ghost's, the key of an integration, and a site
// whose address is not set each say what to do, and none of it is asked
// of anybody with a token that is not one.
func TestWhatIsMissingIsSaid(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	g := p.Service.(*Ghost)
	for _, tt := range []struct{ key, want string }{
		{"not-a-token", "both sides of its colon"},
		{keyID + ":" + strings.Repeat("ff", 32), "Check the Ghost staff access token"},
	} {
		g.Key = func() (string, error) { return tt.key, nil }
		if _, err := p.Draft(t.Context(), id); err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), tt.key) {
			t.Errorf("%v, want %q", err, tt.want)
		}
	}
	g.Key = func() (string, error) { return good, nil }
	f.refuse["GET users"] = http.StatusForbidden
	if _, err := p.Test(t.Context(), id); err == nil || !strings.Contains(err.Error(), "not the key of an integration") {
		t.Errorf("an integration's key answered %v", err)
	}
	g.Base, g.Host = "", func() string { return "" }
	if _, err := p.Draft(t.Context(), id); err == nil || !strings.Contains(err.Error(), "address of your Ghost site") {
		t.Errorf("no address answered %v", err)
	}
}

// Ghost sends a call to a site's own domain on to where its admin is. It
// is not followed, so a pass never reaches another address.
func TestThePassNeverFollowsARedirect(t *testing.T) {
	t.Parallel()
	var reached atomic.Bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Store(true) }))
	defer elsewhere.Close()
	g := ghostOf(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusMovedPermanently)
	}))
	if _, err := g.Find(t.Context(), "Brief 2026-12-24"); err == nil {
		t.Error("a call sent on elsewhere said nothing")
	}
	if reached.Load() {
		t.Error("the call reached the address Ghost sent it on to")
	}
}

func FuzzParse(f *testing.F) {
	f.Add(200, []byte(`{"posts":[{"id":"6489fa3b2c1d4e5f60718293","status":"published","url":"https://a.b/p/","published_at":"2026-12-24T09:00:00.000Z","email":{"status":"pending"}}]}`))
	f.Add(422, []byte(`{"errors":[{"message":"bad\nline","context":"more"}]}`))
	f.Add(403, []byte(`{"errors":[]}`))
	f.Add(200, []byte(`{"posts":[{"status":"published","url":"javascript:x"}]}`))
	f.Fuzz(func(t *testing.T, status int, raw []byte) {
		var answer posts
		if err := parse(status, raw, &answer); err != nil {
			if strings.ContainsAny(err.Error(), "\n\r") {
				t.Errorf("an error on two lines: %q", err)
			}
			return
		}
		for _, p := range answer.Posts {
			s := stateOf(p)
			if s.Link != "" && !strings.HasPrefix(strings.ToLower(s.Link), "https://") {
				t.Errorf("a link that is no web page: %q", s.Link)
			}
			if p.Email != nil && s.Status == publish.StatusDraft {
				t.Error("a post with an email reads as a draft, which would be sent again")
			}
		}
	})
}

// Publish pressed, drafts kept and a test sent from several goroutines
// at once still send the brief once and make one post of it, and one of
// the test sent last.
func TestPublishFromSeveralGoroutines(t *testing.T) {
	t.Parallel()
	f := newSite()
	p, id := publisher(t, f)
	var wg sync.WaitGroup
	for g := range 6 {
		wg.Go(func() {
			ctx := context.Background()
			switch g % 3 {
			case 0:
				_, _ = p.Send(ctx, id, time.Time{}, "")
			case 1:
				_, _ = p.Draft(ctx, id)
			case 2:
				_, _ = p.Test(ctx, id)
				_, _ = p.Settle(ctx, id)
			}
		})
	}
	wg.Wait()
	if f.sends != 1 || f.held() != 2 || len(f.tests) != 2 {
		t.Errorf("%d emails, %d posts, %d tests", f.sends, f.held(), len(f.tests))
	}
}
