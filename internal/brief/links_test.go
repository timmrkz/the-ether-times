package brief

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"ethertimes/internal/sources"
)

// A link works when a page answers it, after its redirects, and says why
// not otherwise: what the page answered, or that nothing did. A page that
// asks for a person first says nothing against its link.
func TestALinkWorks(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/moved":
			http.Redirect(w, r, "/page", http.StatusMovedPermanently)
		case "/page":
			if r.UserAgent() != browser {
				w.WriteHeader(http.StatusForbidden)
			}
		case "/asks-first":
			// Cloudflare's check of whoever comes, before the page.
			w.Header().Set("Cf-Mitigated", "challenge")
			w.WriteHeader(http.StatusForbidden)
		case "/refused":
			w.WriteHeader(http.StatusForbidden)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	for link, want := range map[string]string{
		"/page":       "",
		"/moved":      "",
		"/asks-first": "",
		"/refused":    "it answers 403 Forbidden",
		"/gone":       "it answers 404 Not Found",
	} {
		err := linkWorks(ctx, srv.Client(), srv.URL+link)
		if got := ""; err != nil {
			got = err.Error()
			if got != want {
				t.Errorf("%s: %q, want %q", link, got, want)
			}
		} else if want != "" {
			t.Errorf("%s worked, want %q", link, want)
		}
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	if err := linkWorks(ctx, srv.Client(), closed.URL); err == nil || err.Error() != "no answer" {
		t.Errorf("a server that is gone: %v", err)
	}
	// The app's own client never reaches this machine.
	if err := LinkWorks(ctx, srv.URL+"/page"); !errors.Is(err, sources.ErrNotPublic) {
		t.Errorf("a link to this machine: %v", err)
	}
}
