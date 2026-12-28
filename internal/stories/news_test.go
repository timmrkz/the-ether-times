package stories

import (
	"context"
	"errors"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// oneEvent gives every text of the storage network one point and any other text
// another, as far off as news of another event at the same project lies.
func oneEvent(_ context.Context, texts []string) ([][]float32, error) {
	points := make([][]float32, len(texts))
	for i, t := range texts {
		points[i] = []float32{0.6, 0.8}
		if strings.Contains(t, "storage") {
			points[i] = []float32{1, 0}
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
	core := &store.Research{Core: "The bridge closes."}
	for name, c := range map[string]struct {
		s    store.Story
		want string
	}{
		"an article":                    {store.Story{Items: []string{"article"}, Headline: "The bridge\nmoves", Research: core}, "The bridge moves"},
		"the item that heads the story": {store.Story{Items: []string{"post", "article"}, Headline: "The bridge\nmoves"}, "The bridge moves"},
		"a story no item heads":         {store.Story{Items: []string{"page", "link", "article"}, Headline: "Moved"}, "The bridge moves"},
		"a number of a dashboard":       {store.Story{Items: []string{"finding"}, Headline: "Fees of the bridge up 40 % in a week"}, "Fees of the bridge up 40 % in a week"},
		"the user's own, with a title":  {store.Story{ID: store.OwnPrefix + "1", Headline: "The bridge moves", Note: "Why?"}, "The bridge moves"},
		"the user's own, a note alone":  {store.Story{ID: store.OwnPrefix + "1", Note: "The bridge moves."}, "The bridge moves."},
		"a link alone":                  {store.Story{Items: []string{"link"}, Headline: "https://link.example"}, ""},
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
		if a.news != News(post, items) || !strings.Contains(a.User, "as its source says it: \""+long) || !strings.Contains(a.System, "Every draft opens on the news of the story") {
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
	broken := func(context.Context, []string) ([][]float32, error) { return nil, errors.New("gone") }
	for name, c := range map[string]struct {
		embed              Embed
		note               string
		blurbs             []string
		kept, off, unknown int
	}{
		"one off the news":        {oneEvent, "", []string{on, off, on}, 2, 1, 0},
		"none off it":             {oneEvent, "", []string{on, on}, 2, 0, 0},
		"all off it":              {oneEvent, "", []string{off, off, off}, 1, 2, 0},
		"with a note of the user": {oneEvent, "Tell of the farm.", []string{on, off}, 2, 0, 0},
		"no embedding model":      {nil, "", []string{on, off}, 2, 0, 1},
		"a model that fails":      {broken, "", []string{on, off}, 2, 0, 1},
		"no draft at all":         {oneEvent, "", nil, 0, 0, 0},
	} {
		items, s := swarm()
		byID := map[string]store.Item{"page": {ID: "page", Kind: pageKind, Text: off}}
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
