package x

import (
	"errors"

	"ethertimes/internal/publish"
	"ethertimes/internal/store"
)

// What X charges, in millionths of a dollar, as the guides read on 18
// December 2026 give it, since docs.x.com could not be read from where
// this was written: a post, a post with a link, the account looked up
// and one post read. Held from the X budget before each call, see
// publish.Share.
const (
	PostCost     = 15_000
	LinkPostCost = 200_000
	LookupCost   = 10_000
	ReadCost     = 5_000
)

// X is a publish.Network.
var _ publish.Network = (*X)(nil)

// Name is X as the budgets and Brief.Threads name it, and Title as
// people do.
func (x *X) Name() string  { return store.PaidX }
func (x *X) Title() string { return "X" }

// Link is the page of the post id, under x.com/i/status, which X opens
// under its account, "" for an ID X would not give, see isID.
func Link(id string) string {
	if !isID(id) {
		return ""
	}
	return "https://x.com/i/status/" + id
}

// Fits says whether text is one post as it is, for every account or,
// long, for one that pays for long posts.
func (x *X) Fits(text string, long bool) bool {
	return Count(text) <= most(long) && x.Takes(text) == nil
}

// Takes says X refuses a post with more than one cashtag, see
// store.CashtagsAPost.
func (x *X) Takes(text string) error {
	if len(store.Cashtags(text)) > store.CashtagsAPost {
		return ErrCashtags
	}
	return nil
}

// ErrCashtags is a post with more cashtags than X takes.
var ErrCashtags = errors.New("X takes one cashtag in a post. The preview shows those too many in red")

// Fit is text cut to one post, see Fit.
func (x *X) Fit(text string, long bool) string { return Fit(text, most(long)) }

// most is the most a post may weigh, long or not.
func most(long bool) int {
	if long {
		return Long
	}
	return Most
}

// Cost is what posting text costs: more when X may take a word in it for
// a link, as Count does.
func (x *X) Cost(text string) int64 {
	if linkLike.MatchString(text) {
		return LinkPostCost
	}
	return PostCost
}

// FindCost is the most a look up costs: the account, and the posts read.
func (x *X) FindCost() int64 { return LookupCost + looked*ReadCost }
