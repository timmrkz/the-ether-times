package discover

import (
	"cmp"
	"context"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Where a question is answered without a search: the kind of page that would
// state the answer and who would know it name the page. "Depending on the
// context of the question, there are better and worse places to ask for
// information", the user said on 25 December 2026, and a search of the whole
// web is the worst of them: it costs, and it gave 2 answers for 7 questions.
// A new kind of place is one more line here. See
// docs/decisions/2026-12-25-where-research-asks.md.
var places = map[string]func(f *Finder, ctx context.Context, who string) (string, error){
	stories.Dashboard: (*Finder).numbersOf,
	"release notes":   (*Finder).releasesOf,
	"repository":      (*Finder).repositoryOf,
}

// Placed is the page that would answer a question, and which it is, by its
// ID, 0 for none.
type Placed struct {
	Question int
	Kind     string
	Link     string
}

// Place gives the page that would answer the first question of s somebody can
// have written the answer to, where the app knows it without a search. It
// costs no money, so no limit of a search holds it, but for a story of the
// user's own, of which nothing leaves the Mac.
func (f *Finder) Place(ctx context.Context, m stories.Model, s Seeking) (Placed, error) {
	if m == nil || len(s.Open) == 0 || s.Story.Own() {
		return Placed{}, nil
	}
	q, gap, err := s.pick(ctx, m, f.Store.Now())
	if err != nil || q.ID == 0 {
		return Placed{}, err
	}
	find := places[gap.Kind]
	if find == nil || nameKey(gap.Who) == "" {
		return Placed{}, nil
	}
	link, err := find(f, ctx, gap.Who)
	if err != nil || link == "" || !s.Fresh(link) {
		return Placed{}, err
	}
	return Placed{Question: q.ID, Kind: gap.Kind, Link: link}, nil
}

// nameKey is a name as places compare it: makerKey, without the word a name
// is often said with and as often without, Gnosis Chain or Ondo Finance.
func nameKey(name string) string {
	k := makerKey(name)
	for _, w := range []string{" chain", " network", " protocol", " finance", " labs", " foundation"} {
		if short, ok := strings.CutSuffix(k, w); ok && short != "" {
			return short
		}
	}
	return k
}

// listed is one thing DefiLlama lists, a chain, a maker or a protocol: its
// name by nameKey, its page there and what it holds in dollars.
type listed struct {
	key, page string
	holds     float64
}

// slug is what DefiLlama names a protocol by in its addresses: an answer of
// its list can never lead the app anywhere but one of its pages.
var slug = regexp.MustCompile(`^[a-z0-9][a-z0-9.+()_-]{0,79}$`)

// pages is everything the list names, the chains first, then the makers, then
// the protocols, each the biggest first.
func (v fieldList) pages() []listed {
	out := make([]listed, 0, len(v.Chains)+len(v.Parents)+len(v.Protocols))
	for _, name := range v.Chains {
		if k := nameKey(name); k != "" {
			out = append(out, listed{key: k, page: "https://defillama.com/chain/" + url.PathEscape(name)})
		}
	}
	of := func(name string, holds float64) (listed, bool) {
		s := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "-")
		k := nameKey(name)
		return listed{key: k, page: "https://defillama.com/protocol/" + s, holds: holds}, k != "" && slug.MatchString(s) && !strings.Contains(s, "..")
	}
	held := map[string]float64{}
	var protocols, makers []listed
	for _, p := range v.Protocols {
		if p.Parent != nil {
			held[*p.Parent] += p.Holds
		}
		if l, ok := of(p.Name, p.Holds); ok {
			protocols = append(protocols, l)
		}
	}
	for _, p := range v.Parents {
		if l, ok := of(p.Name, held[p.ID]); ok {
			makers = append(makers, l)
		}
	}
	for _, ls := range [][]listed{makers, protocols} {
		slices.SortStableFunc(ls, func(a, b listed) int { return cmp.Compare(b.holds, a.holds) })
		out = append(out, ls...)
	}
	return out
}

// numbersOf is DefiLlama's page of who, which states what it holds, earns
// and trades, by its whole name, or else the biggest whose name has every word
// of who's: LlamaLend is Curve LlamaLend there.
func (f *Finder) numbersOf(ctx context.Context, who string) (string, error) {
	f.fieldMu.Lock()
	defer f.fieldMu.Unlock()
	if err := f.readField(ctx, f.Store.Now()); err != nil {
		return "", err
	}
	key, best := nameKey(who), listed{}
	for _, l := range f.listed {
		if l.key == key {
			return l.page, nil
		}
		if strings.Contains(" "+l.key+" ", " "+key+" ") && l.holds > best.holds {
			best = l
		}
	}
	return best.page, nil
}

// repositoryOf is the repository of who the app reads, one it stopped
// reading too: a source the user removed is still its maker's.
func (f *Finder) repositoryOf(_ context.Context, who string) (string, error) {
	key, best := strings.ReplaceAll(nameKey(who), " ", ""), ""
	f.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			u, err := url.Parse(s.Address)
			if err != nil || sources.Site(u.Host) != "github.com" {
				continue
			}
			parts := strings.Split(strings.Trim(u.Path, "/"), "/")
			if len(parts) < 2 {
				continue
			}
			same := func(name string) bool { return strings.ReplaceAll(makerKey(name), " ", "") == key }
			repo := "https://github.com/" + parts[0] + "/" + parts[1]
			if same(parts[1]) {
				best = repo
				return
			}
			if best == "" && same(parts[0]) {
				best = repo
			}
		}
	})
	return best, nil
}

// releasesOf is the notes of the latest release of who, on GitHub.
func (f *Finder) releasesOf(ctx context.Context, who string) (string, error) {
	repo, err := f.repositoryOf(ctx, who)
	if repo == "" || err != nil {
		return "", err
	}
	return repo + "/releases/latest", nil
}
