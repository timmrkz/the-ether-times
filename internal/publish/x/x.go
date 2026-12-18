// Package x posts on X for the account whose keys the user gave, through
// X's API v2, so each brief goes out as a thread, see
// docs/decisions/2026-12-18-each-brief-a-thread-on-x.md. A post is
// POST /2/tweets, a reply names the post before it, and a post whose
// answer was lost is found again among the account's own recent posts,
// since X takes no key that makes a repeat a no-op. Posting is OAuth 1.0a
// in the account's name, with four values: the app's API key and secret,
// and the account's access token and secret.
//
// Every answer is untrusted, read by parse, which is fuzzed.
package x

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // OAuth 1.0a signs with HMAC-SHA1, as X asks
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/publish"
)

// API is X's address.
const API = "https://api.x.com"

// answerMost is the most bytes of an answer read. A page of ten posts
// with their fields is a few kilobytes.
const answerMost = 1 << 20

// looked is how many of the account's latest posts are looked through
// for one whose answer was lost. X charges each post read, and the post
// looked for was made moments before, or when Post again is pressed
// after a failure.
const looked = 10

// Keys are the four values that post in an account's name.
type Keys struct {
	// APIKey and APISecret are the developer app's, its consumer key.
	APIKey, APISecret string
	// Token and TokenSecret are the account's access token, made by the
	// account that owns the app, with the app's permission Read and
	// write.
	Token, TokenSecret string
}

// X is X's API with the user's keys.
type X struct {
	Client *http.Client
	// Base is API, a test's server in a test.
	Base string
	// Keys gives the keys, read when a call is made.
	Keys func() (Keys, error)
	// Now is the clock a call is signed at, and Nonce gives the word
	// that makes each signature once only. Both are a test's own in a
	// test.
	Now   func() time.Time
	Nonce func() string
}

// ErrDuplicate is a post X refused as saying the same as one the
// account made a moment ago: most likely this very post, made by a call
// whose answer was lost. Find gives its ID.
var ErrDuplicate = errors.New("X already has a post that says the same")

// Post posts text, as a reply to the post replyTo when it is not empty,
// and gives the new post's ID. It cannot be taken back.
func (x *X) Post(ctx context.Context, text, replyTo string) (string, error) {
	send := map[string]any{"text": text}
	if replyTo != "" {
		if !isID(replyTo) {
			return "", fmt.Errorf("%q is no post of X's", replyTo)
		}
		send["reply"] = map[string]string{"in_reply_to_tweet_id": replyTo}
	}
	var answer struct {
		Data *post `json:"data"`
	}
	if err := x.call(ctx, http.MethodPost, "/2/tweets", nil, send, &answer); err != nil {
		return "", err
	}
	if answer.Data == nil || !isID(answer.Data.ID) {
		return "", errors.New("X took the post and named no ID for it")
	}
	return answer.Data.ID, nil
}

