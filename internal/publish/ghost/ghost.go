// Package ghost is the newsletter service the brief goes out through,
// Ghost's Admin API, read in Ghost's own code at v6.85.1 on 24 December
// 2026: a post is the brief, a draft until its status is published or
// scheduled, on the site from then on, and emailed to every subscriber
// when the same call names a newsletter. Ghost saves the post and its
// one email in one step or not at all, and a post never gets a second.
//
// The calls are signed with a staff access token, made on a person's own
// profile in Ghost. The token never goes out itself: it signs a pass good
// for a few minutes.
//
// A test goes the way the brief does, see test.go.
//
// Every answer is untrusted, read by parse, which is fuzzed.
package ghost

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/brief"
	"ethertimes/internal/publish"
)

// api is where the Admin API is on a site.
const api = "/ghost/api/admin"

// answerMost is the most bytes of an answer read. A post holds its email
// as text, and nothing else here is long.
const answerMost = 16 << 20

// passFor is how long a signed pass is good. Ghost takes none older than
// five minutes.
const passFor = 5 * time.Minute

// soonest is how far ahead a set time is at the least: Ghost takes none
// under two minutes away, so a sooner one waits until then. It never
// goes out before the time the user confirmed.
const soonest = 3 * time.Minute

// Ghost is the Admin API of one site with the user's token.
type Ghost struct {
	Client *http.Client
	// Host is the site's host by Settings, name.ghost.io, "" for none.
	Host func() string
	// Base stands in for https:// and Host in a test, a server's address.
	Base string
	// Key gives the staff access token, read when a call is made.
	Key func() (string, error)
	// Now is the clock a pass is signed at and a send is held to.
	Now func() time.Time
	// TestTo is the address a test goes to by Settings, "" for the one of
	// the person whose token it is, and so is nil.
	TestTo func() string
	// Kept hears why the post of a test could not be removed, nil for
	// nobody.
	Kept func(error)
	// testing makes one Test at a time, since each removes the posts of
	// those before it.
	testing sync.Mutex
}

var _ publish.Service = (*Ghost)(nil)

// post is a post as Ghost writes it, what of it the app reads.
type post struct {
	ID          string  `json:"id"`
	Slug        string  `json:"slug"`
	Status      string  `json:"status"`
	URL         string  `json:"url"`
	PublishedAt *string `json:"published_at"`
	UpdatedAt   string  `json:"updated_at"`
	// EmailOnly is a post that is never on the site, and Segment who its
	// email goes to, set as it is scheduled or published.
	EmailOnly bool   `json:"email_only"`
	Segment   string `json:"email_segment"`
	// Email is the email the post went out as, nil for none.
	Email *struct {
		ID          string  `json:"id"`
		Status      string  `json:"status"`
		Error       *string `json:"error"`
		SubmittedAt *string `json:"submitted_at"`
		// Delivered is how many inboxes took it, as far as Ghost heard.
		Delivered int `json:"delivered_count"`
	} `json:"email"`
}

// posts is the shape every answer about posts has.
type posts struct {
	Posts []post `json:"posts"`
}

// draft is a post as the app writes it.
type draft struct {
	Title string `json:"title"`
	HTML  string `json:"html"`
	// Slug is the end of the post's address on the site, set as it is
	// made and left as it is after.
	Slug       string `json:"slug,omitempty"`
	Status     string `json:"status"`
	Visibility string `json:"visibility"`
	// EmailOnly keeps the post of a test off the site.
	EmailOnly bool `json:"email_only,omitempty"`
	// PublishedAt is the time a post is scheduled for, null for now, and
	// left out of a draft.
	PublishedAt json.RawMessage `json:"published_at,omitempty"`
	// UpdatedAt is when the post was last changed as the app read it.
	// Ghost refuses a change of a post somebody changed since.
	UpdatedAt string `json:"updated_at,omitempty"`
}

