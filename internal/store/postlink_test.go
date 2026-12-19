package store

import "testing"

// The page of a post is made only from an ID of the shape its network
// gives, so an ID read back from a brief file never makes a link to
// anywhere else.
func TestPostLinkOnlyForAnIDTheNetworkGives(t *testing.T) {
	hash := "0x" + "0123456789abcdef0123456789abcdef01234567"
	for _, c := range []struct{ network, id, want string }{
		{PaidX, "1869912345678901234", "https://x.com/i/status/1869912345678901234"},
		{NetworkFarcaster, hash, "https://explorer.neynar.com/" + hash},
		{PaidX, "", ""},
		{PaidX, "12/../../evil", ""},
		{PaidX, "12345678901234567890", ""},
		{NetworkFarcaster, "0123456789abcdef0123456789abcdef01234567", ""},
		{NetworkFarcaster, "0x0123456789ABCDEF0123456789abcdef01234567", ""},
		{NetworkFarcaster, "1", ""},
		{"mastodon", "1", ""},
	} {
		if got := PostLink(c.network, c.id); got != c.want {
			t.Errorf("PostLink(%q, %q) = %q, want %q", c.network, c.id, got, c.want)
		}
	}
}

// A thread links to its first post once that is out, and to nothing
// before, whatever posts after it went.
func TestThreadLinksItsFirstPost(t *testing.T) {
	th := Thread{Network: PaidX, Posts: []ThreadPost{{Text: "The brief"}, {Text: "A story", ID: "8"}}}
	if l := th.Link(); l != "" {
		t.Errorf("a thread whose first post is not out links to %q", l)
	}
	th.Posts[0].ID = "7"
	if l := th.Link(); l != "https://x.com/i/status/7" {
		t.Errorf("the thread links to %q", l)
	}
	if l := (Thread{Network: PaidX}).Link(); l != "" {
		t.Errorf("a thread of no posts links to %q", l)
	}
}
