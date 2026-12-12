package exa

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// Elsewhere is what a search for where a story started leaves out: X
// and Farcaster, where news surfaces after it started, and the sites
// that retell news, so the earliest page left is mostly the one that
// told it first. Tim asked for sources where the news starts on 12
// December 2026.
var Elsewhere = []string{
	"x.com", "twitter.com", "farcaster.xyz", "warpcast.com",
	"reddit.com", "youtube.com", "linkedin.com", "facebook.com", "t.me",
	"theblock.co", "coindesk.com", "cointelegraph.com", "decrypt.co",
	"blockworks.co", "thedefiant.io", "cryptoslate.com", "beincrypto.com",
	"bitcoinist.com", "newsbtc.com", "ambcrypto.com", "u.today",
	"crypto.news", "cryptonews.com", "coinmarketcap.com", "coingecko.com",
	"binance.com", "cryptopolitan.com", "coinpedia.org", "dailyhodl.com",
	"thecryptobasic.com", "coinspeaker.com", "crypto.com", "kraken.com",
	"bankless.com", "dlnews.com", "unchainedcrypto.com", "protos.com",
	"cryptobriefing.com", "finbold.com", "investing.com", "yahoo.com",
	"forbes.com", "bloomberg.com", "reuters.com", "fortune.com",
}

// OriginCost is what one search for where a story started is held at,
// in millionths of a dollar: 0.7 cents in 2026, with the contents of ten
// results included, so asking for none saves nothing but bytes.
const OriginCost = SearchCost

// originsRequest is what a search for where a story started sends: any
// kind of page, no texts, from and to when it was published.
type originsRequest struct {
	Query              string   `json:"query"`
	Type               string   `json:"type"`
	NumResults         int      `json:"numResults"`
	StartPublishedDate string   `json:"startPublishedDate"`
	EndPublishedDate   string   `json:"endPublishedDate"`
	ExcludeDomains     []string `json:"excludeDomains"`
}

// Origins searches Exa for the pages published about words between
// from and to, outside Elsewhere, and gives them earliest first. It
// spends from budget and answers store.ErrOverBudget when the month has
// no room for a search.
func (r Reader) Origins(ctx context.Context, key string, budget sources.Budget, words string, from, to time.Time) ([]sources.Origin, error) {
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
	send, err := json.Marshal(originsRequest{
		Query: words, Type: "auto", NumResults: Results,
		StartPublishedDate: from.UTC().Format("2006-01-02T15:04:05.000Z"),
		EndPublishedDate:   to.UTC().Format("2006-01-02T15:04:05.000Z"),
		ExcludeDomains:     Elsewhere,
	})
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
	origins, cost, err := ParseOrigins(ans.Body, from, to)
	if cost <= 0 || cost > held {
		// A search Exa answered is paid for, whatever it said it cost.
		cost = held
	}
	budget.Spend(held, cost)
	return origins, err
}

// ParseOrigins reads Exa's answer to a search for where a story started
// and gives the pages published from from to to, earliest first, with
// what Exa said the search cost, in millionths of a dollar, or 0 when it
// did not say. A page of a site in Elsewhere is left out, whatever Exa
// let through.
func ParseOrigins(doc []byte, from, to time.Time) ([]sources.Origin, int64, error) {
	var a struct {
		Results *[]struct {
			URL           string `json:"url"`
			Title         string `json:"title"`
			PublishedDate string `json:"publishedDate"`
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
	for _, r := range results {
		link, ok := sources.Page(nil, r.URL)
		if !ok || elsewhere(link) {
			continue
		}
		at, err := time.Parse(time.RFC3339, strings.TrimSpace(r.PublishedDate))
		if err != nil || at.Before(from) || at.After(to) {
			continue
		}
		out = append(out, sources.Origin{Link: link, Title: sources.Plain(r.Title, sources.MaxTitle), At: at.UTC()})
	}
	slices.SortStableFunc(out, func(a, b sources.Origin) int { return a.At.Compare(b.At) })
	return out, cost, nil
}

// elsewhere says whether link is a page of a site in Elsewhere, or of
// one under it.
func elsewhere(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return true
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	for _, d := range Elsewhere {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}
