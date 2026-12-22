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
// user chose on 17 December 2026. The first post names fewer headlines
// when fits, the network's own measure, says it takes no post with three,
// too long or with a cashtag too many on X, so where the newsletter is
// always stays in it. nil fits any post. A
// brief with no stories has no thread.
// A story that tags somebody tags them as network knows them, PaidX or
// store.NetworkFarcaster, @ and their handle there, or names them where
// they have none, see Tagged.On.
// See docs/decisions/2026-12-18-each-brief-a-thread-on-x.md.
func Thread(b Brief, network string, fits func(string) bool) []string {
	all := b.Stories()
	if len(all) == 0 {
		return nil
	}
	below := fmt.Sprintf("%d stories below.", len(all))
	if len(all) == 1 {
		below = "1 story below."
	}
	var first string
	for n := min(len(all), threadHeadlines); n >= 0; n-- {
		var p strings.Builder
		p.WriteString(oneLine(b.Title))
		if n > 0 {
			p.WriteString("\n")
		}
		for _, e := range all[:n] {
			p.WriteString("\n" + oneLine(e.Headline))
		}
		p.WriteString("\n\n" + below + " Full newsletter: link in bio.")
		first = strings.TrimLeft(p.String(), "\n")
		if fits == nil || fits(first) {
			break
		}
	}
	posts := []string{first}
	for _, e := range all {
		post := oneLine(e.Headline)
		blurb := Lines(e.Blurb)
		if e.Tag != nil {
			blurb = strings.Replace(blurb, "@"+e.Tag.Handle, e.Tag.On(network), 1)
		}
		if blurb != "" {
			post += "\n\n" + blurb
		}
		posts = append(posts, post)
	}
	return posts
}
