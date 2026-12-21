package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/updates"
)

// mainsRelease serves a release holding one build for main, its entry signed
// by key, the way publish.yml leaves the release called dev.
func mainsRelease(t *testing.T, key ed25519.PrivateKey, zip []byte) *updates.Source {
	t.Helper()
	digest, size, err := updates.Digest(bytes.NewReader(zip))
	if err != nil {
		t.Fatal(err)
	}
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/app-main.zip":
			_, _ = w.Write(zip)
		case "/channel-main.json":
			b := updates.Build{
				Channel: "main", Name: "main", Version: "0.3.0-main.abc1234", Commit: "abc1234",
				URL: srv.URL + "/app-main.zip", Size: size, SHA256: hex.EncodeToString(digest),
				Signature: updates.Sign(key, digest), Published: time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC),
			}
			b.Claim = updates.SignClaim(key, b)
			_ = json.NewEncoder(w).Encode(b)
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	return &updates.Source{Entries: srv.URL + "/", Client: srv.Client(), Key: key.Public().(ed25519.PublicKey)}
}

// A pull request's check that would refuse main's newest build says so
// before the merge, naming the build, so a stricter check never stops
// every build after it, #360. One that lets it through passes.
//
// On the real disk: the check reads the downloaded zip as a file, as it
// reads the one builds.yml packs.
func TestACheckThatRefusesMainsBuildSaysSoBeforeTheMerge(t *testing.T) {
	t.Parallel()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var said strings.Builder
	if err := checkPublished(context.Background(), mainsRelease(t, key, zipped(t, theApp("main"))), "main", &said); err != nil {
		t.Errorf("main's build, which watches nothing, was refused: %v", err)
	}
	if !strings.Contains(said.String(), "Checking main's build 0.3.0-main.abc1234, of abc1234") {
		t.Errorf("the check did not say which build it judged: %q", said.String())
	}

	files := theApp("main")
	watcher := app
	watcher.imports = append(slices.Clone(app.imports), "_CGWindowListCreateImage")
	files["The Ether Times.app/Contents/MacOS/ethertimes-app"] = watcher.bytes()
	err = checkPublished(context.Background(), mainsRelease(t, key, zipped(t, files)), "main", &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "this check refuses main's build 0.3.0-main.abc1234") ||
		!strings.Contains(err.Error(), "imports _CGWindowListCreateImage") {
		t.Errorf("a check that refuses main's build said %v", err)
	}
}
