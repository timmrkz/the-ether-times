// Package github reads GitHub repositories through its REST API with a
// read-only token: the releases, issues and merged pull requests of the
// clients and the specs, the issues of ethereum/pm, where the All Core
// Devs agendas are, and the merged pull requests of ethereum/EIPs and
// ethereum/ERCs, which bring the EIPs and ERCs. Tim names what to read by
// the page he would read it on: a repository, which reads all three of
// its lists, or its issues or its pull requests alone. It also follows
// a link to GitHub, or to an EIP or an ERC, that an item of any source
// holds, see follow.go.
package github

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
	"sync"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// API is GitHub's REST API.
const API = "https://api.github.com"

// PerPage is how many things one page of a list holds, the newest first.
// A repository makes a few a day, and a busy one more, which the next
// pages bring, see Reader.list.
const PerPage = 50

// Reader reads repositories through its client, from API, or the server
// a test gives.
type Reader struct {
	Client *http.Client
	API    string
}

// What a source reads of its repository: all three lists, the address
// of the repository itself, or its issues or its merged pull requests
// alone, the address of their page. Releases names the list of releases
// read as one of the three, and in the ID of each.
const (
	Everything = "all"
	Releases   = "releases"
	Issues     = "issues"
	Merged     = "pulls"
)

// lists are the lists a repository's own address reads, each with a
// cursor of its own, in the order they are asked.
var lists = []string{Releases, Issues, Merged}

// Repo is a repository and what is read of it.
type Repo struct {
	Owner, Name, What string
}

var name = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

// Recognise reads what Tim typed to add a source as a repository on
// github.com, or its issues or its merged pull requests alone, and gives
// its address. Text that is not a link on github.com gives "", and
// one that names no repository an error.
func Recognise(text string) (string, error) {
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || sources.Site(u.Host) != "github.com" {
		return "", nil
	}
	r, err := ParseAddress(text)
	if err != nil {
		return "", err
	}
	address := "https://github.com/" + r.Owner + "/" + r.Name
	if r.What != Everything {
		address += "/" + r.What
	}
	return address, nil
}

// notRepos are the first parts of a path on github.com that name no
// owner of repositories, but a page of GitHub's own.
var notRepos = map[string]bool{
	"orgs": true, "settings": true, "features": true, "topics": true, "marketplace": true, "about": true,
	"pricing": true, "collections": true, "search": true, "login": true, "apps": true, "sponsors": true,
	"enterprise": true, "explore": true, "notifications": true, "security": true, "site": true, "trending": true,
	"users": true, "advisories": true, "readme": true, "events": true, "customer-stories": true, "team": true,
}

// Candidate is the repository a link on github.com points into, as the
// source that reads its releases, issues and pull requests, the address
// the app suggests for it, see the spec's Discourse and GitHub links. A link to a pull request,
// an issue, a file or a commit names its repository too. A link that
// names no repository gives "".
func Candidate(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" || sources.Site(u.Host) != "github.com" {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || notRepos[strings.ToLower(parts[0])] {
		return ""
	}
	owner, repo := parts[0], strings.TrimSuffix(parts[1], ".git")
	if !name.MatchString(owner) || !name.MatchString(repo) || repo == "." || repo == ".." {
		return ""
	}
	return "https://github.com/" + owner + "/" + repo
}

// Title is how Sources names a repository: owner/name, with what is read
// of it when that is one list alone.
func Title(address string) string {
	r, err := ParseAddress(address)
	if err != nil {
		return address
	}
	switch r.What {
	case Issues:
		return r.Owner + "/" + r.Name + " issues"
	case Merged:
		return r.Owner + "/" + r.Name + " merged"
	}
	return r.Owner + "/" + r.Name
}

// Page is the repository's page on github.com, or the page of the one
// list read of it: its issues, or its merged pull requests.
func Page(address string) string {
	r, err := ParseAddress(address)
	if err != nil {
		return ""
	}
	page := "https://github.com/" + url.PathEscape(r.Owner) + "/" + url.PathEscape(r.Name)
	switch r.What {
	case Issues:
		page += "/issues"
	case Merged:
		page += "/pulls?q=is%3Apr+is%3Amerged"
	}
	return page
}

