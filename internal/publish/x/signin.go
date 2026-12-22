package x

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// How the user signs in to X once, so the app posts in their account's
// name: OAuth 2.0's authorization code flow with PKCE, as X asks of a
// Native App, a public client with no secret. The app opens Authorize in
// the browser, X sends the user back to Callback with a code, and the
// code becomes an access token good for two hours and a refresh token
// that makes the next pair, once. See
// docs/decisions/2026-12-18-each-brief-a-thread-on-x.md.

// Authorize is X's page where the user lets the app post.
const Authorize = "https://x.com/i/oauth2/authorize"

// Callback is where X sends the user back, on the Mac itself. It is
// written in the app's user authentication settings in console.x.com,
// and X takes it only exactly so. X asks for 127.0.0.1 over localhost.
const Callback = "http://127.0.0.1:47817/x"

// Scopes are what the app asks to do: read and write posts, know which
// account signed in, read the posts it bookmarked, and refresh its token
// without asking again.
const Scopes = "tweet.read tweet.write users.read " + bookmarkRead + " offline.access"

// bookmarkRead is the scope that reads the account's bookmarks, asked
// for since 22 December 2026, so a sign-in from before has none.
const bookmarkRead = "bookmark.read"

// ErrSignedOut is a sign-in X no longer takes, or none at all.
var ErrSignedOut = errors.New("X did not take the sign-in. Connect X again in Settings")

// SignIn is one sign-in under way: the app's client ID, the secret word
// only the app knows, whose hash goes to X first, and the word that ties
// X's answer to this sign-in.
type SignIn struct {
	ClientID, Verifier, State string
}

// NewSignIn starts a sign-in for the app clientID, with words from the
// system's random source.
func NewSignIn(clientID string) (SignIn, error) {
	clientID = strings.TrimSpace(clientID)
	if !tokenLike.MatchString(clientID) {
		return SignIn{}, errors.New("that does not look like a Client ID. Copy the OAuth 2.0 Client ID from console.x.com, under your app's keys and tokens")
	}
	return SignIn{ClientID: clientID, Verifier: randomWord(), State: randomWord()}, nil
}

// randomWord is 43 letters of base64url from 32 random bytes, as long as
// RFC 7636 asks a verifier to be at least.
func randomWord() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Challenge is the hash of verifier X is shown first, S256 in RFC 7636.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// URL is the page of X's the app opens for the user to let it post.
func (s SignIn) URL() string {
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {s.ClientID},
		"redirect_uri":          {Callback},
		"scope":                 {Scopes},
		"state":                 {s.State},
		"code_challenge":        {Challenge(s.Verifier)},
		"code_challenge_method": {"S256"},
	}
	return Authorize + "?" + q.Encode()
}

// Code is the code X sent the user back with, read from back, the
// address Callback was opened at. An answer with another state is not
// this sign-in's, and is refused.
func (s SignIn) Code(back *url.URL) (string, error) {
	q := back.Query()
	if q.Get("state") != s.State || s.State == "" {
		return "", errors.New("X sent back a sign-in this app did not start. Connect X again in Settings")
	}
	if e := q.Get("error"); e != "" {
		if e == "access_denied" {
			return "", errors.New("the sign-in to X was cancelled")
		}
		return "", fmt.Errorf("X did not sign in: %s", e)
	}
	code := q.Get("code")
	if !tokenLike.MatchString(code) {
		return "", errors.New("X sent back no code to sign in with")
	}
	return code, nil
}

// Tokens are what a sign-in gives: the access token calls are made with,
// until Expires, the refresh token that makes the next pair once, and
// what X lets them do.
type Tokens struct {
	Access, Refresh string
	Expires         time.Time
	Scope           string
}

// tokenLike is a token, a code or a client ID as OAuth writes them.
var tokenLike = regexp.MustCompile(`^[A-Za-z0-9._~+/=-]{1,1000}$`)

// longest is the longest X is believed to keep a token good, so a
// number in an answer cannot make a token last for ever.
const longest = 24 * time.Hour

// Exchange turns the code X sent back for the sign-in s into tokens.
func (x *X) Exchange(ctx context.Context, s SignIn, code string) (Tokens, error) {
	return x.token(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {Callback},
		"code_verifier": {s.Verifier},
		"client_id":     {s.ClientID},
	})
}

// Refresh makes a new pair of tokens from refresh, which X then takes no
// more: the new refresh token is to be kept before the access token is
// used.
func (x *X) Refresh(ctx context.Context, clientID, refresh string) (Tokens, error) {
	return x.token(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refresh},
		"client_id":     {clientID},
	})
}

// Revoke tells X to take token, a refresh or an access token of the app
// clientID, no more, so a copy of the sign-in left in a backup posts
// nothing. X answers 200 for a token it knew and for one it did not.
func (x *X) Revoke(ctx context.Context, clientID, token string) error {
	form := url.Values{"token": {token}, "client_id": {clientID}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, x.address("/2/oauth2/revoke", nil), strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return x.do(req, nil)
}

// token asks X's token address for tokens with form.
func (x *X) token(ctx context.Context, form url.Values) (Tokens, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, x.address("/2/oauth2/token", nil), strings.NewReader(form.Encode()))
	if err != nil {
		return Tokens{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var answer struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Expires int64  `json:"expires_in"`
		Scope   string `json:"scope"`
	}
	if err := x.do(req, &answer); err != nil {
		return Tokens{}, err
	}
	if !tokenLike.MatchString(answer.Access) || !tokenLike.MatchString(answer.Refresh) {
		return Tokens{}, errors.New("X signed in and gave no tokens the app can keep")
	}
	now := time.Now
	if x.Now != nil {
		now = x.Now
	}
	life := time.Duration(min(max(answer.Expires, 0), int64(longest/time.Second))) * time.Second
	return Tokens{Access: answer.Access, Refresh: answer.Refresh, Expires: now().Add(life), Scope: answer.Scope}, nil
}
