package stories

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ethertimes/internal/store"
)

// How items become stories, see the spec's Stories and
// docs/decisions/2026-12-15-stories-grouped-by-ties.md. Two items are
// tied when they point to the same page, post, forum thread, EIP or
// repository, when one links the other, when one carries the other on
// as its author's own reply, or when their words are close, see
// ties.go. A story is every item a chain of keys reaches from its first,
// and those enough of its posts are like, so one post like two events joins
// neither to the other, and Tim splits an item off by hand.
// A theme joins no groups: it ties the items near a story's first
// item, see Plan.
//
// A story keeps its ID and its items: an item joins a story or starts
// one, and two stories a tie reaches are joined only when Tim touched at
// most one of them, see Join.

// minWords is the fewest words a text needs to be compared by its words
// at all. Two short posts share their few words by chance.
const minWords = 6

// Story keys, as keys gives them.
var (
	eipText = regexp.MustCompile(`(?i)\b(?:EIP|ERC)[- ]?(\d{1,5})\b`)
	eipPage = regexp.MustCompile(`^/(?:EIPS|ERCS)/(?:eip|erc)-(\d{1,5})(?:\.md)?$`)
	xPost   = regexp.MustCompile(`^/[^/]+/status/(\d+)`)
	// A cast, by the first 10 characters of its hash: as farcaster.xyz
	// shares it, /name/0x1a2b3c4d or /~/conversations/0x1a2b3c4d..., and
	// as the app links it, on Neynar's explorer by its whole hash,
	// /0x1a2b3c4d..., so a post that shares a cast joins the cast's own
	// item. A bare /0x... on farcaster.xyz is an account named so.
	cast     = regexp.MustCompile(`^/(?:~/conversations/|[^/~][^/]*/)(0x[0-9a-fA-F]{8})[0-9a-fA-F]*$`)
	explored = regexp.MustCompile(`^/(0x[0-9a-fA-F]{8})[0-9a-fA-F]*$`)
	topic    = regexp.MustCompile(`^/t/(?:[^/]+/)?(\d+)(?:/\d+)?/?$`)
)

