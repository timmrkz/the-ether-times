// Package github reads GitHub repositories through its REST API with a
// read-only token: the releases of the clients and the specs, the issues
// of ethereum/pm, where the All Core Devs agendas are, and the merged
// pull requests of ethereum/pm, ethereum/EIPs and ethereum/ERCs, which
// bring the notes and the EIPs and ERCs. Tim names what to read by the
// page he would read it on: a repository or its releases, its issues or
// its pull requests. It also follows a link to GitHub, or to an EIP or an
// ERC, that an item of any source holds, see follow.go.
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
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// API is GitHub's REST API.
const API = "https://api.github.com"

// PerPage is how many things one read asks for, the newest first. A
// repository makes a few a day at most.
const PerPage = 50

// Reader reads repositories through its client, from API, or the server
// a test gives.
type Reader struct {
	Client *http.Client
	API    string
}

// What a source reads of its repository.
const (
	Releases = "releases"
	Issues   = "issues"
	Merged   = "pulls"
)

// Repo is a repository and what is read of it.
type Repo struct {
	Owner, Name, What string
}

var name = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

// Recognise reads what Tim typed to add a source as a repository on
// github.com, its releases, its issues or its merged pull requests, and
// gives its address. Text that is not a link on github.com gives "", and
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
	if r.What != Releases {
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
// source that reads its releases, the address the app suggests for it,
// see the spec's Discourse and GitHub links. A link to a pull request,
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
// of it when that is not its releases.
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

// Page is the repository's page on github.com, or the page of what is
// read of it: its issues, or its merged pull requests.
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
// github.com or owner/name, as what to read: the releases of a
// repository by default, or its issues or its pull requests.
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
	r := Repo{Owner: parts[0], Name: strings.TrimSuffix(parts[1], ".git"), What: Releases}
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

// list is the address of the API's list of what r reads.
func (r Repo) list(api string) string {
	q := url.Values{"per_page": {strconv.Itoa(PerPage)}}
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

// Read asks the repository for what is new since its cursor.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	repo, err := ParseAddress(req.Source.Address)
	if err != nil {
		return sources.Result{}, err
	}
	api := r.API
	if api == "" {
		api = API
	}
	cur := sources.ParseCursor(req.Source.Cursor)
	header := http.Header{
		"Accept":               {"application/vnd.github+json"},
		"X-Github-Api-Version": {"2022-11-28"},
	}
	if req.Key != "" {
		header.Set("Authorization", "Bearer "+req.Key)
	}
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: repo.list(api), Header: header, Validators: cur.Validators})
	if err != nil {
		return sources.Result{}, err
	}
	if ans.Unchanged {
		return sources.Result{Cursor: req.Source.Cursor, Unchanged: true}, nil
	}
	items, err := Parse(ans.Body, repo, cur.From(req.Since))
	if err != nil {
		return sources.Result{}, err
	}
	next := sources.Cursor{Validators: ans.Validators, After: cur.After}
	for i := range items {
		items[i].Source = req.Source.ID
		next.Past(items[i].At)
	}
	return sources.Result{Items: items, Cursor: next.String()}, nil
}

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
	var list []thing
	if err := json.Unmarshal(doc, &list); err != nil {
		return nil, ErrNotAList
	}
	if len(list) > PerPage*2 {
		list = list[:PerPage*2]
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
	return items, nil
}
