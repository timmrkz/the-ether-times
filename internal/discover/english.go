package discover

import (
	"context"
	"slices"
	"strings"
	"time"

	"ethertimes/engine/runes"
	"ethertimes/engine/trace"
	"ethertimes/internal/store"
)

// The brief is in English, so a source that writes in another language is
// neither suggested nor added, as the user asked on 26 December 2026. One
// that is read before it is suggested is told by what it gave, see
// Finder.newest. An account on X costs money to read, so it is told by
// the posts that led to it, which X gives free of charge, see
// Finder.postsInOther. A source the user adds is theirs to choose, and so
// is an account whose posts they bookmarked: neither is checked. The words
// alone tell the language, see runes.NotEnglish, so the model is not asked.

// MaxPosts is how many posts of an account tell its language at most. One
// alone may be the odd one out, so by one an account is left out of that
// run only, and by more for as long as unlessNotEnglish says.
const MaxPosts = 3

// tellItems and tellRunes are how much of a source tells its language:
// its newest items, and of each its title and the start of its text, so
// one long article does not speak for the rest.
const (
	tellItems = 20
	tellRunes = 300
)

// inOther says the items, the newest first, are in another language than
// English, taken together.
func inOther(items []store.Item) bool {
	var b strings.Builder
	for _, it := range items[:min(len(items), tellItems)] {
		b.WriteString(it.Title + "\n" + runes.Prefix(it.Text, tellRunes) + "\n")
	}
	return runes.NotEnglish(b.String())
}

// free is posts with link, when it leads to a post its kind reads free of
// charge, collect.Kind.FollowsFree, each once and at most MaxPosts.
func (k kinds) free(posts []string, kind store.SourceKind, link string) []string {
	of := k.Kinds[kind]
	if !of.FollowsFree || len(posts) >= MaxPosts || slices.Contains(posts, link) || !of.Follow.Follows(link) {
		return posts
	}
	return append(posts, link)
}

// postsInOther says the posts that led to c are in another language than
// English, taken together, as the kind reads them free of charge. A post
// that cannot be read, or an account none led to, says nothing, and c is
// suggested as before. One the user picked is not asked. It gives how many
// posts it read.
func (f *Finder) postsInOther(ctx context.Context, c Candidate) (bool, int) {
	kind := f.readers()[c.Source.Kind]
	if !kind.FollowsFree || len(c.posts) == 0 || c.Source.By == ByPicks {
		return false, 0
	}
	ctx, reading := trace.Start(ctx, "read the posts of an account", trace.Int("posts", len(c.posts)))
	defer reading.End(nil)
	ctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	var b strings.Builder
	n := 0
	for _, link := range c.posts {
		if post, err := kind.Follow.Follow(ctx, link, ""); err == nil {
			b.WriteString(post.Text + "\n")
			n++
		}
	}
	return runes.NotEnglish(b.String()), n
}

// unlessNotEnglish is found without the sources a run read in another
// language, noted in looked, until as many briefs of sent went out as a
// site waits to be asked again, see waited. Without it an account on X
// left out would take the room of X's budget from the next one in every
// run, see room.
func (k kinds) unlessNotEnglish(found []Candidate, looked map[string]time.Time, sent []time.Time) []Candidate {
	return slices.DeleteFunc(slices.Clone(found), func(c Candidate) bool {
		return c.Source.By != ByPicks && !waited(looked, sent, languageKey(c.Source))
	})
}

// languageKey is how Data.Looked names a source left out for its
// language, in small letters, since links write an account either way.
func languageKey(src store.Source) string {
	return lookedKey(src.Kind, strings.ToLower(src.Address))
}
