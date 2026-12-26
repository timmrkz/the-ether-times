// Package sources is the one interface every kind of source is read
// through, and what the kinds share: one call to a source, Fetch, that
// costs nothing when nothing changed, the budget of a paid API, text
// made plain, and Follower, which reads what a link leads to. Each kind is a package of its
// own under it, feed, forum, site, github, x, farcaster, exa, data and
// events, see the decision record 2026-12-09-sources-read-through-one-interface.md.
//
// A reader writes nothing. It takes a source as it stands and gives what
// it found and where the next collection carries on, and the collection,
// internal/collect, is the one writer of items, cursors and health.
// Everything a reader reads is untrusted: it goes through a parser made
// for it, held to a size, and fuzzed.
//
// Fetch is held to a size and to https and never sends a key on to
// another host. A kind that knows a site gives a Follower, which reads
// what a link there leads to from its own API, never from the link, but
// for internal/sources/page, which reads a page the user links to
// itself. PublicClient is how the brief's links are asked for, and it
// reaches only the internet, never the Mac or its network. Retold says
// whether a link is of a site left out: the built-in Retellers, the
// sites where news is retold rather than started, but those the user
// removed, and the user's own, store.Exclusions. A search for a story's
// start and the story's own links both leave them out. A dashboard is
// the kind data, a site the reader walks a few places of at a time, a
// chart or a list, by a map it keeps of them, and it gives only what
// stands out in them, worked out in Go, see
// docs/decisions/2026-12-12-stories-told-by-numbers.md.
package sources

import (
	"context"
	"errors"
	"time"

	"ethertimes/internal/store"
)

// Reader reads one kind of source.
type Reader interface {
	Read(ctx context.Context, req Request) (Result, error)
}

// Request is one source to read, as the collection hands it over.
type Request struct {
	Source store.Source
	// Key is the API key of the kind, empty for a kind that needs none.
	// It never goes into an error or the log.
	Key string
	// Since is the moment the read asks from: the start of the brief's
	// window, or the source's own last whole read when that is earlier,
	// see collect's askedFrom. A feed read for the first time gives what
	// it has, often months of it, and only the window's part is news.
	Since time.Time
	// Fresh is the first day whose news is still news, see
	// store.FreshFrom. The days of a site that is walked run behind, and
	// one before it is too old for the brief, so it takes no place of a
	// newer one. A post a feed lists later than it dates it is news from
	// this day on. Zero for no such day.
	Fresh time.Time
	// Budget is the month's money of a paid API, nil for a kind that
	// costs nothing.
	Budget Budget
	// Map is the source's map of places, for a kind that walks a site,
	// nil for every other, see store.Map. Briefs is how many briefs went
	// out before this collection, what its waits are counted in.
	Map    *store.Map
	Briefs int
	// Ran is, for a kind that walks a site, how each kind of place of the
	// source fared in the last briefs that went out, by the kind's name:
	// how many findings of it were offered, and how many ran. The walk
	// draws more often from the kinds whose findings Tim kept.
	Ran map[string]store.PlaceCount
	// Bars is, for a kind that walks a site, how far a share of a top or
	// a week's number must have moved to be offered, worked out from what
	// Tim took in and passed over.
	Bars store.Bars
	// Seen says the collection has an item already, by its ID, for a
	// kind that walks a site: what the walk brings when nothing stands
	// out is then a number not brought before. Nil for every other kind.
	Seen func(id string) bool
	// Most is the most new items this read may give, worked out from
	// what the source usually gives, 0 for no limit, see collect's
	// cut-off. A reader that pays for each item asks for no more than
	// this, the newest, and sets Result.More when the source had more.
	// The collection keeps no more than this of any reader's items.
	Most int
	// Room is how long the reader may go on with work that can wait
	// without the collection waiting longer for it: how long the slowest
	// source on another host usually has to take, less what the other
	// sources on its host take. A reader that can leave some of its work
	// to the collections after does it in here.
	Room *Room
	// Calls is, for a kind that walks a site, how many calls of the
	// network this read may ask before it begins no more places, worked
	// out from what its reads usually ask, 0 for no limit, see collect's
	// cut-off. What it leaves it says by Result.More, and the next
	// collection goes on with it. A walk with a bound of its own, or a
	// history filled in Room, needs no other.
	Calls int
}

