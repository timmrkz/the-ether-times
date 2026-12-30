package discover

import (
	"cmp"
	"slices"
	"strings"

	"ethertimes/internal/collect"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// kinds is the table of kinds, with what this package asks of it.
type kinds struct{ collect.Kinds }

// candidate is the source a link points into, its kind and address, by
// the first kind whose Recognise knows it. mine says a kind knows the
// link's site, even when it names no source of it, like any page on
// GitHub, so the site is not asked whether it is a feed.
func (k kinds) candidate(link string) (kind store.SourceKind, address string, mine bool) {
	for _, name := range k.sorted() {
		kd := k.Kinds[name]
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

// poster reads a link as a post of a kind whose posts can be where a
// story started, see collect.Kind.Post: its key, the kind and the post's
// ID, "" for a link that is none, the link written one way, and whether
// it names the source. The kinds with posts are looked up once, for a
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

// known is every source the app has, by kind and address.
func (k kinds) known(have []store.Source) map[string]bool {
	out := make(map[string]bool, len(have))
	for _, s := range have {
		out[keyOf(s.Kind, s.Address)] = true
	}
	return out
}

// followed is the sites the app reads a source of a kind that probes,
// a feed or a forum, by siteOf: a story that started there started at a
// source the app has.
func (k kinds) followed(have []store.Source) map[string]bool {
	out := map[string]bool{}
	for _, s := range have {
		if site := sources.SiteOf(s.Address); site != "" && k.Kinds[s.Kind].Probe != nil {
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