func (g *Ghost) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// draftOf is p as a draft. Its HTML goes in as one HTML card, which Ghost
// keeps as it is, where it would make blocks of its own of bare HTML and
// drop every style of the email. It goes in without the email's own
// column, see brief.Bare: Ghost has one for the email and one for the page.
// over is the room above it in the email.
func draftOf(p publish.Post) draft {
	return draft{Title: p.Subject, HTML: "<!--kg-card-begin: html-->\n" + over + brief.Bare(p.HTML) + "\n<!--kg-card-end: html-->", Status: "draft", Visibility: "public"}
}

// over is the room between the top of the email and the brief, as much as
// Ghost leaves at its sides. Ghost puts 32 pixels there once the header of
// the newsletter is switched off, and has no setting for it, so the first
// headline hung low, as the user saw on 26 December 2026. With the header
// on, Ghost leaves none, and this adds none. Ghost writes the
// rules of a style in a card into the email's own elements, so this is no
// style by the time a mail app reads it. The page on the site has no such
// row, and nothing changes there.
const over = "<style>.body:first-of-type .post-content-row>td{padding-top:20px!important}</style>\n"

// slugOf is marker as the end of a post's address, brief-2026-12-24, by
// which a draft is found again.
func slugOf(marker string) string {
	return strings.Trim(notSlug.ReplaceAllString(strings.ToLower(marker), "-"), "-")
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Create makes a draft of p and gives its ID.
func (g *Ghost) Create(ctx context.Context, p publish.Post) (string, error) {
	d := draftOf(p)
	d.Slug = slugOf(p.Marker)
	made, err := g.make(ctx, d)
	return made.ID, err
}

// make makes the post d and gives it as Ghost holds it.
func (g *Ghost) make(ctx context.Context, d draft) (post, error) {
	var made posts
	if err := g.call(ctx, http.MethodPost, "/posts/?source=html&formats=plaintext", map[string][]draft{"posts": {d}}, &made); err != nil {
		return post{}, err
	}
	if len(made.Posts) != 1 || !isID(made.Posts[0].ID) {
		return post{}, errors.New("Ghost made the draft and named no ID for it")
	}
	return made.Posts[0], nil
}

// Update makes the draft id equal to p.
func (g *Ghost) Update(ctx context.Context, id string, p publish.Post) error {
	return g.change(ctx, id, draftOf(p), "")
}

// change writes d over the draft id, with more in the call's query. A
// post that went out is never written over, ErrPublished. ErrGone when
// Ghost has no such post, and has then changed and sent nothing.
func (g *Ghost) change(ctx context.Context, id string, d draft, more string) error {
	was, err := g.read(ctx, id)
	if err != nil {
		return publish.NotOut(err)
	}
	if was.Status != "draft" || was.Email != nil {
		return publish.ErrPublished
	}
	d.UpdatedAt = was.UpdatedAt
	err = g.call(ctx, http.MethodPut, "/posts/"+id+"/?source=html&formats=plaintext"+more, map[string][]draft{"posts": {d}}, nil)
	if errors.Is(err, errNoPost) {
		return publish.ErrGone
	}
	return err
}

// Find gives the post made of marker. It is mostly a draft whose answer was
// lost, and one published by hand in Ghost since is given too, so no other
// is made and sent beside it: Update and Send refuse it, see change.
func (g *Ghost) Find(ctx context.Context, marker string) (string, error) {
	slug := slugOf(marker)
	var found posts
	// Ghost gives a post of any status when none is named.
	filter := url.QueryEscape("slug:'" + slug + "'")
	if err := g.call(ctx, http.MethodGet, "/posts/?limit=1&formats=plaintext&filter="+filter, nil, &found); err != nil {
		return "", err
	}
	for _, p := range found.Posts {
		if p.Slug == slug && isID(p.ID) {
			return p.ID, nil
		}
	}
	return "", nil
}

// Read says how the post id stands.
func (g *Ghost) Read(ctx context.Context, id string) (publish.State, error) {
	p, err := g.read(ctx, id)
	if err != nil {
		return publish.State{}, err
	}
	return stateOf(p), nil
}

// read is the post id, ErrGone when Ghost has none, a post of the service
// before Ghost among them.
func (g *Ghost) read(ctx context.Context, id string) (post, error) {
	if !isID(id) {
		return post{}, publish.ErrGone
	}
	var answer posts
	err := g.call(ctx, http.MethodGet, "/posts/"+id+"/?include=email&formats=plaintext", nil, &answer)
	if errors.Is(err, errNoPost) {
		return post{}, publish.ErrGone
	}
	if err != nil {
		return post{}, err
	}
	if len(answer.Posts) != 1 {
		return post{}, errors.New("Ghost's answer has no post in it")
	}
	return answer.Posts[0], nil
}

// stateOf is how a post stands. Its email says it once there is one,
// whatever became of the post since, so one unpublished by hand after it
// went out is never taken for a draft and sent again. A post on the site
// with no email went to nobody, which is a send that was stopped.
func stateOf(p post) publish.State {
	s := publish.State{}
	if p.PublishedAt != nil {
		s.SendAt = timeOf(*p.PublishedAt)
	}
	if u, err := url.Parse(p.URL); err == nil && u.Scheme == "https" && u.Host != "" && p.Status == "published" {
		s.Link = p.URL
	}
	if e := p.Email; e != nil {
		if s.SendAt.IsZero() && e.SubmittedAt != nil {
			s.SendAt = timeOf(*e.SubmittedAt)
		}
		switch e.Status {
		case "submitted":
			s.Status = publish.StatusCompleted
		case "failed":
			s.Status = publish.StatusAborted
		default:
			s.Status = publish.StatusSending
		}
		return s
	}
	switch p.Status {
	case "draft":
		// A draft may hold the date of a schedule taken back by hand,
		// and nothing was sent.
		return publish.State{Status: publish.StatusDraft}
	case "scheduled":
		s.Status = publish.StatusScheduled
	default:
		s.Status = publish.StatusAborted
	}
	return s
}

func timeOf(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Send publishes the post id at at and emails it to every subscriber of
// the site's first active newsletter, in the order of Ghost's settings,
// which is the one Ghost itself takes by default, see newsletter.
func (g *Ghost) Send(ctx context.Context, id string, p publish.Post, at time.Time) error {
	letter, err := g.newsletter(ctx)
	if err != nil {
		return publish.NotOut(err)
	}
	d := draftOf(p)
	d.Status, d.PublishedAt = "published", json.RawMessage("null")
	if now := g.now(); at.After(now) {
		if first := now.Add(soonest); at.Before(first) {
			at = first
		}
		d.Status, d.PublishedAt = "scheduled", json.RawMessage(at.UTC().Format(`"2006-01-02T15:04:05.000Z"`))
	}
	return g.change(ctx, id, d, "&email_segment=all&newsletter="+url.QueryEscape(letter.Slug))
}

// newsletter is one of the site's newsletters.
type newsletter struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
}

// newsletter is the newsletter the brief is emailed with, the site's first
// active one.
func (g *Ghost) newsletter(ctx context.Context) (newsletter, error) {
	var answer struct {
		Newsletters []newsletter `json:"newsletters"`
	}
	if err := g.call(ctx, http.MethodGet, "/newsletters/?limit=1&filter=status:active", nil, &answer); err != nil {
		return newsletter{}, err
	}
	if len(answer.Newsletters) != 1 || answer.Newsletters[0].Slug == "" {
		return newsletter{}, errors.New("Ghost has no active newsletter to email the brief with. Look at Newsletters in Ghost's settings")
	}
	return answer.Newsletters[0], nil
}

// isID says id is an ID Ghost gives, 24 hexadecimal digits, so nothing
// else ever stands in an address.
func isID(id string) bool { return ghostID.MatchString(id) }

var ghostID = regexp.MustCompile(`^[0-9a-f]{24}$`)

// token is a staff access token: the ID of the key, and its secret.
var token = regexp.MustCompile(`^([0-9a-fA-F]{24}):([0-9a-fA-F]{64})$`)

// pass is a pass for the Admin API signed with key at now, a JWT with
// HS256, see auth/api-key/admin.ts in Ghost's code.
func pass(key string, now time.Time) (string, error) {
	parts := token.FindStringSubmatch(key)
	if parts == nil {
		return "", errors.New("the Ghost staff access token in Settings is not one of Ghost's. Copy it whole, both sides of its colon")
	}
	secret, err := hex.DecodeString(parts[2])
	if err != nil {
		return "", err
	}
	head, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT", "kid": parts[1]})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{"iat": now.Unix(), "exp": now.Add(passFor).Unix(), "aud": "/admin/"})
	if err != nil {
		return "", err
	}
	b64 := base64.RawURLEncoding
	signed := b64.EncodeToString(head) + "." + b64.EncodeToString(claims)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signed))
	return signed + "." + b64.EncodeToString(mac.Sum(nil)), nil
}

