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
// under internal/sources and a line here.
func Readers(client *http.Client) Kinds {
	return Kinds{
		store.KindFeed:  {Name: "Feed", Reader: feed.Reader{Client: client}, Probe: feed.Probe, Title: feed.Title, Page: feed.Page, Suggest: 2},
		store.KindForum: {Name: "Forum", Reader: forum.Reader{Client: client}, Probe: forum.Probe, Title: forum.Title, Page: forum.Page, Suggest: 1},
		store.KindGitHub: {Name: "GitHub", Reader: github.Reader{Client: client}, Key: keys.GitHub,
			Recognise: github.Recognise, Title: github.Title, Page: github.Page, Follow: github.Reader{Client: client},
			Suggest: 1, Candidate: github.Candidate, Related: github.Reader{Client: client}.Related},
		store.KindX: {Name: "X", Reader: x.Reader{Client: client}, Key: keys.X, Paid: store.PaidX, Recognise: x.Recognise, Page: x.Page,
			Given: x.Embed{Client: client}, Suggest: 2, Post: x.Post},
		store.KindFarcaster: {Name: "Farcaster", Reader: farcaster.Reader{Client: client}, Key: keys.Neynar,
			Recognise: farcaster.Recognise, Title: farcaster.Title, Page: farcaster.Page},
		store.KindData: {Name: "Data", Reader: data.Reader{Client: client}, Title: data.Title, Page: data.Page, Quiet: true, Walks: true, Most: 3, PlaceName: data.PlaceName,
			Starting: data.Starting(), Knows: data.Known, Recognise: data.Recognise},
		store.KindEvents: {Name: "Events", Reader: events.Reader{Client: client}, Title: events.Title, Page: events.Page, Quiet: true,
			Starting: events.Starting(), Knows: events.Known, Recognise: events.Recognise},
		store.KindSite: {Name: "Site", Reader: site.Reader{Client: client}, Probe: site.Probe, ProbeLast: true, Title: site.Title, Page: site.Page},
		store.KindExa: {Name: "Search", Reader: exa.Reader{Client: client}, Key: keys.Exa, Paid: store.PaidExa, Recognise: exa.Recognise,
			Origins: exa.Reader{Client: client}.Origins},
	}
}

// Kinds are the kinds of source the app reads, by their kind.
type Kinds map[store.SourceKind]Kind

// ErrNotASource is text that names no source the app can read.
var ErrNotASource = errors.New("this names no source. A search is added as search: and its words")

// Recognise reads what Tim typed or pasted to add a source: whatever a
// kind's Recognise knows, an X account, a Farcaster channel, a
// repository's page, search: or tweets: and words. A link none of them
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

// Title is how Sources names a source: its name when it has one, what
// its kind makes of its address, or its address.
func (k Kinds) Title(s store.Source) string {
	if s.Name != "" {
		return s.Name
	}
	if title := k[s.Kind].Title; title != nil {
		return title(s.Address)
	}
	return s.Address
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

// ErrNoOrigins is a table where no kind can tell where a story started,
// or none whose key is saved.
var ErrNoOrigins = errors.New("no kind with its key can tell where a story started")

// Origins asks the first kind that can, by its Origins, where words were
// first published between from and to, outside the sites leave names,
// store.Exclusions.Leave, with its key from keys and
// spending from its month in budgets. It gives the pages, earliest
// first, and what the search cost. store.ErrOverBudget is a month with
// no room left, and ErrNoOrigins a kind without its key.
func (k Kinds) Origins(ctx context.Context, keyring Keys, budgets *Budgets, words string, from, to time.Time, leave []string) ([]sources.Origin, int64, error) {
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
			spent = &spending{budget: budgets.of(t.Paid)}
			b = spent
			defer spent.release()
		}
		got, err := t.Origins(ctx, key, b, words, from, to, leave)
		var cost int64
		if spent != nil {
			cost, _ = spent.total()
		}
		return got, cost, err
	}
	return nil, 0, ErrNoOrigins
}

// Related asks the kind of src, by its Related, for the other sources of
// the people behind it, of the same kind, active since since, with its
// key from keys. A kind that cannot tell gives none, and one without its
// key keys.ErrNoKey.
func (k Kinds) Related(ctx context.Context, keyring Keys, src store.Source, since time.Time) ([]string, error) {
	t := k[src.Kind]
	if t.Related == nil {
		return nil, nil
	}
	key := ""
	if t.Key != "" {
		got, err := keyring.Get(t.Key)
		if err != nil {
			return nil, err
		}
		key = got
	}
	return t.Related(ctx, key, src.Address, since)
}

// Paid says whether a source of kind costs money to read.
func (k Kinds) Paid(kind store.SourceKind) bool { return k[kind].Paid != "" }

// looksLikeLink says whether t, written without https://, is a link
// all the same: one word whose first part is a host, like
// github.com/ethereum/pm.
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
	return store.Source{}, fmt.Errorf("%s has no feed, is no forum and lists no articles the app can read. Give the page that lists them, like its blog", host)
}