// Budget is the month's money of a paid API, in millionths of a dollar.
// A paid API charges for what a call returns, X for each post, so a
// reader holds what a full answer would cost, asks for no more than what
// it was given room for, and then spends what the answer really cost.
// Holding is what keeps two readers of one API from both spending the
// last of the month.
type Budget interface {
	// Hold sets aside up to most for one call and gives how much it set
	// aside: less when the month has less room left, and 0 when it has
	// none, which the reader answers with store.ErrOverBudget.
	Hold(most int64) int64
	// Spend counts what the call cost, once it answered or failed, and
	// gives back the rest of what was held. spent is never more than held.
	Spend(held, spent int64)
	// Once is Spend for a cost paid once and not again, like looking an
	// account up, so the month's end is not reckoned from it.
	Once(held, spent int64)
}

// Result is what a source gave.
type Result struct {
	// Items are what the source has that is new, as it said them. The
	// collection drops any it has seen before.
	Items []store.Item
	// Cursor is where the next collection carries on, or the one it was
	// handed when nothing changed. Given with an error, it is kept when it
	// is not empty: what the reader learned before it failed, an X
	// account's user ID that was paid for, is not asked for again.
	Cursor string
	// Address is where the source is now, when it moved since it was
	// added, "" when it did not: a repository that was renamed. The
	// collection keeps it as the source's address, with the cursor.
	Address string
	// Unchanged says the source answered that nothing changed since the
	// cursor, a 304, which costs nothing.
	Unchanged bool
	// Map is the source's map as the read left it, its places visited
	// marked, the ones that failed too, for the collection to keep, also
	// when the read failed. Nil for a kind that walks no site.
	Map *store.Map
	// Walk is the places the read visited, in the order it visited them,
	// and what each gave, for the log to say why a walk found what it
	// found. Nil for a kind that walks no site.
	Walk []Visit
	// Shares is how much of each part of the industry runs on Ethereum,
	// from a dashboard that counts it, for the collection to put on the
	// brief. Nil for every other source, and when none could be read.
	Shares []store.Share
	// More says the reader stopped at Request.Most while the source had
	// more, which it never asked for and skips for good: its cursor
	// carries on from the newest it read. For a kind that walks a site it
	// says the read left places at Request.Calls, for the next collection.
	More bool
	// Left says the read did not fail and still left news it found, or
	// could not ask for, to the next one: articles past what one read
	// takes, a list refused, a budget that ran out halfway. The next read
	// then asks from as far back as this one, see collect's askedFrom, or
	// what was left would be too old for it.
	Left bool
	// Calls is how many calls of the network a walk asked, but for the
	// site's index and what it filled in Room, what its cut-off is worked out from.
	Calls int
}

// Visit is one place a walk visited: its key and name, how many findings
// it gave, and why it gave none when it could not be read or the site
// said it is not there.
type Visit struct {
	Place    string
	Name     string
	Findings int
	Failed   string
	Gone     bool
	// Unnamed is why a finding of the place links CoinGecko by the ID
	// of its asset rather than by CoinGecko's own address, for the log.
	Unnamed string
	// Unproved is why what a finding says of the place is not told, for
	// the log: the price of all markets does not say it, or its number is
	// hardly Ethereum's.
	Unproved string
}

// Follower reads what a link leads to, for the links on a site its kind
// knows, one step deep and never a link on what it read, see the
// decision record 2026-12-11-what-a-link-leads-to.md. It reads through
// Fetch, from its kind's own API, never from an address a stranger
// wrote.
type Follower interface {
	// Follows says whether it reads what link leads to, asking nothing.
	Follows(link string) bool
	// Follow reads what link leads to, with the kind's key, empty for
	// none. A link it does not follow gives ErrNotFollowed.
	Follow(ctx context.Context, link, key string) (store.Linked, error)
}

// ErrNotFollowed is a link a Follower does not read.
var ErrNotFollowed = errors.New("the app does not read what this link leads to")

// Origin is a page published about something, as a search for where a
// story started gives it: its link, its title and when it was published.
type Origin struct {
	Link  string
	Title string
	At    time.Time
	// Text is the first letters of the page's text, plain, which the
	// local model judges the page by, empty when the search gave none.
	Text string
	// Rank is the page's place in the search's own order, from 0, the
	// closest to what was asked first, which a search that gives its pages
	// by when they were published would lose.
	Rank int
}

// NotAsked is a source its reader did not ask, for something only Tim
// can give, a sign-in: no failure of the source, and what it says is
// what he can do.
type NotAsked string

func (n NotAsked) Error() string { return string(n) }
