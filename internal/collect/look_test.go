package collect

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// reads is a follower of the links that start with prefix, which says
// who read a link and with which key.
type reads struct {
	who, prefix string
}

func (r reads) Follows(link string) bool { return strings.HasPrefix(link, r.prefix) }

func (r reads) Follow(_ context.Context, link, key string) (store.Linked, error) {
	return store.Linked{Title: r.who, Text: "key " + key}, nil
}

// A link Tim gives is read by the kind that knows it, a post on X by
// the reader for links he gives, a repository by GitHub's follower with
// GitHub's key, and any other page by the reader of any page, with no
// key. What a link names no page of goes unread.
func TestALinkTimGivesIsReadByTheKindThatKnowsIt(t *testing.T) {
	t.Parallel()
	l := Looker{
		Kinds: Kinds{
			store.KindGitHub: {Key: keys.GitHub, Follow: reads{"github", "https://github.com/"}},
			store.KindX:      {Key: keys.X, Given: reads{"x", "https://x.com/"}},
		},
		Keys: keyring{keys.GitHub: "gh-key", keys.X: "x-key"},
		Page: reads{"page", "https://"},
	}
	for link, want := range map[string]string{
		"https://github.com/a/b":      "github key gh-key",
		"https://x.com/a/status/1":    "x key ",
		"https://example.org/article": "page key ",
	} {
		got, err := l.Look(context.Background(), link)
		if err != nil || got.Title+" "+got.Text != want || got.URL != link || !got.Followed {
			t.Errorf("%s: %+v, %v, want %s", link, got, err, want)
		}
	}
	if _, err := l.Look(context.Background(), "ftp://example.org/"); !errors.Is(err, sources.ErrNotFollowed) {
		t.Errorf("a link to no page gives %v", err)
	}
	l.Keys = keyring{}
	if got, err := l.Look(context.Background(), "https://github.com/a/b"); err != nil || got.Text != "key " {
		t.Errorf("without GitHub's key: %+v, %v", got, err)
	}
}

// The collection never reads a post on X an item links to: the reader
// for links Tim gives is not a follower of the collection, see the
// decision record 2026-12-11-what-a-link-leads-to.md.
func TestTheCollectionDoesNotReadPostsOnX(t *testing.T) {
	t.Parallel()
	kind := Readers(http.DefaultClient)[store.KindX]
	if kind.Follow != nil || kind.Given == nil || !kind.Given.Follows("https://x.com/a/status/1") {
		t.Errorf("X follows %v and reads links Tim gives with %v", kind.Follow, kind.Given)
	}
}
