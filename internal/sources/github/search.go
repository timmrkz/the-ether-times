package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"ethertimes/internal/sources"
)

// In is what Search looks through.
type In string

// Documents are the Markdown files of every public repository, the
// specifications and READMEs among them, Pulls the pull requests and
// Repositories the names, the descriptions and the topics.
const (
	Documents    In = "documents"
	Pulls        In = "pulls"
	Repositories In = "repositories"
)

// Found is one page Search found: its link, which Follow reads, its title and
// the words around what was searched for, as far as GitHub gives them.
type Found struct {
	Link, Title, Text string
}

// maxWords is how many letters of a search are sent, the most GitHub takes.
const maxWords = 256

// Search asks GitHub's own search for what holds every one of words, the best
// first, at most n. A signed-in user may search Documents about nine times a
// minute and the rest thirty times, and sources.ErrLimited says it was more.
func (r Reader) Search(ctx context.Context, in In, words, key string, n int) ([]Found, error) {
	api := r.API
	if api == "" {
		api = API
	}
	path, only := "/search/repositories", ""
	switch in {
	case Documents:
		path, only = "/search/code", " extension:md"
	case Pulls:
		path, only = "/search/issues", " is:pr"
	}
	q := url.Values{"q": {plainWords(words, maxWords-len(only)) + only}, "per_page": {strconv.Itoa(n)}}
	h := http.Header{"Accept": {"application/vnd.github.text-match+json"}, "X-Github-Api-Version": {"2022-11-28"}}
	if key != "" {
		h.Set("Authorization", "Bearer "+key)
	}
	ans, err := sources.Fetch(ctx, r.Client, sources.Call{Address: api + path + "?" + q.Encode(), Header: h})
	if err != nil {
		return nil, err
	}
	found, err := ParseSearch(ans.Body)
	return found[:min(len(found), n)], err
}

// plainWords is words with nothing GitHub reads as more than a word, a
// qualifier like repo: or a quote, since a model wrote them, held to n bytes.
func plainWords(words string, n int) string {
	var out []string
	size := 0
	for _, w := range strings.FieldsFunc(words, func(r rune) bool { return !strings.ContainsRune("-_.", r) && !isWord(r) }) {
		w = strings.Trim(w, "-_.")
		if size += len(w) + 1; w == "" || size > n {
			continue
		}
		if up := strings.ToUpper(w); up == "AND" || up == "OR" || up == "NOT" {
			continue
		}
		out = append(out, w)
	}
	return strings.Join(out, " ")
}

func isWord(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r > 127
}

// ParseSearch reads GitHub's answer to a search, of files, of pull requests or
// of repositories. One whose link Follow would not read is left out.
func ParseSearch(doc []byte) ([]Found, error) {
	var f struct {
		Items []struct {
			Link        string `json:"html_url"`
			FullName    string `json:"full_name"`
			Description string `json:"description"`
			Title       string `json:"title"`
			Number      int64  `json:"number"`
			Path        string `json:"path"`
			Repository  struct {
				FullName string `json:"full_name"`
			} `json:"repository"`
			Matches []struct {
				Fragment string `json:"fragment"`
			} `json:"text_matches"`
		} `json:"items"`
	}
	if err := json.Unmarshal(doc, &f); err != nil {
		return nil, ErrNotFollowable
	}
	var out []Found
	for _, it := range f.Items {
		t, ok := parseTarget(it.Link)
		if !ok || it.Path != "" && t.what != followFile {
			continue
		}
		title, text := it.FullName, it.Description
		switch {
		case it.Path != "":
			title = it.Repository.FullName + ": " + it.Path
		case it.Title != "":
			title = t.owner + "/" + t.name + " #" + strconv.FormatInt(it.Number, 10) + ": " + it.Title
		}
		for _, m := range it.Matches {
			text += "\n" + m.Fragment
		}
		out = append(out, Found{Link: it.Link, Title: sources.Plain(title, sources.MaxTitle), Text: sources.Plain(text, sources.MaxLinked)})
	}
	return out, nil
}

// LatestRelease is the page of the latest release of the repository link is
// in, which GitHub's search never gives, and "" for a link to none.
func LatestRelease(link string) string {
	t, ok := parseTarget(link)
	if !ok || t.eip {
		return ""
	}
	return "https://github.com/" + t.owner + "/" + t.name + "/releases/latest"
}
