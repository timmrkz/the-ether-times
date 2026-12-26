package x

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"ethertimes/internal/brief"
	"ethertimes/internal/publish"
)

// A post is counted as X counts it, or more, never less, so a post the
// app thinks fits is never refused as too long.
func TestAPostIsCountedAsXCountsIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text string
		want int
	}{
		{"", 0},
		{"Blob fees get a floor", 21},
		{"Line\n\nnext", 10},
		{"Ether’s fee · 3 % lower", 23},
		{"Ends…", 6},
		{"Énergie", 7},
		{"日本", 4},
		{"Up 😀", 5},
		{"See ethereum.org now", 31},
		{"https://a.io", 23},
		{"例え.jp", 23},
		// X counts this link as 23. Counting it as its own 56 cuts a
		// post sooner than X would, never later.
		{"Read https://example.org/a/very/long/path/that/goes/on/and/on", 61},
		{"v1.2.3 and e.g. this", 20},
	} {
		if got := Count(c.text); got != c.want {
			t.Errorf("Count(%q) = %d, want %d", c.text, got, c.want)
		}
	}
}

// A story longer than a post is cut at the last whole word that fits,
// with three dots, as the user chose, and one that fits goes whole.
func TestAStoryTooLongIsCutAtAWholeWord(t *testing.T) {
	t.Parallel()
	headline := "A rollup bridge pauses after a bug report\n\n"
	long := headline + "A researcher reported a flaw in how the bridge checks withdrawal proofs, with working code that shows it. The team paused withdrawals within the hour, says no funds were lost, and will reopen once an outside audit firm has reviewed and signed off on the fix."
	want := headline + "A researcher reported a flaw in how the bridge checks withdrawal proofs, with working code that shows it. The team paused withdrawals within the hour, says no funds were lost, and will reopen once an outside audit firm has reviewed and…"
	if got := Fit(long, Most); got != want {
		t.Errorf("Fit gave\n%q\nwant\n%q", got, want)
	}
	if n := Count(want); n > Most {
		t.Errorf("the cut post weighs %d", n)
	}
	fits := headline + "The teams agreed on the first public testnet."
	if got := Fit(fits, Most); got != fits {
		t.Errorf("a post that fits was changed to %q", got)
	}
	// A comma before the cut goes, the dots stand right after the word.
	comma := strings.Repeat("word ", 54) + "last, and more words after it"
	if got := Fit(comma, Most); !strings.HasSuffix(got, " last…") || Count(got) > Most {
		t.Errorf("Fit gave %q, %d", got, Count(got))
	}
	// One word longer than a post is cut where it runs over.
	word := strings.Repeat("a", 300)
	if got := Fit(word, Most); got != strings.Repeat("a", 278)+"…" {
		t.Errorf("Fit of one long word gave %d letters: %q", len(got), got)
	}
}

// X takes one cashtag in a post, so one with more is no post as it is,
// however short, and its words are never changed for it. A thread's first
// post then names fewer headlines.
func TestAPostWithTwoCashtagsIsNotTaken(t *testing.T) {
	t.Parallel()
	x := &X{}
	one, two := "It lost $12 million in $ETH.", "It lost $ETH and $ARB."
	if x.Takes(one) != nil || !x.Fits(one, false) {
		t.Errorf("one cashtag is refused: %v", x.Takes(one))
	}
	if !errors.Is(x.Takes(two), ErrCashtags) || x.Fits(two, true) || x.Fit(two, true) != two {
		t.Errorf("two cashtags: takes %v, fits %v, as %q", x.Takes(two), x.Fits(two, true), x.Fit(two, true))
	}
	b := brief.Brief{Title: "Monday", Sections: []brief.Section{{Entries: []brief.Entry{{Headline: "$ETH falls"}, {Headline: "Fees fall"}, {Headline: "$ARB too"}}}}}
	first := brief.Thread(b, x.Name(), func(p string) bool { return x.Fits(p, true) })[0]
	if want := "Monday\n\n$ETH falls\nFees fall\n\n3 stories below. Full newsletter: link in bio."; first != want {
		t.Errorf("the first post is %q, want %q", first, want)
	}
}