// ParseAddress reads a source's address, a page of a repository on
// github.com or owner/name, as what to read: all of a repository's lists,
// its releases, issues and merged pull requests, or its issues or its
// pull requests alone. A link to its releases is the repository, since
// that is what its releases were read as before it read all three.
func ParseAddress(address string) (Repo, error) {
	a := strings.TrimSpace(address)
	if !strings.Contains(a, "://") {
		a = "https://github.com/" + strings.TrimPrefix(a, "/")
	}
	u, err := url.Parse(a)
	if err != nil || u.Scheme != "https" || sources.Site(u.Host) != "github.com" {
		return Repo{}, fmt.Errorf("%q is not a repository on github.com", address)
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || !name.MatchString(parts[0]) || !name.MatchString(parts[1]) || parts[1] == "." || parts[1] == ".." {
		return Repo{}, fmt.Errorf("%q is not a repository on github.com", address)
	}
	r := Repo{Owner: parts[0], Name: strings.TrimSuffix(parts[1], ".git"), What: Everything}
	if len(parts) > 2 {
		switch parts[2] {
		case "releases", "tags":
		case "issues":
			r.What = Issues
		case "pulls", "pull":
			r.What = Merged
		default:
			return Repo{}, fmt.Errorf("%q is not a repository's releases, issues or pull requests", address)
		}
	}
	return r, nil
}

// page is the address of a page of the API's list of what r reads,
// counted from 1, as GitHub counts them.
func (r Repo) page(api string, n int) string {
	q := url.Values{"per_page": {strconv.Itoa(PerPage)}}
	if n > 1 {
		q.Set("page", strconv.Itoa(n))
	}
	path := Releases
	switch r.What {
	case Issues:
		path = "issues"
		q.Set("state", "all")
		q.Set("sort", "created")
		q.Set("direction", "desc")
	case Merged:
		path = "pulls"
		q.Set("state", "closed")
		q.Set("sort", "updated")
		q.Set("direction", "desc")
	}
	return api + "/repos/" + url.PathEscape(r.Owner) + "/" + url.PathEscape(r.Name) + "/" + path + "?" + q.Encode()
}

// Read asks the repository for what is new since its cursor: the one
// list its address names, or all three of a repository's own address,
// each from a cursor of its own. A list the repository does not have,
// issues turned off, gives nothing, and any other list that fails fails
// the read, so the next collection asks every list again from where it
// was.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	repo, err := ParseAddress(req.Source.Address)
	if err != nil {
		return sources.Result{}, err
	}
	api := r.API
	if api == "" {
		api = API
	}
	header := http.Header{
		"Accept":               {"application/vnd.github+json"},
		"X-Github-Api-Version": {"2022-11-28"},
	}
	if req.Key != "" {
		header.Set("Authorization", "Bearer "+req.Key)
	}
	if repo.What != Everything {
		cur := sources.ParseCursor(req.Source.Cursor)
		items, next, unchanged, cut, err := r.list(ctx, api, header, repo, cur, req.Since, req.Most)
		if err != nil {
			return sources.Result{}, err
		}
		if unchanged {
			return sources.Result{Cursor: req.Source.Cursor, Unchanged: true}, nil
		}
		for i := range items {
			items[i].Source = req.Source.ID
		}
		return sources.Result{Items: items, Cursor: next.String(), More: cut}, nil
	}
	// The three lists are asked at once, so a repository takes as long
	// to read as one list. Each goroutine has its own recover, since the
	// collection's recover reaches only the goroutine that called Read: a
	// fault in one list fails the read, not the app.
	cursors := parseCursors(req.Source.Cursor)
	type answer struct {
		items     []store.Item
		next      sources.Cursor
		unchanged bool
		cut       bool
		err       error
	}
	answers := make([]answer, len(lists))
	var wg sync.WaitGroup
	for i, what := range lists {
		one, cur := Repo{Owner: repo.Owner, Name: repo.Name, What: what}, cursors[what]
		wg.Go(func() {
			a := &answers[i]
			defer func() {
				if p := recover(); p != nil {
					a.err = ErrFault
				}
			}()
			a.items, a.next, a.unchanged, a.cut, a.err = r.list(ctx, api, header, one, cur, req.Since, req.Most)
		})
	}
	wg.Wait()
	var items []store.Item
	unchanged, more := true, false
	for i, what := range lists {
		a := answers[i]
		if what != Releases && errors.Is(a.err, sources.ErrMissing) {
			delete(cursors, what)
			continue
		}
		if a.err != nil {
			return sources.Result{}, fmt.Errorf("its %s: %w", what, a.err)
		}
		cursors[what] = a.next
		unchanged = unchanged && a.unchanged
		more = more || a.cut
		items = append(items, a.items...)
	}
	// A repository read whole is read for its releases: its issues and
	// merged pull requests are changes to its code, see store.Item.Code.
	// A list read alone is one Tim named for its news, like EIPs.
	for i := range items {
		items[i].Source = req.Source.ID
		items[i].Code = items[i].Kind != "release"
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	return sources.Result{Items: items, Cursor: writeCursors(cursors), Unchanged: unchanged, More: more}, nil
}

// list asks for one list of repo, from its cursor, and gives what is new
// in it, the cursor the next read carries on from, and whether the list
// answered that nothing changed. It reads page after page until a page
// reaches back to the cursor or the brief's window, so a busy repository
// loses none of what is new, issue 217: one page of 50, newest first,
// moved the cursor past the rest. Once it holds most, the source's
// cut-off, it stops, keeps the newest most and says it cut, the rest
// skipped for good.
func (r Reader) list(ctx context.Context, api string, header http.Header, repo Repo, cur sources.Cursor, since time.Time, most int) ([]store.Item, sources.Cursor, bool, bool, error) {
	from := cur.From(since)
	var items []store.Item
	var validators sources.Validators
	unchanged := false
	cut, err := sources.Back(from, most, func(n int) (sources.Paged, error) {
		call := sources.Call{Address: repo.page(api, n+1), Header: header}
		if n == 0 {
			call.Validators = cur.Validators
		}
		ans, err := sources.Fetch(ctx, r.Client, call)
		if err != nil {
			return sources.Paged{}, err
		}
		if n == 0 {
			if ans.Unchanged {
				unchanged = true
				return sources.Paged{}, nil
			}
			validators = ans.Validators
		}
		got, page, err := parse(ans.Body, repo, from)
		items = append(items, got...)
		page.New = len(got)
		return page, err
	})
	if err != nil {
		return nil, cur, false, false, err
	}
	if unchanged {
		return nil, cur, true, false, nil
	}
	items = sources.OnceOldestFirst(items, sources.Itself)
	if cut {
		items = sources.Newest(items, most)
	}
	next := sources.Cursor{Validators: validators, After: cur.After}
	for _, it := range items {
		next.Past(it.At)
	}
	return items, next, false, cut, nil
}

// parseCursors reads the cursor of a repository's own address, one
// cursor for each of its lists. A cursor of one list alone, as a
// repository's address kept when it read only its releases, is the
// cursor of its releases, so they are not read again from the start.
func parseCursors(s string) map[string]sources.Cursor {
	out := map[string]sources.Cursor{}
	var raw map[string]json.RawMessage
	if s == "" || json.Unmarshal([]byte(s), &raw) != nil {
		return out
	}
	whole := false
	for _, what := range lists {
		if b, ok := raw[what]; ok {
			out[what] = sources.ParseCursor(string(b))
			whole = true
		}
	}
	if !whole {
		out[Releases] = sources.ParseCursor(s)
	}
	return out
}

// writeCursors writes the cursors of a repository's lists as its source
// keeps them, leaving out a list with none.
func writeCursors(cursors map[string]sources.Cursor) string {
	keep := map[string]json.RawMessage{}
	for what, c := range cursors {
		if s := c.String(); s != "" {
			keep[what] = json.RawMessage(s)
		}
	}
	if len(keep) == 0 {
		return ""
	}
	b, _ := json.Marshal(keep)
	return string(b)
}

// ErrFault is a list whose read panicked, a fault of the app's own.
var ErrFault = errors.New("reading it went wrong inside the app")

// ErrNotAList is an answer that is not the API's list.
var ErrNotAList = errors.New("GitHub did not answer with a list")

// thing is a release, an issue or a pull request, as much as is read.
type thing struct {
	ID          int64      `json:"id"`
	Number      int64      `json:"number"`
	HTMLURL     string     `json:"html_url"`
	Name        string     `json:"name"`
	TagName     string     `json:"tag_name"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	Draft       bool       `json:"draft"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	PublishedAt *time.Time `json:"published_at"`
	MergedAt    *time.Time `json:"merged_at"`
	PullRequest *struct{}  `json:"pull_request"`
	User        *struct {
		Login string `json:"login"`
	} `json:"user"`
	Author *struct {
		Login string `json:"login"`
	} `json:"author"`
}

// Parse reads the API's list of what repo reads and gives what came after
// after, oldest first: releases by when they were published, issues by
// when they were opened, and pull requests by when they were merged. A
// draft release, a pull request in the list of issues and a pull request
// closed without a merge are left out.
func Parse(doc []byte, repo Repo, after time.Time) ([]store.Item, error) {
	items, _, err := parse(doc, repo, after)
	return items, err
}

// parse is Parse, and what the page says for sources.Back: every entry
// on it by its ID, when the oldest was made by the order the list is
// in, and a next page when the page is full. Releases and issues are
// listed by when they were made, and merged pull requests by when they
// last changed, which is never before they were merged.
func parse(doc []byte, repo Repo, after time.Time) ([]store.Item, sources.Paged, error) {
	var list []thing
	if err := json.Unmarshal(doc, &list); err != nil {
		return nil, sources.Paged{}, ErrNotAList
	}
	if len(list) > PerPage*2 {
		list = list[:PerPage*2]
	}
	page := sources.Paged{More: len(list) >= PerPage}
	for _, t := range list {
		page.Keys = append(page.Keys, strconv.FormatInt(t.ID, 10))
		at := t.CreatedAt
		if repo.What == Merged {
			at = t.UpdatedAt
		}
		if page.Oldest.IsZero() || at.Before(page.Oldest) {
			page.Oldest = at
		}
	}
	home := &url.URL{Scheme: "https", Host: "github.com"}
	full := repo.Owner + "/" + repo.Name
	var items []store.Item
	for _, t := range list {
		var at time.Time
		kind, title, by := "", "", ""
		switch repo.What {
		case Releases:
			if t.Draft || t.PublishedAt == nil {
				continue
			}
			at, kind, title = *t.PublishedAt, "release", t.Name
			if strings.TrimSpace(title) == "" {
				title = t.TagName
			}
			if t.Author != nil {
				by = t.Author.Login
			}
		case Issues:
			if t.PullRequest != nil {
				continue
			}
			at, kind, title = t.CreatedAt, "issue", t.Title
		case Merged:
			if t.MergedAt == nil {
				continue
			}
			at, kind, title = *t.MergedAt, "merged", t.Title
		}
		if by == "" && t.User != nil {
			by = t.User.Login
		}
		if !at.After(after) {
			continue
		}
		link, ok := sources.Page(home, t.HTMLURL)
		if !ok || !strings.HasPrefix(strings.ToLower(link), strings.ToLower("https://github.com/"+full+"/")) {
			continue
		}
		title = sources.Plain(title, sources.MaxTitle)
		if title == "" {
			continue
		}
		key := strconv.FormatInt(t.ID, 10)
		if repo.What != Releases {
			key = strconv.FormatInt(t.Number, 10)
		}
		items = append(items, store.Item{
			ID:     sources.ItemID("github", full, repo.What, key),
			Author: sources.Plain(by, sources.MaxTitle),
			At:     at.UTC(),
			URL:    link,
			Title:  sources.Plain(full+": "+title, sources.MaxTitle),
			Text:   sources.Plain(t.Body, sources.MaxText),
			Kind:   kind,
		})
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	return items, page, nil
}