// call makes one call to the Admin API with a pass in its header, and
// reads the answer into into, nil for none.
func (g *Ghost) call(ctx context.Context, method, path string, send any, into any) error {
	base := g.Base
	if base == "" {
		host := g.Host()
		if host == "" {
			return errors.New("the address of your Ghost site is not set. Add it on Ghost's tile under Publish to in Settings")
		}
		base = "https://" + host
	}
	key, err := g.Key()
	if err != nil {
		return fmt.Errorf("the Ghost staff access token: %w", err)
	}
	signed, err := pass(key, g.now())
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
	req, err := http.NewRequestWithContext(ctx, method, base+api+path, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Ghost "+signed)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Version", "v6.0")
	if send != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	status, raw, err := publish.Call(g.Client, req, "Ghost", answerMost)
	if err != nil {
		return err
	}
	return parse(status, raw, into)
}

// errNotFound is an answer that what was asked for is not there, and
// errNoPost is that one in Ghost's own words. A page that says so may come
// from what stands before Ghost, and proves nothing about a post.
var (
	errNotFound = errors.New("Ghost does not have what the app asked for. Check the address of your site in Settings, the one that ends in ghost.io")
	errNoPost   = fmt.Errorf("%w", errNotFound)
)

// hostLimit is the type of Ghost's refusal by what the site itself may
// do, too many subscribers or an account in review, which no other token
// would change. Ghost gives it the same 403 as a token that may not.
const hostLimit = "HostLimitError"

