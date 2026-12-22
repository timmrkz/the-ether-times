package x

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// BookmarksPage is the page of an account's own bookmarks on x.com, and
// the address of the one source of the kind.
const BookmarksPage = "https://x.com/i/bookmarks"

// How many bookmarks one ask is for. X gives the newest first, so a
// peek at the first two says whether anything is new, two so one X no
// longer shows does not hide that, and only then more are asked for,
// from the newest again, until one read before ends the page. X charges
// a post once a day however often it is asked for, and its next page is
// not relied on. A first read asks once, for firstAsk.
const (
	peek     = 2
	firstAsk = 20
)

var asks = []int{peek, 10, 50}

// recent is how old a post may be to be taken from a read that cannot
// tell new bookmarks from old, the first one above all: X does not say
// when a post was bookmarked. So the posts bookmarked last night come
// with the first read, and the bookmarks of the years before stay out.
const recent = 48 * time.Hour

// knownMost is how many bookmarks read before the cursor keeps.
const knownMost = 100

// Owner is the account signed in to X and the token its bookmarks are
// read with, which X gives nobody else.
type Owner struct {
	User, Token string
}

// Bookmarks reads the bookmarks of the account the app is signed in to,
// each a post Tim picked for the brief on his phone, as he asked on 22
// December 2026. See docs/decisions/2026-12-22-a-bookmark-on-x-is-a-pick.md.
type Bookmarks struct {
	Client *http.Client
	API    string
	// Now is the time of a read, time.Now when nil.
	Now func() time.Time
	// Owner is the account signed in, or why there is none to read, a
	// sources.NotAsked while X is not connected for it. The app hands in
	// its one sign-in, since X takes a refresh token once. Nil is no
	// sign-in.
	Owner func(ctx context.Context) (Owner, error)
}

// NotConnected is a read of bookmarks with no sign-in to X.
const NotConnected = sources.NotAsked("Connect X in Settings, and the posts you bookmark go into the brief")

// RecogniseBookmarks reads the link of the bookmarks page as the source.
func RecogniseBookmarks(text string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(text))
	if err != nil || u.Scheme != "https" || sources.Site(u.Host) != "x.com" || strings.Trim(u.Path, "/") != "i/bookmarks" {
		return "", nil
	}
	return BookmarksPage, nil
}

// kept is where the next read of the bookmarks carries on: whose they
// are, the IDs of the newest read before, the newest first, and All,
// that they were every bookmark there was, so any other is new.
type kept struct {
	User  string   `json:"user"`
	Known []string `json:"known,omitempty"`
	All   bool     `json:"all,omitempty"`
}

func parseKept(s string) kept {
	var k kept
	if json.Unmarshal([]byte(s), &k) != nil || !number.MatchString(k.User) {
		return kept{}
	}
	k.Known = slices.DeleteFunc(k.Known, func(id string) bool { return !number.MatchString(id) })
	return k
}