// fake is X's API as its reference describes it, in memory: the posts it
// took, a post with the same text as one before refused, and a post
// named in lose taken with its answer lost, as a dropped connection
// loses it.
type fake struct {
	mu    sync.Mutex
	posts []post
	reads int
	since []string
	forms []url.Values
	// challenge is the hash of the verifier X was shown at Authorize,
	// and refresh the one refresh token X takes now, the refreshes-th.
	challenge string
	refresh   string
	refreshes int
	lose      map[string]bool
	auth      []string
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	if r.URL.Path == "/2/oauth2/token" {
		f.token(w, r)
		return
	}
	if r.Header.Get("Authorization") != "Bearer good-token" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"title":"Unauthorized","type":"about:blank","status":401,"detail":"Unauthorized"}`))
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/2/tweets":
		var in struct {
			Text  string `json:"text"`
			Reply *struct {
				To string `json:"in_reply_to_tweet_id"`
			} `json:"reply"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		for _, p := range f.posts {
			if p.Text == in.Text {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"detail":"You are not allowed to create a Tweet with duplicate content.","type":"about:blank","title":"Forbidden","status":403}`))
				return
			}
		}
		p := post{ID: fmt.Sprint(1000 + len(f.posts)), Text: in.Text}
		if in.Reply != nil {
			p.Referenced = append(p.Referenced, struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			}{"replied_to", in.Reply.To})
		}
		f.posts = append(f.posts, p)
		if f.lose[in.Text] {
			delete(f.lose, in.Text)
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]string{"id": p.ID, "text": p.Text}})
	case r.Method == http.MethodGet && r.URL.Path == "/2/users/me":
		_, _ = w.Write([]byte(`{"data":{"id":"42","name":"The Ether Times","username":"ethertimes"}}`))
	case r.Method == http.MethodGet && r.URL.Path == "/2/users/42/tweets":
		f.since = append(f.since, r.URL.Query().Get("since_id"))
		since, _ := strconv.Atoi(r.URL.Query().Get("since_id"))
		var page []map[string]any
		meta := map[string]any{}
		for i := len(f.posts) - 1; i >= 0; i-- {
			p := f.posts[i]
			if id, _ := strconv.Atoi(p.ID); id <= since {
				break
			}
			if len(page) == 10 {
				meta["next_token"] = "older"
				break
			}
			f.reads++
			// X writes & as an entity in a post's text, and a word it
			// takes for a link as a link of its own.
			text := strings.ReplaceAll(p.Text, "&", "&amp;")
			text = strings.ReplaceAll(text, "ethereum.org", "https://t.co/Ab12Cd34Ef")
			one := map[string]any{"id": p.ID, "text": text, "referenced_tweets": p.Referenced}
			// It cuts the text of a long post, and gives the whole of
			// it only when it is asked for.
			if letters := []rune(text); len(letters) > Most {
				one["text"] = string(letters[:Most-1]) + "…"
				if strings.Contains(r.URL.Query().Get("tweet.fields"), "note_tweet") {
					one["note_tweet"] = map[string]string{"text": text}
				}
			}
			page = append(page, one)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": page, "meta": meta})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// token is X's token address: a code made for the verifier of the
// sign-in, or the one refresh token it gave last, each taken once.
func (f *fake) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.forms = append(f.forms, r.PostForm)
	good := false
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		good = r.PostForm.Get("code") == "the-code" && r.PostForm.Get("redirect_uri") == "http://127.0.0.1:47817/x" &&
			Challenge(r.PostForm.Get("code_verifier")) == f.challenge
	case "refresh_token":
		good = r.PostForm.Get("refresh_token") == f.refresh && f.refresh != ""
	}
	if !good || r.PostForm.Get("client_id") != "client-id" {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid_grant","error_description":"Value passed for the token was invalid."}`))
		return
	}
	// A code and a refresh token are each taken once, and every answer
	// gives the next refresh token.
	f.challenge = ""
	f.refreshes++
	f.refresh = fmt.Sprint("refresh-", f.refreshes)
	_ = json.NewEncoder(w).Encode(map[string]any{"token_type": "bearer", "expires_in": 7200, "access_token": "good-token",
		"scope": "tweet.read tweet.write users.read bookmark.read offline.access", "refresh_token": f.refresh})
}

func client(t *testing.T, f *fake) *X {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return &X{
		Client: srv.Client(), Base: srv.URL,
		Token: func(context.Context) (string, error) { return "good-token", nil },
		Now:   func() time.Time { return time.Date(2026, 12, 18, 13, 2, 0, 0, time.UTC) },
	}
}

