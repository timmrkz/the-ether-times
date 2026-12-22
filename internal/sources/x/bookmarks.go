package x

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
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

// X gives the newest bookmark first and charges for each post it returns,
// so a read looks at the newest alone, and with nothing new that is all
// it asks for. Only while all so far are new does it ask for one more,
// from the newest again, up to most, so it pays for what is new and one
// post beside, as Tim asked on 22 December 2026. X charges a post once a
// day however often it is asked for, and its next page is not relied on.
// A first read, which knows none, begins with few.
const (
	few  = 4
	most = 20
)

// recent is how old a post may be to be taken from a read that cannot
// tell new bookmarks from old: X does not say when a post was bookmarked.
// The first read takes its few newest however old, the posts bookmarked
// last night, and more only as long as they are recent.
const recent = 48 * time.Hour

// knownMost is how many bookmarks read before the cursor keeps, and
// authorsMost how many authors looked up.
const (
	knownMost   = 100
	authorsMost = 500
)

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
	// Authors is the accounts the app knows already, by their user IDs,
	// so none of them is paid for again, see AuthorsOf. Nil knows none.
	Authors func() map[string]Author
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
// that they were every bookmark there was, so any other is new. Paid is
// the posts X returned on Day, in UTC, which it charges for once a day,
// and Authors the accounts looked up, each paid for once.
type kept struct {
	User    string            `json:"user"`
	Known   []string          `json:"known,omitempty"`
	All     bool              `json:"all,omitempty"`
	Day     string            `json:"day,omitempty"`
	Paid    []string          `json:"paid,omitempty"`
	Authors map[string]Author `json:"authors,omitempty"`
}

func parseKept(s string) kept {
	var k kept
	if json.Unmarshal([]byte(s), &k) != nil || !number.MatchString(k.User) {
		return kept{}
	}
	k.Known = slices.DeleteFunc(k.Known, func(id string) bool { return !number.MatchString(id) })
	maps.DeleteFunc(k.Authors, func(id string, a Author) bool { return !handle.MatchString(a.Handle) })
	return k
}

// Read gives the posts bookmarked since the last read, each marked
// Bookmarked. Another account signed in is read as if for the first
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
	first, n := was.User != owner.User, 1
	if first {
		was, n = kept{User: owner.User, Authors: was.Authors}, few
	}
	if day := b.now().UTC().Format(time.DateOnly); was.Day != day {
		was.Day, was.Paid = day, nil
	}
	since := b.now().Add(-recent)
	var page Posts
	// ended says the read need not go on, and whole that the page is
	// every bookmark there is.
	ended, whole := false, false
	for {
		if page, err = b.ask(ctx, req.Budget, owner, n, &was); err != nil {
			return sources.Result{}, err
		}
		// A post X no longer shows is left out of its answer, so a look at
		// the newest alone that gives none says nothing yet.
		whole = n > 1 && page.Returned < n && page.Next == ""
		if first {
			ended = slices.ContainsFunc(page.Items, func(it store.Item) bool { return it.At.Before(since) })
		} else {
			ended = reached(page.IDs, was.Known)
		}
		if ended || whole || n >= most {
			break
		}
		n++
	}
	fresh := unread(page.IDs, was)
	// With none read before on the page, only the recent are surely new.
	unsure := !was.All && len(fresh) == len(page.IDs)
	picked := map[string]bool{}
	for i, id := range fresh {
		picked[sources.ItemID("x", id)] = unsure && (!first || i >= few)
	}
	page.Items = slices.DeleteFunc(page.Items, func(it store.Item) bool {
		onlyRecent, ok := picked[it.ID]
		return !ok || onlyRecent && it.At.Before(since)
	})
	if err := b.name(ctx, req.Budget, owner, page, &was); err != nil {
		return sources.Result{}, err
	}
	for i := range page.Items {
		page.Items[i].Source, page.Items[i].Bookmarked = req.Source.ID, true
	}
	next := was
	next.Known, next.All = slices.Clone(page.IDs), whole || was.All && ended
	for _, id := range was.Known {
		if !slices.Contains(page.IDs, id) {
			next.Known = append(next.Known, id)
		}
	}
	if len(next.Known) > knownMost {
		next.Known, next.All = next.Known[:knownMost], false
	}
	cursor, _ := json.Marshal(next)
	return sources.Result{Items: page.Items, Cursor: string(cursor)}, nil
}

// reached says a page with the bookmarks ids goes down to those read
// before, known, so what is new is all on it. An old bookmark taken off
// and put on again stands over newer ones and is no such sign: it takes
// the newest known at the foot, or two known in their old order.
func reached(ids, known []string) bool {
	above := -1
	for i, id := range ids {
		at := slices.Index(known, id)
		if at == 0 && i == len(ids)-1 || above >= 0 && at > above {
			return true
		}
		above = at
	}
	return false
}

// unread is the posts of ids not read before that stand over one that
// was. What stands under them all was bookmarked before, unless every
// bookmark had been read.
func unread(ids []string, was kept) []string {
	known := func(id string) bool { return slices.Contains(was.Known, id) }
	if !was.All {
		low := len(ids) - 1
		for low >= 0 && !known(ids[low]) {
			low--
		}
		if low >= 0 {
			ids = ids[:low]
		}
	}
	return slices.DeleteFunc(slices.Clone(ids), known)
}

