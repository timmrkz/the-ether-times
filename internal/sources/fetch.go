package sources

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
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
// request, and a redirect followed only to https, only a few times, and
// never to another host when the request carries a key.
func Client() *http.Client {
	return &http.Client{Timeout: Timeout, CheckRedirect: checkRedirect}
}

// keyed marks a request whose caller set headers of its own, a key among
// them. Go takes Authorization and Cookie off a request sent on to
// another host, but not a key in a header of an API's own, like
// x-api-key, so such a request is not sent on to another host at all.
type keyed struct{}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return fmt.Errorf("sent on more than %d times", maxRedirects)
	}
	if req.URL.Scheme != "https" {
		return fmt.Errorf("sent on to %s, which is not https", req.URL.Scheme)
	}
	if req.Context().Value(keyed{}) != nil && req.URL.Host != via[0].URL.Host {
		return fmt.Errorf("sent on from %s to %s, which would be given its key", via[0].URL.Host, req.URL.Host)
	}
	return nil
}

// maxValidator is the longest ETag or Last-Modified date that is kept. A
// real one is tens of bytes. One longer is dropped, so a server cannot
// make the settings file large, which is written whole on every change.
const maxValidator = 256

func short(s string) string {
	if len(s) > maxValidator {
		return ""
	}
	return s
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
	return Validators{ETag: short(v.ETag), Modified: short(v.Modified)}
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

// ErrMissing is a 404 or a 410, a page the source does not have or has
// no more, and ErrLimited an answer that the source's limit of requests
// is spent for now: a 429, a 418, Binance's ban for asking on after a
// 429, or a 403 that says no requests are left, as GitHub answers. Both
// are an ErrStatus too.
var (
	ErrMissing = fmt.Errorf("%w, it has no such page", ErrStatus)
	ErrLimited = fmt.Errorf("%w, its limit of requests is spent for now", ErrStatus)
)

// ErrRefused is a site that does not let the app read its page, told by the
// page reader alone, which asks the site itself: the same answer of an API
// is about a key, a limit or the one thing asked for.
var ErrRefused = errors.New("the site does not let the app read it")

// statusError is an answer that was neither the document nor a 304,
// with its status kept, and how long the source asked to be left alone,
// its Retry-After in seconds, so Passing can tell one that may pass.
type statusError struct {
	code  int
	after time.Duration
	err   error
}

func (e *statusError) Error() string { return e.err.Error() }
func (e *statusError) Unwrap() error { return e.err }

// Status is the status of the answer err tells of, 0 for any other error.
func Status(err error) int {
	if s, ok := errors.AsType[*statusError](err); ok {
		return s.code
	}
	return 0
}

// answered is the error of res from host, which ends with the status,
// 503 Service Unavailable.
func answered(host string, kind error, res *http.Response) error {
	code := res.StatusCode
	after := time.Duration(0)
	if secs, err := strconv.Atoi(strings.TrimSpace(res.Header.Get("Retry-After"))); err == nil && secs > 0 {
		after = time.Duration(secs) * time.Second
	}
	return &statusError{code: code, after: after, err: fmt.Errorf("%s: %w, %d %s", host, kind, code, http.StatusText(code))}
}

// brokeError is a request whose connection could not be made, broke, or
// was reset, told by Fetch alone, from the connection and the answer's
// body, never from what the app made of the answer.
type brokeError struct{ err error }

func (e *brokeError) Error() string { return e.err.Error() }
func (e *brokeError) Unwrap() error { return e.err }

// broke marks err from the connection when it may pass: a connection
// refused, reset or cut short, or a name the resolver could not look up
// for now. A name that does not exist, a certificate refused, a redirect
// the app would not follow and a request that took longer than Timeout
// are left as they are: each says the same a little later, or costs
// Timeout again.
func broke(err error) error {
	var dns *net.DNSError
	var netErr net.Error
	switch {
	case errors.As(err, &netErr) && netErr.Timeout():
		return err
	case errors.As(err, &dns):
		if dns.IsNotFound {
			return err
		}
		return &brokeError{err}
	case errors.As(err, new(*net.OpError)), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return &brokeError{err}
	}
	return err
}

// MostAfter is the longest a source may ask to be left alone, by its
// Retry-After, and still be asked again within one collection.
const MostAfter = 10 * time.Second

// slowError is a request that ran out of time, in words that say how far it
// came: no connection, a connection and no answer, or an answer that
// stopped. Go says all three as "context deadline exceeded (Client.Timeout
// exceeded while awaiting headers)", which stood on Sources beside the
// Flashbots forum for four days and told the user nothing. It is still a
// net.Error whose Timeout is true, through what it wraps.
type slowError struct {
	host, how string
	err       error
}

func (e *slowError) Error() string { return e.host + " " + e.how }
func (e *slowError) Unwrap() error { return e.err }

const (
	slowConnect = "could not be reached in time: it took no connection"
	slowAnswer  = "took the connection and did not answer in time"
	slowBody    = "began its answer and did not finish it in time"
)

// slowly is err said as how when it is the time that ran out, or whoever
// asked gave the source up and says so in the cause of ctx, and err as it is
// otherwise, as when a collection is stopped.
func slowly(ctx context.Context, host, how string, err error) error {
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() || ctx.Err() != nil && context.Cause(ctx) != ctx.Err() {
		return &slowError{host: host, how: how, err: err}
	}
	return err
}

// Slow is how far a source came that ran out of time or was given up, in
// words, and "" for any other failure.
func Slow(err error) string {
	var e *slowError
	if errors.As(err, &e) {
		return e.Error()
	}
	return ""
}

// Passing says a source that failed with err from Fetch may well answer
// when asked again a little later: it said it is down for a moment, 500,
// 502, 503 or 504, or too busy for no longer than MostAfter, a 429 with
// a Retry-After, or the connection could not be made or broke. A page it
// does not have, a request it refused, an answer the app would not read,
// a limit GitHub keeps for the hour or a source that took longer than
// Timeout say the same the next time, or cost as much again, and are not
// passing.
func Passing(err error) bool {
	var status *statusError
	if errors.As(err, &status) {
		switch status.code {
		case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		case http.StatusTooManyRequests:
			return status.after > 0 && status.after <= MostAfter
		}
		return false
	}
	return errors.As(err, new(*brokeError))
}

// Refused says the source answered a request it would not take, a 400,
// which asking the same again cannot pass.
func Refused(err error) bool {
	var status *statusError
	return errors.As(err, &status) && status.code == http.StatusBadRequest
}

// Call is one request to a source.
type Call struct {
	// Method is GET when empty. A search API is asked with a POST.
	Method string
	// Address is where the call goes, https only. It carries no key: a
	// key goes in Header, so an error that names the address names no key.
	Address string
	// Header is set on the request, an API's key for example, and is
	// never part of an error.
	Header http.Header
	// Body is what a POST sends, nil for none.
	Body []byte
	// Validators are what the last answer said of itself. A GET sends
	// them, so a server with nothing newer answers 304 and nothing is
	// read.
	Validators Validators
	// Most is the most of the answer read, MaxAnswer when 0: more only
	// for an index a reader asks for seldom, like DefiLlama's list of
	// every chain.
	Most int64
}

// Answer is what a call gave.
type Answer struct {
	// Body is the document, nil when the server said it had nothing newer.
	Body []byte
	// Validators are the ones to send next time.
	Validators Validators
	// Unchanged is a 304: nothing newer than the validators sent.
	Unchanged bool
	// Type is what the server said the document is, its Content-Type,
	// so an error can say what a link sent that was not what the app
	// asked for.
	Type string
}

// Fetch makes one call to a source and reads its answer, held to
// MaxAnswer, https only and with the client's limits. A 304 is an answer
// that nothing changed.
func Fetch(ctx context.Context, client *http.Client, c Call) (Answer, error) {
	u, err := url.Parse(c.Address)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return Answer{}, fmt.Errorf("%q is not an https address", c.Address)
	}
	most := cmp.Or(c.Most, MaxAnswer)
	method := c.Method
	if method == "" {
		method = http.MethodGet
	}
	var send io.Reader
	if c.Body != nil {
		send = bytes.NewReader(c.Body)
	}
	if len(c.Header) > 0 {
		ctx = context.WithValue(ctx, keyed{}, true)
	}
	// Set by the connection's own goroutine, which may outlive a request that
	// ran out of time.
	var connected atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }})
	req, err := http.NewRequestWithContext(ctx, method, u.String(), send)
	if err != nil {
		return Answer{}, err
	}
	for k, vs := range c.Header {
		for _, val := range vs {
			req.Header.Add(k, val)
		}
	}
	req.Header.Set("User-Agent", "The Ether Times")
	v := c.Validators
	if method == http.MethodGet {
		if v.ETag != "" {
			req.Header.Set("If-None-Match", v.ETag)
		}
		if v.Modified != "" {
			req.Header.Set("If-Modified-Since", v.Modified)
		}
	}
	res, err := client.Do(req)
	if err != nil {
		// The error names the address, which carries no token: a token
		// goes in a header, never in an address.
		how := slowConnect
		if connected.Load() {
			how = slowAnswer
		}
		return Answer{}, slowly(ctx, u.Host, how, broke(err))
	}
	defer res.Body.Close()
	code := res.StatusCode
	switch {
	case code == http.StatusNotModified:
		return Answer{Validators: v, Unchanged: true}, nil
	case code == http.StatusNotFound || code == http.StatusGone:
		return Answer{}, answered(u.Host, ErrMissing, res)
	// Binance answers 418 to an address it banned for asking on after
	// a 429.
	case code == http.StatusTooManyRequests || code == http.StatusTeapot || code == http.StatusForbidden && res.Header.Get("X-Ratelimit-Remaining") == "0":
		return Answer{}, answered(u.Host, ErrLimited, res)
	case code != http.StatusOK:
		return Answer{}, answered(u.Host, ErrStatus, res)
	case res.ContentLength > most:
		return Answer{}, fmt.Errorf("%s answered with %d bytes, more than the %d a source may", u.Host, res.ContentLength, most)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, most+1))
	if err != nil {
		return Answer{}, slowly(ctx, u.Host, slowBody, broke(err))
	}
	if int64(len(body)) > most {
		return Answer{}, fmt.Errorf("%s answered with more than the %d bytes a source may", u.Host, most)
	}
	return Answer{
		Body:       body,
		Validators: Validators{ETag: short(res.Header.Get("ETag")), Modified: short(res.Header.Get("Last-Modified"))},
		Type:       short(res.Header.Get("Content-Type")),
	}, nil
}
