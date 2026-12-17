// Package farcaster reads Farcaster through Neynar's API, free tier:
// the casts of chosen accounts and of the ethereum channel. An account
// or a channel is asked for its newest casts, and those cast since the
// last collection are an item each.
package farcaster

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// API is Neynar's API.
const API = "https://api.neynar.com"

// Web is where a cast is read on the web.
const Web = "https://farcaster.xyz"

// Shown is where farcaster.xyz's own app asks for a cast and its
// replies, the address the cast's page asks, read from that page on Tim's
// Mac on 17 December 2026. It needs no key and is not documented.
const Shown = "/~api/v2/thread-casts"

// Checks is how many casts are asked about at once, see Read.
const Checks = 4

// Limit is how many casts one read asks for, the newest first. A channel
// gets a few dozen a day, the free tier allows up to 100 at once.
const Limit = 100

// Reader reads Farcaster through its client, from API or the server a
// test gives.
type Reader struct {
	Client *http.Client
	API    string
	// App is where farcaster.xyz answers for its app, Web when empty.
	App string
}

// Feed is an account or a channel.
type Feed struct {
	User, Channel string
}

var (
	username = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,63}$`)
	channel  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	hash     = regexp.MustCompile(`^0x[0-9a-f]{8,64}$`)
)

// Recognise reads what Tim typed to add a source as a Farcaster account
// or channel, a link on farcaster.xyz or warpcast.com, and gives its
// address, the link to its page: https://farcaster.xyz/<name> or
// https://farcaster.xyz/~/channel/<name>. A source is a link and nothing
// else, as Tim asked on 17 December 2026, so /channel and @name are no
// addresses. Text that is not a link on Farcaster gives "", and one
// written wrong an error.
func Recognise(text string) (string, error) {
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || sources.Site(u.Host) != "farcaster.xyz" {
		return "", nil
	}
	f, err := ParseAddress(text)
	if err != nil {
		return "", err
	}
	return f.Page(), nil
}

// Page is the channel's or the account's page on farcaster.xyz.
func Page(address string) string {
	f, err := ParseAddress(address)
	if err != nil {
		return ""
	}
	return f.Page()
}

// Page is the channel's or the account's page on farcaster.xyz, its
// address.
func (f Feed) Page() string {
	if f.Channel != "" {
		return "https://farcaster.xyz/~/channel/" + f.Channel
	}
	return "https://farcaster.xyz/" + f.User
}

// ParseAddress reads a source's address, the link to an account or a
// channel on farcaster.xyz or warpcast.com. A link and nothing else: an
// @ or a / means nothing to the app, as Tim asked on 17 December 2026.
func ParseAddress(address string) (Feed, error) {
	u, err := url.Parse(strings.ToLower(strings.TrimSpace(address)))
	if err != nil || u.Scheme != "https" || u.Host == "" || sources.Site(u.Host) != "farcaster.xyz" {
		return Feed{}, fmt.Errorf("%q is not a Farcaster account or channel", address)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case len(parts) >= 3 && parts[0] == "~" && parts[1] == "channel" && channel.MatchString(parts[2]):
		return Feed{Channel: parts[2]}, nil
	case parts[0] != "~" && username.MatchString(parts[0]):
		return Feed{User: parts[0]}, nil
	}
	return Feed{}, fmt.Errorf("%q is not a Farcaster account or channel", address)
}

// Older is the link an address a build before 17 December 2026 kept for
// an account or a channel stands for, "" for any other. Those builds
// kept an account as @name and a channel as /name. Only
// collect.AddStarting asks it, to write such an address in Tim's folder
// as its link, see collect.Kind.Older.
func Older(address string) string {
	a := strings.ToLower(address)
	if name, ok := strings.CutPrefix(a, "/"); ok && channel.MatchString(name) {
		return Feed{Channel: name}.Page()
	}
	if name, ok := strings.CutPrefix(a, "@"); ok && username.MatchString(name) {
		return Feed{User: name}.Page()
	}
	return ""
}

// cursor is where the next read carries on: an account's fid, looked up
// once, and when the newest cast read was cast.
type cursor struct {
	FID   int64     `json:"fid,omitempty"`
	After time.Time `json:"after,omitzero"`
}

func parseCursor(s string) cursor {
	var c cursor
	if s == "" || json.Unmarshal([]byte(s), &c) != nil || c.FID < 0 {
		return cursor{}
	}
	return c
}

func (c cursor) String() string {
	if c == (cursor{}) {
		return ""
	}
	b, _ := json.Marshal(c)
	return string(b)
}

// Read asks the account or the channel for its casts since the cursor.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	feed, err := ParseAddress(req.Source.Address)
	if err != nil {
		return sources.Result{}, err
	}
	api := r.API
	if api == "" {
		api = API
	}
	header := http.Header{"X-Api-Key": {req.Key}, "Accept": {"application/json"}}
	cur := parseCursor(req.Source.Cursor)
	var list string
	if feed.Channel != "" {
		list = api + "/v2/farcaster/feed/channels?" + url.Values{"channel_ids": {feed.Channel}, "limit": {strconv.Itoa(Limit)}}.Encode()
	} else {
		if cur.FID == 0 {
			ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: api + "/v2/farcaster/user/by_username?" + url.Values{"username": {feed.User}}.Encode(), Header: header})
			if err != nil {
				return sources.Result{}, err
			}
			if cur.FID, err = ParseUser(ans.Body); err != nil {
				return sources.Result{}, err
			}
		}
		list = api + "/v2/farcaster/feed/user/casts?" + url.Values{"fid": {strconv.FormatInt(cur.FID, 10)}, "limit": {strconv.Itoa(Limit)}, "include_replies": {"false"}}.Encode()
	}
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: list, Header: header})
	if err != nil {
		return sources.Result{Cursor: cur.String()}, err
	}
	after := req.Since
	if cur.After.After(after) {
		after = cur.After
	}
	items, hashes, err := parseCasts(ans.Body, after)
	if err != nil {
		return sources.Result{Cursor: cur.String()}, err
	}
	for i := range items {
		items[i].Source = req.Source.ID
		if items[i].At.After(cur.After) {
			cur.After = items[i].At
		}
	}
	// A cast farcaster.xyz hides is read, so the cursor passes it, and
	// left out, since its link opens nothing but an error, issue #48.
	hidden := r.hidden(ctx, hashes)
	items = slices.DeleteFunc(items, func(it store.Item) bool { return hidden[it.ID] })
	return sources.Result{Items: items, Cursor: cur.String()}, nil
}

// hidden are the items, by their ID, of the casts farcaster.xyz says it
// does not show. Neynar hands over every cast on the network, and the app
// at farcaster.xyz hides those of some accounts: its page of such a cast
// says "Error retrieving data", and its own API "Cast 0x... is not
// available", as Tim saw on 17 December 2026. Only that answer hides a
// cast: one that cannot be had, or says anything else, keeps it, so an
// API that moves or goes down loses no cast. Checks casts are asked
// about at once.
func (r Reader) hidden(ctx context.Context, hashes map[string]string) map[string]bool {
	app := cmp.Or(r.App, Web)
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		hidden = map[string]bool{}
		turns  = make(chan struct{}, Checks)
	)
	for id, h := range hashes {
		wg.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			address := app + Shown + "?" + url.Values{"castHash": {h}, "limit": {"15"}}.Encode()
			ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: address, ReadMissing: true})
			if err != nil || !ans.Missing || !Hidden(ans.Body, h) {
				return
			}
			mu.Lock()
			hidden[id] = true
			mu.Unlock()
		})
	}
	wg.Wait()
	return hidden
}

// Hidden says whether farcaster.xyz's answer of a 404 about a cast,
// doc, says it hides the cast whose hash is hash: an error that says
// "Cast <hash> is not available", the hash written as it is asked.
func Hidden(doc []byte, hash string) bool {
	var a struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if json.Unmarshal(doc, &a) != nil {
		return false
	}
	for _, e := range a.Errors {
		if strings.EqualFold(e.Message, "Cast "+hash+" is not available") {
			return true
		}
	}
	return false
}

// ErrNotNeynar is an answer that is not Neynar's.
var ErrNotNeynar = errors.New("Neynar did not answer as its API does")

// ParseUser reads Neynar's answer to a lookup by username and gives the
// account's fid.
func ParseUser(doc []byte) (int64, error) {
	var u struct {
		User *struct {
			FID int64 `json:"fid"`
		} `json:"user"`
	}
	if err := json.Unmarshal(doc, &u); err != nil || u.User == nil || u.User.FID <= 0 {
		return 0, ErrNotNeynar
	}
	return u.User.FID, nil
}

// ParseCasts reads Neynar's answer of casts and gives those cast after
// after, oldest first, each with its page on the web.
func ParseCasts(doc []byte, after time.Time) ([]store.Item, error) {
	items, _, err := parseCasts(doc, after)
	return items, err
}

// parseCasts is ParseCasts, and the whole hash of each item's cast, by
// the item's ID.
func parseCasts(doc []byte, after time.Time) ([]store.Item, map[string]string, error) {
	var f struct {
		Casts *[]struct {
			Hash      string    `json:"hash"`
			Text      string    `json:"text"`
			Timestamp time.Time `json:"timestamp"`
			Author    struct {
				Username    string `json:"username"`
				DisplayName string `json:"display_name"`
			} `json:"author"`
			Embeds []struct {
				URL      string `json:"url"`
				Metadata *struct {
					HTML *struct {
						Title       string `json:"ogTitle"`
						Description string `json:"ogDescription"`
					} `json:"html"`
				} `json:"metadata"`
			} `json:"embeds"`
		} `json:"casts"`
	}
	if err := json.Unmarshal(doc, &f); err != nil || f.Casts == nil {
		return nil, nil, ErrNotNeynar
	}
	casts := *f.Casts
	if len(casts) > Limit*2 {
		casts = casts[:Limit*2]
	}
	var items []store.Item
	hashes := map[string]string{}
	for _, c := range casts {
		h := strings.ToLower(c.Hash)
		name := strings.ToLower(c.Author.Username)
		if !hash.MatchString(h) || !username.MatchString(name) || !c.Timestamp.After(after) {
			continue
		}
		text := sources.Plain(c.Text, sources.MaxText)
		var links []string
		var linked []store.Linked
		for _, e := range c.Embeds {
			link, ok := sources.Page(nil, e.URL)
			if !ok || slices.Contains(links, link) || len(links) == 10 {
				continue
			}
			links = append(links, link)
			// Neynar reads the page's head for its card.
			if e.Metadata != nil && e.Metadata.HTML != nil {
				if l, ok := sources.Said(link, e.Metadata.HTML.Title, e.Metadata.HTML.Description); ok {
					linked = append(linked, l)
				}
			}
		}
		if text == "" && len(links) == 0 {
			continue
		}
		author := "@" + name
		hashes[sources.ItemID("farcaster", h)] = h
		items = append(items, store.Item{
			ID:     sources.ItemID("farcaster", h),
			Author: author,
			At:     c.Timestamp.UTC(),
			URL:    Web + "/" + name + "/" + h[:10],
			Text:   text,
			Links:  links,
			Linked: linked,
			Kind:   "cast",
		})
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	return items, hashes, nil
}
