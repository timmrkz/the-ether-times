package discover

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/github"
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

// Placed is the page that would answer Questions, by their IDs, none for no
// page.
type Placed struct {
	Questions []int
	Kind      string
	Link      string
}

// Place gives the page that would answer the first question of s that has a
// place the app knows without a search, and every other question the same
// page would answer. It costs no money, so no limit of a search holds it, but
// for a story of the user's own, of which nothing leaves the Mac.
func (f *Finder) Place(ctx context.Context, m stories.Model, s Seeking) (Placed, error) {
	if m == nil || len(s.Open) == 0 || s.Story.Own() {
		return Placed{}, nil
	}
	picked, err := s.pick(ctx, m, f.Store.Now())
	if err != nil {
		return Placed{}, err
	}
	var out Placed
	var failed error
	links := map[stories.Where]string{}
	for _, q := range s.Open {
		w := picked.where(q.ID)
		find := places[w.Kind]
		if w.Who = makerKey(w.Who); find == nil || w.Who == "" {
			continue
		}
		link, ok := links[w]
		if !ok {
			// A place that cannot be asked now hides none of the others.
			if link, err = find(f, ctx, w.Who); err != nil {
				failed = errors.Join(failed, err)
			}
			links[w] = link
		}
		if link == "" || !s.Fresh(link) || out.Link != "" && out.Link != link {
			continue
		}
		out.Kind, out.Link = w.Kind, link
		out.Questions = append(out.Questions, q.ID)
	}
	if out.Link != "" {
		return out, nil
	}
	return Placed{}, failed
}

// nameKey is a name as places compare it: makerKey, without the word a name
// is often said with and as often without, Gnosis Chain or Ondo Finance. A
// foundation or a company is another holder than what it is named for: what
// Ethereum holds is not what the Ethereum Foundation does.
func nameKey(name string) string {
	k := makerKey(name)
	for _, w := range []string{" chain", " network", " protocol", " finance"} {
		if short, ok := strings.CutSuffix(k, w); ok && short != "" {
			return short
		}
	}
	return k
}

// listed is one thing DefiLlama lists, a chain, a maker or a protocol: its
// whole name by makerKey, its short one by nameKey, that one without its
// maker's before it, LlamaLend of Curve LlamaLend, its page there and what
// it holds in dollars, which the list does not say of a chain.
type listed struct {
	whole, short, own, page string
	holds                   float64
	chain                   bool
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
			out = append(out, listed{whole: makerKey(name), short: k, page: "https://defillama.com/chain/" + url.PathEscape(name), chain: true})
		}
	}
	add := func(name, maker string, holds float64) {
		s := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "-")
		l := listed{whole: makerKey(name), short: nameKey(name), page: "https://defillama.com/protocol/" + s, holds: holds}
		if l.short == "" || !slug.MatchString(s) || strings.Contains(s, "..") {
			return
		}
		if own, ok := strings.CutPrefix(l.short, maker+" "); ok && maker != "" {
			l.own = own
		}
		out = append(out, l)
	}
	maker, held := map[string]string{}, map[string]float64{}
	for _, p := range v.Parents {
		maker[p.ID] = nameKey(p.Name)
	}
	for _, p := range v.Protocols {
		if p.Parent != nil {
			held[*p.Parent] += p.Holds
		}
	}
	for _, p := range v.Parents {
		add(p.Name, "", held[p.ID])
	}
	for _, p := range v.Protocols {
		under := ""
		if p.Parent != nil {
			under = maker[*p.Parent]
		}
		add(p.Name, under, p.Holds)
	}
	return out
}

// overChain is the least a protocol holds, in dollars, to be meant by a name
// it shares with a chain: Spark holds 5.8 billion, and few know the chain. Of
// 613 chains 116 shared theirs on 25 December 2026, none of the big ones.
const overChain = 10_000_000

