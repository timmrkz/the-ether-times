package discover

import (
	"cmp"
	"net/url"
	"slices"
	"strings"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// kinds is the table of kinds, with what this package asks of it.
type kinds struct{ collect.Kinds }

// candidate is the source a link points into, its kind and address, by
// the first kind whose Candidate or Recognise knows it. mine says a kind
// knows the link's site, even when it names no source of it, like a
// page of GitHub's own, so the site is not asked whether it is a feed.
func (k kinds) candidate(link string) (kind store.SourceKind, address string, mine bool) {
	for _, name := range k.sorted() {
		kd := k.Kinds[name]
		if kd.Candidate != nil {
			if a := kd.Candidate(link); a != "" {
				return name, a, true
			}
		}
		if kd.Recognise == nil {
			continue
		}
		a, err := kd.Recognise(link)
		if err != nil {
			return "", "", true
		}
		if a != "" {
			return name, a, true
		}
	}
	return "", "", false
}

// post reads link as a post of a kind whose posts can be where a story
// started, see collect.Kind.Post: its key, the kind and the post's ID,
// "" for a link that is none, the link written one way, and whether it
// names the source.
func (k kinds) post(link string) (key, page string, named bool) { return k.poster()(link) }

// poster is post with the kinds that have posts looked up once, for a
// caller that reads many links.
func (k kinds) poster() func(link string) (key, page string, named bool) {
	type posting struct {
		kind store.SourceKind
		post func(string) (string, string, bool)
	}
	var all []posting
	for _, name := range k.sorted() {
		if p := k.Kinds[name].Post; p != nil {
			all = append(all, posting{name, p})
		}
	}
	return func(link string) (string, string, bool) {
		for _, p := range all {
			if id, page, named := p.post(link); id != "" {
				return string(p.kind) + " " + id, page, named
			}
		}
		return "", "", false
	}
}

// sorted is the kinds in one order, so a link two kinds could know is
// always given to the same one.
func (k kinds) sorted() []store.SourceKind {
	out := make([]store.SourceKind, 0, len(k.Kinds))
	for name := range k.Kinds {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

// probing is the kinds that ask a site what it is, the one a site needs
// to be pointed at least for first: a forum on one link, a feed on two.
func (k kinds) probing() []store.SourceKind {
	var out []store.SourceKind
	for _, name := range k.sorted() {
		if kd := k.Kinds[name]; kd.Probe != nil && kd.Suggest > 0 {
			out = append(out, name)
		}
	}
	slices.SortStableFunc(out, func(a, b store.SourceKind) int { return cmp.Compare(k.Kinds[a].Suggest, k.Kinds[b].Suggest) })
	return out
}

// known is every source the app has, by kind and address, and by what
// its kind's Candidate makes of its address, so a repository read for
// its merged pull requests is not suggested again for its releases.
func (k kinds) known(have []store.Source) map[string]bool {
	out := make(map[string]bool, len(have))
	for _, s := range have {
		out[keyOf(s.Kind, s.Address)] = true
		if c := k.Kinds[s.Kind].Candidate; c != nil {
			if a := c(s.Address); a != "" {
				out[keyOf(s.Kind, a)] = true
			}
		}
	}
	return out
}

// followed is the sites the app reads a source of a kind that probes,
// a feed or a forum, by siteOf: a story that started there started at a
// source the app has.
func (k kinds) followed(have []store.Source) map[string]bool {
	out := map[string]bool{}
	for _, s := range have {
		if site := siteOf(s.Address); site != "" && k.Kinds[s.Kind].Probe != nil {
			out[site] = true
		}
	}
	return out
}

func keyOf(kind store.SourceKind, address string) string {
	return string(kind) + "\x00" + strings.ToLower(address)
}

// lookedKey is how Data.Looked names a site asked by a kind.
func lookedKey(kind store.SourceKind, site string) string {
	return string(kind) + " " + site
}

// siteOf is the one name of the site of a link on the web, "" for an
// address that is none: its host, and on a host where many authors each
// have a site of their own under a path, see shared, the author's path
// too, so one author's feed is not taken for all of them.
func siteOf(address string) string {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	host := sources.Site(u.Host)
	if !shared[host] {
		return host
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	// Medium names a feed /feed/@author, and the author's posts
	// /@author/a-post.
	if len(parts) > 1 && parts[0] == "feed" {
		parts = parts[1:]
	}
	if parts[0] == "" {
		return host
	}
	return host + "/" + strings.ToLower(parts[0])
}

// shared are the hosts where each author's site is a path of its own,
// mirror.xyz/author or medium.com/@author, rather than a host of its own.
var shared = map[string]bool{
	"mirror.xyz":    true,
	"paragraph.com": true,
	"paragraph.xyz": true,
	"medium.com":    true,
	"hackmd.io":     true,
	"substack.com":  true,
	"dev.to":        true,
	"hashnode.com":  true,
}
