package discover

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// keptStory is a story Find sources works from, with its brief, its
// items by ID and its first item, the earliest.
type keptStory struct {
	brief string
	// out is a story of a brief that went out, not one still on Today,
	// and chosen one the user put in a brief, not one still Queued.
	out, chosen bool
	story       *store.Story
	items       map[string]store.Item
	first       store.Item
}

// kept is the stories of the briefs of the last Accepted the user kept,
// the newest brief first: of a brief that went out the stories it ran,
// in its order, and of one that did not, like Today's, every story in
// the brief, in Queued or one the judge proposes, the brief's
// first. A story rejected or left out is not one. A story is there once
// however many briefs hold it, as the newest has it: one waiting in
// Queued is in the brief of its day and in every brief after it. So a
// story of an earlier brief that a newer one holds counts only where the
// earlier one had it in the brief, not where it only waited there. It
// counts as the earlier one has it where the newer only proposes it, a
// story that came back and nobody acted on, since what research found
// and that it went out are with the brief it was in.
func kept(briefs []store.Brief, now time.Time) []keptStory {
	var out []keptStory
	// at is where in out each story is, and newer every story of the
	// briefs after the one at hand, kept there or not.
	at, newer := map[string]int{}, map[string]bool{}
	for i := len(briefs) - 1; i >= 0; i-- {
		b := briefs[i]
		if b.Window.To.Before(now.Add(-Accepted)) {
			continue
		}
		sent := b.Out()
		order := slices.DeleteFunc(keepable(b), func(id string) bool { return newer[id] && !slices.Contains(b.Order, id) })
		items := make(map[string]store.Item, len(b.Items))
		for _, it := range b.Items {
			items[it.ID] = it
		}
		stories := make(map[string]*store.Story, len(b.Stories))
		for j := range b.Stories {
			stories[b.Stories[j].ID] = &b.Stories[j]
		}
		for _, id := range order {
			st := stories[id]
			if st == nil || (!sent && review.Group(*st) == review.GroupLeftOut && !closeCall(*st)) {
				continue
			}
			// had is only true of a story this brief had in it.
			i, had := at[id]
			if had && (out[i].chosen || !closeCall(*out[i].story)) {
				out[i].chosen = true
				continue
			}
			k := keptStory{brief: b.ID, out: sent, chosen: slices.Contains(b.Order, id), story: st, items: items}
			k.first = firstOf(st, items)
			if had {
				out[i] = k
				continue
			}
			at[id] = len(out)
			out = append(out, k)
		}
		for _, st := range b.Stories {
			newer[st.ID] = true
		}
	}
	return out
}

// besides is the stories of ids that ks holds none of, once each, as the
// newest of briefs has them, whatever the user did with them. It takes
// what it finds out of ids.
func besides(briefs []store.Brief, ids map[string]bool, ks []keptStory) []keptStory {
	for _, k := range ks {
		delete(ids, k.story.ID)
	}
	var out []keptStory
	for i := len(briefs) - 1; i >= 0 && len(ids) > 0; i-- {
		b := briefs[i]
		for j := range b.Stories {
			st := &b.Stories[j]
			if !ids[st.ID] {
				continue
			}
			delete(ids, st.ID)
			own := map[string]store.Item{}
			for _, it := range b.Items {
				if slices.Contains(st.Items, it.ID) {
					own[it.ID] = it
				}
			}
			out = append(out, keptStory{brief: b.ID, story: st, items: own, first: firstOf(st, own)})
		}
	}
	return out
}

// firstOf is the first item st is told from in items, the earliest, none
// when they hold none of its.
func firstOf(st *store.Story, items map[string]store.Item) store.Item {
	var first store.Item
	for _, id := range st.Told() {
		if it, ok := items[id]; ok && (first.ID == "" || it.At.Before(first.At)) {
			first = it
		}
	}
	return first
}

