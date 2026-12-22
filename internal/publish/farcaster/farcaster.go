// Package farcaster casts on Farcaster for the account whose signer the
// user approved, through Neynar's API v2, so each brief goes out as a
// thread there as it does on X, see
// docs/decisions/2026-12-19-each-brief-a-thread-on-farcaster.md. A cast is
// POST /v2/farcaster/cast with the signer's UUID: the first cast of a
// thread goes into a channel, /ethereum by default, and each reply names
// the cast before it, since a cast is in a channel or answers a cast,
// never both. A cast carries an idempotency key made from its words and
// the cast it answers, so a cast asked for again is taken once, and one
// whose answer was lost is found again among the account's own latest.
//
// How the pieces fit, read on 19 December 2026 in Neynar's API reference
// (github.com/neynarxyz/OAS, of 2 December 2026) and in Farcaster's node
// (github.com/farcasterxyz/snapchain): the API key is the user's
// developer account at Neynar, which pays for calls and posts nothing
// itself. A signer is a key Neynar keeps that may cast in the account's
// name once it was approved for the account, and its UUID
// works only with the API key it was made with. A cast holds 320 bytes,
// and a long cast 1,024 for every account. Farcaster's node also takes
// casts of 10,000 bytes and chained casts since 23 October 2026, which
// Neynar's API cannot make, see
// docs/decisions/2026-12-19-each-brief-a-thread-on-farcaster.md.
//
// Every answer is untrusted, read by parse, which is fuzzed.
package farcaster

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"ethertimes/internal/publish"
	"ethertimes/internal/store"
)

// API is Neynar's address.
const API = "https://api.neynar.com"

// answerMost is the most bytes of an answer read. A page of 25 casts
// with their authors and embeds is some tens of kilobytes.
const answerMost = 4 << 20

// looked is how many of the account's latest casts are looked through
// for one whose answer was lost. It was made moments before, or when
// Post the rest is pressed after a failure.
const looked = 25

// Farcaster is Neynar's API in the name of the account whose signer the
// user approved.
type Farcaster struct {
	Client *http.Client
	// Base is API, a test's server in a test.
	Base string
	// Key gives the Neynar API key, and Signer the signer's UUID, read
	// when a call is made.
	Key    func() (string, error)
	Signer func() (string, error)
	// Channel gives the channel a thread's first cast goes into, as
	// Settings keeps it, see store.ChannelID, "" for none.
	Channel func() string
}

// ErrNotApproved is a signer the user has not approved in the Farcaster
// app, or took back since.
var ErrNotApproved = errors.New("Farcaster does not let the app cast for the account: Neynar says its signer is not approved, or was taken back. Approve it for the account in Neynar's developer portal, then press Post the rest")

// errUnknownSigner is a signer Neynar does not know with the API key
// saved, one mistyped or made with another key.
var errUnknownSigner = errors.New("Neynar does not know the Farcaster signer saved under Keys with the Neynar API key saved there. Check both in Settings, a signer works only with the key it was made with")

// ErrDuplicate is a cast Neynar refused as asked for already.
var ErrDuplicate = publish.ErrDuplicate

// ErrTooLong is a cast Neynar refused as longer than a cast may be.
var ErrTooLong = publish.ErrTooLong

var (
	// tooLong and duplicate are the words Neynar refuses a cast in for
	// its length, or as asked for already.
	// Farcaster's node says "text > 320 bytes", which Neynar may pass on.
	tooLong = regexp.MustCompile(`(?i)too long|text length|bytes`)
	// unknown are the words of a signer Neynar does not know.
	unknown   = regexp.MustCompile(`(?i)not found|invalid|unknown|does not exist|doesn't exist`)
	duplicate = regexp.MustCompile(`(?i)duplicate|idempoten`)
	// castHash is a cast's hash as Neynar writes it.
	castHash = regexp.MustCompile(`^(0x)?[0-9a-fA-F]{40}$`)
)

// Post casts text, as a reply to the cast replyTo when it is not empty,
// or else into the channel, and gives the new cast's hash. It cannot be
// taken back.
func (f *Farcaster) Post(ctx context.Context, text, replyTo string) (string, error) {
	signer, err := f.Signer()
	if err != nil {
		return "", err
	}
	send := map[string]any{"signer_uuid": signer, "text": text, "idem": idem(text, replyTo)}
	if replyTo != "" {
		hash, ok := hashOf(replyTo)
		if !ok {
			return "", fmt.Errorf("%q is no cast of Farcaster's", replyTo)
		}
		send["parent"] = hash
	} else if f.Channel != nil {
		c, err := store.ChannelID(f.Channel())
		if err != nil {
			return "", fmt.Errorf("%w. Check the channel under Publish to in Settings", err)
		}
		if c != "" {
			send["channel_id"] = c
		}
	}
	var answer struct {
		Cast *cast `json:"cast"`
	}
	if err := f.call(ctx, http.MethodPost, "/v2/farcaster/cast", nil, send, &answer); err != nil {
		return "", err
	}
	if answer.Cast == nil {
		return "", errors.New("Neynar took the cast and named no hash for it")
	}
	hash, ok := hashOf(answer.Cast.Hash)
	if !ok {
		return "", errors.New("Neynar took the cast and named no hash for it")
	}
	return hash, nil
}

