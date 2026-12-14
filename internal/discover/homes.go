package discover

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"ethertimes/internal/store"
)

// The homes of those who make the news: a maker the model named for two
// or more of the stories searched gets a search for its own site, see
// docs/decisions/2026-12-14-the-homes-of-those-who-make-the-news.md.

// MinStories is how many of the stories searched in the last month a
// maker made before its own site is searched for.
const MinStories = 2

// maker is one maker of the stories searched: its name as the model
// first gave it, and how many stories it made.
type maker struct {
	name    string
	stories int
}

// makerKey is a maker's name as it is counted: lower case, letters and
// digits, without "the" before it or "team" after it, so "The Lighthouse
// team" and "Lighthouse" count as one. Empty for no name.
func makerKey(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	if len(words) > 0 && words[0] == "the" {
		words = words[1:]
	}
	if n := len(words); n > 0 && words[n-1] == "team" {
		words = words[:n-1]
	}
	return strings.Join(words, " ")
}

// homeAsk is a search for the own site of each maker of MinStories or
// more of the stories searched, as searches keeps them, the maker of
// the most stories first, then by name, each not asked in the last
// month, as a story's search, since Looked lets go of it after Accepted,
// and not paused, at most room. Each asks for the pages of the last
// Pushed and takes the one page the model reads as the maker's own, see
// Finder.home.
func homeAsk(searches []store.Search, looked map[string]time.Time, paused map[string]bool, now time.Time, room int) []asking {
	makers := map[string]*maker{}
	for _, s := range searches {
		k := makerKey(s.Maker)
		if s.Way != store.SearchStory || k == "" {
			continue
		}
		if makers[k] == nil {
			makers[k] = &maker{name: strings.TrimSpace(s.Maker)}
		}
		makers[k].stories++
	}
	keys := make([]string, 0, len(makers))
	for k, m := range makers {
		if m.stories >= MinStories {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b string) int {
		if d := makers[b].stories - makers[a].stories; d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	var out []asking
	for _, k := range keys {
		if len(out) >= room {
			break
		}
		key := "home " + k
		if _, asked := looked[originKey(key)]; asked || paused[key] {
			continue
		}
		m := makers[k]
		out = append(out, asking{story: key, words: "The official site of " + m.name + ", with its blog, announcements, research and releases", made: m.name,
			way: store.SearchHome, from: now.Add(-Pushed), to: now, why: homeWhy(m.name, m.stories), many: 1})
	}
	return out
}

// homeWhy is why a maker's own site is suggested.
func homeWhy(name string, stories int) string {
	return fmt.Sprintf("Home of %s, who made %d stories you kept", name, stories)
}
