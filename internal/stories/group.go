package stories

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"ethertimes/internal/store"
)

// How items become stories, see the spec's Stories. Items that point to
// the same page, the same post, the same forum thread or the same EIP
// join one story, and so do items whose words are nearly the same. For a
// pair in between the model answers one question, same news or not.
//
// Grouping only ever adds: an item joins a story or starts one, so a
// story Tim decided on keeps its ID, its items and his decision. Two
// stories that tell the same news in words too far apart to be compared
// here are joined after judging, and only one Tim has not touched joins
// another, see join.go.

// The shares of words two texts have in common, see similarity, above
// which they are one story, and above which the model is asked.
const (
	sameWords  = 0.6
	askedWords = 0.3
)

// maxSameAsks is the most same-news questions one grouping asks, the
// most alike first. Each takes the model a second or two.
const maxSameAsks = 40

// minWords is the fewest words a text needs to be compared by its words
// at all. Two short posts share their few words by chance.
const minWords = 6

// Story keys, as keys gives them.
var (
	eipText = regexp.MustCompile(`(?i)\b(?:EIP|ERC)[- ]?(\d{1,5})\b`)
	eipPage = regexp.MustCompile(`^/(?:EIPS|ERCS)/(?:eip|erc)-(\d{1,5})(?:\.md)?$`)
	xPost   = regexp.MustCompile(`^/[^/]+/status/(\d+)`)
	topic   = regexp.MustCompile(`^/t/(?:[^/]+/)?(\d+)(?:/\d+)?/?$`)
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
	// the findings of its place.
	if it.Kind == "finding" && it.Place != "" {
		add("place:" + strconv.FormatInt(it.Source, 10) + "/" + it.Place)
		return out
	}
	add(pageKey(it.URL))
	for _, l := range it.Links {
		add(pageKey(l))
	}
	// The EIP a title names, or the one EIP a post's text names. A text
	// that names several is about none of them in particular.
	if m := eipText.FindAllStringSubmatch(it.Title, -1); len(m) > 0 {
		for _, n := range m {
			add("eip:" + strings.TrimLeft(n[1], "0"))
		}
	} else if m := eipText.FindAllStringSubmatch(it.Text, -1); len(m) == 1 {
		add("eip:" + strings.TrimLeft(m[0][1], "0"))
	}
	return out
}

// pageKey is the one name of the page link leads to, "" for no page or a
// front page.
func pageKey(link string) string {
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
	case host == "x.com" || host == "farcaster.xyz":
		if m := xPost.FindStringSubmatch(path); m != nil {
			return host + ":" + m[1]
		}
		// A profile is who said it, not what was said.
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
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len(w) >= 3 && !stopWords[w] {
			out[w] = true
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

// similarity is the share of words two texts have in common, of all the
// words either has, 0 when either is too short to tell.
func similarity(a, b map[string]bool) float64 {
	if len(a) < minWords || len(b) < minWords {
		return 0
	}
	both := 0
	for w := range a {
		if b[w] {
			both++
		}
	}
	return float64(both) / float64(len(a)+len(b)-both)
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

// Headline is what a story is called until it is drafted: its first
// item's title, or the start of what it says.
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

// group is one story as grouping sees it.
type group struct {
	id    string
	keys  map[string]bool
	words []map[string]bool
	texts []string
}

// Plan works out where every item of b that is in no story goes, asking
// same whether two texts are the same news for a pair in between, and
// gives the joinings in the order of the items. It changes nothing: Apply
// does, so the model is asked without the brief held.
func Plan(ctx context.Context, b *store.Brief, same func(ctx context.Context, a, b string) (bool, error)) ([]Joining, error) {
	inStory := map[string]bool{}
	items := map[string]store.Item{}
	for _, it := range b.Items {
		items[it.ID] = it
	}
	var groups []*group
	byID := map[string]*group{}
	addTo := func(g *group, it store.Item) {
		for _, k := range keys(it) {
			g.keys[k] = true
		}
		g.words = append(g.words, itemWords(it))
		g.texts = append(g.texts, textOf(it))
	}
	for _, s := range b.Stories {
		g := &group{id: s.ID, keys: map[string]bool{}}
		for _, id := range s.Items {
			inStory[id] = true
			if it, ok := items[id]; ok {
				addTo(g, it)
			}
		}
		groups = append(groups, g)
		byID[s.ID] = g
	}
	var fresh []store.Item
	for _, it := range b.Items {
		if !inStory[it.ID] {
			fresh = append(fresh, it)
		}
	}
	slices.SortStableFunc(fresh, func(a, b store.Item) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.ID, b.ID))
	})
	asks := 0
	var out []Joining
	for _, it := range fresh {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		join := joinByKey(groups, it)
		if join == nil {
			var err error
			join, _, err = joinByWords(ctx, groups, it, same, &asks)
			if err != nil {
				return out, err
			}
		}
		if join != nil {
			addTo(join, it)
			out = append(out, Joining{Item: it.ID, Story: join.id})
			continue
		}
		id := StoryID(it)
		for n := 2; byID[id] != nil; n++ {
			id = fmt.Sprintf("%s-%d", StoryID(it), n)
		}
		g := &group{id: id, keys: map[string]bool{}}
		addTo(g, it)
		groups = append(groups, g)
		byID[id] = g
		out = append(out, Joining{Item: it.ID, Story: id, New: true})
	}
	return out, nil
}

