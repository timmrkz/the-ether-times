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

	"ethertimes/engine/trace"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// BookmarksPage is the page of an account's own bookmarks on x.com, and
// the address of the one source of the kind.
const BookmarksPage = "https://x.com/i/bookmarks"

// most is the most bookmarks one read asks for. X gives the newest first
// and charges for each post it returns, so a read looks at the newest
// alone, and asks for one more, from the newest again, only while all so
// far are new. It stops at the first it knows, or at four, all new, with
// no fifth asked for, as Tim asked on 22 December 2026. X charges a post
// once a day however often it is asked for, and its next page is not
// relied on. A first read, which knows none, asks for the four at once.
const most = 4

// knownMost is how many bookmarks read before the cursor keeps,
// authorsMost how many authors looked up, years of them, and postsMost
// how many posts of each.
const (
	knownMost   = 100
	authorsMost = 5000
	postsMost   = 10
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
// are and the IDs of the newest read before, the newest first. Paid is
// the posts X returned on Day, in UTC, which it charges for once a day,
// and Authors the accounts looked up, each paid for once. Posts is which
// posts of each author were bookmarked, the newest last, see Picks, by
// the author's user ID, so one whose name X did not give counts too. An
// account looked up by a build before it kept them was looked up for
// one, which stands there with no number. Owed is the posts bookmarks answer
// that X could not be asked for on Day, each asked for once more on it: on
// a later day the bookmark is in a brief of its own already.
type kept struct {
	User    string              `json:"user"`
	Known   []string            `json:"known,omitempty"`
	Day     string              `json:"day,omitempty"`
	Paid    []string            `json:"paid,omitempty"`
	Authors map[string]Author   `json:"authors,omitempty"`
	Posts   map[string][]string `json:"posts,omitempty"`
	Owed    []string            `json:"owed,omitempty"`
}

func parseKept(s string) kept {
	var k kept
	if json.Unmarshal([]byte(s), &k) != nil || !number.MatchString(k.User) {
		return kept{}
	}
	k.Known = slices.DeleteFunc(k.Known, func(id string) bool { return !number.MatchString(id) })
	k.Owed = slices.DeleteFunc(k.Owed, func(id string) bool { return !number.MatchString(id) })
	k.Owed = k.Owed[:min(len(k.Owed), most)]
	maps.DeleteFunc(k.Authors, func(id string, a Author) bool { return !handle.MatchString(a.Handle) })
	if k.Posts == nil {
		k.Posts = map[string][]string{}
	}
	for id := range k.Authors {
		if len(k.Posts[id]) == 0 {
			k.Posts[id] = []string{""}
		}
	}
	return k
}

// Read gives the posts bookmarked since the last read, each marked
// Bookmarked, and the post each of them answers, see answered. Another
// account signed in is read as if for the first time. The budget has to have room for a whole ask, or nothing is asked.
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
	n := 1
	if was.User != owner.User {
		was, n = kept{User: owner.User, Authors: was.Authors, Posts: was.Posts}, most
	}
	if day := b.now().UTC().Format(time.DateOnly); was.Day != day {
		was.Day, was.Paid, was.Owed = day, nil, nil
	}
	var page Posts
	for ; ; n++ {
		if page, err = b.ask(ctx, req.Budget, owner, n, &was); err != nil {
			return sources.Result{}, err
		}
		// A post X no longer shows is left out of its answer, so a look at
		// the newest alone that gives none says nothing yet.
		whole := n > 1 && page.Returned < n && page.Next == ""
		if n >= most || whole || reached(page.IDs, was.Known) {
			break
		}
	}
	picked := map[string]bool{}
	for _, id := range unread(page.IDs, was.Known) {
		picked[sources.ItemID("x", id)] = true
	}
	page.Items = slices.DeleteFunc(page.Items, func(it store.Item) bool { return !picked[it.ID] })
	for i := range page.Items {
		page.Items[i].Bookmarked = true
	}
	to, err := b.answered(ctx, req.Budget, owner, &page, &was)
	if err != nil {
		return sources.Result{}, err
	}
	if err := b.name(ctx, req.Budget, owner, page, &was); err != nil {
		return sources.Result{}, err
	}
	for i := range page.Items {
		page.Items[i].Source = req.Source.ID
		id := to[page.Items[i].ID]
		if id == "" {
			continue
		}
		page.Items[i].Continues = "https://x.com/i/status/" + id
		if at := slices.IndexFunc(page.Items, func(it store.Item) bool { return it.ID == sources.ItemID("x", id) }); at >= 0 {
			page.Items[i].Continues = page.Items[at].URL
		}
	}
	next := was
	next.Known = slices.Clone(page.IDs)
	for _, id := range was.Known {
		if !slices.Contains(page.IDs, id) {
			next.Known = append(next.Known, id)
		}
	}
	next.Known = next.Known[:min(len(next.Known), knownMost)]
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

// unread is the posts of ids not read before that stand over the lowest
// one that was, known. What stands under it was bookmarked before.
func unread(ids, known []string) []string {
	was := func(id string) bool { return slices.Contains(known, id) }
	low := len(ids)
	for i, id := range ids {
		if was(id) {
			low = i
		}
	}
	return slices.DeleteFunc(slices.Clone(ids[:low]), was)
}

// ask asks X for the newest n bookmarks.
func (b Bookmarks) ask(ctx context.Context, budget sources.Budget, owner Owner, n int, was *kept) (Posts, error) {
	return b.posts(ctx, budget, owner, "/2/users/"+url.PathEscape(owner.User)+"/bookmarks", url.Values{"max_results": {strconv.Itoa(n)}}, n, was)
}

// answered reads the posts that posts of page answer, those of a bookmark
// alone, and adds them to page, each marked Answered. A reply often says
// nothing without the post it answers: "that can lose you everything". It
// gives the number of the post each item answers, by the item's ID. X charges
// for each like for any post, so one is read only for a bookmark, and only
// one step up. A post that is gone leaves the reply by itself. One X could
// not be asked for, down for a moment or with no room in the budget, does so
// until the next read, see kept.Owed, which finds the reply by that number: the
// bookmark was paid for and matters more.
func (b Bookmarks) answered(ctx context.Context, budget sources.Budget, owner Owner, page *Posts, was *kept) (map[string]string, error) {
	to := map[string]string{}
	again := was.Owed
	was.Owed = nil
	ask := slices.Clone(again)
	for _, it := range page.Items {
		id := answers(page.By[it.ID].refs)
		if id == "" {
			continue
		}
		to[it.ID] = id
		if at := slices.IndexFunc(page.Items, func(other store.Item) bool { return other.ID == sources.ItemID("x", id) }); at >= 0 {
			page.Items[at].Answered = true
		} else if !slices.Contains(ask, id) {
			ask = append(ask, id)
		}
	}
	if len(ask) == 0 {
		return to, nil
	}
	at, reading := trace.Start(ctx, "read the posts bookmarks answer", trace.Int("posts", len(ask)))
	found, err := b.posts(at, budget, owner, "/2/tweets", url.Values{"ids": {strings.Join(ask, ",")}}, len(ask), was)
	reading.End(err)
	// An answer with no post in it says all of them are gone.
	if err != nil && !errors.Is(err, ErrNotX) {
		was.Owed = slices.DeleteFunc(ask, func(id string) bool { return slices.Contains(again, id) })
		return to, ctx.Err()
	}
	maps.DeleteFunc(to, func(_, id string) bool { return slices.Contains(ask, id) && !slices.Contains(found.IDs, id) })
	for _, it := range found.Items {
		it.Answered = true
		page.Items, page.By[it.ID] = append(page.Items, it), found.By[it.ID]
	}
	slices.SortStableFunc(page.Items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	return to, nil
}

// posts asks X for at most n posts at path, and counts each post it
// returned but those it returned before on the same day, was.Paid. What
// is held is the most it may cost: a bookmark costs a fifth of a post
// when the account signed in owns the developer app, which X does not
// say.
func (b Bookmarks) posts(ctx context.Context, budget sources.Budget, owner Owner, path string, q url.Values, n int, was *kept) (Posts, error) {
	want := int64(n) * PostCost
	held := budget.Hold(want)
	if held < want {
		budget.Spend(held, 0)
		return Posts{}, store.ErrOverBudget
	}
	q.Set("tweet.fields", "created_at,entities,note_tweet,author_id,in_reply_to_user_id,referenced_tweets")
	doc, err := b.get(ctx, owner, path, q)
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
// one X is asked for, a cent each, and remembered with the post, see
// Picks, so no account is paid for twice. An author X does not give
// leaves the post without, linked by its number, since the bookmark
// matters more than the name.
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
		if max(len(was.Authors), len(was.Posts)) > authorsMost {
			was.Authors, was.Posts = nil, nil
		}
		if was.Authors == nil {
			was.Authors = map[string]Author{}
		}
		maps.Copy(was.Authors, found)
		maps.Copy(authors, found)
	}
	if was.Posts == nil {
		was.Posts = map[string][]string{}
	}
	for i := range page.Items {
		by := page.By[page.Items[i].ID]
		by.sign(&page.Items[i], authors)
		// A post only answered is none he picked.
		if page.Items[i].Bookmarked && number.MatchString(by.author) && !slices.Contains(was.Posts[by.author], by.post) {
			posts := append(was.Posts[by.author], by.post)
			was.Posts[by.author] = posts[max(0, len(posts)-postsMost):]
		}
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

// Picks is the accounts whose posts the user bookmarked, by the links to
// their pages, and how many posts of each, by what the cursor of the
// bookmarks, s, keeps. An account the app read as a source by then is
// not among them, since the bookmarks never look one up.
func Picks(s store.Source) map[string]int {
	picks := map[string]int{}
	k := parseKept(s.Cursor)
	for id, a := range k.Authors {
		picks["https://x.com/"+a.Handle] = len(k.Posts[id])
	}
	return picks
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
