package exa

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// OriginCost is what one search for where a story started is held at,
// in millionths of a dollar: 0.7 cents in 2026, with the contents of ten
// results included, so asking for none saves nothing but bytes.
const OriginCost = SearchCost

// originsRequest is what a search for where a story started sends: any
// kind of page, from and to when it was published, with the first
// PageText letters of each page's text, which the price includes, for
// the local model to judge the page by.
type originsRequest struct {
	Query              string   `json:"query"`
	Type               string   `json:"type"`
	NumResults         int      `json:"numResults"`
	StartPublishedDate string   `json:"startPublishedDate,omitempty"`
	EndPublishedDate   string   `json:"endPublishedDate,omitempty"`
	ExcludeDomains     []string `json:"excludeDomains"`
	Contents           contents `json:"contents"`
}

// contents asks for the first letters of each page's text.
type contents struct {
	Text struct {
		MaxCharacters int `json:"maxCharacters"`
	} `json:"text"`
}

// PageText is the most letters of a page's text a search for where a
// story started asks for, what the model reads of it.
const PageText = 1500

// Origins searches Exa for the pages published about words between
// from and to, outside the sites of leave, and gives them earliest first.
// With from and to both zero it asks for any page, dated or not, and
// gives them in Exa's order, the closest to words first, as a search for
// a maker's own site wants, whose home page has no date. It
// spends from budget and answers store.ErrOverBudget when the month has
// no room for a search.
func (r Reader) Origins(ctx context.Context, key string, budget sources.Budget, words string, from, to time.Time, leave []string) ([]sources.Origin, error) {
	words = sources.Plain(words, MaxQuery)
	if words == "" {
		return nil, errors.New("a search takes some words")
	}
	if budget == nil {
		return nil, errors.New("Exa is searched only with a budget")
	}
	api := r.API
	if api == "" {
		api = API
	}
	req := originsRequest{Query: words, Type: "auto", NumResults: Results, ExcludeDomains: leave, Contents: pageText()}
	if !anyTime(from, to) {
		req.StartPublishedDate = from.UTC().Format("2006-01-02T15:04:05.000Z")
		req.EndPublishedDate = to.UTC().Format("2006-01-02T15:04:05.000Z")
	}
	send, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	held := budget.Hold(OriginCost)
	if held < OriginCost {
		budget.Spend(held, 0)
		return nil, store.ErrOverBudget
	}
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{
		Method:  http.MethodPost,
		Address: api + "/search",
		Header:  http.Header{"X-Api-Key": {key}, "Content-Type": {"application/json"}},
		Body:    send,
	})
	if err != nil {
		budget.Spend(held, 0)
		return nil, err
	}
	origins, cost, err := ParseOrigins(ans.Body, from, to, leave)
	if cost <= 0 || cost > held {
		// A search Exa answered is paid for, whatever it said it cost.
		cost = held
	}
	budget.Spend(held, cost)
	return origins, err
}

// ParseOrigins reads Exa's answer to a search for where a story started
// and gives the pages published from from to to, earliest first, or with
// both zero every page, dated or not, in Exa's order, with
// what Exa said the search cost, in millionths of a dollar, or 0 when it
// did not say. A page of a site of leave is left out, whatever Exa
// let through.
func ParseOrigins(doc []byte, from, to time.Time, leave []string) ([]sources.Origin, int64, error) {
	var a struct {
		Results *[]struct {
			URL           string `json:"url"`
			Title         string `json:"title"`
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
	var out []sources.Origin
	for rank, r := range results {
		link, ok := sources.Page(nil, r.URL)
		if _, retold := sources.Retold(link, leave); !ok || retold {
			continue
		}
		at, err := time.Parse(time.RFC3339, strings.TrimSpace(r.PublishedDate))
		switch {
		case anyTime(from, to):
			if err != nil {
				at = time.Time{}
			}
		case err != nil || at.Before(from) || at.After(to):
			continue
		}
		out = append(out, sources.Origin{Link: link, Title: sources.Plain(r.Title, sources.MaxTitle), At: at.UTC(), Text: sources.Plain(r.Text, PageText), Rank: rank})
	}
	if !anyTime(from, to) {
		slices.SortStableFunc(out, func(a, b sources.Origin) int { return a.At.Compare(b.At) })
	}
	return out, cost, nil
}

// anyTime says a search asks for pages of any time, from and to both
// zero.
func anyTime(from, to time.Time) bool { return from.IsZero() && to.IsZero() }

// pageText asks for PageText letters of each page.
func pageText() contents {
	var c contents
	c.Text.MaxCharacters = PageText
	return c
}
