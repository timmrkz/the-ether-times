package collect

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/sources/data"
	"ethertimes/internal/sources/events"
	"ethertimes/internal/sources/exa"
	"ethertimes/internal/sources/farcaster"
	"ethertimes/internal/sources/feed"
	"ethertimes/internal/sources/forum"
	"ethertimes/internal/sources/github"
	"ethertimes/internal/sources/site"
	"ethertimes/internal/sources/x"
	"ethertimes/internal/store"
)

// Readers is the table of kinds: every kind of source the app reads, with
// what it needs, each reading through client. A new kind is a package
// under internal/sources and a line here. GitHub has no Reader: its links
// are followed, and a repository an older build read is taken off
// Sources, since Kind.Knows knows none.
func Readers(client *http.Client) Kinds {
	return Kinds{
		store.KindFeed: {Name: "Feed", Reader: feed.Reader{Client: client}, Probe: feed.Probe, Page: feed.Page, Suggest: 2, Starting: picked(store.KindFeed)},
		store.KindForum: {Name: "Forum", Reader: forum.Reader{Client: client}, Recognise: forum.Recognise, Probe: forum.Probe, Page: forum.Page, Suggest: 1,
			Starting: picked(store.KindForum)},
		store.KindGitHub: {Name: "GitHub", Key: keys.GitHub, Recognise: github.Recognise, Follow: github.Reader{Client: client},
			Knows: func(string) bool { return false }},
		store.KindX: {Name: "X", Reader: x.Reader{Client: client}, Key: keys.X, Paid: store.PaidX, Fewest: x.MinPosts, Recognise: x.Recognise, Older: x.Older, Page: x.Page, Account: x.Account,
			Follow: x.Embed{Client: client}, FollowsFree: true, Suggest: 2, Post: x.Post, Starting: picked(store.KindX)},
		store.KindBookmarks: {Name: "Bookmarks", Reader: x.Bookmarks{Client: client}, Paid: store.PaidX, Picked: true, Picks: x.Picks, Unset: x.NotConnected, Quiet: true, Recognise: x.RecogniseBookmarks,
			Title: func(string) string { return "Your bookmarks on X" }, Page: func(string) string { return x.BookmarksPage },
			Starting: []store.Source{{Kind: store.KindBookmarks, Address: x.BookmarksPage}}},
		store.KindFarcaster: {Name: "Farcaster", Reader: farcaster.Reader{Client: client}, Key: keys.Neynar,
			Recognise: farcaster.Recognise, Older: farcaster.Older, Page: farcaster.Page},
		store.KindData: {Name: "Data", Reader: data.Reader{Client: client}, Title: data.Title, Page: data.Page, Quiet: true, Walks: true, Most: data.Most, PlaceName: data.PlaceName,
			Starting: data.Starting(), Knows: data.Known, Recognise: data.Recognise},
		store.KindEvents: {Name: "Events", Reader: events.Reader{Client: client}, Title: events.Title, Page: events.Page, Quiet: true,
			Starting: events.Starting(), Knows: events.Known, Recognise: events.Recognise},
		store.KindSite: {Name: "Site", Reader: site.Reader{Client: client}, Probe: site.Probe, ProbeLast: true, Page: site.Page},
		store.KindExa: {Name: "Search", Reader: exa.Reader{Client: client}, Key: keys.Exa, Paid: store.PaidExa, Fewest: exa.Results, Recognise: exa.Recognise,
			Origins: exa.Reader{Client: client}.Origins},
	}
}

// Kinds are the kinds of source the app reads, by their kind.
type Kinds map[store.SourceKind]Kind

// SignedIn has the bookmarks read as the account owner gives, the app's
// one sign-in to X, and with the authors the app knows, see x.Bookmarks.
func (k Kinds) SignedIn(client *http.Client, owner func(context.Context) (x.Owner, error), authors func() map[string]x.Author) {
	b := k[store.KindBookmarks]
	b.Reader = x.Bookmarks{Client: client, Owner: owner, Authors: authors}
	k[store.KindBookmarks] = b
}

// ErrNotASource is text that names no source the app can read.
var ErrNotASource = errors.New("this names no source. A search is added as search: and its words")

