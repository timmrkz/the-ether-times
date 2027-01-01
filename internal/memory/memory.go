// Package memory is what the app learns from its own work: which posts tell one
// event, see events.go, and how the stories it told belong together.
//
// Every story is a point, where the embedding model puts its headline and its
// blurb, and a storyline is points with links between them. Every story
// researched is linked once: the language model says which of the closest earlier
// ones it goes on from, or none, see before.go. It is one question that never
// changes, and no answer of the user's is put into it. More links come from pages: research on a story
// read one an earlier story was told from, so somebody who wrote about the one
// named the other. What the user says of two stories stands over both, as a link
// or as two kept apart. A new story is compared with every story of a storyline,
// so each link lets the app find chapters it would have missed. One that lies
// closer to a story kept out of the storyline is kept out with it. See lines.go.
//
// What the app guesses is never a link, or it would learn from itself: that was
// tried and found 9 of 60, where one that learned nothing found 16.
//
// The user asked for it on 28 December 2026: "if we are not changing or moving
// in number space, and if we are not training a model, then we're just
// tinkering with a prompt again", and "the app can actually get better by being
// used by me, so that I don't just have to make a bunch of stuff on top". See
// docs/decisions/2026-12-29-one-memory-that-learns.md.
package memory

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Memory reads what was learned from the store, and keeps what is chosen there.
type Memory struct {
	Store  *store.Store
	pages  store.PerBrief[map[string]pages]
	stood  store.PerBrief[map[string]standing]
	came   store.PerBrief[map[string]research.Came]
	marked marked
	// Information is the posts and pages the app keeps as one web of words, see
	// information.go.
	Information Information
}

// newest is how many stories are compared, the newest: about two months of
// briefs. Every two are compared, which 400 take 0.1 s for.
const newest = 400

// placed is the space of told, the newest first.
func (m *Memory) placed(ctx context.Context, embed stories.Embed, told []store.Told) (*space, error) {
	texts := make([]string, len(told))
	for i, s := range told {
		texts[i] = research.Compared(s.Headline, s.Blurb)
	}
	var points [][]float32
	if len(texts) > 0 {
		var err error
		if points, err = embed(ctx, texts); err != nil {
			return nil, err
		}
	}
	if len(points) != len(texts) {
		return nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	read, err := m.pagesOf(told)
	if err != nil {
		return nil, err
	}
	return spaceOf(told, points, read), nil
}

// pagesOf is the pages of each of told. A damaged brief gives none.
func (m *Memory) pagesOf(told []store.Told) (map[string]pages, error) {
	out := map[string]pages{}
	var briefs []string
	for _, t := range told {
		if !slices.Contains(briefs, t.Brief) {
			briefs = append(briefs, t.Brief)
		}
	}
	for _, id := range briefs {
		of, err := m.pages.Of(m.Store, id, pagesOf)
		if err != nil && !errors.Is(err, store.ErrDamaged) {
			return nil, err
		}
		for story, p := range of {
			// The newest telling of one that waited in Queued counts.
			if _, ok := out[story]; !ok {
				out[story] = p
			}
		}
	}
	m.pages.Keep(briefs)
	return out, nil
}

// told is the stories every brief tells that have words, the newest first, and
// the newest telling of one that waited in Queued alone. One merged into another
// is told by that one, which into names.
func (m *Memory) told() (_ []store.Told, into map[string]string, _ error) {
	all, err := m.Store.Told()
	if err != nil {
		return nil, nil, err
	}
	var out []store.Told
	seen := map[string]bool{}
	into = map[string]string{}
	for _, s := range all {
		for _, id := range s.Merged {
			if id != s.Story {
				seen[id], into[id] = true, s.Story
			}
		}
	}
	for _, s := range slices.Backward(all) {
		if s.Headline != "" && !seen[s.Story] {
			seen[s.Story] = true
			out = append(out, s)
		}
	}
	return out, into, nil
}

// home is where the story id is told, by into.
func home(into map[string]string, id string) string {
	for range len(into) {
		next, ok := into[id]
		if !ok {
			break
		}
		id = next
	}
	return id
}

// said is what the user said of every two stories, those they connected or took
// out on Today over what they answered in the Laboratory. A story merged into
// another since counts as that one.
func (m *Memory) said(into map[string]string) (out []store.Connected) {
	var all []store.Connected
	m.Store.Read(func(d *store.Data) { all = slices.Concat(d.Connected, d.Judged) })
	seen := map[[2]string]bool{}
	for _, c := range all {
		a, b := home(into, c.A), home(into, c.B)
		if pair := [2]string{min(a, b), max(a, b)}; a != b && !seen[pair] {
			seen[pair] = true
			out = append(out, store.Connected{A: pair[0], B: pair[1], Apart: c.Apart})
		}
	}
	return out
}

// Apart says the user took one of the stories a and b out of the storyline of
// the other.
func (m *Memory) Apart(a, b string) (bool, error) {
	_, into, err := m.told()
	if err != nil {
		return false, err
	}
	a, b = home(into, a), home(into, b)
	return slices.ContainsFunc(m.said(into), func(c store.Connected) bool {
		return c.Apart && c.A == min(a, b) && c.B == max(a, b)
	}), nil
}
