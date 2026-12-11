// Package kit is the newsletter service the brief goes out through,
// Kit's API v4, see developers.kit.com, read on 11 December 2026: a
// broadcast is the brief, a draft while its send_at is null, sent at
// its send_at once one is set, and on the Creator Profile's feed of
// past issues while it is public. Kit has no call for a test email, so a
// test is a broadcast of its own to the subscribers with one tag, which
// the user gives their own address in Kit.
//
// Every answer is untrusted, read by parse, which is fuzzed.
package kit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/publish"
)

// API is Kit's address.
const API = "https://api.kit.com"

// answerMost is the most bytes of an answer read. A broadcast holds its
// email, a list of drafts the emails of each.
const answerMost = 16 << 20

// Kit is Kit's API with the user's key.
type Kit struct {
	Client *http.Client
	// Base is API, a test's server in a test.
	Base string
	// Key gives the API key, read when a call is made.
	Key func() (string, error)
	// TestTag is the tag of the subscribers a test goes to.
	TestTag func() string
	// Now is the clock a test sends at.
	Now func() time.Time
}

var _ publish.Service = (*Kit)(nil)

// broadcast is a broadcast as Kit writes it, what of it the app reads.
type broadcast struct {
	ID          int64    `json:"id"`
	Description *string  `json:"description"`
	Status      string   `json:"status"`
	PublicURL   *string  `json:"public_url"`
	SendAt      *string  `json:"send_at"`
	Filter      []filter `json:"subscriber_filter"`
}

// body is a broadcast as the app writes it.
type body struct {
	Subject     string   `json:"subject"`
	Content     string   `json:"content"`
	Description string   `json:"description"`
	PreviewText string   `json:"preview_text"`
	Public      bool     `json:"public"`
	PublishedAt string   `json:"published_at"`
	SendAt      *string  `json:"send_at"`
	Filter      []filter `json:"subscriber_filter,omitempty"`
}

// filter is who a broadcast goes to. Kit takes one kind of group per
// filter from the API, so a test names all, alone.
type filter struct {
	All []group `json:"all"`
}

type group struct {
	Type string  `json:"type"`
	IDs  []int64 `json:"ids"`
}