// idem is the idempotency key of the cast text answering replyTo: the
// same for the same cast asked for again, so Neynar takes it once, and
// 16 letters, as Neynar's reference asks.
func idem(text, replyTo string) string {
	sum := sha256.Sum256([]byte(replyTo + "\x00" + text))
	return hex.EncodeToString(sum[:8])
}

// Find gives the hash of the account's own cast that says text, the
// reply to replyTo when it is not empty and a cast that answers none
// when it is, or "" for none, among the account's latest casts. all says
// they go back to replyTo or to the account's first, so a cast not found
// is not there.
func (f *Farcaster) Find(ctx context.Context, text, replyTo string) (id string, all bool, err error) {
	parent := ""
	if replyTo != "" {
		hash, ok := hashOf(replyTo)
		if !ok {
			return "", false, fmt.Errorf("%q is no cast of Farcaster's", replyTo)
		}
		parent = hash
	}
	fid, err := f.account(ctx)
	if err != nil {
		return "", false, err
	}
	q := url.Values{"fid": {strconv.FormatInt(fid, 10)}, "limit": {strconv.Itoa(looked)}, "include_replies": {"true"}}
	var page struct {
		Casts []cast `json:"casts"`
		Next  *struct {
			Cursor *string `json:"cursor"`
		} `json:"next"`
	}
	if err := f.call(ctx, http.MethodGet, "/v2/farcaster/feed/user/casts", q, nil, &page); err != nil {
		return "", false, err
	}
	for _, c := range page.Casts {
		hash, ok := hashOf(c.Hash)
		all = all || ok && parent != "" && hash == parent
		if !ok || c.Author.FID != fid || !same(c.Text, text) {
			continue
		}
		theirs := ""
		if c.Parent != nil {
			theirs, _ = hashOf(*c.Parent)
		}
		if theirs == parent {
			return hash, true, nil
		}
	}
	return "", all || page.Next != nil && (page.Next.Cursor == nil || *page.Next.Cursor == ""), nil
}

// account is the FID of the account the signer casts for, once the user
// approved it.
func (f *Farcaster) account(ctx context.Context) (int64, error) {
	signer, err := f.Signer()
	if err != nil {
		return 0, err
	}
	var s struct {
		Status string `json:"status"`
		FID    int64  `json:"fid"`
	}
	if err := f.call(ctx, http.MethodGet, "/v2/farcaster/signer", url.Values{"signer_uuid": {signer}}, nil, &s); err != nil {
		return 0, err
	}
	if s.Status != "approved" || s.FID <= 0 {
		return 0, ErrNotApproved
	}
	return s.FID, nil
}

// cast is a cast as Neynar writes it, what of it the app reads.
type cast struct {
	Hash   string  `json:"hash"`
	Text   string  `json:"text"`
	Parent *string `json:"parent_hash"`
	Author struct {
		FID int64 `json:"fid"`
	} `json:"author"`
}

// hashOf is a cast's hash written one way, 0x and lower case, and
// whether s is one.
func hashOf(s string) (string, bool) {
	if !castHash.MatchString(s) {
		return "", false
	}
	return "0x" + strings.ToLower(strings.TrimPrefix(s, "0x")), true
}

// same says whether Neynar's text of a cast says text: a line may end
// differently, and space at the ends may go.
func same(theirs, text string) bool {
	norm := func(s string) string { return strings.Join(strings.Fields(strings.ReplaceAll(s, "\r\n", "\n")), " ") }
	return norm(theirs) == norm(text)
}

// call makes one call to Neynar with the API key, and reads the answer
// into into, nil for none.
func (f *Farcaster) call(ctx context.Context, method, path string, query url.Values, send any, into any) error {
	key, err := f.Key()
	if err != nil {
		return publish.NotOut(err)
	}
	var payload io.Reader
	if send != nil {
		raw, err := json.Marshal(send)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(raw)
	}
	base := f.Base
	if base == "" {
		base = API
	}
	address := base + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, address, payload)
	if err != nil {
		return err
	}
	req.Header.Set("x-api-key", key)
	req.Header.Set("Accept", "application/json")
	if send != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	status, raw, err := publish.Call(f.Client, req, "Neynar", answerMost)
	if err != nil {
		return err
	}
	return publish.Answered(status, parse(status, raw, into))
}

// parse reads an answer of Neynar's with status into into, or says what
// went wrong in Neynar's own words where it gave some.
func parse(status int, raw []byte, into any) error {
	if status < 200 || status > 299 {
		var e struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		}
		_ = json.Unmarshal(raw, &e)
		says := publish.OneLine(e.Message)
		switch {
		case status == http.StatusUnauthorized:
			return errors.New("Neynar did not take the API key. Check the Neynar API key in Settings")
		case status == http.StatusTooManyRequests:
			return errors.New("Neynar asks to wait before the next cast")
		case strings.Contains(strings.ToLower(says+" "+e.Code), "signer") && unknown.MatchString(says+" "+e.Code):
			return errUnknownSigner
		case strings.Contains(strings.ToLower(says+" "+e.Code), "signer"):
			return ErrNotApproved
		case duplicate.MatchString(says + " " + e.Code):
			return ErrDuplicate
		case tooLong.MatchString(says):
			return ErrTooLong
		case says != "":
			return fmt.Errorf("Neynar says: %s", says)
		}
		return fmt.Errorf("Neynar answered %d", status)
	}
	if into == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return errors.New("Neynar's answer is not what its API reference says")
	}
	return nil
}
