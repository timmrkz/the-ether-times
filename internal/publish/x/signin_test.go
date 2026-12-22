package x

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// The hash of a verifier is RFC 7636's own example, Appendix B, written
// by hand from there.
func TestTheChallengeOfRFC7636sExample(t *testing.T) {
	t.Parallel()
	if got := Challenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Errorf("Challenge gave %q", got)
	}
}

// The page the app opens asks X for exactly what posting needs, sends
// the user back to the one address the console allows, and shows X the
// verifier's hash, never the verifier.
func TestTheSignInPageAsksForWhatPostingNeeds(t *testing.T) {
	t.Parallel()
	s, err := NewSignIn("  client-id ")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Verifier) < 43 || s.State == "" || s.State == s.Verifier {
		t.Fatalf("sign-in %+v", s)
	}
	again, _ := NewSignIn("client-id")
	if again.Verifier == s.Verifier || again.State == s.State {
		t.Error("two sign-ins share their secret words")
	}
	u, err := url.Parse(s.URL())
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if u.Scheme != "https" || u.Host != "x.com" || u.Path != "/i/oauth2/authorize" {
		t.Errorf("the page is %s", u)
	}
	for k, want := range map[string]string{
		"response_type": "code", "client_id": "client-id", "redirect_uri": "http://127.0.0.1:47817/x",
		"scope": "tweet.read tweet.write users.read bookmark.read offline.access", "state": s.State, "code_challenge_method": "S256",
	} {
		if q.Get(k) != want {
			t.Errorf("%s is %q, want %q", k, q.Get(k), want)
		}
	}
	if q.Get("code_challenge") == "" || strings.Contains(s.URL(), s.Verifier) {
		t.Errorf("the page shows %q, and must show the hash and never the verifier", q.Get("code_challenge"))
	}
	if _, err := NewSignIn("not a client id"); err == nil {
		t.Error("a Client ID with spaces was taken")
	}
}

// Only the answer to this sign-in gives its code: another state, a
// cancel or no code is refused.
func TestOnlyThisSignInsAnswerGivesItsCode(t *testing.T) {
	t.Parallel()
	s := SignIn{ClientID: "client-id", Verifier: "v", State: "state-1"}
	back := func(q string) *url.URL { u, _ := url.Parse(Callback + "?" + q); return u }
	if code, err := s.Code(back("state=state-1&code=the-code")); err != nil || code != "the-code" {
		t.Errorf("Code gave %q, %v", code, err)
	}
	for _, q := range []string{
		"state=state-2&code=the-code",
		"code=the-code",
		"state=state-1&error=access_denied",
		"state=state-1",
		"state=state-1&code=a%20b",
	} {
		if code, err := s.Code(back(q)); err == nil {
			t.Errorf("the answer %s gave the code %q", q, code)
		}
	}
	if _, err := (SignIn{}).Code(back("state=&code=the-code")); err == nil {
		t.Error("an answer to no sign-in was taken")
	}
}

// The code becomes the account's tokens once, timed from the clock, and
// the refresh token makes the next pair once. A refresh token X no
// longer takes asks for a new sign-in.
func TestTheCodeAndTheRefreshGiveTokensOnce(t *testing.T) {
	t.Parallel()
	f := &fake{}
	x := client(t, f)
	s, err := NewSignIn("client-id")
	if err != nil {
		t.Fatal(err)
	}
	f.challenge = Challenge(s.Verifier)
	ctx := context.Background()
	got, err := x.Exchange(ctx, s, "the-code")
	if err != nil {
		t.Fatal(err)
	}
	want := Tokens{Access: "good-token", Refresh: "refresh-1", Expires: time.Date(2026, 12, 18, 15, 2, 0, 0, time.UTC), Scope: "tweet.read tweet.write users.read bookmark.read offline.access"}
	if got != want {
		t.Errorf("Exchange gave %+v, want %+v", got, want)
	}
	if _, err := x.Exchange(ctx, s, "the-code"); !errors.Is(err, ErrSignedOut) {
		t.Errorf("a code taken twice gave %v", err)
	}
	if got, err := x.Refresh(ctx, "client-id", "refresh-1"); err != nil || got.Access != "good-token" || got.Refresh != "refresh-2" {
		t.Errorf("Refresh gave %+v, %v", got, err)
	}
	if _, err := x.Refresh(ctx, "client-id", "refresh-1"); !errors.Is(err, ErrSignedOut) {
		t.Errorf("a refresh token used before gave %v", err)
	}
	if len(f.forms) != 4 || f.forms[0].Get("code_verifier") != s.Verifier || f.forms[2].Get("grant_type") != "refresh_token" {
		t.Errorf("X was asked %v", f.forms)
	}
}

// Remove in Settings tells X to take the sign-in's tokens no more, each
// with the app's Client ID, as a public client revokes them.
func TestRevokeTellsXToTakeTheTokenNoMore(t *testing.T) {
	t.Parallel()
	var got []url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Method != http.MethodPost || r.URL.Path != "/2/oauth2/revoke" || r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		got = append(got, r.PostForm)
		_, _ = w.Write([]byte(`{"revoked":true}`))
	}))
	t.Cleanup(srv.Close)
	x := &X{Client: srv.Client(), Base: srv.URL}
	if err := x.Revoke(context.Background(), "client-id", "refresh-1"); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Get("token") != "refresh-1" || got[0].Get("client_id") != "client-id" {
		t.Errorf("X was asked %v", got)
	}
}