// keepable is the stories of b that kept may take, by ID: the brief's
// in its order, and of one that did not go out those in Queued and those
// the judge proposes after them.
func keepable(b store.Brief) []string {
	out := slices.Clone(b.Order)
	if b.Out() {
		return out
	}
	for _, st := range b.Stories {
		if !slices.Contains(out, st.ID) && (review.Group(st) == review.GroupQueued || closeCall(st)) {
			out = append(out, st.ID)
		}
	}
	return out
}

// closeCall is a story the judge proposes and Tim has not acted on,
// shown at the top of Rejected, see stories.Proposed. Find sources still
// asks where it started, as it did in Undecided, see
// docs/decisions/2026-12-12-finding-sources-on-demand.md.
func closeCall(st store.Story) bool {
	return st.State == "" && stories.Proposed(st)
}

// origin is where a story started as its own items show it, with no
// search: a page, the earliest time an item was it or linked to it, how
// many of its items did, and whether it is an item the app read itself.
type origin struct {
	link string
	// named says the link names its source, false only for a post whose
	// links never named its account, x.com/i/status.
	named bool
	at    time.Time
	cites int
	own   bool
}

// sure says the start is known well enough not to ask Exa: the app read
// it itself, or more than one post of the story points at it. One link
// of one post may be anything, a transaction or a gist.
func (o origin) sure() bool { return o.own || o.cites > 1 }

// originOf is where the story started by its own items: the page most of
// them are or link to, since posts about one piece of news point at
// where it came from. Of pages as many point at, an item the app read
// itself comes first, then the earliest. An item is the app's own only
// when read, says which of its sources read it first-hand: a source it
// reads, not a search whose results are anybody's pages. A page of a
// site the user leaves out, leave, which are at first the sites that
// retell news, X and Farcaster too, store.Exclusions.Leave, is never
// where a story started, so a story of posts there with no other link
// has no start its items show. The site of each such link an item
// points to, not the item's own address, is noted in left, which the
// story's own posts are, so it counts the stories a site took a link
// of. A post of a kind whose posts can be where news starts, an X post,
// post, is a page all the same, however its link is written: one an
// item links to, and an item that is one, unless it links to another
// page, a post it quotes too, which is nearer where the news started. A
// link of a post to itself, to its picture, is the post. An item counts
// once for each page. Only posts of X and Farcaster carry links. An
// item of any other kind shows its start by being it.
func originOf(k keptStory, read func(source int64) bool, post func(link string) (string, string, bool), leave []string, left map[string]bool) (origin, bool) {
	pages := map[string]*origin{}
	once := map[string]bool{}
	var out []linked
	note := func(l linked, it store.Item, own bool) {
		if l.key == "" || once[l.key] {
			return
		}
		once[l.key] = true
		o := pages[l.key]
		if o == nil {
			o = &origin{link: l.page, named: l.named, at: it.At}
			pages[l.key] = o
		}
		if l.named && !o.named {
			o.link, o.named = l.page, true
		}
		o.cites++
		o.own = o.own || own
		if it.At.Before(o.at) {
			o.at = it.At
		}
	}
	for _, id := range k.story.Told() {
		it, ok := k.items[id]
		if !ok {
			continue
		}
		clear(once)
		out = out[:0]
		self := linkOf(it.URL, post, leave)
		// A post that links to another page, a post it quotes too, points
		// nearer the start than itself. A link to the post itself, to its
		// picture, is the post.
		pointsOut := false
		for _, link := range slices.Compact(slices.Sorted(slices.Values(it.Links))) {
			l := linkOf(link, post, leave)
			if link == it.URL || (self.key != "" && l.key == self.key) {
				continue
			}
			if l.retold != "" {
				left[l.retold] = true
			}
			pointsOut = pointsOut || l.key != ""
			out = append(out, l)
		}
		if !self.post || !pointsOut {
			note(self, it, read(it.Source))
		}
		for _, l := range out {
			note(l, it, false)
		}
	}
	var best *origin
	for _, o := range pages {
		if best == nil || better(*o, *best) {
			best = o
		}
	}
	if best == nil {
		return origin{}, false
	}
	return *best, true
}

// linked is a link as originOf reads it: the page it counts for, by key
// and as it is written, whether it names its source, and whether it is a
// post. A link of a site left out counts for none, key "", and retold is
// that site, "" for a link that cannot be read.
type linked struct {
	key, page   string
	named, post bool
	retold      string
}

