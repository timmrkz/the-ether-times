// Package github reads what a link to GitHub leads to, or one to an EIP or
// an ERC, through GitHub's REST API with a read-only token, see follow.go:
// the page of a repository, a pull request, a release or a file that an
// item, a note or research names. It reads no repository for its news.
// The collections did until 27 December 2026. In 17 briefs 1,474 of 6,749
// items were from GitHub and one of 136 stories, and the user chose on
// that day to have Collect stop reading it.
package github

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"

	"ethertimes/internal/sources"
)

// API is GitHub's REST API.
const API = "https://api.github.com"

// Reader follows links through its client, at API, or the server a test
// gives.
type Reader struct {
	Client *http.Client
	API    string
}

var name = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

// ErrNoSource is a link on github.com given as a source.
var ErrNoSource = errors.New("the app reads no source on GitHub. Research opens its pages where a story links to one")

// Recognise refuses a link on github.com typed to add a source, so none
// of its pages is taken for a feed or a list of articles either. Any
// other text gives "".
func Recognise(text string) (string, error) {
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || sources.Site(u.Host) != "github.com" {
		return "", nil
	}
	return "", ErrNoSource
}
