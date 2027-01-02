// Package exa is the Exa scout: a few news searches each window, and a
// search of posts on X for accounts not yet in Sources. A search is a
// source whose address is what it asks Exa, with "tweets:" before it for
// a search of posts. Exa charges for each search, so each is held to the
// month's budget like X.
package exa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// API is Exa's API.
const API = "https://api.exa.ai"

// SearchCost is what one search is held at, in millionths of a dollar:
// a search of ten results with their text costs 0.7 cents in 2026. What
// Exa says it cost is spent, at most this.
const SearchCost = 10_000

// Results is how many results one search asks for.
const Results = 10

// MaxQuery is the longest search, in runes.
const MaxQuery = 300

// Reader searches Exa through its client, from API or the server a test
// gives.
type Reader struct {
	Client *http.Client
	API    string
	// Now is the time a search is read at, time.Now when nil.
	Now func() time.Time
}

func (r Reader) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// Search is what a source asks Exa.
type Search struct {
	Query    string
	Category string
}

// TweetsPrefix starts the address of a search of posts on X.
const TweetsPrefix = "tweets:"

// SearchPrefix comes before the words of a news search typed to add
// one, as TweetsPrefix before a search of posts on X. Words alone only
// search the list in Sources, since a search costs money each time it
// runs.
const SearchPrefix = "search:"

// Recognise reads what Tim typed to add a source as a search, search:
// or tweets: and its words, and gives its address: the words of a news
// search, or tweets: and the words. Text without either gives "", and
// one with no words or too many an error.
func Recognise(text string) (string, error) {
	t := strings.TrimSpace(text)
	switch {
	case hasPrefix(t, SearchPrefix):
		t = strings.TrimSpace(t[len(SearchPrefix):])
	case hasPrefix(t, TweetsPrefix):
	default:
		return "", nil
	}
	s, err := ParseAddress(t)
	if err != nil {
		return "", err
	}
	if s.Category == "tweet" {
		return TweetsPrefix + " " + s.Query, nil
	}
	return s.Query, nil
}

func hasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// ParseAddress reads a source's address as a search: news, or posts on X
// when it starts with TweetsPrefix.
func ParseAddress(address string) (Search, error) {
	s := Search{Query: strings.TrimSpace(address), Category: "news"}
	if hasPrefix(s.Query, TweetsPrefix) {
		s.Query, s.Category = strings.TrimSpace(s.Query[len(TweetsPrefix):]), "tweet"
	}
	s.Query = sources.Plain(s.Query, 4*MaxQuery)
	if s.Query == "" || utf8.RuneCountInString(s.Query) > MaxQuery {
		return Search{}, fmt.Errorf("a search takes some words, at most %d", MaxQuery)
	}
	return s, nil
}

// maxAnswer is the most of an answer that is read: it has the whole text of each of
// Results pages, where sources.MaxAnswer is for one.
const maxAnswer = Results * sources.MaxAnswer

// request is what a search sends.
type request struct {
	Query              string   `json:"query"`
	Type               string   `json:"type"`
	Category           string   `json:"category"`
	NumResults         int      `json:"numResults"`
	StartPublishedDate string   `json:"startPublishedDate"`
	ExcludeDomains     []string `json:"excludeDomains,omitempty"`
	Contents           struct {
		// Text true is the whole of each page, which costs what its start does: a
		// search is paid by its results.
		Text bool `json:"text"`
	} `json:"contents"`
}

// cursor is what a search leaves for the next: when the newest page it
// gave was published, and the pages it gave that the next one may be
// given again, those of that day on.
type cursor struct {
	sources.Cursor
	Listed []listed `json:"listed,omitempty"`
}

// listed is a page a search gave, and when Exa says it was published.
type listed struct {
	URL string    `json:"url"`
	At  time.Time `json:"at"`
}

// MaxListed is the most pages a search remembers it gave, the newest.
const MaxListed = 100

func readCursor(s string) cursor {
	var c cursor
	if s == "" || json.Unmarshal([]byte(s), &c) != nil {
		return cursor{}
	}
	c.Cursor = sources.ParseCursor(s)
	return c
}

func (c cursor) String() string {
	if len(c.Listed) == 0 {
		return c.Cursor.String()
	}
	b, _ := json.Marshal(c)
	return string(b)
}

// has says the search gave link before.
func (c cursor) has(link string) bool {
	return slices.ContainsFunc(c.Listed, func(l listed) bool { return l.URL == link })
}

// add remembers items as given, and forgets what the next search, which
// asks from the day of c.After, is not given again.
func (c *cursor) add(items []store.Item) {
	for _, it := range items {
		c.Listed = append(c.Listed, listed{it.URL, it.At})
	}
	c.Listed = slices.DeleteFunc(c.Listed, func(l listed) bool { return !l.At.After(beforeDay(c.After)) })
	slices.SortStableFunc(c.Listed, func(a, b listed) int { return a.At.Compare(b.At) })
	c.Listed = sources.Newest(c.Listed, MaxListed)
}

// beforeDay is the last moment before the day of t in UTC. Exa gives
// what was published after the moment it is asked from, and dates a page
// it knows only the day of at that day's first moment.
func beforeDay(t time.Time) time.Time {
	return t.UTC().Truncate(24 * time.Hour).Add(-time.Millisecond)
}

// leaveOut is the pages given as Exa is asked to leave them out, so they
// take no place among the Results of a search: each as its site and
// path. Exa leaves out all that starts with a path, so a page whose
// address may be the start of others, a site's news page, is not
// among them, nor one told apart by its query. Those are given again and
// dropped, and each takes one of the ten places until the day is over.
func (c cursor) leaveOut() []string {
	var out []string
	for _, l := range c.Listed {
		u, err := url.Parse(l.URL)
		if err != nil || u.RawQuery != "" {
			continue
		}
		path := strings.TrimSuffix(u.EscapedPath(), "/")
		if names(path[strings.LastIndexByte(path, '/')+1:]) {
			out = append(out, sources.Site(u.Host)+path)
		}
	}
	return out
}