// Find gives the ID of the account's own post that says text, or ""
// for none. A reply is the account's reply to replyTo, whatever X made of
// its words, looked for among the posts made since replyTo: X writes a
// word it takes for a link as a link of its own in a post's text, and a
// thread answers each post once. A first post, replyTo empty, is looked
// for by its words among the account's latest, those links aside.
func (x *X) Find(ctx context.Context, text, replyTo string) (string, error) {
	if replyTo != "" && !isID(replyTo) {
		return "", fmt.Errorf("%q is no post of X's", replyTo)
	}
	var me struct {
		Data *struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := x.call(ctx, http.MethodGet, "/2/users/me", nil, nil, &me); err != nil {
		return "", err
	}
	if me.Data == nil || !isID(me.Data.ID) {
		return "", errors.New("X did not say which account the keys are for")
	}
	q := url.Values{"max_results": {strconv.Itoa(looked)}, "tweet.fields": {"referenced_tweets"}}
	if replyTo != "" {
		q.Set("since_id", replyTo)
	}
	var page struct {
		Data []post `json:"data"`
	}
	if err := x.call(ctx, http.MethodGet, "/2/users/"+me.Data.ID+"/tweets", q, nil, &page); err != nil {
		return "", err
	}
	for _, p := range page.Data {
		if !isID(p.ID) {
			continue
		}
		if replyTo != "" && p.repliesTo(replyTo) || replyTo == "" && p.repliesTo("") && same(p.Text, text) {
			return p.ID, nil
		}
	}
	return "", nil
}

// reference is a post another post names, the one it answers among them.
type reference struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// post is a post as X writes it, what of it the app reads.
type post struct {
	ID         string      `json:"id"`
	Text       string      `json:"text"`
	Referenced []reference `json:"referenced_tweets"`
}

// repliesTo says whether p answers the post id, or, for "", answers none.
func (p post) repliesTo(id string) bool {
	i := slices.IndexFunc(p.Referenced, func(r reference) bool { return r.Type == "replied_to" })
	if id == "" {
		return i < 0
	}
	return i >= 0 && p.Referenced[i].ID == id
}

// same says whether X's text of a post says text: X writes &, < and > as
// HTML entities, may end a line differently, and puts a link of its own
// where it took a word for a link, so words that look like links are
// left out on both sides.
func same(theirs, text string) bool {
	norm := func(s string) string {
		s = linkLike.ReplaceAllString(strings.ReplaceAll(s, "\r\n", "\n"), "")
		return strings.Join(strings.Fields(s), " ")
	}
	return norm(html.UnescapeString(theirs)) == norm(text)
}

var digits = regexp.MustCompile(`^[0-9]{1,20}$`)

// isID says whether id is one of X's IDs, a number.
func isID(id string) bool { return digits.MatchString(id) }

// call makes one call to X, signed with the keys, and reads the answer
// into into, nil for none.
func (x *X) call(ctx context.Context, method, path string, query url.Values, send any, into any) error {
	keys, err := x.Keys()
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
	base := x.Base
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
	now, nonce := time.Now, x.Nonce
	if x.Now != nil {
		now = x.Now
	}
	if nonce == nil {
		nonce = randomNonce
	}
	req.Header.Set("Authorization", authorization(method, base+path, query, keys, nonce(), now().Unix()))
	req.Header.Set("Accept", "application/json")
	if send != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	status, raw, err := publish.Call(x.Client, req, "X", answerMost)
	if err != nil {
		return err
	}
	return parse(status, raw, into)
}

// parse reads an answer of X's with status into into, or says what went
// wrong in X's own words where it gave some.
func parse(status int, raw []byte, into any) error {
	if status < 200 || status > 299 {
		var e struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
			Errors []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		_ = json.Unmarshal(raw, &e)
		says := e.Detail
		if says == "" && len(e.Errors) > 0 {
			says = e.Errors[0].Message
		}
		if says == "" {
			says = e.Title
		}
		switch {
		case status == http.StatusUnauthorized:
			return errors.New("X did not take the keys. Check X posting in Settings")
		case status == http.StatusTooManyRequests:
			return errors.New("X asks to wait before the next post")
		case status == http.StatusForbidden && strings.Contains(strings.ToLower(says), "duplicate"):
			return ErrDuplicate
		case says != "":
			return fmt.Errorf("X says: %s", publish.OneLine(says))
		}
		return fmt.Errorf("X answered %d", status)
	}
	if into == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return errors.New("X's answer is not what its API reference says")
	}
	return nil
}

// authorization is the OAuth 1.0a header that signs a call to address,
// its query and form fields in params, with keys, as RFC 5849 says: the
// method, the address and every field, sorted and joined, signed with
// HMAC-SHA1 by the two secrets. A JSON body is not signed.
func authorization(method, address string, params url.Values, keys Keys, nonce string, at int64) string {
	oauth := [][2]string{
		{"oauth_consumer_key", keys.APIKey},
		{"oauth_nonce", nonce},
		{"oauth_signature_method", "HMAC-SHA1"},
		{"oauth_timestamp", strconv.FormatInt(at, 10)},
		{"oauth_token", keys.Token},
		{"oauth_version", "1.0"},
	}
	// Each field encoded, then sorted by its name and, for a name given
	// twice, by its value, as RFC 5849 section 3.4.1.3.2 says.
	var fields [][2]string
	for _, kv := range oauth {
		fields = append(fields, [2]string{escape(kv[0]), escape(kv[1])})
	}
	for k, vs := range params {
		for _, v := range vs {
			fields = append(fields, [2]string{escape(k), escape(v)})
		}
	}
	slices.SortFunc(fields, func(a, b [2]string) int {
		if c := strings.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return strings.Compare(a[1], b[1])
	})
	pairs := make([]string, len(fields))
	for i, f := range fields {
		pairs[i] = f[0] + "=" + f[1]
	}
	base := strings.ToUpper(method) + "&" + escape(address) + "&" + escape(strings.Join(pairs, "&"))
	mac := hmac.New(sha1.New, []byte(escape(keys.APISecret)+"&"+escape(keys.TokenSecret)))
	mac.Write([]byte(base))
	oauth = append(oauth, [2]string{"oauth_signature", base64.StdEncoding.EncodeToString(mac.Sum(nil))})
	slices.SortFunc(oauth, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) })
	var h strings.Builder
	h.WriteString("OAuth ")
	for i, kv := range oauth {
		if i > 0 {
			h.WriteString(", ")
		}
		fmt.Fprintf(&h, `%s="%s"`, escape(kv[0]), escape(kv[1]))
	}
	return h.String()
}

// escape is RFC 3986's percent-encoding, as OAuth 1.0a asks: every byte
// but letters, digits and -._~ as %XX in capitals.
func escape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

// randomNonce is a word used once, 32 hex digits from the system's
// random source.
func randomNonce() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