func (k *Kit) now() time.Time {
	if k.Now != nil {
		return k.Now()
	}
	return time.Now()
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func bodyOf(p publish.Post, public bool, published time.Time, sendAt *time.Time) body {
	b := body{Subject: p.Subject, Content: p.HTML, Description: p.Marker, PreviewText: p.Preview, Public: public, PublishedAt: stamp(published)}
	if sendAt != nil {
		s := stamp(*sendAt)
		b.SendAt = &s
	}
	return b
}

// Create makes a draft broadcast of p, not public, and gives its ID.
func (k *Kit) Create(ctx context.Context, p publish.Post) (string, error) {
	var answer struct {
		Broadcast *broadcast `json:"broadcast"`
	}
	if err := k.call(ctx, http.MethodPost, "/v4/broadcasts", bodyOf(p, false, k.now(), nil), &answer); err != nil {
		return "", err
	}
	if answer.Broadcast == nil || answer.Broadcast.ID <= 0 {
		return "", errors.New("Kit made the draft and named no ID for it")
	}
	return strconv.FormatInt(answer.Broadcast.ID, 10), nil
}

// Update makes the draft id equal to p, a draft and not public.
func (k *Kit) Update(ctx context.Context, id string, p publish.Post) error {
	path, err := broadcastPath(id)
	if err != nil {
		return err
	}
	return k.call(ctx, http.MethodPut, path, bodyOf(p, false, k.now(), nil), nil)
}

// Find gives the draft whose description is marker.
func (k *Kit) Find(ctx context.Context, marker string) (string, error) {
	var answer struct {
		Broadcasts []broadcast `json:"broadcasts"`
	}
	if err := k.call(ctx, http.MethodGet, "/v4/broadcasts?status=draft&per_page=1000", nil, &answer); err != nil {
		return "", err
	}
	for _, b := range answer.Broadcasts {
		if b.Description != nil && *b.Description == marker && b.ID > 0 {
			return strconv.FormatInt(b.ID, 10), nil
		}
	}
	return "", nil
}

// Read says how the broadcast id stands.
func (k *Kit) Read(ctx context.Context, id string) (publish.State, error) {
	path, err := broadcastPath(id)
	if err != nil {
		return publish.State{}, err
	}
	var answer struct {
		Broadcast *broadcast `json:"broadcast"`
	}
	if err := k.call(ctx, http.MethodGet, path, nil, &answer); err != nil {
		return publish.State{}, err
	}
	if answer.Broadcast == nil {
		return publish.State{}, errors.New("Kit's answer has no broadcast in it")
	}
	return stateOf(*answer.Broadcast, k.now()), nil
}

// stateOf is how a broadcast stands at now. A link is only one to a web
// page.
func stateOf(b broadcast, now time.Time) publish.State {
	s := publish.State{Status: b.Status}
	switch b.Status {
	case publish.StatusDraft, publish.StatusScheduled, publish.StatusSending, publish.StatusCompleted, publish.StatusAborted:
	default:
		// An answer with no status that the app knows: a send time
		// ahead says scheduled, one past says sent, none a draft, so a
		// brief never waits on a word Kit does not write.
		s.Status = publish.StatusDraft
		if b.SendAt != nil {
			s.Status = publish.StatusCompleted
			if t, err := time.Parse(time.RFC3339, *b.SendAt); err == nil && t.After(now) {
				s.Status = publish.StatusScheduled
			}
		}
	}
	if b.PublicURL != nil {
		if u, err := url.Parse(*b.PublicURL); err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil {
			s.Link = u.String()
		}
	}
	if b.SendAt != nil {
		if t, err := time.Parse(time.RFC3339, *b.SendAt); err == nil {
			s.SendAt = t
		}
	}
	return s
}

// Send sets the broadcast id public, to go to every subscriber at at.
func (k *Kit) Send(ctx context.Context, id string, p publish.Post, at time.Time) error {
	path, err := broadcastPath(id)
	if err != nil {
		return err
	}
	return k.call(ctx, http.MethodPut, path, bodyOf(p, true, at, &at), nil)
}

// ErrTestAudience is a test Kit did not take as going to the test tag
// alone. Kit sends a broadcast with no filter to every subscriber, so
// such a test is not sent.
var ErrTestAudience = errors.New("Kit did not keep the test tag as the only audience of the test, so no test was sent. The test waits in Kit as a draft")

// Test sends p now, as a broadcast of its own that is not public, to the
// subscribers with the test tag. It is made as a draft first and read
// back, and only sent once Kit says it goes to that tag alone: a filter
// Kit dropped would send the test to every subscriber.
func (k *Kit) Test(ctx context.Context, p publish.Post) error {
	name := "Test"
	if k.TestTag != nil {
		name = strings.TrimSpace(k.TestTag())
	}
	var answer struct {
		Tags []struct {
			ID   int64  `json:"id"`
			Name string `json:"name"`
		} `json:"tags"`
	}
	if err := k.call(ctx, http.MethodGet, "/v4/tags?per_page=1000", nil, &answer); err != nil {
		return err
	}
	tag := int64(0)
	for _, t := range answer.Tags {
		if strings.EqualFold(strings.TrimSpace(t.Name), name) && t.ID > 0 {
			tag = t.ID
		}
	}
	if tag == 0 {
		return fmt.Errorf("Kit has no tag named %q. In Kit, give your own address that tag, or name another tag in Settings", name)
	}
	now := k.now()
	only := []filter{{All: []group{{Type: "tag", IDs: []int64{tag}}}}}
	draft := bodyOf(p, false, now, nil)
	draft.Filter = only
	var made struct {
		Broadcast *broadcast `json:"broadcast"`
	}
	if err := k.call(ctx, http.MethodPost, "/v4/broadcasts", draft, &made); err != nil {
		return err
	}
	if made.Broadcast == nil || made.Broadcast.ID <= 0 {
		return errors.New("Kit made the test and named no ID for it, so it was not sent")
	}
	path, err := broadcastPath(strconv.FormatInt(made.Broadcast.ID, 10))
	if err != nil {
		return err
	}
	var read struct {
		Broadcast *broadcast `json:"broadcast"`
	}
	if err := k.call(ctx, http.MethodGet, path, nil, &read); err != nil {
		return err
	}
	if read.Broadcast == nil || !tagAlone(read.Broadcast.Filter, tag) {
		return ErrTestAudience
	}
	send := bodyOf(p, false, now, &now)
	send.Filter = only
	return k.call(ctx, http.MethodPut, path, send, nil)
}

// tagAlone says whether filters send to the subscribers with tag and
// nobody else.
func tagAlone(filters []filter, tag int64) bool {
	return len(filters) == 1 && len(filters[0].All) == 1 && filters[0].All[0].Type == "tag" &&
		len(filters[0].All[0].IDs) == 1 && filters[0].All[0].IDs[0] == tag
}

// broadcastPath is the address of the broadcast id, which is a number.
func broadcastPath(id string) (string, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		return "", fmt.Errorf("%q is no broadcast of Kit's", id)
	}
	return "/v4/broadcasts/" + strconv.FormatInt(n, 10), nil
}

