package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ethertimes/internal/sources"
)

// MaxRelated is how many of one owner's repositories are given at most,
// the most recently pushed first.
const MaxRelated = 5

// Related gives the other repositories of the owner of address, as their
// own addresses, which read their releases, issues and pull requests:
// those pushed since since, neither a fork nor archived, at most
// MaxRelated, the most recently pushed first. The teams behind a client
// or a library mostly release the rest of their work there too.
func (r Reader) Related(ctx context.Context, key, address string, since time.Time) ([]string, error) {
	repo, err := ParseAddress(address)
	if err != nil {
		return nil, err
	}
	api := r.API
	if api == "" {
		api = API
	}
	header := http.Header{
		"Accept":               {"application/vnd.github+json"},
		"X-Github-Api-Version": {"2022-11-28"},
	}
	if key != "" {
		header.Set("Authorization", "Bearer "+key)
	}
	q := url.Values{"sort": {"pushed"}, "direction": {"desc"}, "per_page": {"30"}, "type": {"owner"}}
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: api + "/users/" + url.PathEscape(repo.Owner) + "/repos?" + q.Encode(), Header: header})
	if err != nil {
		return nil, err
	}
	return ParseRelated(ans.Body, repo, since)
}

// ErrNotRepos is an answer that is not the API's list of repositories.
var ErrNotRepos = errors.New("GitHub did not answer with a list of repositories")

// ParseRelated reads the API's list of the repositories of repo's owner
// and gives the others pushed since since, neither a fork nor archived,
// at most MaxRelated, as their own addresses.
func ParseRelated(doc []byte, repo Repo, since time.Time) ([]string, error) {
	var list []struct {
		Name     string    `json:"name"`
		Fork     bool      `json:"fork"`
		Archived bool      `json:"archived"`
		PushedAt time.Time `json:"pushed_at"`
		Owner    *struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	if err := json.Unmarshal(doc, &list); err != nil {
		return nil, ErrNotRepos
	}
	if len(list) > 100 {
		list = list[:100]
	}
	var out []string
	for _, r := range list {
		if len(out) == MaxRelated {
			break
		}
		if r.Fork || r.Archived || r.PushedAt.Before(since) || r.Owner == nil || !strings.EqualFold(r.Owner.Login, repo.Owner) {
			continue
		}
		if !name.MatchString(r.Name) || r.Name == "." || r.Name == ".." || strings.EqualFold(r.Name, repo.Name) {
			continue
		}
		out = append(out, "https://github.com/"+repo.Owner+"/"+r.Name)
	}
	return out, nil
}
