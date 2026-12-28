package publish

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// Call makes one call req of the service named who, through client, or
// Go's own when it is nil, and gives the answer's status and at most
// most bytes of it. A call carries its key in a header, which Go would
// pass on to wherever a redirect sends it, so a call is never sent on.
// Every service the brief goes out through calls this way, Ghost, X and
// Farcaster.
func Call(client *http.Client, req *http.Request, who string, most int) (int, []byte, error) {
	c := http.Client{}
	if client != nil {
		c = *client
	}
	sentOn := fmt.Errorf("%s sent the call on to another address, and the key does not go with it", who)
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return sentOn }
	resp, err := c.Do(req)
	if err != nil {
		// Go's error names the whole address, and an address may hold a
		// key, Neynar's signer in its query, so only why the call failed
		// goes on into a thread, a toast and the log.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		said := fmt.Errorf("%s could not be reached: %w", who, err)
		// The same call says the same a moment later when the app gave it
		// up, the service sent it on, no such address exists, as with the
		// Mac offline, or the certificate is wrong.
		var dns *net.DNSError
		var cert *tls.CertificateVerificationError
		if req.Context().Err() == nil && !errors.Is(err, sentOn) && !(errors.As(err, &dns) && dns.IsNotFound) && !errors.As(err, &cert) {
			said = Away(said)
		}
		// With no line to the service, nothing was asked of it.
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return 0, nil, NotOut(said)
		}
		return 0, nil, said
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, int64(most)+1))
	if err != nil {
		cut := fmt.Errorf("%s's answer was cut off: %w", who, err)
		if req.Context().Err() == nil {
			cut = Away(cut)
		}
		return 0, nil, cut
	}
	if len(raw) > most {
		return 0, nil, fmt.Errorf("%s's answer is larger than any answer it gives", who)
	}
	return resp.StatusCode, raw, nil
}

// ErrAway is a service that gave no answer of its own, down for a moment
// or its line lost, and may answer the same call a little later. Whether
// it took the call is not known, so whoever tries again asks first.
var ErrAway = errors.New("the service is not answering for the moment")

// away is an error that is ErrAway too, in its own words.
type away struct{ error }

func (away) Is(target error) bool { return target == ErrAway }
func (e away) Unwrap() error      { return e.error }

// Away is err, and ErrAway with it.
func Away(err error) error { return away{err} }

// ErrNotOut is a post that is surely not out: the network said no to it,
// or was never asked. A call that ends any other way may have posted.
var ErrNotOut = errors.New("the post is not out")

// notOut is an error that is ErrNotOut too, in its own words.
type notOut struct{ error }

func (notOut) Is(target error) bool { return target == ErrNotOut }
func (e notOut) Unwrap() error      { return e.error }

// NotOut is err, and ErrNotOut with it, nil for nil.
func NotOut(err error) error {
	if err == nil {
		return nil
	}
	return notOut{err}
}

// Answered is err, what an answer with status says went wrong, and
// ErrNotOut with it when the service refused the call: a status of 400
// to 499, but for 408, a call the service gave up waiting on.
func Answered(status int, err error) error {
	if status >= 400 && status < 500 && status != http.StatusRequestTimeout {
		return NotOut(err)
	}
	return err
}

// OneLine is a service's own words on one line, at most 300 letters, so
// an error it gave never breaks a toast or the log.
func OneLine(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r < ' ' || r == ' ' || r == 0x7f }), " ")
	if r := []rune(s); len(r) > 300 {
		return string(r[:299]) + "…"
	}
	return s
}