// call makes one call to Kit with the key in its header, and reads the
// answer into into, nil for none.
func (k *Kit) call(ctx context.Context, method, path string, send any, into any) error {
	key, err := k.Key()
	if err != nil {
		return err
	}
	var payload io.Reader
	if send != nil {
		raw, err := json.Marshal(send)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(raw)
	}
	base := k.Base
	if base == "" {
		base = API
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, payload)
	if err != nil {
		return err
	}
	req.Header.Set("X-Kit-Api-Key", key)
	req.Header.Set("Accept", "application/json")
	if send != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	// A call carries the key in a header of Kit's own, which Go would
	// pass on to wherever a redirect sends it, so a call is never sent on.
	client := http.Client{}
	if k.Client != nil {
		client = *k.Client
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return errors.New("Kit sent the call on to another address, and the key does not go with it")
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Kit could not be reached: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, answerMost+1))
	if err != nil {
		return fmt.Errorf("Kit's answer was cut off: %w", err)
	}
	if len(raw) > answerMost {
		return errors.New("Kit's answer is larger than any answer it gives")
	}
	return parse(resp.StatusCode, raw, into)
}

// parse reads an answer of Kit's with status into into, or says what
// went wrong in Kit's own words where it gave some.
func parse(status int, raw []byte, into any) error {
	switch {
	case status == http.StatusTooManyRequests:
		return errors.New("Kit asks to wait a minute before the next call")
	case status == http.StatusUnauthorized:
		return errors.New("Kit did not take the API key. Check the Kit API key in Settings")
	case status < 200 || status > 299:
		var e struct {
			Errors []string `json:"errors"`
		}
		if json.Unmarshal(raw, &e) == nil && len(e.Errors) > 0 {
			return fmt.Errorf("Kit says: %s", oneLine(strings.Join(e.Errors, ". ")))
		}
		return fmt.Errorf("Kit answered %d", status)
	}
	if into == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return errors.New("Kit's answer is not what its API reference says")
	}
	return nil
}

// oneLine is Kit's words on one line, at most 300 letters.
func oneLine(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r < ' ' || r == ' ' || r == 0x7f }), " ")
	if r := []rune(s); len(r) > 300 {
		return string(r[:299]) + "…"
	}
	return s
}
