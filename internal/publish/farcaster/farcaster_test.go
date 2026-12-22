package farcaster

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

// fake is Neynar as its API reference of 2 December 2026 says it
// answers: the key checked on every call, a signer approved for account
// 42 or one waiting for approval, casts kept with their parent and
// channel, a cast asked for again with the same idempotency key taken
// once, and the account's casts newest first.
type fake struct {
	mu    sync.Mutex
	keys  []string
	casts []sent
	// lose takes a cast of these words and answers as if the line broke.
	lose map[string]bool
	// other is a cast of another account the feed shows, as a feed of a
	// user never would, to be sure it is never taken for the account's.
	other *sent
	// more says the feed has casts older than those it gives.
	more bool
}

// sent is a cast the fake took.
type sent struct {
	Hash    string
	Text    string
	Parent  string
	Channel string
	Idem    string
	FID     int64
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.keys = append(f.keys, r.Header.Get("x-api-key"))
	if r.Header.Get("x-api-key") != "good-key" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"Invalid API key"}`))
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v2/farcaster/signer":
		switch r.URL.Query().Get("signer_uuid") {
		case "good-signer":
			_, _ = w.Write([]byte(`{"signer_uuid":"good-signer","public_key":"0xab","status":"approved","fid":42}`))
		case "waiting-signer":
			_, _ = w.Write([]byte(`{"signer_uuid":"waiting-signer","public_key":"0xab","status":"pending_approval"}`))
		case "revoked-signer":
			_, _ = w.Write([]byte(`{"signer_uuid":"revoked-signer","public_key":"0xab","status":"revoked","fid":42}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Signer not found"}`))
		}
	case r.Method == http.MethodPost && r.URL.Path == "/v2/farcaster/cast":
		f.cast(w, r)
	case r.Method == http.MethodGet && r.URL.Path == "/v2/farcaster/feed/user/casts":
		f.feed(w, r)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fake) cast(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Signer  string `json:"signer_uuid"`
		Text    string `json:"text"`
		Idem    string `json:"idem"`
		Parent  string `json:"parent"`
		Channel string `json:"channel_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if in.Signer == "waiting-signer" {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Signer is not approved","code":"SignerNotApproved"}`))
		return
	}
	if in.Parent != "" && in.Channel != "" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"A cast answers a cast or goes into a channel, not both"}`))
		return
	}
	if len(in.Text) > Long {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"text > 1024 bytes"}`))
		return
	}
	var c sent
	found := false
	for _, before := range f.casts {
		if before.Idem == in.Idem {
			c, found = before, true
		}
	}
	if !found {
		c = sent{Hash: fmt.Sprintf("0x%040x", 1000+len(f.casts)), Text: in.Text, Parent: in.Parent, Channel: in.Channel, Idem: in.Idem, FID: 42}
		f.casts = append(f.casts, c)
	}
	if f.lose[in.Text] {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "cast": map[string]any{"hash": strings.ToUpper(c.Hash[2:]), "author": map[string]any{"fid": c.FID}, "text": c.Text}})
}