// linkOf reads link for originOf, see linked.
func linkOf(link string, post func(string) (string, string, bool), leave []string) linked {
	if link == "" {
		return linked{}
	}
	if key, page, named := post(link); key != "" {
		return linked{key: key, page: page, named: named, post: true}
	}
	if site, retold := sources.Retold(link, leave); retold {
		return linked{retold: site}
	}
	return linked{key: link, page: link, named: true}
}

// better says whether a is where a story started rather than b.
func better(a, b origin) bool {
	if a.cites != b.cites {
		return a.cites > b.cites
	}
	if a.own != b.own {
		return a.own
	}
	if !a.at.Equal(b.at) {
		return a.at.Before(b.at)
	}
	return cmp.Less(a.link, b.link)
}

// Traced is what the kept stories' own links tell of where they started,
// see originOf. Stories is how many stories the user chose, in a brief
// that went out or in Today's, their posts point at a start for, sure,
// and Yours how many of those the app read the start of itself: the
// share of news it reads first-hand. A source added later does not
// change what it read then, so the share rises only as the sources read
// bring the news first. Sources and Sites are the starts the app does
// not read, to suggest or to ask whether they are a source.
type Traced struct {
	Stories, Yours int
	// Left is how many of the stories had a post that linked to each
	// site left out, see originOf.
	Left    map[string]int
	Sources []Candidate
	Sites   []Site
	// ids are the stories whose start is sure, which Exa is not asked.
	ids map[string]bool
}

// trace finds where each kept story started by its own links. A start
// the app did not read is pointed at by its citations, like a link of a
// brief, see Candidates, and asked once, why says the story. A story
// whose start is not sure is left to Exa. A link to a site of leave is
// no start, see originOf. The links of the user's note on a story are
// pointed at too, see noted.
func (k kinds) trace(stories []keptStory, have []store.Source, leave []string) Traced {
	read := map[int64]bool{}
	for _, s := range have {
		if kd := k.Kinds[s.Kind]; s.Due() && (kd.Paid == "" || kd.Post != nil) {
			read[s.ID] = true
		}
	}
	p := pointing{known: k.known(have), knownSite: k.followed(have), seen: map[string]int{}, dead: deadSites(stories)}
	out := Traced{ids: map[string]bool{}, Left: map[string]int{}}
	counted := map[string]bool{}
	post := k.poster()
	for _, s := range stories {
		left := map[string]bool{}
		o, ok := originOf(s, func(id int64) bool { return read[id] }, post, leave, left)
		for site := range left {
			out.Left[site]++
		}
		clear(counted)
		if ok && o.sure() {
			out.ids[s.story.ID] = true
			if s.out || s.chosen {
				out.Stories++
				if o.own {
					out.Yours++
				}
			}
			if !o.own {
				why := startedAt(s.brief, headlineOf(s.story, s.first), s.out) + cited(o.cites)
				if start, ok := k.start(o.link, why, ByBriefs, o.at, o.cites); ok {
					key := start.key()
					counted[key] = true
					p.add(&out, start, key, o.cites)
				}
			}
		}
		k.noted(s, leave, &p, &out, counted)
		k.researched(s, leave, &p, &out, counted)
	}
	return out
}

// researchedKinds are the kinds of page research found a fact on that
// teach Find sources where news starts: a repository, a specification,
// a forum, a dashboard or a blog, never news retold or a post, see
// research.KindOf.
var researchedKinds = []string{"repository", "specification", "forum", "dashboard", "blog"}