// Recognise reads what Tim typed or pasted to add a source: whatever a
// kind's Recognise knows, the link to an X account, a Farcaster account
// or channel, or search: or tweets: and words. A link none of them
// knows is given with no kind, for Probe to ask. Words that are none of
// these name no source, since the field they are typed in also searches
// the list.
func (k Kinds) Recognise(text string) (store.Source, error) {
	t := strings.TrimSpace(text)
	if t == "" {
		return store.Source{}, ErrNotASource
	}
	if !strings.Contains(t, "://") && looksLikeLink(t) {
		t = "https://" + t
	}
	if rest, ok := strings.CutPrefix(t, "http://"); ok {
		t = "https://" + rest
	}
	for _, kind := range k.sorted() {
		if k[kind].Recognise == nil {
			continue
		}
		address, err := k[kind].Recognise(t)
		if err != nil {
			return store.Source{}, err
		}
		if address != "" {
			return store.Source{Kind: kind, Address: address}, nil
		}
	}
	u, err := url.Parse(t)
	if err != nil || u.Host == "" || !strings.Contains(t, "://") {
		return store.Source{}, ErrNotASource
	}
	if u.Scheme != "https" || u.User != nil {
		return store.Source{}, fmt.Errorf("%q is not an https link", text)
	}
	return store.Source{Address: u.String()}, nil
}

// sorted is the kinds in one order, so a text two kinds could know is
// always given to the same one.
func (k Kinds) sorted() []store.SourceKind {
	return slices.Sorted(maps.Keys(k))
}

// Title is how Sources names a source: the name the user gave it, or
// else what it is named without one, see Unnamed.
func (k Kinds) Title(s store.Source) string { return cmp.Or(s.Name, k.Unnamed(s)) }

// Unnamed is how a source with no name of the user's is named: by the
// name its kind gives it, like a dashboard's, or else the link its name
// opens, Page, without its https://. A name that reads as a link is the
// link it opens, never a shorter one, as Tim asked on 18 December 2026.
func (k Kinds) Unnamed(s store.Source) string {
	if title := k[s.Kind].Title; title != nil {
		return title(s.Address)
	}
	return strings.TrimPrefix(cmp.Or(k.Page(s), s.Address), "https://")
}

// UnreadPicks is why o, one source's reading, did not bring the posts Tim
// picked himself, "" when it did or its kind gives none he picked. Any
// other source that was not read says so in its row on Sources, but a
// bookmark was put there to be in the brief, and Tim looks for it on
// Today, where he pressed Collect. His report of 22 December 2026 was of
// bookmarks that were missing with nothing said there. A kind he never
// set up is no such reason, see Kind.Unset.
func (k Kinds) UnreadPicks(o Outcome) string {
	why := cmp.Or(o.Error, o.Skipped)
	if kind := k[o.Kind]; !kind.Picked || why == "" || why == string(kind.Unset) {
		return ""
	}
	return k.Title(store.Source{Kind: o.Kind, Address: o.Address}) + " were not read. " + why
}

// Accounts is the accounts on X and Farcaster of the sources the app
// reads or read, those it only suggested or Tim removed left out, for
// Tags to suggest where a story names them, see store.Suggest.
func (k Kinds) Accounts(srcs []*store.Source) []store.Account {
	var out []store.Account
	for _, s := range srcs {
		fn := k[s.Kind].Account
		if fn == nil || s.State == store.Suggested || s.State == store.Removed {
			continue
		}
		if a, ok := fn(*s); ok {
			out = append(out, a)
		}
	}
	return out
}

// Page is where a person looks at s on the web, as its name in Sources
// opens it: its kind's page, "" for a kind with none, like a search,
// and only ever a page on the web.
func (k Kinds) Page(s store.Source) string {
	page := ""
	if fn := k[s.Kind].Page; fn != nil {
		page = fn(s.Address)
	}
	u, err := url.Parse(page)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return page
}

// ErrDaySpent is a search paced to the day's share that today's share
// held back, though the month had room, see Kinds.Origins.
var ErrDaySpent = errors.New("today's share of the month is spent")

// ErrNoOrigins is a table where no kind can tell where a story started,
// or none whose key is saved.
var ErrNoOrigins = errors.New("no kind with its key can tell where a story started")

// KeysOf is the keys a collection reads srcs with, each once, those of the
// sources it reads alone.
func (k Kinds) KeysOf(srcs []*store.Source) []keys.Kind {
	var out []keys.Kind
	for _, s := range srcs {
		if kind := k[s.Kind]; s.Due() && kind.Reader != nil && kind.Key != "" && !slices.Contains(out, kind.Key) {
			out = append(out, kind.Key)
		}
	}
	return out
}

// CanSearch says a kind can tell where words were published and its key
// is saved, so Origins has somebody to ask.
func (k Kinds) CanSearch(keyring Keys) bool {
	for _, t := range k {
		if t.Origins == nil {
			continue
		}
		if t.Key == "" {
			return true
		}
		if _, err := keyring.Get(t.Key); err == nil {
			return true
		}
	}
	return false
}