// A thread is each post a reply to the one before, in order, every call
// signed in the account's name.
func TestAThreadIsEachPostAReplyToTheOneBefore(t *testing.T) {
	t.Parallel()
	f := &fake{}
	x := client(t, f)
	ctx := context.Background()
	before := ""
	for _, text := range []string{"Friday's brief", "Fees fall", "Clients ship & test"} {
		id, err := x.Post(ctx, text, before)
		if err != nil {
			t.Fatal(err)
		}
		before = id
	}
	if len(f.posts) != 3 {
		t.Fatalf("X took %d posts, want 3", len(f.posts))
	}
	if len(f.posts[0].Referenced) != 0 || !f.posts[1].repliesTo(f.posts[0].ID) || !f.posts[2].repliesTo(f.posts[1].ID) {
		t.Errorf("posts %+v are not a thread", f.posts)
	}
	for _, a := range f.auth {
		if a != "Bearer good-token" {
			t.Errorf("a call went with %q, not the account's token", a)
		}
	}
}

// A post whose answer was lost is found among the account's posts, by
// its text and the post it answers, so it is never posted twice, and X
// refusing it again as a duplicate says so.
func TestAPostWhoseAnswerWasLostIsFound(t *testing.T) {
	t.Parallel()
	f := &fake{lose: map[string]bool{"Clients ship & test": true, "Read it on ethereum.org": true}}
	x := client(t, f)
	ctx := context.Background()
	first, err := x.Post(ctx, "Friday's brief", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.Post(ctx, "Clients ship & test", first); err == nil || errors.Is(err, publish.ErrNotOut) {
		t.Fatalf("a lost answer gave %v, want one that leaves open whether the post is out", err)
	}
	if _, err := x.Post(ctx, "Clients ship & test", first); !errors.Is(err, ErrDuplicate) || !errors.Is(err, publish.ErrNotOut) {
		t.Errorf("posting again gave %v, want ErrDuplicate, a refusal", err)
	}
	got, _, err := x.Find(ctx, "Clients ship & test", first)
	if err != nil || got != "1001" {
		t.Errorf("Find gave %q, %v, want 1001", got, err)
	}
	if got, _, err := x.Find(ctx, "Clients ship & test", "999"); err != nil || got != "" {
		t.Errorf("a post answering another post was found: %q, %v", got, err)
	}
	if got, _, err := x.Find(ctx, "Never posted", ""); err != nil || got != "" {
		t.Errorf("a post never made was found: %q, %v", got, err)
	}
	if len(f.posts) != 2 {
		t.Errorf("X holds %d posts, want 2", len(f.posts))
	}
	if len(f.since) == 0 || f.since[0] != first {
		t.Errorf("a reply was looked for since %q, want since the post it answers, %s", f.since, first)
	}
	// A post with a word X took for a link: X's text is not the text
	// posted, and the post is still found, a reply by its place in the
	// thread and a first post by its other words.
	if _, err := x.Post(ctx, "Read it on ethereum.org", "1001"); err == nil {
		t.Fatal("a lost answer was taken as a post made")
	}
	if got, _, err := x.Find(ctx, "Read it on ethereum.org", "1001"); err != nil || got != "1002" {
		t.Errorf("Find of a reply with a link word gave %q, %v, want 1002", got, err)
	}
	g := &fake{lose: map[string]bool{"Brief\n\nSee ethereum.org": true}}
	y := client(t, g)
	if _, err := y.Post(ctx, "Brief\n\nSee ethereum.org", ""); err == nil {
		t.Fatal("a lost answer was taken as a post made")
	}
	if got, _, err := y.Find(ctx, "Brief\n\nSee ethereum.org", ""); err != nil || got != "1000" {
		t.Errorf("Find of a first post with a link word gave %q, %v, want 1000", got, err)
	}
	if got, _, err := y.Find(ctx, "Brief\n\nSee another page", ""); err != nil || got != "" {
		t.Errorf("a first post with other words was found: %q, %v", got, err)
	}
}

// A first post longer than 280 whose answer was lost is found by all its
// words, so its thread goes on under it and it is posted once. Another
// that starts with the same 280 letters is not taken for it.
func TestALongFirstPostWhoseAnswerWasLostIsFound(t *testing.T) {
	t.Parallel()
	long := "Friday's brief\n\n" + strings.Repeat("Clients ship & test the next upgrade\n", 11) + "\n11 stories below."
	f := &fake{lose: map[string]bool{long: true}}
	x := client(t, f)
	ctx := context.Background()
	if _, err := x.Post(ctx, long, ""); err == nil {
		t.Fatal("a lost answer was taken as a post made")
	}
	if got, _, err := x.Find(ctx, long+" More.", ""); err != nil || got != "" {
		t.Errorf("a longer post was taken for it: %q, %v", got, err)
	}
	first, _, err := x.Find(ctx, long, "")
	if err != nil || first != "1000" {
		t.Fatalf("Find gave %q, %v, want 1000", first, err)
	}
	if _, err := x.Post(ctx, "Fees fall", first); err != nil {
		t.Fatal(err)
	}
	if len(f.posts) != 2 || !f.posts[1].repliesTo(first) {
		t.Errorf("X holds %+v, want the first post once and a reply to it", f.posts)
	}
}

// A sign-in X does not take says where to fix it, and the token never
// follows a redirect to another address.
func TestTheKeysAndARedirect(t *testing.T) {
	t.Parallel()
	f := &fake{}
	x := client(t, f)
	x.Token = func(context.Context) (string, error) { return "old-token", nil }
	if _, err := x.Post(context.Background(), "Hello", ""); !errors.Is(err, ErrSignedOut) {
		t.Errorf("a token X does not take gave %v", err)
	}
	var elsewhere []string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere = append(elsewhere, r.Header.Get("Authorization"))
	}))
	t.Cleanup(other.Close)
	moved := httptest.NewServer(http.RedirectHandler(other.URL+"/2/tweets", http.StatusTemporaryRedirect))
	t.Cleanup(moved.Close)
	y := client(t, f)
	y.Base = moved.URL
	if _, err := y.Post(context.Background(), "Hello", ""); err == nil {
		t.Error("a redirected post was taken as made")
	}
	if len(elsewhere) != 0 {
		t.Errorf("the call with the token went on to another address: %q", elsewhere)
	}
}