// numbersOf is DefiLlama's page of who, which states what it holds, earns
// and trades. Only its whole name counts, or its name but for the words
// nameKey leaves out: the page of another holder, Exponent Strategy Vaults
// for Strategy, answers every question about a number, and wrongly. There is
// none either where a bigger one goes by the same name under its maker's:
// LlamaLend is mostly said of Curve's, and is the name of another.
func (f *Finder) numbersOf(ctx context.Context, who string) (string, error) {
	f.fieldMu.Lock()
	defer f.fieldMu.Unlock()
	if err := f.readField(ctx, f.Store.Now()); err != nil {
		return "", err
	}
	key := nameKey(who)
	var chain, whole, short, own listed
	bigger := func(had *listed, l listed) {
		if had.page == "" || l.holds > had.holds {
			*had = l
		}
	}
	for _, l := range f.listed {
		switch {
		case l.chain && l.short == key:
			bigger(&chain, l)
		case l.whole == who:
			bigger(&whole, l)
		case l.short == key:
			bigger(&short, l)
		case l.own == key:
			bigger(&own, l)
		}
	}
	best := whole
	if best.page == "" {
		best = short
	}
	switch {
	case chain.page != "" && (best.holds < overChain || strings.HasSuffix(who, " chain")):
		return chain.page, nil
	case own.holds > best.holds:
		return "", nil
	}
	return best.page, nil
}

// repositories are makers whose repository goes by another name.
var repositories = map[string]string{"geth": "goethereum"}

// ofEthereum are the repositories research asks in a folder that never read
// one as a source.
var ofEthereum = []string{"https://github.com/ethereum/go-ethereum", "https://github.com/ethereum/consensus-specs"}

// repositoryOf is the repository of who, by those the app knows: the ones it
// read as sources until 27 December 2026, which it keeps as removed,
// ofEthereum, and those the stories the user kept in the last month lead to,
// so research gets to know a new maker's from the news. It is the one named
// as who, the first of these, or the only one of an owner named so.
func (f *Finder) repositoryOf(_ context.Context, who string) (string, error) {
	key := strings.ReplaceAll(nameKey(who), " ", "")
	key = cmp.Or(repositories[key], key)
	same := func(name string) bool { return strings.ReplaceAll(makerKey(name), " ", "") == key }
	var known []string
	f.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			known = append(known, s.Address)
		}
	})
	now := f.Store.Now()
	briefs, err := f.briefs(now)
	if err != nil {
		return "", err
	}
	known = append(known, ofEthereum...)
	for _, k := range kept(briefs, now) {
		known = append(known, k.leadsTo()...)
	}
	var owned []string
	for _, link := range known {
		owner, name, ok := github.Repository(link)
		if !ok {
			continue
		}
		repo := "https://github.com/" + owner + "/" + name
		if same(name) {
			return repo, nil
		}
		if same(owner) && !slices.ContainsFunc(owned, func(o string) bool { return strings.EqualFold(o, repo) }) {
			owned = append(owned, repo)
		}
	}
	if len(owned) == 1 {
		return owned[0], nil
	}
	return "", nil
}

// leadsTo is every link of the story: those of its own items, of the user's
// note on it, and the pages research found its facts on.
func (k keptStory) leadsTo() []string {
	var out []string
	for _, id := range k.story.Told() {
		out = append(append(out, k.items[id].URL), k.items[id].Links...)
	}
	out = append(out, stories.NoteLinks(k.story.Note)...)
	if found := k.story.Found(); found != nil {
		for _, fact := range found.OwnNews().Facts {
			out = append(out, fact.Page)
		}
	}
	return out
}

// releasesOf is the notes of the latest release of who, on GitHub, by the
// address that keeps leading to them when the next one is out. A repository
// with no release has none.
func (f *Finder) releasesOf(ctx context.Context, who string) (string, error) {
	repo, err := f.repositoryOf(ctx, who)
	kind := f.Kinds[store.KindGitHub]
	if repo == "" || err != nil || kind.Follow == nil {
		return "", err
	}
	key := ""
	if f.Keys != nil {
		// GitHub answers with no key too.
		if k, err := f.Keys.Get(kind.Key); err == nil {
			key = k
		}
	}
	latest, err := kind.Follow.Follow(ctx, repo+"/releases/latest", key)
	if errors.Is(err, sources.ErrMissing) {
		return "", nil
	}
	return latest.URL, err
}