// Read gives the posts bookmarked since the last read, each marked
// Bookmarked, only those in the folder for the brief once there is one,
// see BriefFolder. Another account signed in is read as if for the first
// time. The budget has to have room for a whole ask, or nothing is asked.
func (b Bookmarks) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	if req.Budget == nil {
		return sources.Result{}, errors.New("X is read only with a budget")
	}
	if b.Owner == nil {
		return sources.Result{}, NotConnected
	}
	owner, err := b.Owner(ctx)
	if err != nil {
		return sources.Result{}, err
	}
	was := parseKept(req.Source.Cursor)
	sizes := asks
	if was.User != owner.User {
		was, sizes = kept{User: owner.User}, []int{firstAsk}
	}
	known := map[string]bool{}
	for _, id := range was.Known {
		known[id] = true
	}
	var page Posts
	// ended says the page reaches down to a post read before, and whole
	// that it is every bookmark there is.
	ended, whole := false, false
	for _, n := range sizes {
		if page, err = b.ask(ctx, req.Budget, owner, n); err != nil {
			return sources.Result{}, err
		}
		got := len(page.IDs)
		// A post X no longer shows is left out of its answer, so a peek
		// that gives fewer says nothing yet.
		whole = n > peek && page.Returned < n && page.Next == ""
		// An older bookmark taken off and put on again stands over newer
		// ones, so a peek ends the read only at the very newest known.
		ended = got > 0 && known[page.IDs[got-1]] && (n > peek || page.IDs[0] == was.Known[0])
		if ended || whole {
			break
		}
	}
	// New is every post not read before that stands over one that was.
	// What stands under them all was bookmarked before, unless every
	// bookmark had been read. A page with none known cannot tell.
	fresh := page.IDs
	since := time.Time{}
	if !was.All {
		low := len(fresh) - 1
		for low >= 0 && !known[fresh[low]] {
			low--
		}
		if low >= 0 {
			fresh = fresh[:low]
		} else {
			since = b.now().Add(-recent)
		}
	}
	fresh = slices.DeleteFunc(slices.Clone(fresh), func(id string) bool { return known[id] })
	in, sure := map[string]bool{}, false
	if len(fresh) > 0 {
		if in, sure, err = b.inFolder(ctx, req.Budget, owner, fresh); err != nil {
			return sources.Result{}, err
		}
	}
	// One in the folder for the brief is a pick however old it is.
	picked := map[string]time.Time{}
	for _, id := range fresh {
		if in[id] {
			picked[sources.ItemID("x", id)] = time.Time{}
		} else if !sure {
			picked[sources.ItemID("x", id)] = since
		}
	}
	var items []store.Item
	for _, it := range page.Items {
		if from, ok := picked[it.ID]; !ok || it.At.Before(from) {
			continue
		}
		it.Source, it.Bookmarked = req.Source.ID, true
		items = append(items, it)
	}
	next := kept{User: owner.User, Known: slices.Clone(page.IDs), All: whole || was.All && ended}
	for _, id := range was.Known {
		if !slices.Contains(page.IDs, id) {
			next.Known = append(next.Known, id)
		}
	}
	if len(next.Known) > knownMost {
		next.Known, next.All = next.Known[:knownMost], false
	}
	cursor, _ := json.Marshal(next)
	return sources.Result{Items: items, Cursor: string(cursor)}, nil
}

// ask asks X for the newest n bookmarks, and for more than a peek with who
// wrote each, which X may charge as an account looked up. What is held
// is the most it may cost: a bookmark costs a fifth of a post when the
// account signed in owns the developer app, which X does not say.
func (b Bookmarks) ask(ctx context.Context, budget sources.Budget, owner Owner, n int) (Posts, error) {
	each := int64(PostCost)
	q := url.Values{"max_results": {strconv.Itoa(n)}, "tweet.fields": {"created_at,entities,note_tweet,author_id,in_reply_to_user_id,referenced_tweets"}}
	if n > peek {
		each += LookupCost
		q.Set("expansions", "author_id")
		q.Set("user.fields", "username,name")
	}
	want := int64(n) * each
	held := budget.Hold(want)
	if held < want {
		budget.Spend(held, 0)
		return Posts{}, store.ErrOverBudget
	}
	api := b.API
	if api == "" {
		api = API
	}
	ans, err := sources.Fetch(ctx, b.Client, sources.Call{Address: api + "/2/users/" + url.PathEscape(owner.User) + "/bookmarks?" + q.Encode(),
		Header: http.Header{"Authorization": {"Bearer " + owner.Token}}})
	if err != nil {
		budget.Spend(held, 0)
		return Posts{}, err
	}
	page, err := parsePosts(ans.Body, "", n)
	budget.Spend(held, min(int64(page.Returned)*PostCost+int64(page.Users)*LookupCost, held))
	return page, err
}

func (b Bookmarks) now() time.Time { return Reader{Now: b.Now}.now() }