// researched points at the pages research on a kept story found facts
// on, of the kinds close to where news starts, one point a story, so a
// site research found facts on for two stories is suggested or asked,
// as the design of research on a story says. What is suggested is only
// suggested: the user adds it or not. A page of an earlier brief is the
// briefs' own, and no source.
func (k kinds) researched(s keptStory, leave []string, p *pointing, out *Traced, counted map[string]bool) {
	if s.story.Found() == nil {
		return
	}
	why := "Research on “" + headlineOf(s.story, s.first) + "” found facts here"
	for _, f := range s.story.Found().OwnNews().Facts {
		if !slices.Contains(researchedKinds, f.Kind) {
			continue
		}
		if _, retold := sources.Retold(f.Page, leave); retold {
			continue
		}
		start, ok := k.start(f.Page, why, ByResearch, s.first.At, 1)
		if !ok {
			continue
		}
		if key := start.key(); !counted[key] {
			counted[key] = true
			p.add(out, start, key, 1)
		}
	}
}

// noted points at the links of the user's note on a story, as the
// user's own word that it is where to read such news: what Write reads
// for a story of their own, and a link put to any other. Each weighs
// enough, the pickiest kind's Suggest, so it is suggested, or its site
// asked, on the user's word alone. A link to a site of leave is no
// source, like a start, but for one a kind knows, an account on X or a
// post of it. A story counts once for a source
// or a site, counted, which holds the start its posts point at too, so
// a note that links where the posts do, or twice to one site, does not
// weigh it again. A note is no start: Exa is still asked where the
// story started. The why says the story by its headline and the note
// links here, never what the note says, which stays on the machine.
func (k kinds) noted(s keptStory, leave []string, p *pointing, out *Traced, counted map[string]bool) {
	if s.story.Note == "" {
		return
	}
	why := notedIn(s.brief, headlineOf(s.story, s.first))
	for _, link := range stories.NoteLinks(s.story.Note) {
		if kind, _, _ := k.candidate(link); kind == "" {
			if _, retold := sources.Retold(link, leave); retold {
				continue
			}
		}
		start, ok := k.start(link, why, ByNote, s.first.At, k.enough())
		if !ok {
			continue
		}
		if key := start.key(); !counted[key] {
			counted[key] = true
			p.add(out, start, key, k.enough())
		}
	}
}

// notedIn is why a link of a note is suggested: the story by its
// headline, or the day of its brief for one not drafted yet.
func notedIn(brief, headline string) string {
	if headline == "" {
		return "Your note on a story of " + dayOf(brief) + " links here"
	}
	return "Your note on “" + headline + "” links here"
}

// pointing is what the trace has pointed at so far: the sources and
// sites the app has, which are not suggested again, and where each
// source or site found sits in Traced, so one pointed at twice weighs
// both.
type pointing struct {
	known, knownSite map[string]bool
	seen             map[string]int
	// dead is the sites research read in vain for deadStories stories,
	// which are never suggested, see deadSites.
	dead map[string]bool
}

// deadStories is how many kept stories research read a site for and
// found nothing there before the site is never suggested.
const deadStories = 3

// deadSites is the sites research read pages of for deadStories or more
// of the stories, and found no fact on for any of them: a site that
// never answers is no source, however often news links to it. Only a
// page read with nothing in it counts, not one that could not be read,
// which says nothing about what the site holds.
func deadSites(stories []keptStory) map[string]bool {
	vain := map[string]int{}
	for _, s := range stories {
		if s.story.Found() == nil {
			continue
		}
		dead, gave := map[string]bool{}, map[string]bool{}
		for _, r := range s.story.Found().Trail {
			if site := deadKey(r.Link); site != "" && r.Dead && r.Failed == "" {
				dead[site] = true
			}
		}
		for _, f := range s.story.Found().Facts {
			gave[deadKey(f.Page)] = true
		}
		for site := range dead {
			if !gave[site] {
				vain[site]++
			}
		}
	}
	out := map[string]bool{}
	for site, n := range vain {
		if n >= deadStories {
			out[site] = true
		}
	}
	return out
}

// deadKey names the site of link the way a dead site is kept: by its
// host, or on a host where every source is a path of its own, a
// repository on GitHub or an account on X, by that path, so one
// repository read in vain never stands for all of GitHub.
func deadKey(link string) string {
	site := siteOf(link)
	if site == "" || !pathSources[site] {
		return site
	}
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	n := 1
	if site == "github.com" {
		n = 2
	}
	if len(parts) < n || parts[n-1] == "" {
		return ""
	}
	return site + "/" + strings.ToLower(strings.Join(parts[:n], "/"))
}

