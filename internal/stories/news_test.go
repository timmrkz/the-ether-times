package stories

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// oneEvent gives every text of the storage network one point, what only its page
// tells, who pays in ETH, a second, and any other text a third, as far off as news
// of another event at the same project lies.
func oneEvent(_ context.Context, texts []string) ([][]float32, error) {
	points := make([][]float32, len(texts))
	for i, t := range texts {
		points[i] = []float32{0.6, 0.8}
		switch {
		case strings.Contains(t, "storage"):
			points[i] = []float32{1, 0}
		case strings.Contains(t, "pays in ETH"):
			points[i] = []float32{0, -1}
		}
	}
	return points, nil
}

// The news of a story is what somebody wrote of it, whatever the story is told
// from, and never what research or a page made of it.
func TestTheNewsIsWhatItsSourceSays(t *testing.T) {
	t.Parallel()
	const long = "The bridge moves to a new chain on 1 February."
	items := map[string]store.Item{
		"article": {ID: "article", Kind: "article", Title: "The bridge\nmoves", Text: "Its team said so."},
		"post":    {ID: "post", Kind: "post", Text: long + "\n\nIt opened in May. " + strings.Repeat("More of its past stands here. ", 20)},
		"link":    {ID: "link", Kind: "post", Text: "https://link.example"},
		"finding": {ID: "finding", Kind: "finding", Title: "Fees of the bridge up 40 % in a week", Text: "The bridge took $4 million."},
		"page":    {ID: "page", Kind: pageKind, Title: "Another bridge closes", Text: "It closed."},
	}
	items["shown"] = store.Item{ID: "shown", Kind: "post", Text: "https://t.example/1", Linked: []store.Linked{{URL: "https://bridge.example", Title: "The bridge pays back"}}}
	core := &store.Research{Core: "The bridge closes."}
	for name, c := range map[string]struct {
		s    store.Story
		want string
	}{
		"an article":                       {store.Story{Items: []string{"article"}, Headline: "The bridge\nmoves", Research: core}, "The bridge moves"},
		"the item that heads the story":    {store.Story{Items: []string{"post", "article"}, Headline: "The bridge\nmoves"}, "The bridge moves"},
		"a story no item heads":            {store.Story{Items: []string{"page", "link", "article"}, Headline: "Moved"}, "The bridge moves"},
		"a number of a dashboard":          {store.Story{Items: []string{"finding"}, Headline: "Fees of the bridge up 40 % in a week"}, "Fees of the bridge up 40 % in a week"},
		"the user's own, with a title":     {store.Story{ID: store.OwnPrefix + "1", Headline: "The bridge moves", Note: "Why?"}, "The bridge moves"},
		"the user's own, a note alone":     {store.Story{ID: store.OwnPrefix + "1", Note: "The bridge moves."}, "The bridge moves."},
		"a link the app read the page of":  {store.Story{Items: []string{"shown"}, Headline: "https://t.example/1"}, "The bridge pays back"},
		"a line it was settled on":         {store.Story{Items: []string{"article"}, Headline: "The bridge\nmoves", News: "Its team said so."}, "Its team said so."},
		"a line that stands there no more": {store.Story{Items: []string{"article"}, Headline: "The bridge\nmoves", News: "It closed for good."}, "The bridge moves"},
		"a link whose page research read":  {store.Story{Items: []string{"link", "page"}, Headline: "https://link.example"}, "Another bridge closes"},
		"a link alone":                     {store.Story{Items: []string{"link"}, Headline: "https://link.example"}, ""},
	} {
		if got := News(c.s, items); got != c.want {
			t.Errorf("%s: the news is %q, want %q", name, got, c.want)
		}
	}
	post := store.Story{Items: []string{"post"}, Headline: Headline(items["post"])}
	if got := News(post, items); !strings.HasPrefix(got, long+" It opened in May.") || len(got) > newsRunes || !strings.HasSuffix(got, ".") {
		t.Errorf("a long post says %q, want whole sentences of its start", got)
	}
	// Every asking of a round gives the drafts the same news, word for word.
	for _, angles := range [][]Angle{Angles[:4], Angles[1:2]} {
		a := DraftAsk(post, "Brief.", "Style.", "", angles, 40, day, items, nil, "", nil)
		if a.news != News(post, items) || !strings.Contains(a.User, "as its source says it: \""+long) || !strings.Contains(a.System, "The draft of the angle change opens on it") {
			t.Errorf("the drafts of %d angles are not given the news:\n%s", len(angles), a.User)
		}
	}
}

