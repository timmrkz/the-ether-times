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

// Web is Farcaster's own app on the web, where its accounts and
// channels have their pages.
const Web = "https://farcaster.xyz"

// Explorer is where a cast is read on the web, by its whole hash:
// Neynar's explorer, which shows every cast on the network. farcaster.xyz
// hides the casts of accounts that have not accepted its terms since 15
// October 2026, and its link to such a cast opens only an error, issue
// #48. Tim chose the explorer over another app on 17 December 2026, since
// it shows the cast without speaking for any one app.
const Explorer = "https://explorer.neynar.com/"

// Limit is how many casts one page holds, the newest first. A channel
// gets a few dozen a day, the free tier allows up to 100 at once, and a
// busier day reads on to the next page, see Reader.Read.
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

// Recognise reads what Tim typed to add a source as a Farcaster account
// or channel, a link on farcaster.xyz or warpcast.com, and gives its
// address, the link to its page: https://farcaster.xyz/<name> or
// https://farcaster.xyz/~/channel/<name>. A source is a link and nothing
// else, as Tim asked on 17 December 2026, so /channel and @name are no
// addresses. Text that is not a link on Farcaster gives "", and one
// written wrong an error, as does a cast on Explorer.
func Recognise(text string) (string, error) {
	u, err := url.Parse(text)
	if err == nil && u.Host != "" && strings.EqualFold("https://"+u.Host+"/", Explorer) {
		// A cast on the explorer is Farcaster's, and no source: Find
		// sources takes it for no site to read either.
		return "", fmt.Errorf("%q is a cast, not a Farcaster account or channel", text)
	}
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
	after := req.Since
	if cur.After.After(after) {
		after = cur.After
	}
	// Page after page, until a page reaches back to the cursor or the
	// brief's window, so a busy channel loses none of its new casts,
	// issue 217: one page of the newest moved the cursor past the rest.
	var items []store.Item
	for page := ""; ; {
		address := list
		if page != "" {
			address += "&" + url.Values{"cursor": {page}}.Encode()
		}
		ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: address, Header: header})
		if err != nil {
			return sources.Result{Cursor: cur.String()}, err
		}
		got, err := ParseCasts(ans.Body, after)
		if err != nil {
			return sources.Result{Cursor: cur.String()}, err
		}
		items = append(items, got...)
		if page = nextPage(ans.Body, after); page == "" || after.IsZero() {
			break
		}
	}
	// A cast made while the pages were read moves the rest down, so the
	// last of one page comes again at the top of the next.
	seen := make(map[string]bool, len(items))
	items = slices.DeleteFunc(items, func(it store.Item) bool {
		if seen[it.ID] {
			return true
		}
		seen[it.ID] = true
		return false
	})
	slices.SortStableFunc(items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	for i := range items {
		items[i].Source = req.Source.ID
		if items[i].At.After(cur.After) {
			cur.After = items[i].At
		}
	}
	return sources.Result{Items: items, Cursor: cur.String()}, nil
}

// nextPage is Neynar's cursor for the page after doc, when that page
// may hold casts after after: there is one, and every cast on doc was
// cast after after, since the newest come first. "" when there is none
// to ask.
func nextPage(doc []byte, after time.Time) string {
	var f struct {
		Casts []struct {
			Timestamp time.Time `json:"timestamp"`
		} `json:"casts"`
		Next struct {
			Cursor string `json:"cursor"`
		} `json:"next"`
	}
	if json.Unmarshal(doc, &f) != nil || len(f.Casts) == 0 {
		return ""
	}
	for _, c := range f.Casts {
		if !c.Timestamp.After(after) {
			return ""
		}
	}
	return f.Next.Cursor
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
// after, oldest first, each with its page on Neynar's explorer.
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
			URL:    Explorer + h,
			Text:   text,
			Links:  links,
			Linked: linked,
			Kind:   "cast",
		})
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	return items, nil
}
