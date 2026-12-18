package brief

import (
	"fmt"
	"strings"
)

// threadHeadlines is how many headlines the first post of a thread
// names.
const threadHeadlines = 3

// Thread is the brief as a thread of posts, whole, before a network
// fits each to its length: a first post with the brief's title, its
// first three headlines and where the newsletter is, then one post per
// story in the brief's order, its headline on a line of its own and its
// blurb under it. No links, no bold and no names of sources, as the
// user chose on 17 December 2026. A brief with no stories has no thread.
// See docs/decisions/2026-12-18-each-brief-a-thread-on-x.md.
func Thread(b Brief) []string {
	all := b.Stories()
	if len(all) == 0 {
		return nil
	}
	var first strings.Builder
	first.WriteString(oneLine(b.Title))
	first.WriteString("\n")
	for _, e := range all[:min(len(all), threadHeadlines)] {
		first.WriteString("\n" + oneLine(e.Headline))
	}
	below := fmt.Sprintf("%d stories below.", len(all))
	if len(all) == 1 {
		below = "1 story below."
	}
	first.WriteString("\n\n" + below + " Full newsletter: link in bio.")
	posts := []string{strings.TrimLeft(first.String(), "\n")}
	for _, e := range all {
		post := oneLine(e.Headline)
		if blurb := oneLine(e.Blurb); blurb != "" {
			post += "\n\n" + blurb
		}
		posts = append(posts, post)
	}
	return posts
}
