package farcaster

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/publish"
	source "ethertimes/internal/sources/farcaster"
	"ethertimes/internal/store"
)

// Most is the most bytes a cast may hold, and Long a long cast, which
// every account may cast, as Farcaster's node read on 19 December 2026
// gives them. Neynar's reference does not say whether it casts a text
// over Most as a long cast by itself, so a cast refused as too long is
// cast again cut to Most, as publish.Share does for every network.
const (
	Most = 320
	Long = 1024
)

// Farcaster is a publish.Network.
var _ publish.Network = (*Farcaster)(nil)

// Name is Farcaster as Brief.Threads names it, and Title as people do.
func (f *Farcaster) Name() string  { return store.NetworkFarcaster }
func (f *Farcaster) Title() string { return "Farcaster" }

// Link is the page of the cast id, on Neynar's explorer by its whole
// hash, as the app links a cast it reads, "" for an ID Post would not
// give, see hashOf.
func Link(id string) string {
	if hash, ok := hashOf(id); !ok || hash != id {
		return ""
	}
	return source.Explorer + id
}

// Fits says whether text is one cast as it is, a long cast or not.
func (f *Farcaster) Fits(text string, long bool) bool { return len(text) <= most(long) }

// Takes says Farcaster refuses no words the app knows of.
func (f *Farcaster) Takes(string) error { return nil }

// Fit is text cut to one cast, see Fit.
func (f *Farcaster) Fit(text string, long bool) string { return Fit(text, most(long)) }

// most is the most bytes a cast may hold, long or not.
func most(long bool) int {
	if long {
		return Long
	}
	return Most
}

// Cost is what a cast costs from a budget of the app's: nothing, since
// Neynar counts its calls against the plan the user pays it for, not
// per cast.
func (f *Farcaster) Cost(string) int64 { return 0 }

// FindCost is what looking a cast up costs from a budget: nothing, as
// Cost.
func (f *Farcaster) FindCost() int64 { return 0 }

// ellipsis ends a cast that was cut, three bytes of it.
const ellipsis = "…"

// Fit is text as one cast of at most most bytes: whole when it fits, or
// else cut at the last whole word that fits and ended in three dots, as
// the user chose for X on 17 December 2026. A word too long to fit alone
// is cut where it runs over, never inside a letter.
func Fit(text string, most int) string {
	if len(text) <= most {
		return text
	}
	room := most - len(ellipsis)
	if room <= 0 {
		return ""
	}
	for end := len(text); end > 0; {
		cut := strings.LastIndexFunc(text[:end], unicode.IsSpace)
		if cut <= 0 {
			break
		}
		end = cut
		head := strings.TrimRightFunc(text[:end], func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune(",;:.-–—", r) })
		if head != "" && len(head) <= room {
			return head + ellipsis
		}
	}
	// No whole word fits: as many letters as do.
	end := room
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + ellipsis
}
