// Package farcaster reads Farcaster through Neynar's API, free tier:
// the casts of chosen accounts and of the ethereum channel. An account
// or a channel is asked for its newest casts, and those cast since the
// last collection are an item each.
package farcaster

import (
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
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// API is Neynar's API.
const API = "https://api.neynar.com"

// Web is where a cast is read on the web.
const Web = "https://farcaster.xyz"

// Limit is how many casts one read asks for, the newest first. A channel
// gets a few dozen a day, the free tier allows up to 100 at once.
const Limit = 100

// Reader reads Farcaster through its client, from API or the server a
// test gives.
type Reader struct {
	Client *http.Client
	API    string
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

// Recognise reads what Tim typed to add a source as a Farcaster channel,
// /ethereum, or a link on farcaster.xyz or warpcast.com to an account or
// a channel, and gives its address, /channel or @name. Text that is not
// about Farcaster gives "", and one written wrong an error.
func Recognise(text string) (string, error) {
	u, err := url.Parse(text)
	onFarcaster := err == nil && u.Host != "" && sources.Site(u.Host) == "farcaster.xyz"
	if !strings.HasPrefix(text, "/") && !onFarcaster {
		return "", nil
	}
	f, err := ParseAddress(text)
	if err != nil {
		return "", err
	}
	if f.Channel != "" {
		return "/" + f.Channel, nil
	}
	return "@" + f.User, nil
}

// Title is how Sources names a Farcaster source: a channel as Farcaster
// /name, an account as its @name.
func Title(address string) string {
	if f, err := ParseAddress(address); err == nil && f.Channel != "" {
		return "Farcaster /" + f.Channel
	}
	return address
}

// Page is the channel's or the account's page on farcaster.xyz.
func Page(address string) string {
	f, err := ParseAddress(address)
	switch {
	case err != nil:
		return ""
	case f.Channel != "":
		return "https://farcaster.xyz/~/channel/" + f.Channel
	}
	return "https://farcaster.xyz/" + f.User
}

// ParseAddress reads a source's address as Tim gives it: @name or a
// link to the account, /ethereum or a link to the channel.
func ParseAddress(address string) (Feed, error) {
	a := strings.ToLower(strings.TrimSpace(address))
	if strings.Contains(a, "://") {
		u, err := url.Parse(a)
		if err != nil || u.Scheme != "https" {
			return Feed{}, fmt.Errorf("%q is not a Farcaster account or channel", address)
		}
		if sources.Site(u.Host) != "farcaster.xyz" {
			return Feed{}, fmt.Errorf("%q is not a Farcaster account or channel", address)
		}
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		switch {
		case len(parts) >= 3 && parts[0] == "~" && parts[1] == "channel":
			a = "/" + parts[2]
		case len(parts) >= 1:
			a = "@" + parts[0]
		}
	}
	switch {
	case strings.HasPrefix(a, "/") && channel.MatchString(a[1:]):
		return Feed{Channel: a[1:]}, nil
	case strings.HasPrefix(a, "@") && username.MatchString(a[1:]):
		return Feed{User: a[1:]}, nil
	}
	return Feed{}, fmt.Errorf("%q is not a Farcaster account or channel", address)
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
	items, err := ParseCasts(ans.Body, after)
	if err != nil {
		return sources.Result{Cursor: cur.String()}, err
	}
	for i := range items {
		items[i].Source = req.Source.ID
		if items[i].At.After(cur.After) {
			cur.After = items[i].At
		}
	}
	return sources.Result{Items: items, Cursor: cur.String()}, nil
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
		return nil, ErrNotNeynar
	}
	casts := *f.Casts
	if len(casts) > Limit*2 {
		casts = casts[:Limit*2]
	}
	var items []store.Item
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
	return items, nil
}