// ask asks X for the newest n bookmarks, and counts each post it
// returned but those it returned before on the same day, was.Paid. What
// is held is the most it may cost: a bookmark costs a fifth of a post
// when the account signed in owns the developer app, which X does not
// say.
func (b Bookmarks) ask(ctx context.Context, budget sources.Budget, owner Owner, n int, was *kept) (Posts, error) {
	want := int64(n) * PostCost
	held := budget.Hold(want)
	if held < want {
		budget.Spend(held, 0)
		return Posts{}, store.ErrOverBudget
	}
	doc, err := b.get(ctx, owner, "/2/users/"+url.PathEscape(owner.User)+"/bookmarks", url.Values{"max_results": {strconv.Itoa(n)},
		"tweet.fields": {"created_at,entities,note_tweet,author_id,in_reply_to_user_id,referenced_tweets"}})
	if err != nil {
		budget.Spend(held, 0)
		return Posts{}, err
	}
	page, err := parsePosts(doc, "", n)
	cost := int64(page.Returned)
	for _, id := range page.IDs {
		if slices.Contains(was.Paid, id) {
			cost--
		} else {
			was.Paid = append(was.Paid, id)
		}
	}
	budget.Spend(held, min(cost*PostCost, held))
	return page, err
}

// name gives each post of page its author: one the app knows, or else
// one X is asked for, a cent each, and remembered, so no account is paid
// for twice. An author X does not give leaves the post without, linked
// by its number, since the bookmark matters more than the name.
func (b Bookmarks) name(ctx context.Context, budget sources.Budget, owner Owner, page Posts, was *kept) error {
	authors := maps.Clone(was.Authors)
	if authors == nil {
		authors = map[string]Author{}
	}
	if b.Authors != nil {
		maps.Copy(authors, b.Authors())
	}
	var ask []string
	for _, it := range page.Items {
		if id := page.By[it.ID].author; number.MatchString(id) && authors[id].Handle == "" && !slices.Contains(ask, id) {
			ask = append(ask, id)
		}
	}
	if len(ask) > 0 {
		found, err := b.lookUp(ctx, budget, owner, ask)
		if err != nil && ctx.Err() != nil {
			return err
		}
		if was.Authors == nil || len(was.Authors) > authorsMost {
			was.Authors = map[string]Author{}
		}
		maps.Copy(was.Authors, found)
		maps.Copy(authors, found)
	}
	for i := range page.Items {
		page.By[page.Items[i].ID].sign(&page.Items[i], authors)
	}
	return nil
}

// lookUp asks X for the accounts ids.
func (b Bookmarks) lookUp(ctx context.Context, budget sources.Budget, owner Owner, ids []string) (map[string]Author, error) {
	want := int64(len(ids)) * LookupCost
	held := budget.Hold(want)
	if held < want {
		budget.Spend(held, 0)
		return nil, store.ErrOverBudget
	}
	doc, err := b.get(ctx, owner, "/2/users", url.Values{"ids": {strings.Join(ids, ",")}, "user.fields": {"username,name"}})
	if err != nil {
		budget.Spend(held, 0)
		return nil, err
	}
	// Paid once: the account is kept in the cursor.
	budget.Once(held, min(int64(returned(doc))*LookupCost, held))
	return parseAuthors(doc)
}

func (b Bookmarks) get(ctx context.Context, owner Owner, path string, q url.Values) ([]byte, error) {
	api := b.API
	if api == "" {
		api = API
	}
	ans, err := sources.Fetch(ctx, b.Client, sources.Call{Address: api + path + "?" + q.Encode(), Header: http.Header{"Authorization": {"Bearer " + owner.Token}}})
	return ans.Body, err
}

func (b Bookmarks) now() time.Time { return Reader{Now: b.Now}.now() }

// Author is an account on X that wrote a post: its handle and its own
// name.
type Author struct {
	Handle string `json:"handle"`
	Name   string `json:"name,omitempty"`
}

// AuthorsOf is the accounts among the sources, by the user IDs X gave
// when each was first read.
func AuthorsOf(from []*store.Source) map[string]Author {
	authors := map[string]Author{}
	for _, s := range from {
		if s.Kind != store.KindX {
			continue
		}
		if h, err := Handle(s.Address); err == nil {
			if c := parseCursor(s.Cursor); c.User != "" {
				authors[c.User] = Author{Handle: h, Name: c.Name}
			}
		}
	}
	return authors
}

// parseAuthors reads X's answer to accounts looked up by their IDs.
func parseAuthors(doc []byte) (map[string]Author, error) {
	var p struct {
		Data []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Username string `json:"username"`
		} `json:"data"`
	}
	if json.Unmarshal(doc, &p) != nil {
		return nil, ErrNotX
	}
	authors := map[string]Author{}
	for _, u := range p.Data {
		if number.MatchString(u.ID) && handle.MatchString(u.Username) {
			authors[u.ID] = Author{Handle: u.Username, Name: store.AccountName(u.Name)}
		}
	}
	return authors, nil
}
