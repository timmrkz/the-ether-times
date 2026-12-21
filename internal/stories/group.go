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
// ties.go. A story is every item a chain of ties reaches from its first,
// so grouping errs toward too much, and Tim splits an item off by hand.
// Meaning alone does not chain: it ties the items near a story's first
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
// nothing about what the item is about and is no key.
func keys(it store.Item) []string {
	var out []string
	add := func(k string) {
		if k != "" && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	// A finding is about one place of its site, whose page many places
	// share: a chart of every chain, a list and its chart. It joins only
	// the findings of its place, and a price's, ETH's against bitcoin, a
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
		// A place of data availability is named alike on every site that
		// reads it, after growthepie's keys, da_blob_count on
		// da_ethereum_blobs, so the same week of blobs Blobscan and
		// growthepie both show is one story, each number confirming the
		// other, as the user asked on 21 December 2026.
		if strings.HasPrefix(k, "da_") {
			add("measure:" + it.Place)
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
		add(PageKey(l))
		add(repoKey(l))
	}
	// The post a thread's later post carries on is the same story.
	add(PageKey(it.Continues))
	// The EIPs a title names, or those a post's text names. A text that
	// names more than mostEIPs is a roundup, about none of them.
	if m := eipText.FindAllStringSubmatch(it.Title, -1); len(m) > 0 {
		for _, n := range m {
			add("eip:" + strings.TrimLeft(n[1], "0"))
		}
	} else if m := eipText.FindAllStringSubmatch(it.Text, -1); len(m) <= mostEIPs {
		for _, n := range m {
			add("eip:" + strings.TrimLeft(n[1], "0"))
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

// wordsOf are the words of a text that say what it is about, lower case,
// three letters or more.
func wordsOf(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range Terms(text) {
		out[w] = true
	}
	return out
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

// itemWords are the words an item is compared by, none for a finding:
// findings of two places say different numbers in the same words, and
// join only by their place, see keys.
func itemWords(it store.Item) map[string]bool {
	if it.Kind == "finding" {
		return nil
	}
	return wordsOf(textOf(it))
}

// textOf is what an item says, its title and its text.
func textOf(it store.Item) string {
	return strings.TrimSpace(it.Title + " " + it.Text)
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
// new when New says so.
type Joining struct {
	Item  string
	Story string
	New   bool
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
		if it.Kind == "finding" {
			followFinding(&b.Stories[i], items)
		}
		inStory[j.Item] = true
		if !slices.Contains(changed, j.Story) {
			changed = append(changed, j.Story)
		}
	}
	return changed
}
