package publish

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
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

// A line that broke, or an answer cut off, may be whole a moment later. A
// call the app gave up, one sent on elsewhere, an address that does not
// exist, as with the Mac offline, and a wrong certificate say the same
// again, so nobody waits on them.
func TestOnlyAFailureThatMayPassIsAway(t *testing.T) {
	t.Parallel()
	ended, end := context.WithCancel(t.Context())
	end()
	fails := func(err error) roundTrip {
		return func(*http.Request) (*http.Response, error) { return nil, err }
	}
	answers := func(status int, body io.Reader) roundTrip {
		return func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://elsewhere.example/"}}, Body: io.NopCloser(body)}, nil
		}
	}
	for name, tt := range map[string]struct {
		ctx  context.Context
		line roundTrip
		want bool
	}{
		"no line":           {t.Context(), fails(&net.OpError{Op: "dial", Err: errors.New("refused")}), true},
		"a line reset":      {t.Context(), fails(&net.OpError{Op: "read", Err: errors.New("reset")}), true},
		"closed unanswered": {t.Context(), fails(io.EOF), true},
		"an answer cut off": {t.Context(), answers(200, iotest.ErrReader(io.ErrUnexpectedEOF)), true},
		"given up":          {ended, fails(context.Canceled), false},
		"sent on":           {t.Context(), answers(http.StatusFound, strings.NewReader("")), false},
		"no such address":   {t.Context(), fails(&net.OpError{Op: "dial", Err: &net.DNSError{IsNotFound: true}}), false},
		"a certificate":     {t.Context(), fails(&tls.CertificateVerificationError{Err: errors.New("expired")}), false},
	} {
		req, err := http.NewRequestWithContext(tt.ctx, http.MethodGet, "https://site.example/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := Call(&http.Client{Transport: tt.line}, req, "Ghost", 10); err == nil || errors.Is(err, ErrAway) != tt.want {
			t.Errorf("%s gave %v, want away %v", name, err, tt.want)
		}
	}
}
