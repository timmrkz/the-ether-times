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

// request is what a search sends.
type request struct {
	Query              string `json:"query"`
	Type               string `json:"type"`
	Category           string `json:"category"`
	NumResults         int    `json:"numResults"`
	StartPublishedDate string `json:"startPublishedDate"`
	Contents           struct {
		Text struct {
			MaxCharacters int `json:"maxCharacters"`
		} `json:"text"`
	} `json:"contents"`
}

// Read searches Exa for what was published since the cursor, or since
// the window started.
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
	cur := sources.ParseCursor(req.Source.Cursor).Upto(now)
	from := cur.From(req.Since)
	body := request{Query: search.Query, Type: "auto", Category: search.Category, NumResults: Results,
		StartPublishedDate: from.UTC().Format("2006-01-02T15:04:05.000Z")}
	body.Contents.Text.MaxCharacters = sources.MaxText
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
	next := sources.Cursor{After: cur.After}
	for i := range items {
		items[i].Source = req.Source.ID
		next.PastUpto(items[i].At, now)
	}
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
		text := sources.Plain(r.Text, sources.MaxText)
		if title == "" && text == "" {
			continue
		}
		items = append(items, store.Item{
			ID:     sources.ItemID("exa", link),
			Author: sources.Author(r.Author),
			At:     at.UTC(),
			URL:    link,
			Title:  title,
			Text:   text,
			Kind:   kind,
		})
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return a.At.Compare(b.At) })
	return items, cost, nil
}
