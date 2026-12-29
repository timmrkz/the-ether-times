package stories

import (
	"slices"
	"strings"

	"ethertimes/internal/store"
)

// ToldFrom says of a draft of s whether it is told from the item gone, one
// being taken out of s, rather than from what is left, those of items s has
// besides and its note: of the terms only one of the two sides has, see Terms,
// it uses two of gone's at least, and more of gone's than of what is left.
// Research read on from both, so what it found says nothing of either.
//
// It says so of all four drafts written with the wrong source in the story of 29
// December 2026 that this was made for, and of none of the six in its two other
// rounds. On 20 briefs of 10 to 29 December it said so of 3912 of 4181 drafts
// held against the one item they were told from, and of 115 of 6574 held
// against an item of another story.
func ToldFrom(s store.Story, gone store.Item, items []store.Item) func(d store.Draft) bool {
	left := []string{s.Note}
	for _, it := range items {
		if it.ID != gone.ID && slices.Contains(s.Items, it.ID) {
			left = append(left, it.Title, it.Text)
		}
	}
	of, rest := termsIn(gone.Title+"\n"+gone.Text), termsIn(strings.Join(left, "\n"))
	return func(d store.Draft) bool {
		took, kept := 0, 0
		for t := range termsIn(d.Headline + "\n" + d.Blurb) {
			switch {
			case of[t] && !rest[t]:
				took++
			case rest[t] && !of[t]:
				kept++
			}
		}
		return took >= 2 && took > kept
	}
}
