package ghost

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
)

// hosts is the internet as a test has it: what each host answers.
type hosts map[string]func(*http.Request) (*http.Response, error)

func (h hosts) RoundTrip(r *http.Request) (*http.Response, error) {
	if answer, ok := h[r.URL.Host]; ok {
		return answer(r)
	}
	return nil, &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: r.URL.Host, IsNotFound: true}}
}

// answers is a host that gives status and body, and sends on to to where
// one is named.
func answers(status int, body, to string) func(*http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		head := http.Header{}
		if to != "" {
			head.Set("Location", "https://"+to+r.URL.Path)
		}
		return &http.Response{StatusCode: status, Header: head, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
}

// The site's own domain sent every call on to name.ghost.io, where the
// token never goes, so a send from it could only fail, issue 590. The
// address kept is the one that answers, as the-ether-times.com's did on 25
// December 2026: www sent on to the domain, and that to its ghost.io.
func TestTheAddressKeptIsTheOneGhostAnswersAt(t *testing.T) {
	const site = `{"site":{"title":"The Ether Times","url":"https://times.example/","version":"6.84"}}`
	web := hosts{
		"theethertimes.ghost.io": answers(200, site, ""),
		"times.example":          answers(302, "<html>302 Found</html>", "theethertimes.ghost.io"),
		"www.times.example":      answers(301, "", "times.example"),
		"ghost.example":          answers(200, site, ""),
		"thief.example":          answers(302, "", "ghost.example"),
		"lure.example":           answers(302, "", "ghost.io.example"),
		"ghost.io.example":       answers(200, site, ""),
		"blog.example":           answers(200, "<html>A blog</html>", ""),
		"other.example":          answers(200, `{"ok":true}`, ""),
		"gone.ghost.io":          answers(404, "No site here", ""),
		"slow.example": func(*http.Request) (*http.Response, error) {
			return nil, context.DeadlineExceeded
		},
		"shut.example": func(*http.Request) (*http.Response, error) {
			return nil, &net.OpError{Op: "dial", Err: errors.New("connection refused")}
		},
	}
	asked := 0
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		asked++
		if r.Header.Get("Authorization") != "" {
			t.Errorf("the call to %s carries a token", r.URL.Host)
		}
		return web.RoundTrip(r)
	})}
	for host, want := range map[string]string{
		"theethertimes.ghost.io": "theethertimes.ghost.io",
		"times.example":          "theethertimes.ghost.io",
		"www.times.example":      "theethertimes.ghost.io",
		"ghost.example":          "ghost.example",
	} {
		if got, err := Address(context.Background(), client, host); err != nil || got != want {
			t.Errorf("%s is kept as %q (%v), want %q", host, got, err, want)
		}
	}
	for host, says := range map[string]string{
		"thief.example":  "no Ghost Admin answers at thief.example",
		"lure.example":   "no Ghost Admin answers at lure.example",
		"blog.example":   "no Ghost Admin answers at blog.example",
		"other.example":  "no Ghost Admin answers at other.example",
		"gone.ghost.io":  "no Ghost Admin answers at gone.ghost.io",
		"nowhere.exampl": "there is no site at nowhere.exampl",
		"slow.example":   "slow.example did not answer in time",
		"shut.example":   "shut.example could not be reached",
	} {
		if got, err := Address(context.Background(), client, host); err == nil || !strings.HasPrefix(err.Error(), says) {
			t.Errorf("%s is kept as %q (%v), want it refused with %q", host, got, err, says)
		} else if strings.Contains(err.Error(), "dial") || strings.Contains(err.Error(), "deadline") {
			t.Errorf("%s is refused in the words of the code: %v", host, err)
		}
	}
	if asked == 0 {
		t.Error("nothing was asked")
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