// A draft that tells something else than the news of its story is not shown, and
// the model is not asked for another. Where all of them do, the closest stays, a
// note of the user's says itself what the story is, and what nothing measures is
// kept: a story never loses its drafts to a guess.
func TestADraftOffTheNewsIsNotShown(t *testing.T) {
	t.Parallel()
	const on, off = "The storage network comes home.", "Its founder has a farm."
	// side is what only a page that tells the news tells, a side of the story.
	const side = "Whoever keeps files on it pays in ETH from summer on."
	broken := func(context.Context, []string) ([][]float32, error) { return nil, errors.New("gone") }
	for name, c := range map[string]struct {
		embed              Embed
		note               string
		blurbs             []string
		kept, off, unknown int
	}{
		"one off the news":        {oneEvent, "", []string{on, off, on}, 2, 1, 0},
		"none off it":             {oneEvent, "", []string{on, on}, 2, 0, 0},
		"a side a page tells":     {oneEvent, "", []string{on, side, on}, 3, 0, 0},
		"all off it":              {oneEvent, "", []string{off, off, off}, 1, 2, 0},
		"with a note of the user": {oneEvent, "Tell of the farm.", []string{on, off}, 2, 0, 0},
		"no embedding model":      {nil, "", []string{on, off}, 2, 0, 1},
		"a model that fails":      {broken, "", []string{on, off}, 2, 0, 1},
		"no draft at all":         {oneEvent, "", nil, 0, 0, 0},
	} {
		items, s := swarm()
		byID := map[string]store.Item{"page": {ID: "page", Kind: pageKind, Text: side}}
		for _, it := range items {
			byID[it.ID] = it
		}
		s.Items = append(s.Items, "page")
		var drafts []store.Draft
		for _, b := range c.blurbs {
			drafts = append(drafts, store.Draft{Headline: "H", Blurb: b})
		}
		var r Result
		got := (&Editor{Embed: c.embed}).onNews(t.Context(), &r, s, byID, c.note, drafts)
		if len(got) != c.kept || r.OffNews != c.off || r.NewsUnmeasured != c.unknown {
			t.Errorf("%s: %d drafts shown, %d off the news, %d not measured, want %d, %d and %d", name, len(got), r.OffNews, r.NewsUnmeasured, c.kept, c.off, c.unknown)
		}
		if c.off == 1 && (got[0].Blurb != on || got[1].Blurb != on) {
			t.Errorf("%s: shown are %+v", name, got)
		}
	}
}

// picksNews says a asks which line is the news of a story.
func picksNews(a Ask) bool { return strings.Contains(a.Schema, `"news"`) }

