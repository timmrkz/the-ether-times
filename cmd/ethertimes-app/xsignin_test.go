package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ethertimes/internal/keys"
	"ethertimes/internal/publish/x"
)

// xServer is X's token and account addresses, as its reference says
// they answer, taking any code.
func xServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/2/oauth2/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"token_type": "bearer", "expires_in": 7200,
				"access_token": "access-1", "refresh_token": "refresh-1"})
		case "/2/users/me":
			if r.Header.Get("Authorization") != "Bearer access-1" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"data":{"id":"42","username":"ethertimes"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Connect in Settings keeps the sign-in in its key file, Settings then
// says which account posts and never shows a token, and a second Connect
// while one waits is refused rather than started twice.
func TestConnectXKeepsTheSignInAndNamesTheAccount(t *testing.T) {
	for _, a := range keys.All {
		t.Setenv(a.Env, "")
	}
	srv := xServer(t)
	s := &EtherTimes{store: memoryStore()}
	s.xSign.x = &x.X{Client: srv.Client(), Base: srv.URL}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.xSign.listen = func() (net.Listener, error) { return ln, nil }
	opened := make(chan string, 1)
	s.xSign.open = func(page string) error {
		opened <- page
		u, _ := url.Parse(page)
		// The second Connect, pressed while X's page is open.
		if err := s.ConnectX("client-id"); err == nil || !strings.Contains(err.Error(), "already") {
			t.Errorf("a second Connect gave %v", err)
		}
		go func() {
			resp, err := http.Get("http://" + ln.Addr().String() + "/x?state=" + url.QueryEscape(u.Query().Get("state")) + "&code=the-code")
			if err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
	if err := s.ConnectX("client-id"); err != nil {
		t.Fatal(err)
	}
	if page := <-opened; !strings.HasPrefix(page, "https://x.com/i/oauth2/authorize?") {
		t.Errorf("the page opened was %s", page)
	}
	var row KeyState
	for _, k := range s.Keys() {
		if k.Kind == keys.XPosting {
			row = k
		}
	}
	if !row.Saved || row.Account != "ethertimes" || !row.Connect {
		t.Errorf("Settings shows %+v", row)
	}
	raw, _ := json.Marshal(s.Keys())
	if strings.Contains(string(raw), "access-1") || strings.Contains(string(raw), "refresh-1") {
		t.Errorf("what Settings is told holds a token: %s", raw)
	}
	kept, err := s.store.keys.Get(keys.XPosting)
	if err != nil || !strings.Contains(kept, `"refresh":"refresh-1"`) {
		t.Errorf("the key file holds %q, %v", kept, err)
	}
	if err := s.RemoveKey(string(keys.XPosting)); err != nil || s.store.keys.Has(keys.XPosting) {
		t.Errorf("Remove left the sign-in: %v", err)
	}
}

// A Client ID that is none is said at the field, before any page opens,
// and Cancel with no sign-in under way does nothing.
func TestConnectXRefusesAClientIDThatIsNone(t *testing.T) {
	s := &EtherTimes{store: memoryStore()}
	s.xSign.open = func(string) error { t.Error("a page opened"); return nil }
	s.xSign.listen = func() (net.Listener, error) { t.Error("the callback's address was taken"); return nil, nil }
	if err := s.ConnectX("not one"); err == nil || !strings.Contains(err.Error(), "Client ID") {
		t.Errorf("ConnectX gave %v", err)
	}
	s.CancelConnectX()
}
