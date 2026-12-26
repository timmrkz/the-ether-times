package quality

import (
	"regexp"
	"slices"
	"strings"

	"ethertimes/internal/store"
)

// Recent is how many briefs before one its stories are held against, for
// whom they told of already, as many as the five days news stays news.
const Recent = store.FreshDays

// themes are what several stories of a day can be about though each names
// somebody else, as four of the eight of 10 December 2026 were about
// post-quantum work. Only what a headline says counts: a blurb mentions a
// theme in passing. Another theme the briefs come back to is a row here.
var themes = []struct {
	name string
	said *regexp.Regexp
}{
	{"post-quantum", regexp.MustCompile(`(?i)quantum|\bPQ`)},
	{"stablecoins", regexp.MustCompile(`(?i)\bstablecoins?\b`)},
	{"tokenized assets", regexp.MustCompile(`(?i)\btokeni[sz](ed|ing|ation)\b`)},
	{"AI", regexp.MustCompile(`\bAI\b`)},
	{"proofs", regexp.MustCompile(`(?i)\b(proofs?|provers?|proving|zkvms?)\b`)},
	{"staking", regexp.MustCompile(`(?i)\b(staking|stakers?|validators?)\b`)},
}

// themesOf are the themes headline is about.
func themesOf(headline string) []string {
	var out []string
	for _, t := range themes {
		if t.said.MatchString(headline) {
			out = append(out, t.name)
		}
	}
	return out
}

// toldBefore is who the story at at of the last of briefs tells of that
// was told of already, by a story over it or by one of the Recent briefs
// before, the newest first, and else the theme it shares with a story over
// it. A theme of the days before is no repeat: stablecoins are news of
// most days.
func toldBefore(briefs []Brief, at int) *Told {
	last := len(briefs) - 1
	story := &briefs[last].Stories[at]
	for i := last; i >= max(0, last-Recent); i-- {
		before := briefs[i].Stories
		if i == last {
			before = before[:at]
		}
		for j := range before {
			if name := story.shares(&before[j]); name != "" {
				return &Told{Name: name, At: briefs[i].At}
			}
		}
	}
	for _, over := range briefs[last].Stories[:at] {
		for _, theme := range story.themes {
			if slices.Contains(over.themes, theme) {
				return &Told{Name: theme, At: briefs[last].At}
			}
		}
	}
	return nil
}

// shares is a name s and o both tell of, "" for none. The word one opens
// with is a name once the other's headline has it as one, Lido pauses
// staking after Lido Lens finds a bug.
func (s *Story) shares(o *Story) string {
	for _, name := range s.names {
		if slices.ContainsFunc(o.names, func(n string) bool { return strings.EqualFold(n, name) }) || opens(name, o.first) {
			return name
		}
	}
	if slices.ContainsFunc(o.names, func(n string) bool { return opens(n, s.first) }) {
		return s.first
	}
	return ""
}

// opens says first is name, or the first word of it, Panoptic of Panoptic
// V2.
func opens(name, first string) bool {
	word, _, _ := strings.Cut(name, " ")
	return first != "" && strings.EqualFold(word, first)
}
