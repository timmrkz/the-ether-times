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
	posts, err := feed.Parse(ans.Body, base)
	if err != nil {
		return "", time.Time{}, err
	}
	var link string
	var at time.Time
	for _, p := range posts {
		// A post with no date is none that can be told as this brief's.
		if p.At.Before(since) || !p.At.After(at) {
			continue
		}
		if it, ok := p.Item(); ok && publish.SameTitle(it.Title, subject) {
			link, at = it.URL, it.At
		}
	}
	return link, at, nil
}