// keys are what makes two items one story: the pages they are and point
// to, by one name each, the post they quote, the forum thread, and the
// EIP or ERC their title names. A link to a site's front page says
// nothing about what the item is about and is no key. lists are the
// pages that are lists, see listPages.
func keys(it store.Item, lists map[string]bool) []string {
	var out []string
	add := func(k string) {
		if k != "" && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	// A finding is about one place of its site, whose page many places
	// share: a chart of every chain, a list and its chart. It joins the
	// findings of its place, those that say the same of its chain, see
	// chainKeys, and a price's, ETH's against bitcoin, a
	// coin's off its peg, or a gap between two exchanges' prices, those
	// of the same asset on every exchange, which
	// names its product alike, ETH-USD, so a move two exchanges show, and
	// a gap beside it, is one story, see
	// docs/decisions/2026-12-18-prices-read-from-exchanges.md.
	if it.Kind == "finding" && it.Place != "" {
		add("place:" + strconv.FormatInt(it.Source, 10) + "/" + it.Place)
		k := store.PlaceKind(it.Place)
		if k == "price" || k == "cross" || k == "gap" || k == "peg" {
			add("price:" + store.PlaceAbout(it.Place))
		}
		// The tokens that stand for staked ETH leave their pegs together,
		// on the day ETH falls, so what is told of them is one story.
		if k == "staked" {
			add("price:staked-eth")
		}
		// A place of data availability is named alike on every site that
		// reads it, after growthepie's keys, da_blob_count on
		// da_ethereum_blobs, so the same week of blobs Blobscan and
		// growthepie both show is one story, each number confirming the
		// other, as the user asked on 21 December 2026.
		if strings.HasPrefix(k, "da_") {
			add("measure:" + it.Place)
		}
		for _, k := range chainKeys(it) {
			add(k)
		}
		return out
	}
	// An event links to its list's page or to what it happened to, a
	// page many items share, so it joins others only by what it says.
	if it.Kind == "event" {
		add("event:" + it.ID)
		return out
	}
	links := it.Links
	// An article that links more than mostLinks pages is a roundup, a
	// week's news in one post, about none of them: tied by them, it
	// would chain every story it names into one.
	if it.Kind == "article" && len(links) > mostLinks {
		links = nil
	}
	for _, l := range append([]string{it.URL}, links...) {
		add(entryKey(l, lists))
		add(repoKey(l))
	}
	// The post a thread's later post carries on is the same story.
	add(PageKey(it.Continues))
	for _, n := range eips(it) {
		add("eip:" + n)
	}
	return out
}

// chainSays is what the numbers of one chain say together, by the kind of
// their place on growthepie and ETHBEAT: how much it is used, the data it
// posts to Ethereum among it, what its token is worth, and the value it
// secures.
var chainSays = map[string]string{
	"txcount": "used", "daa": "used", "throughput": "used", "project-activity": "used", "da_consumers": "used",
	"market_cap": "token", "fdv": "token",
	"tvl": "secured", "project-tvs": "secured",
}

// chainKeys are what a finding of one chain says of it, none for any other:
// a chain's transactions, its operations and its active addresses rising
// in one week are one piece of news. Ink's three, each up 57 to 99 %,
// came as three stories on 22 December 2026 and Tim merged them by hand.
// A rise and a fall are two: Soneium's addresses rose 38 % in the week
// its operations fell 26 %.
//
// Two sites have IDs of their own for six chains, zksync_era and zksync2,
// and one name, so a chain is known by either: ZKsync Era's transactions and
// its operations, both up in one week, were still two stories on 27 December
// 2026.
func chainKeys(it store.Item) []string {
	says, way := chainSays[store.PlaceKind(it.Place)], wayOf(it)
	if says == "" || way == "" {
		return nil
	}
	var out []string
	for _, name := range []string{store.PlaceAbout(it.Place), store.Named(it.About)} {
		if name != "" {
			out = append(out, "chain:"+name+"/"+says+"/"+way)
		}
	}
	return out
}

// wayOf is the way a finding's number went in its last week, up or down, ""
// for one that does not say. A finding about something else than its week, a
// record, a round number passed or a move over 30 days, went that way only
// where its last week did too: a number down 40 % in 30 days may be up in the
// last of its weeks. Ink's transactions passing 20 million for the first time
// rose by 128 % in that week, and stood beside its data up 111 % as a story of
// its own on 27 December 2026.
func wayOf(it store.Item) string {
	way := "up"
	if less(it) {
		way = "down"
	}
	if it.Series == nil || len(it.Series.Values) < 8 {
		if it.Measure == store.MeasureWeek {
			return way
		}
		return ""
	}
	last := "up"
	if v := it.Series.Values; v[len(v)-1] < v[len(v)-8] {
		last = "down"
	}
	if it.Measure == store.MeasureWeek || last == way {
		return last
	}
	return ""
}

// eips is the EIPs it is about: those its title names, or those the text of a
// post names, which has no title. A text that names more than mostEIPs is a
// roundup, about none of them.
func eips(it store.Item) []string {
	if it.Title != "" {
		return eipsIn(it.Title)
	}
	if in := eipsIn(it.OneLine()); len(in) <= mostEIPs {
		return in
	}
	return nil
}

// inPassing is the key of the one EIP the text under a title names, where the
// title names none. It may be about that EIP or name it beside its news, so it
// ties to what is about the EIP, never to another text that names it. Of
// several EIPs none counts: a post on EIP-8571, a forum topic whose text named
// it beside another EIP, and an article on hardware wallets that named that
// other one stood in one story.
func inPassing(it store.Item) string {
	if it.Title == "" || it.Kind == "finding" || it.Kind == "event" || len(eipsIn(it.Title)) > 0 {
		return ""
	}
	if in := eipsIn(it.OneLine()); len(in) == 1 {
		return "eip:" + in[0]
	}
	return ""
}

// everyToken is the standards nearly every token follows. An article names one
// to say what kind of token it writes about, and two that do share no news.
var everyToken = []string{"20", "721", "1155"}

// eipsIn is the numbers of the EIPs text names, each once, but for those of
// everyToken.
func eipsIn(text string) []string {
	var out []string
	for _, m := range eipText.FindAllStringSubmatch(text, -1) {
		if n := strings.TrimLeft(m[1], "0"); !slices.Contains(out, n) && !slices.Contains(everyToken, n) {
			out = append(out, n)
		}
	}
	return out
}

// mostEIPs is the most EIPs a text can name and still be about each,
// and mostLinks the most pages an article can link and still be about
// each.
const (
	mostEIPs  = 3
	mostLinks = 3
)

// repoKey is the GitHub repository link leads into, "" for none: two
// items about one repository's code are about one piece of work, its
// release or its commits. An owner alone is no key, and neither is a
// link to a pull request, an issue or a discussion: one repository
// holds many of them about unrelated things, like every EIP in
// ethereum/EIPs, and each has a page key of its own.
func repoKey(link string) string {
	u, err := url.Parse(link)
	if err != nil || !strings.EqualFold(strings.TrimPrefix(u.Host, "www."), "github.com") {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	if len(parts) > 2 && slices.Contains([]string{"pull", "pulls", "issues", "discussions"}, parts[2]) {
		return ""
	}
	return "repo:" + strings.ToLower(parts[0]+"/"+strings.TrimSuffix(parts[1], ".git"))
}

// listPages are the pages that are lists, by PageKey: a source gave two
// items or more as places on the one page, page#one and page#two, the
// way pqtracker.xyz gives its updates. The page is about none of them,
// and tied by it, unrelated news became one story. A forum's topic is no
// list: its posts are places on it too, and all about it.
func listPages(items []store.Item) map[string]bool {
	type page struct {
		source int64
		key    string
	}
	first := map[page]string{}
	lists := map[string]bool{}
	for _, it := range items {
		_, place, _ := strings.Cut(it.URL, "#")
		k := PageKey(it.URL)
		if place == "" || !strings.HasPrefix(k, "page:") {
			continue
		}
		at := page{it.Source, k}
		if was, ok := first[at]; !ok {
			first[at] = place
		} else if was != place {
			lists[k] = true
		}
	}
	return lists
}

// entryKey is PageKey, but on a list, where it names the entry link leads
// to, and is "" for a link to the whole list.
func entryKey(link string, lists map[string]bool) string {
	k := PageKey(link)
	if !lists[k] {
		return k
	}
	_, place, _ := strings.Cut(link, "#")
	if place == "" {
		return ""
	}
	return k + "#" + place
}

// PageKey is the one name of the page link leads to, "" for no page or a
// front page.
func PageKey(link string) string {
	u, err := url.Parse(link)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	path := strings.TrimRight(u.Path, "/")
	switch {
	case path == "":
		return ""
	case host == "eips.ethereum.org" || host == "ercs.ethereum.org":
		if m := eipPage.FindStringSubmatch(path); m != nil {
			return "eip:" + strings.TrimLeft(m[1], "0")
		}
	case host == "x.com":
		if m := xPost.FindStringSubmatch(path); m != nil {
			return host + ":" + m[1]
		}
		// A profile is who said it, not what was said.
		if !strings.Contains(path[1:], "/") {
			return ""
		}
	case host == "explorer.neynar.com":
		if m := explored.FindStringSubmatch(path); m != nil {
			return "cast:" + strings.ToLower(m[1])
		}
	case host == "farcaster.xyz" || host == "warpcast.com":
		if m := cast.FindStringSubmatch(path); m != nil {
			return "cast:" + strings.ToLower(m[1])
		}
		if !strings.Contains(path[1:], "/") {
			return ""
		}
	case host == "github.com":
		// A repository's page, or an owner's, is no news.
		if strings.Count(path, "/") <= 2 {
			return ""
		}
	}
	if m := topic.FindStringSubmatch(path); m != nil {
		return "topic:" + host + "/" + m[1]
	}
	key := host + path
	if u.RawQuery != "" {
		key += "?" + u.RawQuery
	}
	return "page:" + key
}

// stopWords are left out of the words two texts are compared by.
var stopWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`the and for that this with from are was were has have had not but you your our its
	they their them will would can could should into about over more than just also been being what when where which who
	how all any new now out one two get got via http https www com amp just like here there then`) {
		stopWords[w] = true
	}
}

