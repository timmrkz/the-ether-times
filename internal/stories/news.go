package stories

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"ethertimes/engine/runes"
	"ethertimes/internal/store"
)

// The news of a story is one sentence somebody wrote: the title of its article,
// what its post opens on, what a dashboard's number did, or the user's own words.
// It is settled once, as the story is grouped, and everything else is held to it:
// what research knows the story by, which pages tell it, what every draft opens on, and which draft is
// shown. Until 28 December 2026 research, the choice of pages and the writing
// each had an idea of their own of what the news was, and of 28 drafts of that
// evening 11 did not tell it, all four that both readers called false among them.
// See docs/decisions/2026-12-28-the-news-is-settled-once.md.

// newsRunes is the most of a post that says its news, about two sentences.
const newsRunes = 300

// News is the news of s, "" for a story that says none: of a story told from a
// dashboard's numbers the title of its finding, and of any other what the item
// that heads it says, see Headline.
func News(s store.Story, items map[string]store.Item) string {
	if s.Own() {
		return cmp.Or(titled(s.Headline), opening(s.Note))
	}
	if DataStory(s, items) {
		return titled(Finding(s, items).Title)
	}
	news := ""
	for _, id := range s.Told() {
		it, ok := items[id]
		if !ok || it.Kind == pageKind || wordCount(it) == 0 {
			continue
		}
		says := cmp.Or(titled(it.Title), opening(it.Text))
		if Headline(it) == s.Headline {
			return says
		}
		news = cmp.Or(news, says)
	}
	return news
}

// titled is a title on one line, newsRunes of it at most.
func titled(title string) string { return runes.Prefix(oneLine(title), newsRunes) }

// opening is what text says first, in whole sentences while they fit in
// newsRunes.
func opening(text string) string {
	var out string
	for _, line := range strings.Split(text, "\n") {
		for _, s := range Sentences(line) {
			next := strings.TrimSpace(out + " " + oneLine(s))
			if out != "" && len([]rune(next)) > newsRunes {
				return out
			}
			out = next
		}
	}
	return runes.Prefix(out, newsRunes)
}

// tellsFrom is how close in meaning two texts are that tell the same news, by the
// question grouping asks of items, see SameEvent, and the line news of a recent
// brief is told by. A page about the same project lies below it: on Metis' move
// to a new token four pages of the day lay at 0.84 and more, and the eight about
// tokens minted two weeks before at 0.64 and less.
const tellsFrom = againMeaning

// newsCloseness is how close each of texts lies to the news of s, a story of items: the
// closest of what the story starts from. linked stands in for a post that is a
// link alone. The error is ErrUnmeasured where there is nothing to measure by.
func newsCloseness(ctx context.Context, embed Embed, items []store.Item, s store.Story, linked, texts []string) ([]float32, error) {
	starts := saidOf(items, s)
	if len(starts) == 0 {
		starts = startOf(items, s)
	}
	if len(starts) == 0 {
		starts = linked
	}
	if embed == nil || len(starts) == 0 {
		return nil, ErrUnmeasured
	}
	if len(texts) == 0 {
		return nil, nil
	}
	ask := make([]string, 0, len(starts)+len(texts))
	for _, t := range slices.Concat(starts, texts) {
		ask = append(ask, SameEvent(runes.Prefix(t, ownRunes)))
	}
	points, err := embed(ctx, ask)
	if err != nil {
		return nil, err
	}
	if len(points) != len(ask) {
		return nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(ask))
	}
	out := make([]float32, len(texts))
	for i, p := range points[len(starts):] {
		for _, own := range points[:len(starts)] {
			out[i] = max(out[i], Dot(own, p))
		}
	}
	return out, nil
}

// onNews is drafts without those that tell something else than the news of s, a
// story of items: a draft off the news is not shown, and nothing is asked for in
// its place, so a round may have fewer drafts than Settings asks. The closest
// stays where all are off it. Where the user's note says what the story is, his
// word holds and none is left out, and where nothing measures it every draft
// stays.
func (e *Editor) onNews(ctx context.Context, r *Result, s store.Story, items map[string]store.Item, note string, drafts []store.Draft) []store.Draft {
	if s.Own() || strings.TrimSpace(note) != "" || len(drafts) == 0 {
		return drafts
	}
	var own []store.Item
	for _, id := range s.Told() {
		if it, ok := items[id]; ok && it.Kind != pageKind {
			own = append(own, it)
		}
	}
	texts := make([]string, len(drafts))
	for i, d := range drafts {
		texts[i] = d.Headline + "\n" + d.Blurb
	}
	is, err := newsCloseness(ctx, e.Embed, own, s, nil, texts)
	if err != nil {
		r.NewsUnmeasured++
		return drafts
	}
	best := slices.Max(is)
	kept := make([]store.Draft, 0, len(drafts))
	for i, d := range drafts {
		if is[i] >= tellsFrom || len(kept) == 0 && best < tellsFrom && is[i] == best {
			kept = append(kept, d)
		}
	}
	r.OffNews += len(drafts) - len(kept)
	return kept
}
