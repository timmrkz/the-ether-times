// Package x reads the X accounts Tim keeps in Sources through X's
// official API, pay per use: half a cent for each post it returns, and a
// cent to look an account's user ID up, once. An account is asked for
// its posts since the last one read, without replies and reposts, and
// never for more posts than the month's budget has room for.
package x

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// API is X's API.
const API = "https://api.x.com"

// What X charges, in millionths of a dollar, see the spec's X accounts
// and docs.x.com/x-api/getting-started/pricing.
const (
	PostCost   = 5_000
	LookupCost = 10_000
)

// The fewest and the most posts X returns for one call.
const (
	MinPosts = 5
	MaxPosts = 100
)

// Reader reads X accounts through its client, from API or the server a
// test gives.
type Reader struct {
	Client *http.Client
	API    string
	// Now is the time of a read, time.Now when nil.
	Now func() time.Time
}

func (r Reader) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

var handle = regexp.MustCompile(`^[A-Za-z0-9_]{1,15}$`)

// reserved are the first parts of the paths of X's own pages on x.com,
// which name no account.
var reserved = map[string]bool{
	"i": true, "home": true, "explore": true, "search": true, "hashtag": true, "intent": true,
	"share": true, "settings": true, "notifications": true, "messages": true, "compose": true,
	"login": true, "logout": true, "signup": true, "tos": true, "privacy": true, "about": true,
	"jobs": true, "download": true, "communities": true, "lists": true, "status": true,
}

// Handle reads an account's address, the link to its page on x.com or
// twitter.com, and gives its name. A link and nothing else: an @ means
// nothing to the app, as Tim asked on 17 December 2026, since it names
// accounts on many sites.
func Handle(address string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Scheme != "https" || u.Host == "" || sources.Site(u.Host) != "x.com" {
		return "", fmt.Errorf("%q is not an X account", address)
	}
	a := strings.Split(strings.Trim(u.Path, "/"), "/")[0]
	// x.com/i/web/status/1 and the like are X's own pages, no account's.
	if reserved[strings.ToLower(a)] || !handle.MatchString(a) {
		return "", fmt.Errorf("%q is not an X account", address)
	}
	return a, nil
}

// Older is the link an address a build before 17 December 2026 kept for
// an account stands for, "" for any other. Those builds kept an account
// as @name. Only collect.AddStarting asks it, to write such an address
// in Tim's folder as its link, see collect.Kind.Older.
func Older(address string) string {
	name, ok := strings.CutPrefix(address, "@")
	if !ok || !handle.MatchString(name) {
		return ""
	}
	return "https://x.com/" + name
}

// Page is the account's page on x.com.
func Page(address string) string {
	h, err := Handle(address)
	if err != nil {
		return ""
	}
	return "https://x.com/" + h
}

// Recognise reads what Tim typed to add a source as an X account, a link
// on x.com or twitter.com, and gives its address, the link to its page,
// https://x.com/<name>. A source is a link and nothing else, as Tim
// asked on 17 December 2026: @name is no address, since an @ names an
// account on more sites than X. Text that is not a link on X gives "",
// and an account written wrong an error.
func Recognise(text string) (string, error) {
	if !onX(text) {
		return "", nil
	}
	h, err := Handle(text)
	if err != nil {
		return "", err
	}
	return "https://x.com/" + h, nil
}

// Post reads a link to one post on x.com or twitter.com, which a story's
// items link to or are: the post's number, the same however the link is
// written, and the link written one way, https://x.com/<account>/status/<number>.
// named says the link names the account. A link of X's own,
// x.com/i/status/<number>, names none and is written with i. A link to
// no post gives no number.
func Post(link string) (id, page string, named bool) {
	name, id, ok := postOf(link)
	switch {
	case !ok:
		return "", "", false
	case name == "":
		return id, "https://x.com/i/status/" + id, false
	}
	return id, "https://x.com/" + name + "/status/" + id, true
}

func onX(text string) bool {
	u, err := url.Parse(text)
	return err == nil && u.Host != "" && sources.Site(u.Host) == "x.com"
}