// Terms are the words of a text that say what it is about, in their
// order and as often as they come: lower case, three letters or more,
// and none of the stop words. Grouping compares items by them, and
// research searches the archive by them.
func Terms(text string) []string {
	var out []string
	for _, w := range Words(text) {
		if len(w) >= 3 && !stopWords[w] {
			out = append(out, w)
		}
	}
	return out
}

// A run of runTerms terms in a row that comes in runItems items or more
// of one source is the source's own, its boilerplate: a disclaimer, a
// signature, a line on how to subscribe. crypto-economy.com ends its
// short posts with the same 25 terms of disclaimer, which tied its post
// on a Dogecoin hack to its post on Bitcoin's quantum risk at 0.38 on
// 21 December 2026, issue 394, and so the two stories into one. Two
// items are enough: the text of an item is cut, so a long post never
// reaches its disclaimer, and two of crypto-economy's nine had it. Eight
// terms in a row, stop words left out, are no name or number two posts
// share by chance, and two posts of one site on the same news still
// share their names and numbers outside it. On the brief of 21
// December 2026 it took 38 of 412 items' runs, all footers, templates
// of pull requests and a site's lists of tickers.
const (
	runTerms = 8
	runItems = 2
)

// itemWords are the words each item is compared by, none for a finding:
// findings of two places say different numbers in the same words, and
// join only by their place, see keys. The runs its source repeats are
// left out, see runTerms.
func itemWords(items []store.Item) []map[string]bool {
	terms := make([][]string, len(items))
	bySource := map[int64][]int{}
	for i, it := range items {
		if it.Kind == "finding" {
			continue
		}
		terms[i] = Terms(textOf(it))
		if it.Source != 0 {
			bySource[it.Source] = append(bySource[it.Source], i)
		}
	}
	own := make([][]bool, len(items))
	// A run is told by a hash of the numbers of its terms, not by its
	// words joined: a day of 400 items has some 100,000 runs.
	number := map[string]uint64{}
	ids := make([][]uint64, len(items))
	runOf := func(i, k int) uint64 {
		h := uint64(14695981039346656037)
		for _, n := range ids[i][k : k+runTerms] {
			h = (h ^ n) * 1099511628211
		}
		return h
	}
	type count struct{ items, last int }
	for _, at := range bySource {
		if len(at) < runItems {
			continue
		}
		in := map[uint64]count{}
		for x, i := range at {
			ids[i] = make([]uint64, len(terms[i]))
			for k, w := range terms[i] {
				n, ok := number[w]
				if !ok {
					n = uint64(len(number)) + 1
					number[w] = n
				}
				ids[i][k] = n
			}
			for k := 0; k+runTerms <= len(ids[i]); k++ {
				r := runOf(i, k)
				if c := in[r]; c.items == 0 || c.last != x {
					in[r] = count{c.items + 1, x}
				}
			}
		}
		for _, i := range at {
			for k := 0; k+runTerms <= len(ids[i]); k++ {
				if in[runOf(i, k)].items < runItems {
					continue
				}
				if own[i] == nil {
					own[i] = make([]bool, len(terms[i]))
				}
				for y := k; y < k+runTerms; y++ {
					own[i][y] = true
				}
			}
		}
	}
	out := make([]map[string]bool, len(items))
	for i, t := range terms {
		if t == nil {
			continue
		}
		out[i] = make(map[string]bool, len(t))
		for k, w := range t {
			if own[i] == nil || !own[i][k] {
				out[i][w] = true
			}
		}
	}
	return out
}