// An ID from X is a number, or the answer is not taken: an ID goes into
// an address and into the brief.
func TestAnIDThatIsNoNumberIsRefused(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":"../users/42","text":"Hello"}}`))
	}))
	t.Cleanup(srv.Close)
	x := &X{Client: srv.Client(), Base: srv.URL, Token: func(context.Context) (string, error) { return "t", nil }}
	if id, err := x.Post(context.Background(), "Hello", ""); err == nil {
		t.Errorf("the ID %q was taken", id)
	}
}

// A post that is no number is never sent on to X, neither as the post a
// reply answers nor as the account read from X's answer, and no call goes
// out with it in its address.
func TestNoCallCarriesAnIDThatIsNoNumber(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/2/users/me" {
			_, _ = w.Write([]byte(`{"data":{"id":"42/../../2/tweets"}}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":"1000","text":"Hello"}}`))
	}))
	t.Cleanup(srv.Close)
	x := &X{Client: srv.Client(), Base: srv.URL, Token: func(context.Context) (string, error) { return "t", nil }}
	ctx := context.Background()
	if _, err := x.Post(ctx, "Hello", "../users/42"); err == nil {
		t.Error("a reply to an ID that is no number was taken")
	}
	if _, _, err := x.Find(ctx, "Hello", "../users/42"); err == nil {
		t.Error("a reply to an ID that is no number was looked for")
	}
	mu.Lock()
	if len(paths) != 0 {
		t.Errorf("calls went out for an ID that is no number: %q", paths)
	}
	mu.Unlock()
	if _, _, err := x.Find(ctx, "Hello", ""); err == nil {
		t.Error("an account that is no number was taken")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(paths) != 1 || paths[0] != "/2/users/me" {
		t.Errorf("calls %q, want only /2/users/me", paths)
	}
}

// An answer larger than any X gives is not read on, however it goes.
func TestAnAnswerTooLargeIsRefused(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":"1000","text":"` + strings.Repeat("a", answerMost) + `"}}`))
	}))
	t.Cleanup(srv.Close)
	x := &X{Client: srv.Client(), Base: srv.URL, Token: func(context.Context) (string, error) { return "t", nil }}
	if id, err := x.Post(context.Background(), "Hello", ""); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("an answer over %d bytes gave %q, %v", answerMost, id, err)
	}
}

// A post not found is surely not there only when X named no older post
// past the ones it gave, those since the post it answers for a reply.
func TestAPostNotFoundIsNotThereOnceAllWereSeen(t *testing.T) {
	t.Parallel()
	f := &fake{}
	x := client(t, f)
	var last string
	for i := range 12 {
		if i == 10 {
			if _, all, err := x.Find(t.Context(), "Never posted", ""); err != nil || !all {
				t.Errorf("of 10 posts all seen %v, %v, want them all", all, err)
			}
		}
		id, err := x.Post(t.Context(), fmt.Sprint("Post ", i), "")
		if err != nil {
			t.Fatal(err)
		}
		last = id
	}
	if _, all, err := x.Find(t.Context(), "Post 0", ""); err != nil || all {
		t.Errorf("of 12 posts all seen %v, %v, want the older ones left open", all, err)
	}
	if _, all, err := x.Find(t.Context(), "Never posted", last); err != nil || !all {
		t.Errorf("since the last post all seen %v, %v, want them all", all, err)
	}
}

