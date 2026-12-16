package review

import (
	"errors"
	"slices"
	"testing"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
)

// linkBrief is a brief of one story, open, whose main source is a forum
// topic linked at a reply with a share mark, and a second source.
func linkBrief(t *testing.T) (*Review, string) {
	t.Helper()
	return mergeBrief(t,
		[]store.Item{
			{ID: "topic", Kind: "topic", Title: "EIP-7928 moves to Last Call", URL: "https://forum.example.org/t/eip-7928/24081/37", At: now},
			{ID: "post", Kind: "post", Text: "Block access lists are in Last Call.", URL: "https://x.com/someone/status/1", At: now},
		},
		[]store.Story{{ID: "open", Items: []string{"topic", "post"}, State: store.StateBrief}},
		nil)
}

// links is what the email links for the story open, the main source
// first, and the items the brief keeps.
func links(t *testing.T, r *Review, brief string) ([]string, store.Brief) {
	t.Helper()
	b, err := r.Store.Brief(brief)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]store.Item{}
	for _, it := range b.Items {
		byID[it.ID] = it
	}
	s, err := story(&b, "open")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range thebrief.Links(s, byID, nil) {
		out = append(out, l.URL)
	}
	return out, b
}

// A link on the main source's own site fixes its link: the email's
// headline links to it, it is cleaned on the way, the item keeps its
// words, and Z takes it back, after a restart too. Redo puts it again.
func TestALinkOnTheSameSiteFixesTheMainSource(t *testing.T) {
	t.Parallel()
	r, brief := linkBrief(t)
	if err := r.FixLink(brief, "open", " forum.example.org/t/eip-7928/24081?u=tim#post_1 "); err != nil {
		t.Fatal(err)
	}
	check := func(when, want string, fixed bool) {
		t.Helper()
		got, b := links(t, r, brief)
		if !slices.Equal(got, []string{want, "https://x.com/someone/status/1"}) {
			t.Errorf("%s: the email links %v", when, got)
		}
		if len(b.Items) != 2 || b.Items[0].Fixed != fixed || b.Items[0].Title != "EIP-7928 moves to Last Call" {
			t.Errorf("%s: the items are %+v", when, b.Items)
		}
	}
	check("fixed", "https://forum.example.org/t/eip-7928/24081", true)
	if d := acts(t, r); len(d) != 1 || d[0].Act != store.ActFixLink {
		t.Errorf("the log holds %+v, want one fix_link", d)
	}
	r = &Review{Store: r.Store}
	if ok, err := r.Undo(brief); !ok || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	check("undone", "https://forum.example.org/t/eip-7928/24081/37", false)
	if ok, err := r.Redo(brief); !ok || err != nil {
		t.Fatalf("redo: %v %v", ok, err)
	}
	check("redone", "https://forum.example.org/t/eip-7928/24081", true)
}

// A link to another site is the real source: it becomes the main one,
// the source it took the place of stays second with its words, and Z
// takes it out of the story and the brief, so grouping does not find it
// in no story. Redo adds it again.
func TestALinkToAnotherSiteIsTheNewMainSource(t *testing.T) {
	t.Parallel()
	r, brief := linkBrief(t)
	if err := r.FixLink(brief, "open", "http://eips.ethereum.org/EIPS/eip-7928"); err != nil {
		t.Fatal(err)
	}
	added := []string{"https://eips.ethereum.org/EIPS/eip-7928", "https://forum.example.org/t/eip-7928/24081/37", "https://x.com/someone/status/1"}
	got, b := links(t, r, brief)
	if !slices.Equal(got, added) || len(b.Items) != 3 || !b.Items[2].Fixed {
		t.Errorf("added: the email links %v, the items are %+v", got, b.Items)
	}
	if d := acts(t, r); len(d) != 1 || d[0].Act != store.ActAddLink {
		t.Errorf("the log holds %+v, want one add_link", d)
	}
	td := today(t, r, brief)
	if len(td.InBrief) != 1 {
		t.Fatalf("the brief shows %+v", td.InBrief)
	}
	r = &Review{Store: r.Store}
	if ok, err := r.Undo(brief); !ok || err != nil {
		t.Fatalf("undo: %v %v", ok, err)
	}
	got, b = links(t, r, brief)
	if s, _ := story(&b, "open"); !slices.Equal(got, added[1:]) || len(b.Items) != 2 || !slices.Equal(s.Items, []string{"topic", "post"}) || s.Main != "" {
		t.Errorf("undone: the email links %v, the items are %+v, the story %+v", got, b.Items, s)
	}
	if ok, err := r.Redo(brief); !ok || err != nil {
		t.Fatalf("redo: %v %v", ok, err)
	}
	if got, _ = links(t, r, brief); !slices.Equal(got, added) {
		t.Errorf("redone: the email links %v", got)
	}
}

// On X a site is many people: a link to the same account's post fixes
// the main source's link, one to another account's is added as the main
// source, so the email never credits one person with another's post.
func TestOnXTheSameSourceIsTheSameAccount(t *testing.T) {
	t.Parallel()
	r, brief := mergeBrief(t,
		[]store.Item{
			{ID: "post", Kind: "post", Author: "@someone", URL: "https://x.com/someone/status/1", At: now},
			{ID: "topic", Kind: "topic", URL: "https://forum.example.org/t/eip-7928/24081", At: now},
		},
		[]store.Story{{ID: "open", Items: []string{"post", "topic"}, Main: "post", State: store.StateBrief}},
		nil)
	if err := r.FixLink(brief, "open", "https://twitter.com/SomeOne/status/2"); err != nil {
		t.Fatal(err)
	}
	if got, b := links(t, r, brief); !slices.Equal(got, []string{"https://x.com/SomeOne/status/2", "https://forum.example.org/t/eip-7928/24081"}) || len(b.Items) != 2 {
		t.Errorf("the same account: the email links %v", got)
	}
	if err := r.FixLink(brief, "open", "https://x.com/other/status/9"); err != nil {
		t.Fatal(err)
	}
	if got, b := links(t, r, brief); len(got) != 3 || got[0] != "https://x.com/other/status/9" || len(b.Items) != 3 {
		t.Errorf("another account: the email links %v", got)
	}
}

// What is no link to a web page is refused, said at the field, and
// nothing is logged. A link the same as the one there changes nothing.
// A story of Tim's own takes its sources from its note.
func TestWhatIsNoLinkToFix(t *testing.T) {
	t.Parallel()
	r, brief := linkBrief(t)
	for _, link := range []string{"", "the forum thread", "javascript:alert(1)", "ftp://example.org/a", "https://user@example.org/a", "localhost", "localhost/a.html", "https:/example.org/a", "http:/example.org", "https//example.org"} {
		if err := r.FixLink(brief, "open", link); !errors.Is(err, ErrNotALink) {
			t.Errorf("FixLink(%q) answered %v", link, err)
		}
	}
	if err := r.FixLink(brief, "open", "https://forum.example.org/t/eip-7928/24081/37"); err != nil {
		t.Errorf("the same link answered %v", err)
	}
	if d := acts(t, r); len(d) != 0 {
		t.Errorf("the log holds %+v", d)
	}
	own, ownBrief := mergeBrief(t, nil, []store.Story{{ID: "own-1", Note: "https://example.org/a", State: store.StateBrief}}, nil)
	if err := own.FixLink(ownBrief, "own-1", "https://example.org/b"); err == nil {
		t.Error("a story of your own took a link")
	}
}