// names says the last part of an address names one article: four words
// of its title or more, joined, or a number too long for a year. A topic
// like real-world-assets and a day are neither.
func names(part string) bool {
	digits := 0
	for _, r := range part {
		if r < '0' || r > '9' {
			digits = 0
		} else if digits++; digits > 4 {
			return true
		}
	}
	return strings.Count(part, "-") > 2
}

// Read searches Exa for what was published since the cursor, or since
// req.Since when that is later. A search for news asks from the start of
// that day once it was read before, and leaves out what it gave: Exa
// knows only the day of many pages and dates them at its start, so one
// published after the last search was never found, issue 507. So a search
// finds the ten best pages of that day it has not given, not the newest,
// and the next one the ten after them. A page Exa lists only once a
// search found one of a later day is still missed. To ask further back
// would fill the ten with the news of yesterday. Exa has no
// way to ask for what it found since a moment, it ended its
// startCrawlDate on 1 May 2026. A post on X has its own time, and a
// search of posts asks from the cursor itself.
func (r Reader) Read(ctx context.Context, req sources.Request) (sources.Result, error) {
	search, err := ParseAddress(req.Source.Address)
	if err != nil {
		return sources.Result{}, err
	}
	if req.Budget == nil {
		return sources.Result{}, errors.New("Exa is searched only with a budget")
	}
	api := r.API
	if api == "" {
		api = API
	}
	// Exa guesses when a page was published, at times a year ahead, so
	// its dates never move the cursor past the moment of the search.
	now := r.now()
	cur := readCursor(req.Source.Cursor)
	cur.Cursor = cur.Upto(now)
	from := cur.From(req.Since)
	var leave []string
	if search.Category == "news" && !req.Source.ReadTo.IsZero() {
		from, leave = beforeDay(from), cur.leaveOut()
	}
	body := request{Query: search.Query, Type: "auto", Category: search.Category, NumResults: Results,
		StartPublishedDate: from.UTC().Format("2006-01-02T15:04:05.000Z"), ExcludeDomains: leave}
	body.Contents.Text = true
	send, err := json.Marshal(body)
	if err != nil {
		return sources.Result{}, err
	}
	held := req.Budget.Hold(SearchCost)
	if held < SearchCost {
		req.Budget.Spend(held, 0)
		return sources.Result{}, store.ErrOverBudget
	}
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{
		Method:  http.MethodPost,
		Address: api + "/search",
		Header:  http.Header{"X-Api-Key": {req.Key}, "Content-Type": {"application/json"}},
		Body:    send,
		Most:    maxAnswer,
	})
	if err != nil {
		req.Budget.Spend(held, 0)
		return sources.Result{}, err
	}
	items, cost, err := Parse(ans.Body, search, from)
	if cost <= 0 || cost > held {
		// A search Exa answered is paid for, whatever it said it cost.
		cost = held
	}
	req.Budget.Spend(held, cost)
	if err != nil {
		return sources.Result{}, err
	}
	items = slices.DeleteFunc(items, func(it store.Item) bool { return cur.has(it.URL) })
	next := cursor{Cursor: sources.Cursor{After: cur.After}, Listed: cur.Listed}
	for i := range items {
		items[i].Source = req.Source.ID
		next.PastBy(items[i].At, now)
	}
	next.add(items)
	return sources.Result{Items: items, Cursor: next.String()}, nil
}

// ErrNotExa is an answer that is not Exa's.
var ErrNotExa = errors.New("Exa did not answer as its API does")

// Parse reads Exa's answer to search and gives what was published after
// from, oldest first, with what Exa said the search cost, in millionths
// of a dollar, or 0 when it did not say.
func Parse(doc []byte, search Search, from time.Time) ([]store.Item, int64, error) {
	var a struct {
		Results *[]struct {
			URL           string `json:"url"`
			Title         string `json:"title"`
			Author        string `json:"author"`
			PublishedDate string `json:"publishedDate"`
			Text          string `json:"text"`
		} `json:"results"`
		CostDollars *struct {
			Total float64 `json:"total"`
		} `json:"costDollars"`
	}
	if err := json.Unmarshal(doc, &a); err != nil || a.Results == nil {
		return nil, 0, ErrNotExa
	}
	var cost int64
	if a.CostDollars != nil && a.CostDollars.Total > 0 && a.CostDollars.Total < 100 {
		cost = int64(a.CostDollars.Total*store.Micros + 0.5)
	}
	results := *a.Results
	if len(results) > Results*3 {
		results = results[:Results*3]
	}
	kind := "article"
	if search.Category == "tweet" {
		kind = "post"
	}
	var items []store.Item
	for _, r := range results {
		link, ok := sources.Page(nil, r.URL)
		if !ok {
			continue
		}
		at, err := time.Parse(time.RFC3339, strings.TrimSpace(r.PublishedDate))
		if err != nil || !at.After(from) {
			continue
		}
		title := sources.Plain(r.Title, sources.MaxTitle)
		text := sources.Lines(r.Text, sources.MaxUncut)
		if title == "" && text == "" {
			continue
		}
		items = append(items, store.Item{
			ID:     sources.ItemID("exa", link),
			Author: sources.Author(r.Author),
			At:     at.UTC(),
			URL:    link,
			Title:  title,
			Text:   sources.Cut(text, sources.MaxText),
			Uncut:  text,
			Kind:   kind,
		})
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	return items, cost, nil
}
