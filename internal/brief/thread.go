package brief

import "strings"

// Thread is the brief as a thread of posts, whole, before a network
// fits each to its length: one post per story in the brief's order, its
// headline on a line of its own and its blurb under it. The brief's
// first story opens the thread, since a feed shows that post alone, and
// nothing says there that it is a brief, how many stories follow or
// where the newsletter is, as the user chose for X on 26 December 2026,
// and Farcaster gets the same. No links, no bold and no names of
// sources, as they chose on 17 December 2026. A brief with no stories
// has no thread.
// A story that tags somebody tags them as network knows them, PaidX or
// store.NetworkFarcaster, @ and their handle there, or names them where
// they have none, see Tagged.On.
// See docs/decisions/2026-12-18-each-brief-a-thread-on-x.md.
func Thread(b Brief, network string) []string {
	var posts []string
	for _, e := range b.Stories() {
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