// Origins asks the first kind that can, by its Origins, where words were
// first published between from and to, outside the sites leave names,
// store.Exclusions.Leave, with its key from keys and
// spending from its month in budgets, paced to the day's share when
// paced, as a collection's reads are, see store.Data.Share. It gives the pages, earliest
// first, and what the search cost. store.ErrOverBudget is a month with
// no room left, and ErrNoOrigins a kind without its key.
func (k Kinds) Origins(ctx context.Context, keyring Keys, budgets *Budgets, paced bool, words string, from, to time.Time, leave []string) ([]sources.Origin, int64, error) {
	for _, kind := range k.sorted() {
		t := k[kind]
		if t.Origins == nil {
			continue
		}
		key := ""
		if t.Key != "" {
			got, err := keyring.Get(t.Key)
			if errors.Is(err, keys.ErrNoKey) {
				continue
			}
			if err != nil {
				return nil, 0, err
			}
			key = got
		}
		var spent *spending
		var b sources.Budget
		if t.Paid != "" {
			spent = &spending{budget: budgets.of(t.Paid), paced: paced}
			b = spent
			defer spent.release()
		}
		got, err := t.Origins(ctx, key, b, words, from, to, leave)
		var cost int64
		if spent != nil {
			cost, _ = spent.total()
			if errors.Is(err, store.ErrOverBudget) && spent.paceSpent() {
				err = fmt.Errorf("%w: %w", ErrDaySpent, err)
			}
		}
		return got, cost, err
	}
	return nil, 0, ErrNoOrigins
}

// Paid says whether a source of kind costs money to read.
func (k Kinds) Paid(kind store.SourceKind) bool { return k[kind].Paid != "" }

// looksLikeLink says whether t, written without https://, is a link
// all the same: one word whose first part is a host, like
// blog.ethereum.org/en.
func looksLikeLink(t string) bool {
	if strings.ContainsAny(t, " \t") {
		return false
	}
	host, _, _ := strings.Cut(t, "/")
	return strings.Contains(host, ".") && !strings.HasPrefix(host, ".") && !strings.HasSuffix(host, ".") && !strings.Contains(host, ":")
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// probeTime bounds how long adding a link may ask it.
const probeTime = 20 * time.Second

// Probe asks a link Recognise could not place which kind it is, through
// each kind's own Probe: a feed, a page that names its feed, a forum, a
// page that lists a site's articles. It gives the source to add, or
// says the link is none of them. A kind that says ProbeLast is asked
// after the others, so a site's feed is read rather than its list of
// articles.
func (k Kinds) Probe(ctx context.Context, client *http.Client, link string) (store.Source, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	var failed error
	order := k.sorted()
	slices.SortStableFunc(order, func(a, b store.SourceKind) int {
		return cmp.Compare(b2i(k[a].ProbeLast), b2i(k[b].ProbeLast))
	})
	for _, kind := range order {
		if k[kind].Probe == nil {
			continue
		}
		address, err := k[kind].Probe(ctx, client, link)
		if address != "" {
			// What a kind found may be what another kind knows as its
			// own: a forum's page names its feed of topics, which the
			// forum is read through, see forum.Recognise.
			if own, err := k.Recognise(address); err == nil && own.Kind != "" {
				return own, nil
			}
			return store.Source{Kind: kind, Address: address}, nil
		}
		if err != nil && failed == nil {
			failed = err
		}
	}
	host := link
	if u, err := url.Parse(link); err == nil && u.Host != "" {
		host = u.Host
	}
	if failed != nil {
		return store.Source{}, fmt.Errorf("%s could not be read: %w", host, failed)
	}
	return store.Source{}, fmt.Errorf("%s has no feed, is no forum and lists no articles the app can read%s. Give the page that lists them, like its blog", host, sent(ctx, client, link))
}

// sent says what link sent the app, for the error of a link that is no
// source: the kind of document, and a page's title, which tells a check
// for robots, "Access Denied" or "Just a moment...", from a real page.
// The browser may be sent another, as www.occ.gov's feed was, issue 114.
// "" when it cannot be read again.
func sent(ctx context.Context, client *http.Client, link string) string {
	a, err := sources.Fetch(ctx, client, sources.Call{Address: link})
	if err != nil {
		return ""
	}
	what := strings.TrimSpace(strings.SplitN(a.Type, ";", 2)[0])
	if what == "" {
		what = "a document of no type"
	}
	out := ". It sent the app " + sources.Plain(what, 60)
	if title := sources.TitleOf(a.Body, 80); title != "" {
		out += fmt.Sprintf(", titled %q", title)
	}
	return out
}