// The model points at the line that says the news, and the story keeps it, so
// research and every Write after it go by the same one and ask nothing. A story
// that tells another event than before is settled again. An answer that names no
// line, a model that fails and a story with one line leave it as News tells it.
func TestTheNewsIsPointedAtOnce(t *testing.T) {
	t.Parallel()
	const setup, news = "I looked at every wallet of the thief.", "The thief turned $4 million into ether on Monday."
	items := map[string]store.Item{
		"thread": {ID: "thread", Kind: "post", Text: setup + " It took all night.\n\n" + news, At: day},
		"other":  {ID: "other", Kind: "article", Title: "The vault pays everybody back", Text: "It said so on Sunday.", At: day},
		"short":  {ID: "short", Kind: "post", Text: "The vault pays back.", At: day},
		"rank":   {ID: "rank", Kind: "finding", Place: "p", Title: "The pool climbs to third", Text: "It held $5.", At: day},
		"later":  {ID: "later", Kind: "finding", Place: "p", Title: "The pool climbs to fourth", Text: "It held $4.", At: day},
		"beside": {ID: "beside", Kind: "finding", Place: "q", Title: "Another pool falls by half", Text: "It held $1.", At: day},
	}
	for name, c := range map[string]struct {
		s       store.Story
		answer  string
		want    string
		asks    int
		settled bool
	}{
		"a thread that opens on something else": {store.Story{Items: []string{"thread"}, Headline: "I looked"}, `{"news":3}`, news, 1, true},
		"settled before":                        {store.Story{Items: []string{"thread"}, News: news, NewsOf: []string{"thread"}}, `{"news":1}`, news, 0, true},
		"an item joined since":                  {store.Story{Items: []string{"thread", "other"}, News: news, NewsOf: []string{"thread"}}, `{"news":4}`, "The vault pays everybody back", 1, true},
		"an item joined and no answer":          {store.Story{Items: []string{"thread", "other"}, News: news, NewsOf: []string{"thread"}}, `{}`, news, 1, false},
		"another event than before":             {store.Story{Items: []string{"other"}, News: news}, `{"news":1}`, "The vault pays everybody back", 1, true},
		"a line that is not there":              {store.Story{Items: []string{"thread"}}, `{"news":9}`, setup + " It took all night. " + news, 1, false},
		"no answer at all":                      {store.Story{Items: []string{"thread"}}, `{}`, setup + " It took all night. " + news, 1, false},
		"one line":                              {store.Story{Items: []string{"short"}}, `{"news":1}`, "The vault pays back.", 0, true},
		"an older number of the same place":     {store.Story{Items: []string{"later", "rank", "beside"}, Headline: "The pool climbs to third"}, `{"news":2}`, "The pool climbs to third", 1, true},
		"the user's own":                        {store.Story{ID: store.OwnPrefix + "1", Headline: "My words here", Note: "One. Two."}, `{"news":2}`, "My words here", 0, true},
	} {
		st := openStore(t, day)
		c.s.ID = cmp.Or(c.s.ID, "s")
		id := withItems(t, st, day, slices.Collect(maps.Values(items))...)
		if err := st.UpdateBrief(id, func(b *store.Brief) error { b.Stories = []store.Story{c.s}; return nil }); err != nil {
			t.Fatal(err)
		}
		m := &model{news: func(a Ask) string {
			if strings.Contains(a.User, "Another pool") || strings.Contains(a.User, "https://") {
				t.Errorf("%s: it picks from\n%s", name, a.User)
			}
			return c.answer
		}}
		e := &Editor{Store: st, Model: m.ask}
		got, settled := e.Settle(t.Context(), id, c.s, items)
		if News(got, items) != c.want || m.asked["news"] != c.asks || settled != c.settled {
			t.Errorf("%s: the news is %q after %d asks, settled %v, want %q, %d and %v", name, News(got, items), m.asked["news"], settled, c.want, c.asks, c.settled)
		}
		b, err := st.Brief(id)
		if err != nil {
			t.Fatal(err)
		}
		if c.settled && b.Stories[0].News != got.News {
			t.Errorf("%s: the story keeps %q, want %q", name, b.Stories[0].News, got.News)
		}
	}
}

// A draft off the news is not shown whoever has the drafts written: Write, which
// research ends with, and the first drafts of a story a Collect took in.
func TestEveryDraftingLeavesOutADraftOffTheNews(t *testing.T) {
	t.Parallel()
	const off = "Its founder has a farm in the hills with nine goats and sells the cheese at a market on Sundays, which has nothing to do with what the network did."
	drafts := func(Ask) string {
		return `{"drafts":[{"angle":"change","headline":"The storage network moves","blurb":"The storage network comes home, and everybody who keeps a file on it pays for it on Ethereum from summer on, as its team says in a post."},` +
			`{"angle":"how","headline":"A farm of goats","blurb":"` + off + `"}]}`
	}
	for name, first := range map[string]bool{"Write": false, "the first drafts": true} {
		st := openStore(t, day)
		id := withItems(t, st, day, store.Item{ID: "a", Kind: "post", URL: "https://post.example", Text: "The storage network comes home.", At: day})
		if err := st.UpdateBrief(id, func(b *store.Brief) error {
			b.Stories = []store.Story{{ID: "s", Items: []string{"a"}, Headline: "The storage network comes home.", State: store.StateBrief}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		e := &Editor{Store: st, Model: (&model{drafts: drafts}).ask, Embed: oneEvent}
		var r Result
		var err error
		if first {
			err = e.draft(t.Context(), id, e.settings(), &r, func(Progress) {})
		} else {
			_, _, r, err = e.Redraft(t.Context(), id, "s", "")
		}
		if err != nil {
			t.Fatal(err)
		}
		b, err := st.Brief(id)
		if err != nil {
			t.Fatal(err)
		}
		if got := b.Stories[0].Drafts; len(got) != 1 || got[0].Headline != "The storage network moves" || r.OffNews != 1 {
			t.Errorf("%s: the story has %+v, %d off the news, want the one that tells it", name, got, r.OffNews)
		}
	}
}
