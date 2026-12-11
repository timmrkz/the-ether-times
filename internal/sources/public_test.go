package sources

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func TestOnlyTheInternetIsPublic(t *testing.T) {
	t.Parallel()
	for addr, want := range map[string]bool{
		"93.184.216.34":       true,
		"2606:4700::1111":     true,
		"127.0.0.1":           false,
		"::1":                 false,
		"10.0.0.1":            false,
		"172.16.4.4":          false,
		"192.168.1.1":         false,
		"169.254.169.254":     false,
		"100.64.0.1":          false,
		"0.0.0.0":             false,
		"fe80::1":             false,
		"fd00::1":             false,
		"::ffff:192.168.1.1":  false,
		"224.0.0.1":           false,
		"::ffff:93.184.216.3": true,
	} {
		if got := Public(netip.MustParseAddr(addr)); got != want {
			t.Errorf("Public(%s) = %v", addr, got)
		}
	}
}

// A link to a server on this machine is refused before anything is
// sent: what is refused is the connection itself, checked on the address
// the name resolved to, so a public page that sends the request on to
// this machine is refused the same way.
func TestALinkNeverReachesThisMachine(t *testing.T) {
	t.Parallel()
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asked.Add(1) }))
	defer srv.Close()
	c := PublicClient(5 * time.Second)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Do(req)
	if !errors.Is(err, ErrNotPublic) {
		t.Errorf("a link to this machine answered %v", err)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("the server on this machine was asked %d times", n)
	}
}