// A post X refuses for its length is told apart from other refusals,
// so the thread can post it short, and keeps X's words.
func TestALongPostRefusedIsToldApart(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		status  int
		body    string
		tooLong bool
	}{
		{400, `{"detail":"Your Tweet text is too long. For more information on how Twitter determines text length see https://github.com/twitter/twitter-text.","title":"Invalid Request"}`, true},
		{403, `{"errors":[{"message":"Tweet needs to be a bit shorter."}]}`, true},
		{403, `{"detail":"You are not permitted to perform this action.","title":"Forbidden"}`, false},
		{400, `{"errors":[{"message":"Invalid reply"}]}`, false},
		{500, `{"detail":"text too long to log"}`, false},
	} {
		err := parse(c.status, []byte(c.body), nil)
		if errors.Is(err, ErrTooLong) != c.tooLong || !strings.HasPrefix(err.Error(), "X says: ") {
			t.Errorf("%d %s gave %v", c.status, c.body, err)
		}
	}
}

// FuzzParse holds parse to its promise on any answer: an error or a
// value, never a panic, and X's words on one line of at most 300 letters.
func FuzzParse(f *testing.F) {
	for _, seed := range []struct {
		status int
		body   string
	}{
		{201, `{"data":{"id":"1000","text":"Hello"}}`},
		{200, `{"data":[{"id":"1","text":"a &amp; b","referenced_tweets":[{"type":"replied_to","id":"0"}]}]}`},
		{403, `{"detail":"You are not allowed to create a Tweet with duplicate content.","title":"Forbidden"}`},
		{402, `{"title":"Payment Required","detail":"Your account has no credits left.\nTop up."}`},
		{400, `{"errors":[{"message":"Invalid reply"}]}`},
		{400, `{"detail":"Your Tweet text is too long.","title":"Invalid Request"}`},
		{400, `{"error":"invalid_grant","error_description":"Value passed for the token was invalid."}`},
		{429, ``},
		{500, `<html>`},
		{200, `{"data":`},
	} {
		f.Add(seed.status, []byte(seed.body))
	}
	f.Fuzz(func(t *testing.T, status int, raw []byte) {
		var into struct {
			Data *post `json:"data"`
		}
		err := parse(status, raw, &into)
		if err != nil && (strings.ContainsAny(err.Error(), "\n\r") || len([]rune(err.Error())) > 320) {
			t.Errorf("parse said %q", err)
		}
	})
}

// X as a network of publish: a post costs a post, or a post with a link
// when X may take a word in it for one, and a look up the account and
// the ten posts it reads.
func TestXIsANetworkThatSaysWhatAPostCosts(t *testing.T) {
	t.Parallel()
	x := &X{}
	if x.Name() != "x" || x.Cost("Fees fall on rollups.") != PostCost || x.Cost("Read ethereum.org first.") != LinkPostCost {
		t.Errorf("X is %q, a post costs %d, one with a link %d", x.Name(), x.Cost("Fees fall on rollups."), x.Cost("Read ethereum.org first."))
	}
	if x.FindCost() != LookupCost+10*ReadCost {
		t.Errorf("a look up costs %d", x.FindCost())
	}
	long := strings.Repeat("word ", 80)
	if x.Fits(long, false) || !x.Fits(x.Fit(long, false), false) || x.Fit("short", false) != "short" {
		t.Errorf("a long post fits %v, cut %q", x.Fits(long, false), x.Fit(long, false))
	}
	if !x.Fits(long, true) || x.Fit(long, true) != long {
		t.Errorf("a long post for an account that pays for long posts fits %v, cut %q", x.Fits(long, true), x.Fit(long, true))
	}
}

// A post's page is made only from an ID of the shape X gives, so an ID
// read back from a brief file never makes a link to anywhere else.
func TestLinkOnlyForAnIDXGives(t *testing.T) {
	for id, want := range map[string]string{
		"1869912345678901234":   "https://x.com/i/status/1869912345678901234",
		"":                      "",
		"12/../../evil":         "",
		"123456789012345678901": "",
	} {
		if got := Link(id); got != want {
			t.Errorf("Link(%q) = %q, want %q", id, got, want)
		}
	}
}