// textOf is what an item says, its title and its text.
func textOf(it store.Item) string {
	return strings.TrimSpace(it.Title + " " + it.OneLine())
}

// StoryID is the ID of a story whose first item is it: a hash of the
// item's normalised link, so the same news keeps one ID across
// collections and briefs.
func StoryID(it store.Item) string {
	sum := sha256.Sum256([]byte(it.URL))
	return hex.EncodeToString(sum[:8])
}

// headlineWords is how many words of a post a story without a title is
// named by, until a draft names it.
const headlineWords = 14

// Headline is what an item calls the story it heads until it is
// drafted: its title, or the start of what it says. Which item heads a
// story is Head's to say.
func Headline(it store.Item) string {
	if t := strings.TrimSpace(it.Title); t != "" {
		return t
	}
	words := strings.Fields(it.Text)
	if len(words) <= headlineWords {
		return strings.Join(words, " ")
	}
	return strings.Join(words[:headlineWords], " ") + " …"
}

// Joining is where grouping puts one item: into the story ID, which is
// new when New says so. Beside says it tells other news than the event
// the story tells, see besideOf.
type Joining struct {
	Item   string
	Story  string
	New    bool
	Beside bool
}

// besideOf marks the joinings into a story of b that tells one event of
// several, see store.Story.Beside, whose item neither tells that event nor
// links to it:
// grouping ties to any item of a story, those beside its event too. A
// story nobody touched is read for its event again, so there it holds
// only until then. One in the brief or in Queued is never asked again,
// and without this every Collect mixed other news into it.
func besideOf(b *store.Brief, joinings []Joining, points map[string][]float32) []Joining {
	items := Items(b)
	out := slices.Clone(joinings)
	var lists map[string]bool
	for i := range b.Stories {
		s := &b.Stories[i]
		if len(s.Beside) == 0 {
			continue
		}
		var at []int
		var its, told []store.Item
		for k, j := range out {
			if it, ok := items[j.Item]; ok && j.Story == s.ID {
				at, its = append(at, k), append(its, it)
			}
		}
		if len(its) == 0 {
			continue
		}
		for _, id := range s.Told() {
			if it, ok := items[id]; ok {
				told = append(told, it)
			}
		}
		// A link to what the event is told on ties as closely as its
		// words.
		if lists == nil {
			lists = listPages(b.Items)
		}
		event, passing := map[string]bool{}, map[string]bool{}
		for _, it := range told {
			for _, key := range keys(it, lists) {
				event[key] = true
			}
			passing[inPassing(it)] = true
		}
		for k, same := range tellNewsOf(its, told, points) {
			out[at[k]].Beside = !same && !event[inPassing(its[k])] &&
				!slices.ContainsFunc(keys(its[k], lists), func(key string) bool { return event[key] || passing[key] })
		}
	}
	return out
}

