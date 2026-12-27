package collect

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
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
			store.KindX:      {Key: keys.X, Follow: reads{"x", "https://x.com/"}, FollowsFree: true},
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

// The collection reads a post on X an item links to, free and with no key.
// A link that names no account is left: X is not known to take one.
func TestTheCollectionReadsPostsOnXWithNoKey(t *testing.T) {
	t.Parallel()
	kind := Readers(http.DefaultClient)[store.KindX]
	if kind.Follow == nil || !kind.FollowsFree || kind.followKey() != "" || !kind.Follow.Follows("https://x.com/a/status/1") || kind.Follow.Follows("https://x.com/i/status/1") {
		t.Errorf("X follows %v, free %v", kind.Follow, kind.FollowsFree)
	}
}

// Why a link could not be read is said in plain words in the story's
// pane: what the site answered, or that it could not be reached, never
// Go's words for a connection, which repeat the link.
func TestWhyALinkWasNotReadIsSaidPlainly(t *testing.T) {
	t.Parallel()
	link := "https://example.org/gone"
	for err, want := range map[error]string{
		fmt.Errorf("example.org: %w, 404 Not Found", sources.ErrMissing):                                     "the site has no such page",
		fmt.Errorf("example.org: %w, 429 Too Many Requests", sources.ErrLimited):                             "the site takes no more requests for now",
		fmt.Errorf("example.org: %w, 403 Forbidden", sources.ErrStatus):                                      "the site answered 403 Forbidden",
		&url.Error{Op: "Get", URL: link, Err: errors.New("dial tcp: lookup example.org: no such host")}:      "the site could not be reached",
		&url.Error{Op: "Get", URL: link, Err: &net.OpError{Op: "dial", Err: sources.ErrNotPublic}}:           sources.ErrNotPublic.Error(),
		&url.Error{Op: "Get", URL: link, Err: errors.New("it sends the app on to http, which is not https")}: "it sends the app on to http, which is not https",
		fmt.Errorf("reading: %w", context.DeadlineExceeded):                                                  "the site did not answer in time",
		errors.New("X gave no text of the post"):                                                             "X gave no text of the post",
	} {
		l := Looker{Page: failing{err}}
		if _, got := l.Look(context.Background(), link); got == nil || got.Error() != want || strings.Contains(got.Error(), link) {
			t.Errorf("%v is said as %v, want %q", err, got, want)
		} else if errors.Is(got, sources.ErrMissing) != errors.Is(err, sources.ErrMissing) {
			t.Errorf("%v says a page that is gone: %v, which research tells from a site that lets nobody in", err, errors.Is(got, sources.ErrMissing))
		}
	}
	// Research still hears that a site refused, see store.Read.Refused.
	l := Looker{Page: failing{fmt.Errorf("example.org: %w, %w, 403 Forbidden", sources.ErrStatus, sources.ErrRefused)}}
	if _, got := l.Look(context.Background(), link); !errors.Is(got, sources.ErrRefused) || got.Error() != "the site answered 403 Forbidden" {
		t.Errorf("a refusal is said as %v, with its cause %v", got, errors.Is(got, sources.ErrRefused))
	}
}

// failing is a reader of any page that fails with its error.
type failing struct{ err error }

func (failing) Follows(string) bool { return true }

func (f failing) Follow(context.Context, string, string) (store.Linked, error) {
	return store.Linked{}, f.err
}
