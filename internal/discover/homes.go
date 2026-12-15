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
// the most stories first, then by name, at most room. One is asked when
// it is due as one of the user's own is, see again, once
// store.ProbationBriefs briefs went out since, and not paused, and not
// once it found a source, suggested, added or removed, since the
// maker's home is then known. Each asks for pages of any time, since a
// maker's home page has no date, in Exa's order, and takes the one
// page the model reads as the maker's own, see Finder.home.
func homeAsk(searches []store.Search, have []store.Source, looked map[string]time.Time, sent []time.Time, paused map[string]bool, room int) []asking {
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
		if !again(looked, sent, key) || paused[key] || slices.ContainsFunc(have, func(s store.Source) bool { return s.Search == key }) {
			continue
		}
		m := makers[k]
		out = append(out, asking{story: key, words: homeWords(m.name), made: m.name,
			way: store.SearchHome, why: homeWhy(m.name, m.stories), many: 1})
	}
	return out
}

// researchedMakers is the makers research named for kept stories, as
// the searches of those stories would name them, so homeAsk counts them
// with the makers the stories' searches named. A story whose search
// already named the same maker counts once.
func researchedMakers(kept []keptStory, searches []store.Search) []store.Search {
	var out []store.Search
	for _, s := range kept {
		if s.story.Research == nil || makerKey(s.story.Research.Maker) == "" {
			continue
		}
		maker := s.story.Research.Maker
		if slices.ContainsFunc(searches, func(x store.Search) bool { return x.Key == s.story.ID && makerKey(x.Maker) == makerKey(maker) }) {
			continue
		}
		out = append(out, store.Search{Key: s.story.ID, Way: store.SearchStory, Maker: maker})
	}
	return out
}

// homeWords is what Exa is asked for the own site of name, in the voice
// of the page itself, as an opening is, since Exa matches pages by
// meaning and a description of a site finds directories of sites.
func homeWords(name string) string {
	return "We are " + name + ". This is our own site, with our blog, announcements, research and releases."
}

// homeWhy is why a maker's own site is suggested.
func homeWhy(name string, stories int) string {
	return fmt.Sprintf("Home of %s, who made %d stories you kept", name, stories)
}
