package publish

import (
	"errors"
	"net"
	"net/http"
	"testing"
)

// roundTrip answers every call by itself, so no test needs a network.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A post is surely not out when the network refused it, or was never
// reached. A server that broke, a call given up on or a line cut may
// have posted it.
func TestOnlyAPostSurelyNotOutIsSaidNotOut(t *testing.T) {
	t.Parallel()
	why := errors.New("why")
	for status, want := range map[int]bool{400: true, 401: true, 403: true, 429: true, 408: false, 500: false, 503: false, 201: false} {
		if err := Answered(status, why); errors.Is(err, ErrNotOut) != want || !errors.Is(err, why) || err.Error() != "why" {
			t.Errorf("%d gave %v, not out %v, want %v", status, err, !want, want)
		}
	}
	if err := Answered(403, nil); err != nil {
		t.Errorf("no error became %v", err)
	}
	for op, want := range map[string]bool{"dial": true, "read": false} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://x.example/2/tweets", nil)
		if err != nil {
			t.Fatal(err)
		}
		c := &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { return nil, &net.OpError{Op: op, Err: why} })}
		if _, _, err := Call(c, req, "X", 10); errors.Is(err, ErrNotOut) != want || !errors.Is(err, why) {
			t.Errorf("a line lost at %s gave %v, want not out %v", op, err, want)
		}
	}
}
