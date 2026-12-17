// Package substack finds a brief Tim sent from Substack on the
// publication's public feed, which every Substack publication has at
// /feed, the one way Substack lets an app read what it published. It
// opens nothing and posts nothing: Substack has no way for an app to
// post, so the brief reaches it by the clipboard, see internal/publish's
// handoff.go and docs/decisions/2026-12-17-publishing-on-substack.md.
// The feed is untrusted, and is read by internal/sources/feed, which is
// fuzzed.
package substack

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"

	"ethertimes/internal/publish"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/feed"
)

// Feed is the feed of the publication at Host, the host Settings keep,
// read through Client.
type Feed struct {
	Client *http.Client
	Host   func() string
}

// ErrNoAddress is a feed asked for before Settings name the publication.
var ErrNoAddress = errors.New("Settings name no Substack address yet")

// NewPost is the page of a new post on the publication at host, the one
// Substack's own New post button opens.
func NewPost(host string) string {
	return (&url.URL{Scheme: "https", Host: host, Path: "/publish/post", RawQuery: "type=newsletter"}).String()
}

// Find gives the page and the time of the newest post since since whose
// title is subject, "" for none.
func (f Feed) Find(ctx context.Context, subject string, since time.Time) (string, time.Time, error) {
	host := f.Host()
	if host == "" {
		return "", time.Time{}, ErrNoAddress
	}
	address := (&url.URL{Scheme: "https", Host: host, Path: "/feed"}).String()
	ans, err := sources.Fetch(ctx, f.Client, sources.Call{Address: address})
	if err != nil {
		return "", time.Time{}, err
	}
	base, _ := url.Parse(address)
	items, err := feed.Parse(ans.Body, base, since, time.Time{})
	if err != nil {
		return "", time.Time{}, err
	}
	var link string
	var at time.Time
	for _, it := range items {
		if publish.SameTitle(it.Title, subject) && it.At.After(at) {
			link, at = it.URL, it.At
		}
	}
	return link, at, nil
}
