package kit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/publish"
	"ethertimes/internal/store"
)

var now = time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

// fake is Kit as its API reference describes it, in memory, and counts
// every email it would send. A call named in lose is taken and its
// answer lost, once, as a dropped connection loses it, and one named in
// refuse fails before it is taken.
type fake struct {
	mu         sync.Mutex
	broadcasts map[int64]map[string]any
	next       int64
	sends      int
	tests      []any
	lose       map[string]bool
	refuse     map[string]bool
	keys       []string
	// dropFilter is a Kit that takes a broadcast's filter and keeps
	// none, so it would go to every subscriber.
	dropFilter bool
}

func newFake() *fake {
	return &fake{broadcasts: map[int64]map[string]any{}, next: 100, lose: map[string]bool{}, refuse: map[string]bool{}}
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = append(f.keys, r.Header.Get("X-Kit-Api-Key"))
	if r.Header.Get("X-Kit-Api-Key") != "kit-key" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"errors":["The access token is invalid"]}`))
		return
	}
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	call := r.Method + " " + r.URL.Path
	if in != nil && in["send_at"] != nil && r.Method == http.MethodPut {
		call = "send"
	} else if r.Method == http.MethodPost {
		call = "create"
	}
	if f.refuse[call] {
		delete(f.refuse, call)
		w.WriteHeader(http.StatusBadGateway)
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
	path := strings.TrimPrefix(r.URL.Path, "/v4/")
	switch {
	case r.Method == http.MethodPost && path == "broadcasts":
		f.next++
		in["id"], in["status"] = f.next, "draft"
		if in["subscriber_filter"] == nil || f.dropFilter {
			in["subscriber_filter"] = []any{map[string]any{"all": []any{map[string]any{"type": "all_subscribers"}}}}
		}
		f.broadcasts[f.next] = in
		answer(map[string]any{"broadcast": in})
	case r.Method == http.MethodGet && path == "broadcasts":
		list := []any{}
		for _, b := range f.broadcasts {
			if b["status"] == r.URL.Query().Get("status") {
				list = append(list, b)
			}
		}
		answer(map[string]any{"broadcasts": list})
	case strings.HasPrefix(path, "broadcasts/"):
		id, _ := strconv.ParseInt(strings.TrimPrefix(path, "broadcasts/"), 10, 64)
		b := f.broadcasts[id]
		if b == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodPut {
			if b["status"] != "draft" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = w.Write([]byte(`{"errors":["A broadcast that is sending or sent cannot be changed"]}`))
				return
			}
			for k, v := range in {
				b[k] = v
			}
			if f.dropFilter {
				b["subscriber_filter"] = []any{map[string]any{"all": []any{map[string]any{"type": "all_subscribers"}}}}
			}
			if in["send_at"] != nil && isTest(b) {
				f.tests = append(f.tests, b["subscriber_filter"])
			} else if in["send_at"] != nil {
				f.sends++
				b["status"] = "scheduled"
				b["public_url"] = "https://ethertimes.kit.com/posts/" + strconv.FormatInt(id, 10)
			}
		}
		answer(map[string]any{"broadcast": b})
	case r.Method == http.MethodGet && path == "tags":
		answer(map[string]any{"tags": []any{map[string]any{"id": 7, "name": "test"}, map[string]any{"id": 8, "name": "Readers"}}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// isTest says a broadcast goes to a tag, as a test does.
func isTest(b map[string]any) bool {
	raw, _ := json.Marshal(b["subscriber_filter"])
	return strings.Contains(string(raw), `"tag"`)
}

// drafts counts the broadcasts of the brief, not its tests.
func drafts(f *fake) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, b := range f.broadcasts {
		if !isTest(b) {
			n++
		}
	}
	return n
}

// publisher is a store with a brief of one drafted story, and a
// publisher that sends it through Kit's stand-in.
func publisher(t *testing.T, f *fake) (*publish.Publisher, string) {
	t.Helper()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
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
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	k := &Kit{Client: srv.Client(), Base: srv.URL, Key: func() (string, error) { return "kit-key", nil },
		TestTag: func() string { return "Test" }, Now: func() time.Time { return now }}
	return &publish.Publisher{Store: st, Service: k}, b.ID
}

// A retry against a fake Kit sends nothing twice, see the spec's Build
// batches: a draft whose answer was lost is found again, not made again,
// and a send whose answer was lost is read, not sent again.
func TestARetrySendsNothingTwice(t *testing.T) {
	t.Parallel()
	f := newFake()
	p, id := publisher(t, f)
	ctx := context.Background()

	f.lose["create"] = true
	if _, err := p.Draft(ctx, id); err == nil {
		t.Fatal("a draft whose answer was lost said it was made")
	}
	if b, _ := p.Store.Brief(id); b.Step != store.StepCreating || b.Out() {
		t.Errorf("after the lost answer the brief says %q", b.Step)
	}
	b, err := p.Draft(ctx, id)
	if err != nil || b.Post != "101" || b.Step != store.StepDraft || drafts(f) != 1 {
		t.Fatalf("brief %q %q, err %v, %d drafts in Kit", b.Post, b.Step, err, drafts(f))
	}

	f.lose["send"] = true
	if _, err := p.Send(ctx, id, time.Time{}, ""); err == nil {
		t.Fatal("a send whose answer was lost said it went")
	}
	if b, _ := p.Store.Brief(id); b.Step != store.StepSending || !b.Out() {
		t.Errorf("after the lost answer the brief says %q", b.Step)
	}
	b, err = p.Send(ctx, id, time.Time{}, "")
	// Kit has a send for now as scheduled for now until it goes: on its
	// way.
	if err != nil || b.Step != store.StepSending || b.Link != "https://ethertimes.kit.com/posts/101" {
		t.Fatalf("brief %q %q, err %v", b.Step, b.Link, err)
	}
	if f.sends != 1 {
		t.Errorf("Kit was asked to send %d times", f.sends)
	}
	// A third press finds it on its way, and sends nothing.
	if b, err := p.Send(ctx, id, time.Time{}, ""); err != nil || !b.Out() || f.sends != 1 {
		t.Errorf("a third press: %v, %d sends", err, f.sends)
	}
	if _, err := p.Draft(ctx, id); err != publish.ErrOut {
		t.Errorf("a brief that is out was drafted again: %v", err)
	}
}

// A send whose answer was lost and that Settle finds sent is in the log
// once, with the Markdown that went out, and a press after it logs
// nothing more.
func TestALostSendIsLoggedOnceFound(t *testing.T) {
	t.Parallel()
	f := newFake()
	p, id := publisher(t, f)
	ctx := context.Background()
	f.lose["send"] = true
	if _, err := p.Send(ctx, id, time.Time{}, ""); err == nil {
		t.Fatal("a send whose answer was lost said it went")
	}
	if all, _ := p.Store.Decisions().All(); len(all) != 0 {
		t.Fatalf("a send not known to have gone is in the log: %+v", all)
	}
	if b, err := p.Settle(ctx, id); err != nil || !b.Out() {
		t.Fatalf("settled %q, err %v", b.Step, err)
	}
	_, _ = p.Send(ctx, id, time.Time{}, "")
	all, _ := p.Store.Decisions().All()
	if len(all) != 1 || all[0].Act != store.ActPublish || !strings.Contains(string(all[0].After), "Fork date set") {
		t.Errorf("the log %+v, want one publish with the Markdown", all)
	}
	if f.sends != 1 {
		t.Errorf("Kit was asked to send %d times", f.sends)
	}
}

// A send to a version of the brief that is not the one there is now
// sends nothing and makes no draft.
func TestAChangedBriefIsNotSent(t *testing.T) {
	t.Parallel()
	f := newFake()
	p, id := publisher(t, f)
	if _, err := p.Send(context.Background(), id, time.Time{}, "0123456789abcdef"); err != publish.ErrChanged {
		t.Fatalf("a changed brief answered %v", err)
	}
	if f.sends != 0 || drafts(f) != 0 {
		t.Errorf("%d sends and %d drafts", f.sends, drafts(f))
	}
}

// A send Kit never took leaves the brief open again, and the next press
// sends it once.
func TestASendKitNeverTookIsSentOnce(t *testing.T) {
	t.Parallel()
	f := newFake()
	p, id := publisher(t, f)
	ctx := context.Background()
	f.refuse["send"] = true
	if _, err := p.Send(ctx, id, now.Add(time.Hour), ""); err == nil {
		t.Fatal("a refused send said it went")
	}
	if b, _ := p.Store.Brief(id); b.Step != store.StepDraft || b.Out() {
		t.Errorf("after a refused send the brief says %q", b.Step)
	}
	b, err := p.Send(ctx, id, now.Add(time.Hour), "")
	if err != nil || b.Step != store.StepScheduled || f.sends != 1 || !b.SendAt.Equal(now.Add(time.Hour)) {
		t.Errorf("brief %q at %v, err %v, %d sends", b.Step, b.SendAt, err, f.sends)
	}
	all, _ := p.Store.Decisions().All()
	if len(all) != 1 || all[0].Act != store.ActPublish || !strings.Contains(string(all[0].After), "Fork date set") {
		t.Errorf("the log %+v, want one publish with the Markdown", all)
	}
}

// A test goes to the subscribers of the test tag only, as a broadcast
// of its own, and a tag Kit does not have says so.
func TestATestGoesToTheTag(t *testing.T) {
	t.Parallel()
	f := newFake()
	p, id := publisher(t, f)
	if err := p.Test(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(f.tests)
	if len(f.tests) != 1 || string(raw) != `[[{"all":[{"ids":[7],"type":"tag"}]}]]` || drafts(f) != 0 || f.sends != 0 {
		t.Errorf("tests %s, %d drafts, %d sends", raw, drafts(f), f.sends)
	}
	// A Kit that drops the filter would send the test to everyone: the
	// test is read back first and not sent.
	f.mu.Lock()
	f.dropFilter = true
	f.mu.Unlock()
	if err := p.Test(context.Background(), id); !errors.Is(err, ErrTestAudience) {
		t.Errorf("a test whose filter Kit dropped answered %v", err)
	}
	f.mu.Lock()
	tests, sends := len(f.tests), f.sends
	f.dropFilter = false
	f.mu.Unlock()
	if tests != 1 || sends != 0 {
		t.Errorf("after a dropped filter Kit sent %d tests and %d briefs", tests, sends)
	}
	p.Service.(*Kit).TestTag = func() string { return "Myself" }
	if err := p.Test(context.Background(), id); err == nil || !strings.Contains(err.Error(), `no tag named "Myself"`) {
		t.Errorf("err %v", err)
	}
}

// The key goes in its header, and a key Kit does not take says where to
// change it.
func TestTheKey(t *testing.T) {
	t.Parallel()
	f := newFake()
	p, id := publisher(t, f)
	p.Service.(*Kit).Key = func() (string, error) { return "wrong", nil }
	if _, err := p.Draft(context.Background(), id); err == nil || !strings.Contains(err.Error(), "Kit API key in Settings") {
		t.Errorf("err %v", err)
	}
}

// Kit's answer that sends a call on elsewhere is not followed, so the key
// never reaches another address.
func TestTheKeyNeverFollowsARedirect(t *testing.T) {
	t.Parallel()
	var reached atomic.Bool
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Store(r.Header.Get("X-Kit-Api-Key") != "")
	}))
	defer elsewhere.Close()
	kit := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer kit.Close()
	k := &Kit{Client: kit.Client(), Base: kit.URL, Key: func() (string, error) { return "kit-key", nil }}
	if _, err := k.Find(context.Background(), "The Ether Times brief 2026-12-11"); err == nil {
		t.Error("a call sent on elsewhere said nothing")
	}
	if reached.Load() {
		t.Error("the key reached the address Kit sent the call on to")
	}
}

func FuzzParse(f *testing.F) {
	f.Add(200, []byte(`{"broadcast":{"id":5,"status":"scheduled","public_url":"https://a.kit.com/p","send_at":"2026-12-11T12:00:00Z"}}`))
	f.Add(422, []byte(`{"errors":["bad\nline"]}`))
	f.Add(200, []byte(`{"broadcast":{"public_url":"javascript:x"}}`))
	f.Fuzz(func(t *testing.T, status int, raw []byte) {
		var answer struct {
			Broadcast *broadcast `json:"broadcast"`
		}
		err := parse(status, raw, &answer)
		if err != nil {
			if strings.ContainsAny(err.Error(), "\n\r") {
				t.Errorf("an error on two lines: %q", err)
			}
			return
		}
		if answer.Broadcast == nil {
			return
		}
		s := stateOf(*answer.Broadcast, now)
		if s.Link != "" && !strings.HasPrefix(s.Link, "https://") {
			t.Errorf("a link that is no web page: %q", s.Link)
		}
	})
}

// Publish pressed, drafts kept and a test sent from several goroutines
// at once still send the brief once and make one draft.
func TestPublishFromSeveralGoroutines(t *testing.T) {
	t.Parallel()
	f := newFake()
	p, id := publisher(t, f)
	var wg sync.WaitGroup
	for g := range 6 {
		wg.Go(func() {
			switch g % 3 {
			case 0:
				_, _ = p.Send(context.Background(), id, time.Time{}, "")
			case 1:
				_, _ = p.Draft(context.Background(), id)
			case 2:
				_ = p.Test(context.Background(), id)
				_, _ = p.Settle(context.Background(), id)
			}
		})
	}
	wg.Wait()
	if f.sends != 1 || drafts(f) != 1 {
		t.Errorf("%d sends, %d drafts", f.sends, drafts(f))
	}
}
