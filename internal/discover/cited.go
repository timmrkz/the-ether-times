package discover

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"ethertimes/internal/review"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// keptStory is a story Find sources works from, with its brief, its
// items by ID and its first item, the earliest.
type keptStory struct {
	brief string
	// out is a story of a brief that went out, not one still on Today.
	out   bool
	story *store.Story
	items map[string]store.Item
	first store.Item
}

// kept is the stories of the briefs of the last Accepted the user kept,
// the newest brief first: of a brief that went out the stories it ran,
// in its order, and of one that did not, like Today's, every story in
// the brief or in Undecided, the brief's first. A story rejected or left
// out is not one.
func kept(briefs []store.Brief, now time.Time) []keptStory {
	var out []keptStory
	for i := len(briefs) - 1; i >= 0; i-- {
		b := briefs[i]
		if b.Window.To.Before(now.Add(-Accepted)) {
			continue
		}
		sent := b.Out()
		order := slices.Clone(b.Order)
		if !sent {
			for _, st := range b.Stories {
				if !slices.Contains(order, st.ID) && review.Group(st) == review.GroupUndecided {
					order = append(order, st.ID)
				}
			}
		}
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
			if st == nil || (!sent && review.Group(*st) == review.GroupLeftOut) {
				continue
			}
			k := keptStory{brief: b.ID, out: sent, story: st, items: items}
			for _, iid := range st.Items {
				if it, ok := items[iid]; ok && (k.first.ID == "" || it.At.Before(k.first.At)) {
					k.first = it
				}
			}
			out = append(out, k)
		}
	}
	return out
}

// origin is where a story started as its own items show it, with no
// search: a page, the earliest time an item was it or linked to it, how
// many of its items did, and whether it is an item the app read.
type origin struct {
	link  string
	at    time.Time
	cites int
	own   bool
}

// originOf is where the story started by its own items: the page most of
// them are or link to, since posts about one piece of news point at
// where it came from. Of pages as many point at, an item the app read
// itself comes first, then the earliest. A page of a site that retells
// news, sources.Retold, X and Farcaster too, is never where a story
// started, so a story of posts there with no other link has no origin
// its items show, and Exa is asked instead.
func originOf(k keptStory) (origin, bool) {
	pages := map[string]*origin{}
	note := func(link string, it store.Item, own bool) {
		if link == "" || sources.Retold(link) {
			return
		}
		o := pages[link]
		if o == nil {
			o = &origin{link: link, at: it.At}
			pages[link] = o
		}
		o.cites++
		o.own = o.own || own
		if it.At.Before(o.at) {
			o.at = it.At
		}
	}
	for _, id := range k.story.Items {
		it, ok := k.items[id]
		if !ok {
			continue
		}
		note(it.URL, it, true)
		for _, link := range slices.Compact(slices.Sorted(slices.Values(it.Links))) {
			if link != it.URL {
				note(link, it, false)
			}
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
// see originOf: how many stories they tell it for, how many of those
// started at a source the app reads, and the pages of those that did
// not, with the story each started, to ask whether they are a source.
type Traced struct {
	Stories, Yours int
	Elsewhere      []Site
	Sources        []Candidate
	// ids are the stories whose start is known, which Exa is not asked.
	ids map[string]bool
}

// trace finds where each kept story started by its own links, and
// whether that is a source the app reads: an item it read, a page of a
// site it reads a feed or forum of, or a source of a kind it reads, by
// the kind's Candidate or Recognise. A page it does not read is pointed
// at enough to be asked once, like one Exa found, why says the story.
func (k kinds) trace(stories []keptStory, have []store.Source) Traced {
	var reading []store.Source
	for _, s := range have {
		if s.Due() {
			reading = append(reading, s)
		}
	}
	reads, followed, known := k.known(reading), k.followed(reading), k.known(have)
	knownSite := k.followed(have)
	enough := 0
	for _, kd := range k.Kinds {
		enough = max(enough, kd.Suggest)
	}
	out := Traced{ids: map[string]bool{}}
	seen := map[string]bool{}
	for _, s := range stories {
		o, ok := originOf(s)
		if !ok {
			continue
		}
		out.Stories++
		out.ids[s.story.ID] = true
		kind, address, mine := k.candidate(o.link)
		site := siteOf(o.link)
		switch {
		case o.own, kind != "" && reads[keyOf(kind, address)], site != "" && followed[site]:
			out.Yours++
			continue
		}
		why := startedAt(s.brief, headlineOf(s.story, s.first), s.out) + cited(o.cites)
		switch {
		case kind != "":
			need := k.Kinds[kind].Suggest
			if key := keyOf(kind, address); need > 0 && k.Kinds[kind].Paid == "" && !known[key] && !seen[key] {
				seen[key] = true
				out.Sources = append(out.Sources, Candidate{Source: store.Source{Kind: kind, Address: address, Why: why, By: ByBriefs}, Weight: need})
			}
		case !mine && site != "" && !knownSite[site] && !seen[site]:
			seen[site] = true
			out.Elsewhere = append(out.Elsewhere, Site{Site: site, Link: o.link, Weight: enough, Stories: 1, By: ByBriefs, Why: why, at: o.at})
		}
	}
	return out
}

// cited says how many posts of a story pointed at where it started, when
// more than one did.
func cited(n int) string {
	if n < 2 {
		return ""
	}
	return fmt.Sprintf(", %d of its posts point here", n)
}