// joinByKey is the first story it shares a key with, nil for none.
func joinByKey(groups []*group, it store.Item) *group {
	ks := keys(it)
	for _, g := range groups {
		for _, k := range ks {
			if g.keys[k] {
				return g
			}
		}
	}
	return nil
}

// joinByWords is the story whose items read most like it, when they read
// alike enough, or the model says so for a pair in between, nil for none.
//
// It also says how it joined: by words nearly the same, or by the
// model's answer, store.CoveredWords or store.CoveredModel.
func joinByWords(ctx context.Context, groups []*group, it store.Item, same func(ctx context.Context, a, b string) (bool, error), asks *int) (*group, string, error) {
	w := itemWords(it)
	type near struct {
		g     *group
		share float64
		text  string
	}
	var nears []near
	for _, g := range groups {
		best, text := 0.0, ""
		for i, gw := range g.words {
			if s := similarity(w, gw); s > best {
				best, text = s, g.texts[i]
			}
		}
		if best >= askedWords {
			nears = append(nears, near{g, best, text})
		}
	}
	slices.SortStableFunc(nears, func(a, b near) int { return cmp.Compare(b.share, a.share) })
	for _, n := range nears {
		if n.share >= sameWords {
			return n.g, store.CoveredWords, nil
		}
		if same == nil || *asks >= maxSameAsks {
			return nil, "", nil
		}
		*asks++
		yes, err := same(ctx, textOf(it), n.text)
		if err != nil {
			return nil, "", err
		}
		if yes {
			return n.g, store.CoveredModel, nil
		}
	}
	return nil, "", nil
}

// Apply puts the joinings into b: each item still in no story into its
// story, a new story made for it when it is new. A story that gains an
// item is judged again, see Judged.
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
		inStory[j.Item] = true
		if !slices.Contains(changed, j.Story) {
			changed = append(changed, j.Story)
		}
	}
	return changed
}

// Covers is the story of recent, the briefs that went out last, that
// each story of b not yet covered is the news of, by brief/story: one
// that shares a key with it, else one whose items read alike enough, or
// that same says is the same news for a pair in between, as grouping
// joins items. A story that is covered is never suggested again: the
// judge is told what it covers and says whether what is new adds
// something, and with something new it waits in Undecided, see Vote. It changes nothing, so the model is asked without the
// brief held: MarkCovered puts the answer into b.
func Covers(ctx context.Context, b *store.Brief, recent []store.Brief, same func(ctx context.Context, a, b string) (bool, error)) (map[string]Cover, error) {
	sent := map[string]string{}
	var told []*group
	for _, r := range recent {
		items := map[string]store.Item{}
		for _, it := range r.Items {
			items[it.ID] = it
		}
		inBrief := map[string]bool{}
		for _, id := range r.Order {
			inBrief[id] = true
		}
		for _, s := range r.Stories {
			if !inBrief[s.ID] {
				continue
			}
			g := &group{id: r.ID + "/" + s.ID, keys: map[string]bool{}}
			for _, id := range s.Items {
				it := items[id]
				for _, k := range keys(it) {
					g.keys[k] = true
					if _, ok := sent[k]; !ok {
						sent[k] = g.id
					}
				}
				g.words = append(g.words, itemWords(it))
				g.texts = append(g.texts, textOf(it))
			}
			told = append(told, g)
		}
	}
	out := map[string]Cover{}
	if len(told) == 0 {
		return out, nil
	}
	items := map[string]store.Item{}
	for _, it := range b.Items {
		items[it.ID] = it
	}
	asks := 0
	for _, s := range b.Stories {
		if s.Covered {
			continue
		}
	look:
		for _, id := range s.Items {
			for _, k := range keys(items[id]) {
				if covers, ok := sent[k]; ok {
					out[s.ID] = Cover{Story: covers, By: store.CoveredLink}
					break look
				}
			}
		}
		if _, ok := out[s.ID]; ok {
			continue
		}
		for _, id := range s.Items {
			if err := ctx.Err(); err != nil {
				return out, err
			}
			g, by, err := joinByWords(ctx, told, items[id], same, &asks)
			if err != nil {
				return out, err
			}
			if g != nil {
				out[s.ID] = Cover{Story: g.id, By: by}
				break
			}
		}
	}
	return out, nil
}

// Cover is the story of a recent brief a story covers, as
// brief/story, and how that was found, a store.Covered kind.
type Cover struct {
	Story string
	By    string
}

// Repeat is a story found to be the news of one a recent brief ran, for
// the log: the story, the one it covers as brief/story, and how it was
// found, so a repeat can be understood afterwards, as Tim asked on 12
// December 2026. Only names, no text of the story.
type Repeat struct {
	Story  string `json:"story"`
	Covers string `json:"covers"`
	By     string `json:"by"`
}

// MarkCovered marks the stories of b covers names as covered, each with
// the story it covers and how it was found, see Covers, and says which
// it marked.
func MarkCovered(b *store.Brief, covers map[string]Cover) []Repeat {
	var marked []Repeat
	for i := range b.Stories {
		s := &b.Stories[i]
		if c, ok := covers[s.ID]; ok && !s.Covered {
			s.Covered, s.Covers, s.CoveredBy = true, c.Story, c.By
			marked = append(marked, Repeat{Story: s.ID, Covers: c.Story, By: c.By})
		}
	}
	return marked
}