// parse reads an answer of Ghost's with status into into, or says what
// went wrong in Ghost's own words where it gave some.
func parse(status int, raw []byte, into any) error {
	if status < 200 || status > 299 {
		var e struct {
			Errors []struct {
				Message string `json:"message"`
				Context string `json:"context"`
				Type    string `json:"type"`
			} `json:"errors"`
		}
		said, kind := "", ""
		if json.Unmarshal(raw, &e) == nil && len(e.Errors) > 0 {
			said = publish.OneLine(strings.TrimSpace(e.Errors[0].Message + " " + e.Errors[0].Context))
			kind = e.Errors[0].Type
		}
		switch {
		case status == http.StatusNotFound && said != "":
			return errNoPost
		case status == http.StatusNotFound:
			return errNotFound
		case status == http.StatusUnauthorized:
			return errors.New("Ghost did not take the staff access token. Check the Ghost staff access token in Settings")
		case status == http.StatusForbidden && kind != hostLimit:
			return fmt.Errorf("Ghost does not allow this with that token: %s. It has to be the staff access token of your own profile in Ghost, not the key of an integration", or(said, "no reason given"))
		case status == http.StatusTooManyRequests:
			return fmt.Errorf("Ghost asks to wait before it is asked again: %s", or(said, "no reason given"))
		case status == http.StatusServiceUnavailable, status >= 500 && said == "":
			// Ghost itself answers 503 with a page while it starts or is
			// worked on, before it looks at the call. Any other failure with
			// no word of Ghost's comes from what stands before it, a 502, a
			// 504 or one of Cloudflare's own, 520 to 524, and Ghost may
			// have taken the call then.
			return publish.Away(fmt.Errorf("Ghost is down for the moment and answered %d", status))
		case said != "":
			return fmt.Errorf("Ghost says: %s", said)
		}
		return fmt.Errorf("Ghost answered %d", status)
	}
	if into == nil {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return errors.New("Ghost's answer is not what its Admin API gives")
	}
	return nil
}

func or(s, instead string) string {
	if s == "" {
		return instead
	}
	return strings.TrimSuffix(s, ".")
}