// pathSources are the hosts where a source is a path, an account or a
// repository, and the host itself is no one's site.
var pathSources = map[string]bool{
	"github.com":    true,
	"x.com":         true,
	"twitter.com":   true,
	"farcaster.xyz": true,
	"warpcast.com":  true,
	"youtube.com":   true,
	"reddit.com":    true,
}

// key names what start points at, the same for a source or a site
// however its link was written.
func (start pointed) key() string {
	if start.source != nil {
		return keyOf(start.source.Source.Kind, start.source.Source.Address)
	}
	return "site\x00" + start.site.Site
}

// add puts start, named key, into out with weight, or adds the weight
// to the source or site already there, a site counting one story more.
func (p *pointing) add(out *Traced, start pointed, key string, weight int) {
	switch {
	case start.source != nil:
		if p.known[key] || p.dead[deadKey(start.source.Source.Address)] {
			return
		}
		if i, ok := p.seen[key]; ok {
			out.Sources[i].Weight += weight
			return
		}
		p.seen[key] = len(out.Sources)
		out.Sources = append(out.Sources, *start.source)
	case !p.knownSite[start.site.Site] && !p.dead[start.site.Site]:
		if i, ok := p.seen[key]; ok {
			out.Sites[i].Weight += weight
			out.Sites[i].Stories++
			return
		}
		p.seen[key] = len(out.Sites)
		out.Sites = append(out.Sites, *start.site)
	}
}

// merge adds the sites the stories started at to those the briefs'
// links point at, by weight, the most pointed at first. A site both
// count weighs both, and says the story it started and how it was
// found, which tells more than how often it is linked.
func (t Traced) merge(sites []Site) []Site {
	out := slices.Clone(sites)
	for _, s := range t.Sites {
		i := slices.IndexFunc(out, func(o Site) bool { return o.Site == s.Site })
		if i < 0 {
			out = append(out, s)
			continue
		}
		out[i].Weight += s.Weight
		out[i].Why, out[i].Link, out[i].By, out[i].at = s.Why, s.Link, s.By, s.at
	}
	slices.SortStableFunc(out, func(a, b Site) int {
		if a.Weight != b.Weight {
			return b.Weight - a.Weight
		}
		return cmp.Compare(a.Site, b.Site)
	})
	return out
}

// pointed is what a page where a story started points at: a source its
// kind knows from the link, or a site to ask what it is.
type pointed struct {
	source *Candidate
	site   *Site
}

// start is what the page link, where a story started, points at, with
// why, how it was found and how much it weighs: a source of a kind that
// suggests, by its Candidate or Recognise, an account on X too, whose
// posts are where news can start, or a site no kind knows, to ask. ok is
// false for a page of a kind that is not suggested, like a Farcaster
// channel, or of a site a kind knows without naming a source. Exa's
// searches and the trace both make their finds through it.
func (k kinds) start(link, why, by string, at time.Time, weight int) (pointed, bool) {
	kind, address, mine := k.candidate(link)
	switch {
	case kind != "":
		if k.Kinds[kind].Suggest == 0 {
			return pointed{}, false
		}
		return pointed{source: &Candidate{Source: store.Source{Kind: kind, Address: address, Why: why, By: by}, Weight: weight, posts: k.free(nil, kind, link)}}, true
	case !mine:
		site := siteOf(link)
		if site == "" {
			return pointed{}, false
		}
		return pointed{site: &Site{Site: site, Link: link, Weight: weight, Stories: 1, By: by, Why: why, at: at}}, true
	}
	return pointed{}, false
}

// enough is the weight that has the pickiest kind suggest a source or
// ask a site at once, for a start Exa found, which was paid for.
func (k kinds) enough() int {
	n := 0
	for _, kd := range k.Kinds {
		n = max(n, kd.Suggest)
	}
	return n
}

// cited says how many posts of a story pointed at where it started, when
// more than one did.
func cited(n int) string {
	if n < 2 {
		return ""
	}
	return fmt.Sprintf(", %d of its posts point here", n)
}
