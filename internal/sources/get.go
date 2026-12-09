package sources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// MaxAnswer is the most of an answer a reader reads. A feed or a forum's
// latest topics is tens of kilobytes. One that says more is refused
// unread, not cut short, so half a document is never taken for a whole.
const MaxAnswer = 4 << 20

// Timeout bounds one request, so a source that never answers holds the
// collection for no longer than this.
const Timeout = 30 * time.Second

// maxRedirects is how many times a request may be sent on.
const maxRedirects = 5

// Client is the client a reader is given in the app: a timeout on every
// request, and a redirect followed only to https and only a few times.
func Client() *http.Client {
	return &http.Client{Timeout: Timeout, CheckRedirect: checkRedirect}
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("sent on more than %d times", maxRedirects)
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("sent on to %s, which is not https", req.URL.Scheme)
	}
	return nil
}

// Validators are what a server said of an answer, so the next request
// asks only for something newer: its ETag and its Last-Modified date.
type Validators struct {
	ETag     string `json:"etag,omitempty"`
	Modified string `json:"modified,omitempty"`
}

// ParseValidators reads a cursor written by Validators.Cursor. An empty
// or unreadable cursor is no validators, so the next request asks for
// everything, which is what a first collection does anyway.
func ParseValidators(cursor string) Validators {
	var v Validators
	if cursor == "" || json.Unmarshal([]byte(cursor), &v) != nil {
		return Validators{}
	}
	return v
}

// Cursor writes the validators as a source's cursor.
func (v Validators) Cursor() string {
	if v == (Validators{}) {
		return ""
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// ErrStatus is an answer that was neither the document nor a 304.
var ErrStatus = errors.New("the source answered with an error")

// Answer is what a conditional GET gave.
type Answer struct {
	// Body is the document, nil when the server said it had nothing newer.
	Body []byte
	// Validators are the ones to send next time.
	Validators Validators
	// Unchanged is a 304: nothing newer than the validators sent.
	Unchanged bool
}

// Get asks for the document at address, https only, sending the
// validators so a server with nothing newer answers 304 and nothing is
// read. header is set on the request, an API's token for example, and is
// never part of an error.
func Get(ctx context.Context, client *http.Client, address string, v Validators, header http.Header) (Answer, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return Answer{}, fmt.Errorf("%q is not an https address", address)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Answer{}, err
	}
	for k, vs := range header {
		for _, val := range vs {
			req.Header.Add(k, val)
		}
	}
	req.Header.Set("User-Agent", "The Ether Times")
	if v.ETag != "" {
		req.Header.Set("If-None-Match", v.ETag)
	}
	if v.Modified != "" {
		req.Header.Set("If-Modified-Since", v.Modified)
	}
	res, err := client.Do(req)
	if err != nil {
		// The error names the address, which carries no token: a token
		// goes in a header, never in an address.
		return Answer{}, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotModified:
		return Answer{Validators: v, Unchanged: true}, nil
	case res.StatusCode != http.StatusOK:
		return Answer{}, fmt.Errorf("%s: %w, %d %s", u.Host, ErrStatus, res.StatusCode, http.StatusText(res.StatusCode))
	case res.ContentLength > MaxAnswer:
		return Answer{}, fmt.Errorf("%s answered with %d bytes, more than the %d a source may", u.Host, res.ContentLength, MaxAnswer)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, MaxAnswer+1))
	if err != nil {
		return Answer{}, err
	}
	if len(body) > MaxAnswer {
		return Answer{}, fmt.Errorf("%s answered with more than the %d bytes a source may", u.Host, MaxAnswer)
	}
	return Answer{
		Body:       body,
		Validators: Validators{ETag: res.Header.Get("ETag"), Modified: res.Header.Get("Last-Modified")},
	}, nil
}
