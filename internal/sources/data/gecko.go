package data

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/sources"
)

// Most is the most findings of one site a collection keeps, the ones that
// stand out most.
const Most = 3

// geckoCoins is where CoinGecko lists its coins' pages.
const geckoCoins = "https://www.coingecko.com/en/coins/"

// geckoPage is CoinGecko's page of the asset it calls id. A price's
// finding links it, as the user asked on 22 December 2026: neither page
// of an exchange opened for a story on RARI, Kraken's was gone, and "I'm
// not sure why we would link some weird exchange page in a news article
// if somewhat more neutral price feeds are available". The finding's
// text still names the exchange its closes are from.
//
// The word in the address CoinGecko itself uses can be another than its
// ID, USDC's page is usdc and its ID usd-coin, and the ID's address leads
// there. ownPages puts CoinGecko's own in what is told.
func geckoPage(id string) string { return geckoCoins + url.PathEscape(id) }

// geckoCoin is the address of what CoinGecko's API says of the asset it
// calls id, without its prices, its trades and its texts in every
// language. It takes no key.
func geckoCoin(id string) string {
	return "https://api.coingecko.com/api/v3/coins/" + url.PathEscape(id) +
		"?localization=false&tickers=false&market_data=false&community_data=false&developer_data=false&sparkline=false"
}

// parseGeckoWord is the word CoinGecko's page of the asset id has in its
// address, from what its API says of the asset.
func parseGeckoWord(doc []byte, id string) (string, error) {
	var v struct {
		ID   string `json:"id"`
		Word string `json:"web_slug"`
	}
	if err := decode(doc, &v); err != nil {
		return "", err
	}
	if v.ID != id || !gecko.MatchString(v.Word) {
		return "", fmt.Errorf("CoinGecko names no page of %s", id)
	}
	return v.Word, nil
}

// CoinGecko lets one address ask about 5 times a minute without a key, so
// an asset is asked for once while the app runs, for every exchange that
// tells of it, and only when a finding about it is kept. After an answer
// that failed nothing is asked for geckoRest, so no exchange's read waits
// on a CoinGecko that does not answer longer than geckoWait, once.
const (
	geckoWait = 5 * time.Second
	geckoRest = time.Minute
)

// geckoWords is the words of CoinGecko's pages asked for, by the asset's
// ID, and until when it is left alone, and why.
type geckoWords struct {
	mu    sync.Mutex
	by    map[string]string
	until time.Time
	why   error
}

// word is the word of the page of the asset id, or why CoinGecko could
// not be asked. Whoever else needs one waits, so two exchanges that tell
// of one asset at once ask for it once.
func (g *geckoWords) word(ctx context.Context, r Reader, id string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if w, ok := g.by[id]; ok {
		return w, nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if r.now().Before(g.until) {
		return "", g.why
	}
	within, stop := context.WithTimeout(ctx, geckoWait)
	defer stop()
	ans, err := sources.Fetch(within, r.Client, sources.Call{Address: geckoCoin(id)})
	w := id
	switch {
	case errors.Is(err, sources.ErrMissing):
		// An asset CoinGecko does not know keeps the address of its ID.
	case err != nil:
		g.until, g.why = r.now().Add(geckoRest), err
		return "", err
	default:
		if w, err = parseGeckoWord(ans.Body, id); err != nil {
			return "", err
		}
	}
	if g.by == nil {
		g.by = map[string]string{}
	}
	g.by[id] = w
	return w, nil
}

// ownPages gives the links to CoinGecko in the findings of res that a
// collection keeps the address CoinGecko itself uses, as the user asked
// on 24 December 2026. A link whose asset CoinGecko could not be asked
// about keeps its ID's address, which leads to the same page, and the
// visit that found it says why.
func (r Reader) ownPages(ctx context.Context, res sources.Result) sources.Result {
	words := &r.pacers().words
	for i := range res.Items[:min(len(res.Items), Most)] {
		it := &res.Items[i]
		own := func(link string) string {
			path, ok := strings.CutPrefix(link, geckoCoins)
			id, _, _ := strings.Cut(path, "/")
			if !ok || !gecko.MatchString(id) {
				return link
			}
			w, err := words.word(ctx, r, id)
			if err != nil {
				for j := range res.Walk {
					if res.Walk[j].Place == it.Place {
						res.Walk[j].Unnamed = short(err.Error())
					}
				}
				return link
			}
			return geckoPage(w) + strings.TrimPrefix(path, id)
		}
		it.URL = own(it.URL)
		for j, l := range it.Links {
			it.Links[j] = own(l)
		}
	}
	return res
}