// Apply puts the joinings into b: each item still in no story into its
// story, a new story made for it when it is new. A story that gains an
// item is judged again, see Judged, and one that gains a newer finding
// of the place its headline names is headed by it, see followFinding.
func Apply(b *store.Brief, joinings []Joining) (changed []string) {
	items := map[string]store.Item{}
	for _, it := range b.Items {
		items[it.ID] = it
	}
	inStory := map[string]bool{}
	at := map[string]int{}
	for i, s := range b.Stories {
		at[s.ID] = i
		for _, id := range s.Items {
			inStory[id] = true
		}
	}
	for _, j := range joinings {
		it, ok := items[j.Item]
		if !ok || inStory[j.Item] {
			continue
		}
		i, there := at[j.Story]
		if !there {
			if !j.New {
				continue
			}
			b.Stories = append(b.Stories, store.Story{ID: j.Story, Headline: Headline(it)})
			i = len(b.Stories) - 1
			at[j.Story] = i
		}
		b.Stories[i].Items = append(b.Stories[i].Items, j.Item)
		if j.Beside {
			b.Stories[i].Beside = append(b.Stories[i].Beside, j.Item)
		}
		if it.Kind == "finding" && !j.Beside {
			followFinding(&b.Stories[i], items)
		}
		inStory[j.Item] = true
		if !slices.Contains(changed, j.Story) {
			changed = append(changed, j.Story)
		}
	}
	return changed
}