func (f *fake) feed(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("fid") != "42" || q.Get("include_replies") != "true" || q.Get("limit") != strconv.Itoa(looked) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"not the feed the app asks for"}`))
		return
	}
	all := slices.Clone(f.casts)
	if f.other != nil {
		// The newest, so the account's own cast is found only past it.
		all = append(all, *f.other)
	}
	var out []map[string]any
	for i := len(all) - 1; i >= 0; i-- {
		c := all[i]
		var parent any
		if c.Parent != "" {
			parent = c.Parent
		}
		out = append(out, map[string]any{"hash": c.Hash, "text": c.Text, "parent_hash": parent, "author": map[string]any{"fid": c.FID}})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"casts": out, "next": map[string]any{"cursor": map[bool]any{true: "older"}[f.more]}})
}

func client(t *testing.T, f *fake) *Farcaster {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return &Farcaster{
		Client: srv.Client(), Base: srv.URL,
		Key:     func() (string, error) { return "good-key", nil },
		Signer:  func() (string, error) { return "good-signer", nil },
		Channel: func() string { return "/ethereum" },
	}
}

// A thread's first cast goes into the channel, and each cast after it
// answers the one before, in no channel, every call with the key.
func TestAThreadStartsInTheChannelAndEachCastAnswersTheOneBefore(t *testing.T) {
	t.Parallel()
	f := &fake{}
	fc := client(t, f)
	ctx := context.Background()
	before := ""
	var hashes []string
	for _, text := range []string{"Friday's brief", "Fees fall", "Clients ship & test"} {
		hash, err := fc.Post(ctx, text, before)
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, hash)
		before = hash
	}
	if len(f.casts) != 3 {
		t.Fatalf("Neynar took %d casts, want 3", len(f.casts))
	}
	if f.casts[0].Channel != "ethereum" || f.casts[0].Parent != "" {
		t.Errorf("the first cast went to channel %q, answering %q, want /ethereum and none", f.casts[0].Channel, f.casts[0].Parent)
	}
	for i := 1; i < 3; i++ {
		if f.casts[i].Parent != hashes[i-1] || f.casts[i].Channel != "" {
			t.Errorf("cast %d answers %q in channel %q, want %q in none", i, f.casts[i].Parent, f.casts[i].Channel, hashes[i-1])
		}
	}
	for _, h := range hashes {
		if !strings.HasPrefix(h, "0x") || strings.ToLower(h) != h {
			t.Errorf("hash %q is not written one way", h)
		}
	}
	for _, k := range f.keys {
		if k != "good-key" {
			t.Errorf("a call went with key %q", k)
		}
	}
}

// With no channel set, the first cast goes to the account's own feed,
// and a channel that is no channel's name is never sent.
func TestAChannelIsOnlySentWhenItIsOne(t *testing.T) {
	t.Parallel()
	f := &fake{}
	fc := client(t, f)
	fc.Channel = func() string { return "" }
	if _, err := fc.Post(context.Background(), "Friday's brief", ""); err != nil {
		t.Fatal(err)
	}
	if f.casts[0].Channel != "" {
		t.Errorf("the first cast went to channel %q with none set", f.casts[0].Channel)
	}
	fc.Channel = func() string { return "/Not a channel?x=1" }
	if _, err := fc.Post(context.Background(), "Saturday's brief", ""); err == nil || !strings.Contains(err.Error(), "Settings") {
		t.Errorf("a channel that is none gave %v", err)
	}
	if len(f.casts) != 1 {
		t.Errorf("Neynar took %d casts, want 1", len(f.casts))
	}
}

// A cast whose answer was lost is found among the account's casts by
// its words and the cast it answers, and asked for again it is taken
// once, by its idempotency key, so it never goes out twice.
func TestACastWhoseAnswerWasLostIsFoundAndNeverCastTwice(t *testing.T) {
	t.Parallel()
	f := &fake{lose: map[string]bool{"Clients ship & test": true}}
	fc := client(t, f)
	ctx := context.Background()
	first, err := fc.Post(ctx, "Friday's brief", "")
	if err != nil {
		t.Fatal(err)
	}
	f.other = &sent{Hash: fmt.Sprintf("0x%040x", 9), Text: "Clients ship & test", Parent: first, FID: 7}
	if _, err := fc.Post(ctx, "Clients ship & test", first); err == nil {
		t.Fatal("a lost answer was taken as a cast made")
	}
	got, _, err := fc.Find(ctx, "Clients ship  &  test\n", first)
	if err != nil || got != f.casts[1].Hash {
		t.Errorf("Find gave %q, %v, want %s", got, err, f.casts[1].Hash)
	}
	if got, _, err := fc.Find(ctx, "Clients ship & test", ""); err != nil || got != "" {
		t.Errorf("a cast answering another was found as a first cast: %q, %v", got, err)
	}
	// A cast not found is surely not there when the feed goes back to the
	// cast it answers, or has none older.
	for _, c := range []struct {
		parent    string
		more, all bool
	}{{first, true, true}, {"", false, true}, {"", true, false}} {
		f.more = c.more
		if got, all, err := fc.Find(ctx, "Never cast", c.parent); err != nil || got != "" || all != c.all {
			t.Errorf("a cast never made, answering %q, gave %q, all seen %v, %v, want %v", c.parent, got, all, err, c.all)
		}
	}
	if got, _, err := fc.Find(ctx, "Friday's brief", ""); err != nil || got != first {
		t.Errorf("the first cast was found as %q, %v, want %s", got, err, first)
	}
	delete(f.lose, "Clients ship & test")
	again, err := fc.Post(ctx, "Clients ship & test", first)
	if err != nil || again != f.casts[1].Hash || len(f.casts) != 2 {
		t.Errorf("casting again gave %q, %v with %d casts, want the same cast and 2", again, err, len(f.casts))
	}
	if idem("a", "b") == idem("a", "c") || idem("a", "") == idem("b", "") || len(idem("a", "")) != 16 {
		t.Errorf("idempotency keys %q %q %q do not tell casts apart", idem("a", "b"), idem("a", "c"), idem("a", ""))
	}
}

// A signer the user has not approved says where to approve it, when
// casting and when looking a cast up.
func TestASignerNotApprovedSaysWhereToApproveIt(t *testing.T) {
	t.Parallel()
	f := &fake{}
	fc := client(t, f)
	fc.Signer = func() (string, error) { return "waiting-signer", nil }
	ctx := context.Background()
	if _, err := fc.Post(ctx, "Friday's brief", ""); !errors.Is(err, ErrNotApproved) {
		t.Errorf("a cast by a signer not approved gave %v", err)
	}
	if _, _, err := fc.Find(ctx, "Friday's brief", ""); !errors.Is(err, ErrNotApproved) {
		t.Errorf("a look up by a signer not approved gave %v", err)
	}
	if !strings.Contains(ErrNotApproved.Error(), "developer portal") {
		t.Errorf("ErrNotApproved says %q", ErrNotApproved)
	}
	// Taken back, a signer keeps its account, and is still refused.
	fc.Signer = func() (string, error) { return "revoked-signer", nil }
	if _, _, err := fc.Find(ctx, "Friday's brief", ""); !errors.Is(err, ErrNotApproved) {
		t.Errorf("a look up by a signer taken back gave %v", err)
	}
	// One Neynar does not know is told apart: approving it would not help.
	fc.Signer = func() (string, error) { return "mistyped", nil }
	if _, _, err := fc.Find(ctx, "Friday's brief", ""); err == nil || errors.Is(err, ErrNotApproved) || !strings.Contains(err.Error(), "under Keys") {
		t.Errorf("a look up by a signer Neynar does not know gave %v", err)
	}
	if len(f.casts) != 0 {
		t.Errorf("Neynar took %d casts", len(f.casts))
	}
}

// A key Neynar does not take says where to fix it, and the key never
// follows a redirect to another address.
func TestTheKeyAndARedirect(t *testing.T) {
	t.Parallel()
	f := &fake{}
	fc := client(t, f)
	fc.Key = func() (string, error) { return "bad-key", nil }
	if _, err := fc.Post(context.Background(), "Hello", ""); err == nil || !strings.Contains(err.Error(), "Neynar API key in Settings") {
		t.Errorf("a bad key gave %v", err)
	}
	var elsewhere []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere = append(elsewhere, r.Header.Get("x-api-key"))
	}))
	t.Cleanup(other.Close)
	moved := httptest.NewServer(http.RedirectHandler(other.URL+"/v2/farcaster/cast", http.StatusTemporaryRedirect))
	t.Cleanup(moved.Close)
	y := client(t, f)
	y.Base = moved.URL
	if _, err := y.Post(context.Background(), "Hello", ""); err == nil {
		t.Error("a redirected cast was taken as made")
	}
	if len(elsewhere) != 0 {
		t.Errorf("the call with the key went on to another address: %q", elsewhere)
	}
}

// A Neynar that cannot be reached says so without the address called,
// which holds the signer, so the signer never reaches a thread's line,
// a toast or the log.
func TestNeynarOutOfReachNeverNamesTheSigner(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.NotFoundHandler())
	gone := srv.URL
	srv.Close()
	fc := client(t, &fake{})
	fc.Base = gone
	fc.Signer = func() (string, error) { return "SECRET-SIGNER-UUID", nil }
	ctx := context.Background()
	_, _, err := fc.Find(ctx, "Friday's brief", "")
	if err == nil || strings.Contains(err.Error(), "SECRET-SIGNER-UUID") || !strings.Contains(err.Error(), "could not be reached") {
		t.Errorf("a Neynar out of reach gave %v", err)
	}
	if _, err := fc.Post(ctx, "Friday's brief", ""); err == nil || strings.Contains(err.Error(), "SECRET-SIGNER-UUID") {
		t.Errorf("a cast to a Neynar out of reach gave %v", err)
	}
}

// A reply to something that is no cast's hash is refused before any
// call, and a cast too long for Neynar is told apart, so publish.Share
// casts it again cut.
func TestWhatNeynarCannotTakeIsToldApart(t *testing.T) {
	t.Parallel()
	f := &fake{}
	fc := client(t, f)
	ctx := context.Background()
	for _, bad := range []string{"1000", "0x12", "../v2/farcaster/signer", "0x" + strings.Repeat("g", 40)} {
		if _, err := fc.Post(ctx, "Hello", bad); err == nil {
			t.Errorf("a reply to %q was cast", bad)
		}
		if _, _, err := fc.Find(ctx, "Hello", bad); err == nil {
			t.Errorf("a reply to %q was looked up", bad)
		}
	}
	if len(f.keys) != 0 {
		t.Errorf("%d calls went to Neynar for casts that are none", len(f.keys))
	}
	if _, err := fc.Post(ctx, strings.Repeat("a", Long+1), ""); !errors.Is(err, ErrTooLong) {
		t.Errorf("a cast too long gave %v, want ErrTooLong", err)
	}
	if err := parse(http.StatusInternalServerError, []byte(`{"message":"text > 320 bytes"}`), nil); !errors.Is(err, ErrTooLong) {
		t.Errorf("the node's own words passed on gave %v, want ErrTooLong", err)
	}
	if err := parse(http.StatusBadRequest, []byte(`{"message":"Duplicate cast","code":"DuplicateCast"}`), nil); !errors.Is(err, ErrDuplicate) {
		t.Errorf("a duplicate gave %v, want ErrDuplicate", err)
	}
}

// A cast too long is cut by bytes at the last whole word that fits and
// ended in three dots, never inside a letter, and one that fits is left
// whole.
func TestACastTooLongIsCutAtAWholeWord(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text string
		most int
		want string
	}{
		{"Fees fall", Most, "Fees fall"},
		{"Fees fall on rollups, again", 20, "Fees fall on…"},
		{"Grüße aus Köln für alle", 18, "Grüße aus…"},
		{"Supercalifragilistic", 10, "Superca…"},
		{"ÄÄÄÄÄÄ", 8, "ÄÄ…"},
		{"word", 2, ""},
	} {
		got := Fit(c.text, c.most)
		if got != c.want {
			t.Errorf("Fit(%q, %d) = %q, want %q", c.text, c.most, got, c.want)
		}
		if len(got) > c.most || !utf8.ValidString(got) {
			t.Errorf("Fit(%q, %d) = %q, %d bytes", c.text, c.most, got, len(got))
		}
	}
}

// Farcaster as a network of publish: casts cost no budget of the app's,
// and a cast fits by Farcaster's bytes, long or not.
func TestFarcasterIsANetworkThatFitsByBytes(t *testing.T) {
	t.Parallel()
	fc := &Farcaster{}
	if fc.Name() != "farcaster" || fc.Title() != "Farcaster" || fc.Cost("Fees fall") != 0 || fc.FindCost() != 0 {
		t.Errorf("Farcaster is %q %q, a cast costs %d, a look up %d", fc.Name(), fc.Title(), fc.Cost("Fees fall"), fc.FindCost())
	}
	long := strings.Repeat("Gebühr ", 60)
	if fc.Fits(long, false) || !fc.Fits(fc.Fit(long, false), false) || fc.Fit("short", false) != "short" {
		t.Errorf("a long cast fits %v, cut %q", fc.Fits(long, false), fc.Fit(long, false))
	}
	if !fc.Fits(long, true) || fc.Fit(long, true) != long {
		t.Errorf("a long cast fits %v as a long cast, cut %q", fc.Fits(long, true), fc.Fit(long, true))
	}
}

// FuzzParse holds parse to its promise on any answer: an error or a
// value, never a panic, and Neynar's words on one line of at most 300
// letters.
func FuzzParse(f *testing.F) {
	for _, seed := range []struct {
		status int
		body   string
	}{
		{200, `{"success":true,"cast":{"hash":"0x71d5225f77e0164388b1d4c120825f3a2c1f131c","author":{"fid":42},"text":"Hello"}}`},
		{200, `{"casts":[{"hash":"0x71d5225f77e0164388b1d4c120825f3a2c1f131c","text":"a","parent_hash":null,"author":{"fid":42}}],"next":{"cursor":null}}`},
		{200, `{"signer_uuid":"x","status":"approved","fid":42}`},
		{400, `{"message":"Text is too long","code":"InvalidField","property":"text"}`},
		{500, `{"message":"text > 320 bytes"}`},
		{404, `{"message":"Signer not found","code":"NotFound"}`},
		{403, `{"message":"Signer is not approved\nApprove it","code":"SignerNotApproved"}`},
		{409, `{"message":"Duplicate idempotency key"}`},
		{401, `{"message":"Invalid API key"}`},
		{429, ``},
		{500, `<html>`},
		{200, `{"cast":`},
	} {
		f.Add(seed.status, []byte(seed.body))
	}
	f.Fuzz(func(t *testing.T, status int, raw []byte) {
		var into struct {
			Cast  *cast  `json:"cast"`
			Casts []cast `json:"casts"`
		}
		err := parse(status, raw, &into)
		if err != nil && (strings.ContainsAny(err.Error(), "\n\r") || len([]rune(err.Error())) > 320) {
			t.Errorf("parse said %q", err)
		}
	})
}

// A cast's page is made only from a hash as Post gives it, whole, in
// small letters, after 0x, so a hash read back from a brief file never
// makes a link to anywhere else.
func TestLinkOnlyForAHashPostGives(t *testing.T) {
	hash := "0x0123456789abcdef0123456789abcdef01234567"
	for id, want := range map[string]string{
		hash:     "https://explorer.neynar.com/" + hash,
		hash[2:]: "",
		"0x0123456789ABCDEF0123456789abcdef01234567": "",
		"0x1": "",
		"":    "",
	} {
		if got := Link(id); got != want {
			t.Errorf("Link(%q) = %q, want %q", id, got, want)
		}
	}
}
