package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/sources"
)

// The same owner's other repositories pushed since the start of the
// month: no fork, nothing archived, not the one read already, nothing
// quiet since, and nothing another owner holds, the newest first.
func TestTheSameOwnersRepositoriesPushedLately(t *testing.T) {
	var asked string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.String()
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(fixture(t, "repos.json"))
	}))
	defer srv.Close()
	c := sources.Client()
	c.Transport = srv.Client().Transport
	got, err := Reader{Client: c, API: srv.URL}.Related(context.Background(), "secret-token", "https://github.com/example/node/pulls", since)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://github.com/example/relay", "https://github.com/example/specs"}
	if !slices.Equal(got, want) {
		t.Errorf("related %v, want %v", got, want)
	}
	if !strings.HasPrefix(asked, "/users/example/repos?") || !strings.Contains(asked, "sort=pushed") {
		t.Errorf("asked %s", asked)
	}
}

// Untrusted bytes: whatever GitHub says, a related repository is one of
// the owner's, named as GitHub names one, at most MaxRelated of them.
func FuzzParseRelated(f *testing.F) {
	f.Add(fixture(f, "repos.json"))
	repo := Repo{Owner: "example", Name: "node", What: Releases}
	f.Fuzz(func(t *testing.T, doc []byte) {
		got, err := ParseRelated(doc, repo, since)
		if err != nil {
			return
		}
		if len(got) > MaxRelated {
			t.Fatalf("%d related", len(got))
		}
		for _, a := range got {
			r, err := ParseAddress(a)
			if err != nil || r.Owner != "example" || r.What != Everything || Candidate(a) != a {
				t.Fatalf("related %q", a)
			}
		}
	})
}
