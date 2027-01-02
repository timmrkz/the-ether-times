package collect

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/events"
	"ethertimes/internal/sources/exa"
	"ethertimes/internal/sources/farcaster"
	"ethertimes/internal/sources/feed"
	"ethertimes/internal/sources/forum"
	"ethertimes/internal/sources/github"
	"ethertimes/internal/sources/page"
	"ethertimes/internal/sources/site"
	"ethertimes/internal/sources/x"
	"ethertimes/internal/store"
)

// answers is every site there is, each path answering what it holds.
type answers map[string]string

func (a answers) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	if said, ok := a[r.URL.Path]; ok {
		_, _ = io.WriteString(w, said)
	} else {
		http.NotFound(w, r)
	}
	res := w.Result()
	res.Request = r
	return res, nil
}

// inJSON is s as it stands between the quotes of a JSON answer.
func inJSON(s string) string {
	b, _ := json.Marshal(s)
	return strings.Trim(string(b), `"`)
}

// room is a month of a paid API with room left.
type room struct{}

func (room) Hold(most int64) int64 { return most }
func (room) Spend(int64, int64)    {}
func (room) Once(int64, int64)     {}

// "The app needs to keep the sources as they are", as the user said on 1 January
// 2027. Every reader gives the last words of a long text, and the text it gives
// for the brief stays as short as it was.
func TestEveryReaderGivesTheWholeText(t *testing.T) {
	t.Parallel()
	const last = "the very last words"
	words := strings.Repeat("A long text that goes on and on. ", 200) + last
	html := "<p>" + words + "</p>"
	readme := "```\nmake\n```\n\n" + words
	day := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	at := day.Format(time.RFC3339)
	rss := func(link string) string {
		return `<rss version="2.0"><channel><title>F</title><item><title>News</title><link>` + link + `</link><pubDate>` + day.Format(time.RFC1123Z) + `</pubDate><description><![CDATA[` + html + `]]></description></item></channel></rss>`
	}
	list := `{"users":[],"topic_list":{"topics":[{"id":7,"title":"A topic","slug":"a-topic","created_at":"` + at + `"}]}}`
	c := &http.Client{Transport: answers{
		"/feed.xml":                    rss("https://a.example/news"),
		"/latest.json":                 list,
		"/t/7.json":                    `{"post_stream":{"posts":[{"username":"ann","post_number":1,"cooked":"` + inJSON(html) + `"}]}}`,
		"/latest.rss":                  rss("https://failing.example/t/a-topic/7"),
		"/insights":                    `<html><body><a href="/insights/one">The first insight of the day</a></body></html>`,
		"/insights/one":                `<!DOCTYPE html><html><head><meta property="article:published_time" content="` + at + `"></head><body><article>` + html + `</article></body></html>`,
		"/2/users/by/username/example": `{"data":{"id":"1","name":"Example","username":"example"}}`,
		"/2/users/1/tweets":            `{"data":[{"id":"3","text":"A long","created_at":"` + at + `","note_tweet":{"text":"` + words + `"}}],"meta":{"result_count":1}}`,
		"/oembed":                      `{"author_name":"Example","html":"` + inJSON("<blockquote>"+html+"</blockquote>") + `"}`,
		"/v2/farcaster/feed/channels":  `{"casts":[{"object":"cast","hash":"0x1a2b3c4d5e6f708192a3b4c5d6e7f80912345678","author":{"username":"ann"},"text":"` + words + `","timestamp":"` + at + `"}]}`,
		"/search":                      `{"results":[{"title":"News","url":"https://a.example/news","publishedDate":"` + at + `","text":"` + words + `"}],"costDollars":{"total":0.007}}`,
		"/repos/a/b":                   `{"full_name":"a/b","description":"A client"}`,
		"/repos/a/b/readme":            readme,
		"/config":                      `{"chainCoingeckoIds":{"Ethereum":{},"Base":{"parent":{"chain":"Ethereum"}}}}`,
		"/hacks":                       `[{"name":"Dory","date":` + jsonOf(day.Unix()) + `,"amount":2000000,"chain":["Ethereum"],"description":"` + words + `"}]`,
	}}
	item := func(r sources.Reader, kind store.SourceKind, address string, errs int) func() (store.Linked, error) {
		return func() (store.Linked, error) {
			res, err := r.Read(context.Background(), sources.Request{Source: store.Source{ID: 1, Kind: kind, Address: address, State: store.Active, Errors: errs}, Since: day.Add(-time.Hour), Key: "key", Budget: room{}})
			if err != nil || len(res.Items) != 1 {
				return store.Linked{}, err
			}
			it := res.Items[0]
			return store.Linked{Text: it.Text, Uncut: it.Uncut, Raw: it.Raw}, nil
		}
	}
	markup := map[string]string{"a feed": html, "a forum": html, "a forum by its feed": html, "a post linked to": "<blockquote>" + html + "</blockquote>", "GitHub": readme}
	now := func() time.Time { return day.Add(time.Hour) }
	for name, read := range map[string]func() (store.Linked, error){
		"a feed":              item(feed.Reader{Client: c}, store.KindFeed, "https://a.example/feed.xml", 0),
		"a forum":             item(forum.Reader{Client: c}, store.KindForum, "https://forum.example", 0),
		"a forum by its feed": item(forum.Reader{Client: c}, store.KindForum, "https://failing.example", 2),
		"a site":              item(site.Reader{Client: c}, store.KindSite, "https://s.example/insights", 0),
		"X":                   item(x.Reader{Client: c, API: "https://api.example", Now: now}, store.KindX, "https://x.com/example", 0),
		"Farcaster":           item(farcaster.Reader{Client: c, API: "https://api.example"}, store.KindFarcaster, "https://farcaster.xyz/~/channel/ethereum", 0),
		"Exa":                 item(exa.Reader{Client: c, API: "https://api.example", Now: now}, store.KindExa, "Ethereum", 0),
		"a hack":              item(events.Reader{Client: c, Now: now}, store.KindEvents, events.Hacks, 0),
		"a post linked to": func() (store.Linked, error) {
			return x.Embed{Client: c, Endpoints: []string{"https://x.example/oembed"}}.Follow(context.Background(), "https://x.com/example/status/3", "")
		},
		"GitHub": func() (store.Linked, error) {
			return github.Reader{Client: c, API: "https://api.example"}.Follow(context.Background(), "https://github.com/a/b", "")
		},
		"a page": func() (store.Linked, error) {
			return page.Reader{Client: c}.Follow(context.Background(), "https://s.example/insights/one", "")
		},
		"what is beside a link": func() (store.Linked, error) {
			l, _ := sources.Said("https://a.example", "A page", words)
			return l, nil
		},
	} {
		got, err := read()
		if err != nil || !strings.HasSuffix(got.Uncut, last) || got.Text == "" || strings.Contains(got.Text, last) {
			t.Errorf("%s gave %d letters for the brief and %d in all, ending %q, %v", name, len(got.Text), len(got.Uncut), got.Uncut[max(0, len(got.Uncut)-30):], err)
		}
		// What was sent is kept too, where the words were made of it.
		if want := markup[name]; got.Raw != want {
			t.Errorf("of %s %.40q is kept as it was sent, want %.40q", name, got.Raw, want)
		}
	}
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
