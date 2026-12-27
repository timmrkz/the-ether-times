package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// What a link on GitHub leads to, as Follow reads it.
const (
	followRepo    = "repo"
	followIssue   = "issue"
	followRelease = "release"
	followCommit  = "commit"
	followFile    = "file"
)

// target is what a link leads to, read from the link against patterns,
// so the API is asked for it and the link itself is never fetched.
type target struct {
	owner, name string
	what        string
	// ref is the issue's or pull request's number, the release's tag, empty
	// for the latest,
	// the commit's hash, or the file's path.
	ref string
	// at is the branch or commit a file is read at.
	at string
	// eip says the file is an EIP or an ERC, which starts with its
	// title and description.
	eip bool
}

var (
	eipPage   = regexp.MustCompile(`^/(EIPS|ERCS)/(eip|erc)-([0-9]{1,5})(?:\.md)?/?$`)
	number    = regexp.MustCompile(`^[0-9]{1,9}$`)
	commitSHA = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	tag       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,99}$`)
)

// notOwners are the first parts of a path on github.com that name a page
// of GitHub's own, never an owner.
var notOwners = []string{"orgs", "sponsors", "settings", "marketplace", "features", "topics", "collections",
	"apps", "enterprise", "login", "notifications", "search", "explore", "pulls", "issues", "about", "pricing", "users"}

// parseTarget reads a link as what Follow reads: on github.com a
// repository and what is under it, and an EIP or an ERC on
// eips.ethereum.org or ercs.ethereum.org, which live in ethereum/EIPs and
// ethereum/ERCs.
func parseTarget(link string) (target, bool) {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return target{}, false
	}
	switch sources.Site(u.Host) {
	case "eips.ethereum.org", "ercs.ethereum.org":
		m := eipPage.FindStringSubmatch(u.Path)
		if m == nil {
			return target{}, false
		}
		repo := map[string]string{"EIPS": "EIPs", "ERCS": "ERCs"}[m[1]]
		return target{owner: "ethereum", name: repo, what: followFile, ref: m[1] + "/" + m[2] + "-" + m[3] + ".md", eip: true}, true
	case "github.com":
	default:
		return target{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || !part(parts[0]) || !part(parts[1]) || slices.Contains(notOwners, strings.ToLower(parts[0])) {
		return target{}, false
	}
	t := target{owner: parts[0], name: strings.TrimSuffix(parts[1], ".git"), what: followRepo}
	if !part(t.name) {
		return target{}, false
	}
	rest := parts[2:]
	at := func(i int) string {
		if i < len(rest) {
			return rest[i]
		}
		return ""
	}
	switch at(0) {
	case "pull", "issues":
		if number.MatchString(at(1)) {
			t.what, t.ref = followIssue, at(1)
		}
	case "releases":
		switch {
		case at(1) == "tag" && tag.MatchString(at(2)):
			t.what, t.ref = followRelease, at(2)
		case at(1) == "" || at(1) == "latest":
			t.what = followRelease
		}
	case "commit":
		if commitSHA.MatchString(at(1)) {
			t.what, t.ref = followCommit, at(1)
		}
	case "blob":
		path := rest[min(2, len(rest)):]
		if part(at(1)) && len(path) > 0 && strings.HasSuffix(strings.ToLower(path[len(path)-1]), ".md") &&
			!slices.ContainsFunc(path, func(p string) bool { return !part(p) }) {
			t.what, t.ref, t.at = followFile, strings.Join(path, "/"), at(1)
		}
	}
	return t, true
}

// Repository is the owner and the name of the repository link is of or
// leads into, an EIP's too, and false for any other link.
func Repository(link string) (owner, name string, ok bool) {
	t, ok := parseTarget(link)
	return t.owner, t.name, ok
}

// part says whether p may be one part of a path in a repository: a name
// GitHub allows, and never one that leads up or stays in place.
func part(p string) bool {
	return name.MatchString(p) && strings.Trim(p, ".") != ""
}

// Follows says whether Follow reads what link leads to.
func (r Reader) Follows(link string) bool {
	_, ok := parseTarget(link)
	return ok
}

// repo is the API's address of t's repository.
func (t target) repo(api string) string {
	return api + "/repos/" + url.PathEscape(t.owner) + "/" + url.PathEscape(t.name)
}

// page is the API's address of what t leads to: the repository itself,
// or the issue, release, commit or file under it.
func (t target) page(api string) string {
	repo := t.repo(api)
	switch t.what {
	case followIssue:
		return repo + "/issues/" + t.ref
	case followRelease:
		if t.ref == "" {
			return repo + "/releases/latest"
		}
		return repo + "/releases/tags/" + url.PathEscape(t.ref)
	case followCommit:
		return repo + "/commits/" + t.ref
	case followFile:
		address := repo + "/contents/" + escapePath(t.ref)
		if t.at != "" {
			address += "?" + url.Values{"ref": {t.at}}.Encode()
		}
		return address
	}
	return repo
}

// erc is where an ERC that a link names as an EIP lives since the ERCs
// moved to a repository of their own, ok false for anything else.
func (t target) erc() (target, bool) {
	n, ok := strings.CutPrefix(t.ref, "EIPS/eip-")
	if !t.eip || t.name != "EIPs" || !ok {
		return target{}, false
	}
	t.name, t.ref = "ERCs", "ERCS/erc-"+n
	return t, true
}

// Follow reads what link leads to through GitHub's API: a repository's
// description and README, a pull request's or an issue's title and
// text, a release's name and notes, a commit's message, or a Markdown
// file, an EIP or an ERC among them. The API's limit spent for the hour
// is sources.ErrLimited.
func (r Reader) Follow(ctx context.Context, link, key string) (store.Linked, error) {
	t, ok := parseTarget(link)
	if !ok {
		return store.Linked{}, sources.ErrNotFollowed
	}
	api := r.API
	if api == "" {
		api = API
	}
	get := func(address string, raw bool) ([]byte, error) {
		h := http.Header{"Accept": {"application/vnd.github+json"}, "X-Github-Api-Version": {"2022-11-28"}}
		if raw {
			h.Set("Accept", "application/vnd.github.raw+json")
		}
		if key != "" {
			h.Set("Authorization", "Bearer "+key)
		}
		ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: address, Header: h})
		return ans.Body, err
	}
	out := store.Linked{URL: link}
	switch t.what {
	case followFile:
		doc, err := get(t.page(api), true)
		if erc, ok := t.erc(); ok && errors.Is(err, sources.ErrMissing) {
			doc, err = get(erc.page(api), true)
		}
		if err != nil {
			return store.Linked{}, err
		}
		if t.eip {
			out.Title, out.Whole = ParseEIP(doc)
		} else {
			out.Title = sources.Plain(t.owner+"/"+t.name+": "+t.ref, sources.MaxTitle)
			out.Whole = sources.PlainMarkdown(string(doc), sources.MaxWhole)
		}
	case followRepo:
		doc, err := get(t.page(api), false)
		if err != nil {
			return store.Linked{}, err
		}
		if out.Title, _, err = ParseFollowed(followRepo, doc); err != nil {
			return store.Linked{}, err
		}
		// A repository without a README is still its description.
		readme, err := get(t.repo(api)+"/readme", true)
		switch {
		case err == nil:
			out.Whole = sources.PlainMarkdown(string(readme), sources.MaxWhole)
		case !errors.Is(err, sources.ErrMissing):
			return store.Linked{}, err
		}
	default:
		doc, err := get(t.page(api), false)
		if err != nil {
			return store.Linked{}, err
		}
		if out.Title, out.Whole, err = ParseFollowed(t.what, doc); err != nil {
			return store.Linked{}, err
		}
		if t.what == followRelease && t.ref == "" {
			out.URL = taggedRelease(t, doc)
		}
		out.Title = sources.Plain(t.owner+"/"+t.name+" "+out.Title, sources.MaxTitle)
	}
	out.Text = sources.Plain(out.Whole, sources.MaxLinked)
	if out.Title == "" && out.Text == "" {
		return store.Linked{}, ErrNotFollowable
	}
	return out, nil
}

// taggedRelease is the address of the release doc is, the latest of t, which
// leads to it when the next one is out too.
func taggedRelease(t target, doc []byte) string {
	page := "https://github.com/" + t.owner + "/" + t.name + "/releases/"
	var f struct {
		TagName string `json:"tag_name"`
	}
	if json.Unmarshal(doc, &f) != nil || !tag.MatchString(f.TagName) {
		return page + "latest"
	}
	return page + "tag/" + f.TagName
}

// escapePath escapes each part of a path in a repository, keeping the
// slashes between them.
func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

// ErrNotFollowable is an answer of GitHub's that is not what was asked.
var ErrNotFollowable = errors.New("GitHub did not answer as its API does")

// ParseFollowed reads GitHub's answer about what a link leads to, of the
// kind what, repo, issue, release or commit, and gives its title and its
// text made plain. A repository's text is its README, read apart.
func ParseFollowed(what string, doc []byte) (title, text string, err error) {
	var f struct {
		FullName    string  `json:"full_name"`
		Description string  `json:"description"`
		Number      int64   `json:"number"`
		Title       string  `json:"title"`
		Name        string  `json:"name"`
		TagName     string  `json:"tag_name"`
		Body        *string `json:"body"`
		Commit      *struct {
			Message string `json:"message"`
		} `json:"commit"`
	}
	if err := json.Unmarshal(doc, &f); err != nil {
		return "", "", ErrNotFollowable
	}
	body := ""
	if f.Body != nil {
		body = *f.Body
	}
	switch what {
	case followRepo:
		if owner, repo, _ := strings.Cut(f.FullName, "/"); !part(owner) || !part(repo) {
			return "", "", ErrNotFollowable
		}
		title = f.FullName
		if d := strings.TrimSpace(f.Description); d != "" {
			title += ": " + d
		}
	case followIssue:
		if f.Title == "" || f.Number <= 0 {
			return "", "", ErrNotFollowable
		}
		title, text = "#"+strconv.FormatInt(f.Number, 10)+": "+f.Title, body
	case followRelease:
		if f.TagName == "" {
			return "", "", ErrNotFollowable
		}
		title, text = "release "+f.TagName, body
		if n := strings.TrimSpace(f.Name); n != "" && n != f.TagName {
			title += ": " + n
		}
	case followCommit:
		if f.Commit == nil || strings.TrimSpace(f.Commit.Message) == "" {
			return "", "", ErrNotFollowable
		}
		first, rest, _ := strings.Cut(strings.TrimSpace(f.Commit.Message), "\n")
		title, text = "commit: "+first, rest
	default:
		return "", "", ErrNotFollowable
	}
	return sources.Plain(title, sources.MaxTitle), sources.PlainMarkdown(text, sources.MaxWhole), nil
}

// ParseEIP reads an EIP or an ERC as its file in ethereum/EIPs or
// ethereum/ERCs has it: its number and title from the header between
// its two lines of dashes, and as its text the description there and
// the words after it.
func ParseEIP(doc []byte) (title, text string) {
	s := strings.TrimPrefix(string(doc), "\uFEFF")
	head := map[string]string{}
	if rest, ok := strings.CutPrefix(s, "---\n"); ok {
		if h, body, ok := strings.Cut(rest, "\n---"); ok {
			for line := range strings.Lines(h) {
				if k, v, ok := strings.Cut(line, ":"); ok {
					head[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
				}
			}
			s = body
		}
	}
	title = head["title"]
	if n := head["eip"]; number.MatchString(n) {
		prefix := "EIP-"
		if strings.EqualFold(head["category"], "ERC") {
			prefix = "ERC-"
		}
		title = prefix + n + ": " + title
	}
	text = sources.PlainMarkdown(head["description"]+"\n\n"+s, sources.MaxWhole)
	return sources.Plain(title, sources.MaxTitle), text
}