// cursor is where the next read of an account carries on: its user ID,
// looked up once, and the newest post read, every post before it read
// too. A read the budget or a failure cut short leaves a gap, since X
// gives the newest posts first: Upto is the oldest post it read and
// Newest the newest, and the posts after Since and before Upto are
// still to read. The next read reads the gap first, then Since moves to
// Newest, so no post is skipped and none is paid for twice, issue 216.
// Gone is the account a paid lookup found X has none of, in the month
// GoneIn, in Berlin: it is looked up again only in another month or by
// another name, so a suspended or renamed account does not cost a cent
// every Collect, issue 218. Name is the account's own name, which the
// lookup gave with its user ID, kept so its posts carry it and Tags can
// suggest the account by it. An account looked up before 21 December
// 2026 has none until it is looked up again.
type cursor struct {
	User   string `json:"user,omitempty"`
	Name   string `json:"name,omitempty"`
	Since  string `json:"since,omitempty"`
	Upto   string `json:"upto,omitempty"`
	Newest string `json:"newest,omitempty"`
	Gone   string `json:"gone,omitempty"`
	GoneIn string `json:"gone_in,omitempty"`
}

var (
	number    = regexp.MustCompile(`^[0-9]{1,20}$`)
	monthName = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}$`)
)

func parseCursor(s string) cursor {
	var c cursor
	if s == "" || json.Unmarshal([]byte(s), &c) != nil {
		return cursor{}
	}
	if !number.MatchString(c.User) {
		c.User = ""
	}
	if !number.MatchString(c.Since) {
		c.Since = ""
	}
	// A gap is both its ends, or none, and so is an account gone.
	if !number.MatchString(c.Upto) || !number.MatchString(c.Newest) {
		c.Upto, c.Newest = "", ""
	}
	if !handle.MatchString(c.Gone) || !monthName.MatchString(c.GoneIn) {
		c.Gone, c.GoneIn = "", ""
	}
	c.Name = store.AccountName(c.Name)
	return c
}

// Account is the account an X source reads, with the name its cursor
// keeps, empty for one looked up before names were kept, see cursor.
func Account(s store.Source) (store.Account, bool) {
	h, err := Handle(s.Address)
	if err != nil {
		return store.Account{}, false
	}
	return store.Account{Network: store.PaidX, Handle: h, Name: parseCursor(s.Cursor).Name}, true
}

func (c cursor) String() string {
	if c == (cursor{}) {
		return ""
	}
	b, _ := json.Marshal(c)
	return string(b)
}

// Read asks the account for its posts since the cursor, page by page
// while the budget has room, a gap an earlier read left first. Without
// room for the fewest X returns, it asks nothing and says the budget is
// spent. A read cut short after a page gives what it read, its cursor
// marking the gap. A read that reaches req.Most, far more than the
// account usually posts, asks for nothing more and leaves no gap: X
// charges for every post it returns, so the rest of a burst is never
// read or paid for, and the next read carries on from the newest post.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	name, err := Handle(req.Source.Address)
	if err != nil {
		return sources.Result{}, err
	}
	if req.Budget == nil {
		return sources.Result{}, errors.New("X is read only with a budget")
	}
	api := r.API
	if api == "" {
		api = API
	}
	header := http.Header{"Authorization": {"Bearer " + req.Key}}
	cur := parseCursor(req.Source.Cursor)
	if cur.User == "" {
		month := store.MonthOf(r.now())
		if cur.Gone == name && cur.GoneIn == month {
			return sources.Result{Cursor: cur.String()}, fmt.Errorf("%w, as it answered this month. It is asked again next month", ErrNoAccount)
		}
		held := req.Budget.Hold(LookupCost)
		if held < LookupCost {
			req.Budget.Spend(held, 0)
			return sources.Result{}, store.ErrOverBudget
		}
		ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: api + "/2/users/by/username/" + url.PathEscape(name), Header: header})
		if err != nil {
			// X charges for a lookup it answers, not for one it refuses.
			req.Budget.Spend(held, 0)
			return sources.Result{}, err
		}
		// Paid once: the user ID is kept in the cursor.
		req.Budget.Once(held, LookupCost)
		id, named, err := ParseUser(ans.Body)
		if errors.Is(err, ErrNoAccount) {
			cur.Gone, cur.GoneIn = name, month
			return sources.Result{Cursor: cur.String()}, err
		}
		if err != nil {
			return sources.Result{}, err
		}
		cur.User, cur.Name, cur.Gone, cur.GoneIn = id, named, "", ""
	}

	var items []store.Item
	// read says a page was read, so what it gave is kept.
	read := false
	// One ask, the gap or the posts since, is read page by page: token
	// is the page after the last, newest the newest post the ask gave,
	// and oldest the oldest so far.
	var token, newest, oldest string
	// left is how many more posts the read may pay for, see req.Most.
	left := int64(req.Most)
	more := false
	for {
		// Only what this ask may cost is held, so a cut-off of a few
		// posts holds a few, and other accounts read at the same time
		// find the day's share there, see collect's daily pace.
		want := int64(MaxPosts)
		if req.Most > 0 {
			want = min(want, max(left, MinPosts))
		}
		held := req.Budget.Hold(want * PostCost)
		most := min(held/PostCost, want)
		if most < MinPosts {
			req.Budget.Spend(held, 0)
			err = store.ErrOverBudget
			break
		}
		q := url.Values{
			"max_results": {strconv.FormatInt(most, 10)},
			"exclude":     {"replies,retweets"},
			// The author and the post a reply answers are fields of the
			// posts X returns, and X charges by the post, not by its
			// fields. No expansion is asked, since it would return the
			// posts answered.
			"tweet.fields": {"created_at,entities,note_tweet,author_id,in_reply_to_user_id,referenced_tweets"},
		}
		if cur.Since != "" {
			q.Set("since_id", cur.Since)
		} else if !req.Since.IsZero() {
			q.Set("start_time", req.Since.UTC().Format(time.RFC3339))
		}
		if cur.Upto != "" {
			q.Set("until_id", cur.Upto)
		}
		if token != "" {
			q.Set("pagination_token", token)
		}
		var ans sources.Answer
		ans, err = sources.Fetch(ctx, r.Client, sources.Call{Address: api + "/2/users/" + cur.User + "/tweets?" + q.Encode(), Header: header})
		if err != nil {
			req.Budget.Spend(held, 0)
			if cur.Upto != "" && sources.Refused(err) {
				// X will not read the gap: it is given up, so the account
				// is read on and not refused on every Collect.
				cur.Since, cur.Upto, cur.Newest = cur.Newest, "", ""
				token, newest, oldest, err = "", "", "", nil
				continue
			}
			break
		}
		var page Posts
		page, err = ParsePosts(ans.Body, name, int(most))
		// X charges for every post it returned, kept or not.
		req.Budget.Spend(held, min(int64(page.Returned)*PostCost, held))
		if err != nil {
			break
		}
		read = true
		items = append(items, page.Items...)
		left -= int64(page.Returned)
		if newest == "" {
			newest = page.Newest
		}
		// A page goes on only from posts older than the last page's, so
		// an answer that pages on with nothing new ends the ask, and
		// every page that goes on costs money the budget holds.
		older := page.Oldest != "" && (oldest == "" || below(page.Oldest, oldest))
		if older {
			oldest = page.Oldest
		}
		// Since is as far back as an ask pages: posts before it are no
		// news, so a backlog after a month without budget costs the
		// posts of the days news stays news, up to the cut-off, not
		// every post since.
		back := !req.Since.IsZero() && len(page.Items) > 0 && page.Items[0].At.Before(req.Since)
		on := page.Next != "" && older && !back
		// The cut-off reached with more to read: the rest, and a gap
		// not read yet, are skipped for good, and the next read asks
		// for what came after the newest post known.
		if req.Most > 0 && left <= 0 && (on || cur.Upto != "") {
			if cur.Upto != "" {
				newest = cur.Newest
			}
			if newest != "" {
				cur.Since = newest
			}
			cur.Upto, cur.Newest = "", ""
			newest, oldest, more = "", "", true
			break
		}
		if on {
			token = page.Next
			continue
		}
		// The ask is read whole, or as far back as it goes.
		if cur.Upto != "" {
			// The gap is closed: the posts since its newest are next.
			cur.Since, cur.Upto, cur.Newest = cur.Newest, "", ""
			token, newest, oldest = "", "", ""
			continue
		}
		if newest != "" {
			cur.Since = newest
		}
		newest, oldest = "", ""
		break
	}
	// An ask cut short leaves a gap from the oldest post it read. Posts
	// it never reached are read the next time, never skipped.
	if oldest != "" {
		if cur.Upto == "" {
			cur.Newest = newest
		}
		cur.Upto = oldest
	}
	if err != nil && !read {
		return sources.Result{Cursor: cur.String()}, err
	}
	for i := range items {
		items[i].Source = req.Source.ID
		items[i].Name = cur.Name
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	// A gap, or an ask the budget or a failure ended, is left to the next
	// read, which must reach as far back as this one.
	part := cur.Upto != "" || err != nil
	return sources.Result{Items: items, Cursor: cur.String(), More: more, Left: part}, nil
}

// below says the post a is older than the post b, by their IDs, which
// X gives in the order they were posted.
func below(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// ErrNotX is an answer that is not X's.
var ErrNotX = errors.New("X did not answer as its API does")

// ErrNoAccount is an account X says it has none of: suspended, renamed
// or never there.
var ErrNoAccount = errors.New("X has no such account")

// ParseUser reads X's answer to a lookup by username and gives the
// account's user ID and its own name, see store.AccountName.
func ParseUser(doc []byte) (id, name string, err error) {
	var u struct {
		Data *struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
		Errors []struct {
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(doc, &u); err != nil {
		return "", "", ErrNotX
	}
	if u.Data == nil || !number.MatchString(u.Data.ID) {
		if len(u.Errors) > 0 {
			return "", "", fmt.Errorf("%w: %s", ErrNoAccount, sources.Plain(u.Errors[0].Detail, 200))
		}
		return "", "", ErrNotX
	}
	return u.Data.ID, store.AccountName(u.Data.Name), nil
}

// Posts is one page of X's answer of an account's posts: the posts,
// oldest first, the IDs of the newest and the oldest X returned, the
// token of the next page when there are more, and how many posts X
// returned, which is what it charges for, given with an error too. IDs
// is the ID of every post it returned, in X's order, one with nothing to
// read too, and By who wrote each item and what it answers, by the
// item's ID, for posts of any account.
type Posts struct {
	Items          []store.Item
	IDs            []string
	By             map[string]byline
	Newest, Oldest string
	Next           string
	Returned       int
}

// pageToken is the token of a page as X gives it.
var pageToken = regexp.MustCompile(`^[A-Za-z0-9_-]{1,200}$`)

// ParsePosts reads X's answer of an account's posts, of the account
// name, at most most of them.
func ParsePosts(doc []byte, name string, most int) (Posts, error) {
	if !handle.MatchString(name) {
		return Posts{Returned: returned(doc)}, fmt.Errorf("%q is not an X account", name)
	}
	return parsePosts(doc, name, most)
}

// returned is how many posts X returned in doc, also in an answer this
// build cannot read whole, since X charges for every one, issue 218.
func returned(doc []byte) int {
	var raw struct {
		Data []json.RawMessage `json:"data"`
	}
	if json.Unmarshal(doc, &raw) != nil {
		return 0
	}
	return len(raw.Data)
}

// byline is a post's number, its author's user ID, and what it answers.
type byline struct {
	post, author, replyTo string
	refs                  []ref
}

// sign gives it its author, when authors has the account.
func (l byline) sign(it *store.Item, authors map[string]Author) {
	by, ok := authors[l.author]
	if !ok {
		return
	}
	it.Author, it.Name = "@"+by.Handle, by.Name
	it.URL = "https://x.com/" + by.Handle + "/status/" + l.post
	it.Continues = continues(by.Handle, l.author, l.replyTo, l.refs)
}

// parsePosts is ParsePosts for posts of the account name, or with no
// name for posts of any account, see Bookmarks. Such a post names no
// author and is linked under x.com/i/status, which X opens under its
// account, until its byline signs it.
func parsePosts(doc []byte, name string, most int) (page Posts, err error) {
	type meta struct {
		NewestID  string `json:"newest_id"`
		OldestID  string `json:"oldest_id"`
		NextToken string `json:"next_token"`
	}
	var p struct {
		Data []struct {
			ID        string    `json:"id"`
			Text      string    `json:"text"`
			CreatedAt time.Time `json:"created_at"`
			AuthorID  string    `json:"author_id"`
			ReplyTo   string    `json:"in_reply_to_user_id"`
			Refs      []ref     `json:"referenced_tweets"`
			NoteTweet *struct {
				Text string `json:"text"`
			} `json:"note_tweet"`
			Entities *struct {
				URLs []struct {
					ExpandedURL string `json:"expanded_url"`
					UnwoundURL  string `json:"unwound_url"`
					Title       string `json:"title"`
					Description string `json:"description"`
				} `json:"urls"`
			} `json:"entities"`
		} `json:"data"`
		Meta *meta `json:"meta"`
	}
	if err := json.Unmarshal(doc, &p); err != nil || p.Meta == nil && (name != "" || len(p.Data) == 0) {
		return Posts{Returned: returned(doc)}, ErrNotX
	}
	page.Returned, page.By = len(p.Data), map[string]byline{}
	if p.Meta == nil {
		// Posts asked for by their numbers come with no page to go on from.
		p.Meta = &meta{}
	}
	if number.MatchString(p.Meta.NewestID) && number.MatchString(p.Meta.OldestID) {
		page.Newest, page.Oldest = p.Meta.NewestID, p.Meta.OldestID
	}
	if pageToken.MatchString(p.Meta.NextToken) {
		page.Next = p.Meta.NextToken
	}
	items := page.Items
	for _, d := range p.Data {
		if len(items) == most {
			break
		}
		if !number.MatchString(d.ID) {
			continue
		}
		page.IDs = append(page.IDs, d.ID)
		text := d.Text
		if d.NoteTweet != nil && strings.TrimSpace(d.NoteTweet.Text) != "" {
			text = d.NoteTweet.Text
		}
		text = sources.Lines(text, sources.MaxUncut)
		if text == "" {
			continue
		}
		var links []string
		var linked []store.Linked
		if d.Entities != nil {
			for _, u := range d.Entities.URLs {
				// The unwound address is where a shortener really leads,
				// when X followed it.
				link, ok := sources.Page(nil, u.UnwoundURL)
				if !ok {
					link, ok = sources.Page(nil, u.ExpandedURL)
				}
				if !ok || slices.Contains(links, link) || len(links) == 10 {
					continue
				}
				links = append(links, link)
				if l, ok := sources.Said(link, u.Title, u.Description); ok {
					linked = append(linked, l)
				}
			}
		}
		it := store.Item{
			ID:     sources.ItemID("x", d.ID),
			At:     d.CreatedAt.UTC(),
			URL:    "https://x.com/i/status/" + d.ID,
			Text:   sources.Cut(text, sources.MaxText),
			Uncut:  text,
			Links:  links,
			Linked: linked,
			Kind:   "post",
		}
		by := byline{post: d.ID, author: d.AuthorID, replyTo: d.ReplyTo, refs: d.Refs}
		page.By[it.ID] = by
		if name != "" {
			by.sign(&it, map[string]Author{d.AuthorID: {Handle: name}})
		}
		items = append(items, it)
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	page.Items = items
	return page, nil
}

// ref is a post a post refers to, as X names it: the post it answers,
// replied_to, quotes, quoted, or reposts, retweeted.
type ref struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// continues is the address of the post a post carries on, when it is
// its author's reply to their own post, the way a thread is written,
// and empty for any other post, a reply to someone else included.
func continues(name, author, replyTo string, refs []ref) string {
	if author == "" || replyTo != author {
		return ""
	}
	if id := answers(refs); id != "" {
		return "https://x.com/" + name + "/status/" + id
	}
	return ""
}

// answers is the number of the post refs says a post answers, "" for none.
func answers(refs []ref) string {
	for _, r := range refs {
		if r.Type == "replied_to" && number.MatchString(r.ID) {
			return r.ID
		}
	}
	return ""
}
