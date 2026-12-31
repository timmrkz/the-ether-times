package store

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/engine/runes"
)

// A profile is an account on X or on Farcaster that the app met in what
// it read: the author of a post or a cast, an account a post mentions,
// a page's link to an account, the account DefiLlama gives a protocol.
// The app keeps none of them in a list of their own. Each stays where it
// was met, on the item, the page an item links to or the page research
// read, and Tags > Suggested reads them from the stories of the brief,
// so an account is suggested for the story it came up in, see
// docs/decisions/2026-12-21-tags-suggested-from-what-the-app-reads.md.
// A profile is kept as the link to its page, ProfileOf's.

// MaxProfiles is the most profiles one page or one text gives: a page
// that links to more is a list of accounts, not a story about them.
const MaxProfiles = 20

// Profiles is the links among links that lead to an account on X or on
// Farcaster, each as ProfileOf writes it, each account once, in the
// order of links, at most MaxProfiles.
func Profiles(links []string) []string {
	var out []string
	for _, l := range links {
		network, handle, err := ParseProfile(l)
		if err != nil {
			continue
		}
		out = addProfile(out, network, handle)
		if len(out) == MaxProfiles {
			break
		}
	}
	return out
}

// Mentions is the accounts text mentions, @ and a handle where a word
// starts, as links to their profiles on network, PaidX for a post and
// NetworkFarcaster for a cast, each once, at most MaxProfiles. A handle
// the network does not allow is words.
func Mentions(text, network string) []string {
	var out []string
	// A post says one handle many times: each is read once.
	seen := map[string]bool{}
	for _, tok := range tokens(text) {
		h := text[tok.Start+1 : tok.End]
		if seen[Key(h)] {
			continue
		}
		seen[Key(h)] = true
		out = addProfile(out, network, h)
		if len(out) == MaxProfiles {
			break
		}
	}
	return out
}

// addProfile is out with the profile of handle on network, when that is
// an account and out has it not yet.
func addProfile(out []string, network, handle string) []string {
	link, err := ProfileOf(network, handle)
	if err != nil {
		return out
	}
	if slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, link) }) {
		return out
	}
	return append(out, link)
}

// AccountName is an account's own name as X or Farcaster gives it, on
// one line, without the letters that print nothing, bold ones made plain,
// and as long as a tag's name may be, MaxTagName, empty for none. Read again, it stays
// as it is.
func AccountName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, runes.Unstyled(name))
	name = strings.Join(strings.Fields(name), " ")
	if r := []rune(name); len(r) > MaxTagName {
		name = strings.TrimSpace(string(r[:MaxTagName]))
	}
	return name
}

// Met is an account the app met in a story: the link to its profile, its
// own name when the app knows it, and how it came up, one of the Met
// words, strongest first.
type Met struct {
	Link, Name, How string
}

// How an account came up in a story, the surest first: it posted or
// cast one of the story's items, an item mentions it, an item or a page
// research read on the story links to it, or the story's words say its
// name.
const (
	MetPosted    = "Posted"
	MetMentioned = "Mentioned"
	MetLinked    = "Linked"
	MetNamed     = "Named"
)

// Account is an account the app reads as a source: its network, PaidX
// or NetworkFarcaster, its handle, and its own name, empty when the app
// knows none. collect.Kinds.Accounts gives them.
type Account struct {
	Network, Handle, Name string
}

// Suggestion is an account met in a story of a brief that no tag has:
// how it was met, its network and handle, and the headline of the story.
type Suggestion struct {
	Met
	Network, Handle, From string
}

// Suggest is the accounts met in the stories of b being tracked, those
// of Brief in its order and then those Queued, see MetIn, each once,
// none that tags has, Tim's removed and rejected ones too. accounts are
// the sources whose name or handle a story may say.
func Suggest(b *Brief, tags Tags, accounts []Account) []Suggestion {
	items := make(map[string]Item, len(b.Items))
	for _, it := range b.Items {
		items[it.ID] = it
	}
	var tracked []Story
	for _, id := range b.Order {
		if i := slices.IndexFunc(b.Stories, func(st Story) bool { return st.ID == id }); i >= 0 {
			tracked = append(tracked, b.Stories[i])
		}
	}
	for _, st := range b.Stories {
		if st.State == StateQueued && !slices.Contains(b.Order, st.ID) {
			tracked = append(tracked, st)
		}
	}
	var out []Suggestion
	seen := map[string]bool{}
	for _, story := range tracked {
		headline := story.Headline
		if d, ok := story.Wording(); ok {
			headline = d.Headline
		}
		for _, m := range MetIn(story, items, accounts) {
			network, handle, err := ParseProfile(m.Link)
			if err != nil || seen[network+" "+Key(handle)] {
				continue
			}
			seen[network+" "+Key(handle)] = true
			if _, ok := tags.Of(network, handle); ok {
				continue
			}
			out = append(out, Suggestion{Met: m, Network: network, Handle: handle, From: headline})
		}
	}
	return out
}

// MetIn is every account the app met in story, an item of items by its
// ID, each once, in the order of the Met words and then of the story's
// items: the authors of its posts and casts, those its posts and casts
// mention, those its items, the pages they link to and the pages
// research read and took a fact from link to, and the accounts of
// sources the story names, see named. A source's name names it where
// the account met has none. An item in another language than English, see
// notEnglish, gives no account: a tag sends the brief's readers to what
// the account posts, as the user asked on 26 December 2026.
func MetIn(story Story, items map[string]Item, sources []Account) []Met {
	names := map[string]string{}
	for _, a := range sources {
		if a.Name != "" {
			names[a.Network+" "+Key(a.Handle)] = a.Name
		}
	}
	var out []Met
	seen := map[string]bool{}
	add := func(link, name, how string) {
		if seen[strings.ToLower(link)] {
			return
		}
		seen[strings.ToLower(link)] = true
		network, handle, err := ParseProfile(link)
		if err != nil {
			return
		}
		if name == "" {
			name = names[network+" "+Key(handle)]
		}
		out = append(out, Met{Link: link, Name: name, How: how})
	}
	var all, said []Item
	for _, id := range story.Told() {
		if it, ok := items[id]; ok {
			all = append(all, it)
			if !notEnglish(it) {
				said = append(said, it)
			}
		}
	}
	for _, it := range said {
		if network := authorNetwork(it.Kind); network != "" {
			if link, err := ProfileOf(network, strings.TrimPrefix(it.Author, "@")); err == nil {
				add(link, it.Name, MetPosted)
			}
		}
	}
	for _, it := range said {
		if network := authorNetwork(it.Kind); network != "" {
			for _, l := range Mentions(it.Text, network) {
				add(l, "", MetMentioned)
			}
		}
	}
	for _, it := range said {
		for _, l := range Profiles(it.Links) {
			add(l, "", MetLinked)
		}
		for _, l := range it.Linked {
			for _, p := range l.Profiles {
				add(p, "", MetLinked)
			}
		}
	}
	if r := story.Found(); r != nil {
		for _, read := range r.Trail {
			for _, p := range read.Profiles {
				add(p, "", MetLinked)
			}
		}
	}
	w := wordsOf(story, all)
	for _, a := range sources {
		if link, err := ProfileOf(a.Network, a.Handle); err == nil && w.name(a) {
			add(link, a.Name, MetNamed)
		}
	}
	return out
}

// tells is how much of an item's text tells its language, in runes. Of
// the 6,265 texts of a report the first 300 told the same as the whole,
// but for two, both in another language, that only they showed.
const tells = 300

// notEnglish says the item is in another language than English.
func notEnglish(it Item) bool {
	return runes.NotEnglish(it.Title + "\n" + runes.Prefix(it.Text, tells))
}

// authorNetwork is the network of the author of an item of kind, PaidX
// for a post and NetworkFarcaster for a cast, empty for any other kind,
// whose author is no account.
func authorNetwork(kind string) string {
	switch kind {
	case "post":
		return PaidX
	case "cast":
		return NetworkFarcaster
	}
	return ""
}

// storyWords is what a story says, read once for the names of every
// source: head its headline and the headline and blurb of the draft
// picked, and all those with the titles of its items. The texts of its
// items are left out: an article names many in passing, and reading
// them for every source cost the Tags page 3 ms on a large brief,
// review finding 4.
type storyWords struct {
	head, headLower, all string
}

func wordsOf(story Story, items []Item) storyWords {
	var b strings.Builder
	b.WriteString(story.Headline)
	if d, ok := story.Wording(); ok {
		b.WriteString("\n" + d.Headline + "\n" + d.Blurb)
	}
	w := storyWords{head: b.String()}
	for _, it := range items {
		b.WriteString("\n" + it.Title)
	}
	w.all = b.String()
	w.headLower = strings.ToLower(w.head)
	return w
}

// name says whether the story names the account a. A name of words,
// "Danny Ryan", may stand in any of its words, the titles of its items
// too, in its own case. A name of one
// word, "Base", and a handle, in any case, only in what the story itself
// says, its headline and its draft, since one word like Base or Optimism
// is also a word an article says of something else, "base fees". A
// handle shorter than 5 letters and a name every story says, Ethereum,
// name nothing, see NameSaid.
func (w storyWords) name(a Account) bool {
	if n := NameSaid(a.Name); n != "" {
		if strings.ContainsRune(n, ' ') {
			if says(w.all, n) {
				return true
			}
		} else if says(w.head, n) {
			return true
		}
	}
	h := strings.ToLower(a.Handle)
	return utf8.RuneCountInString(h) >= 5 && !everyStory(h) && says(w.headLower, h)
}

// everyStory says a name is one every story of the brief says.
func everyStory(name string) bool {
	return slices.Contains([]string{"ethereum", "eth", "ether"}, strings.ToLower(name))
}

// NameSaid is the part of an account's own name a story's words would
// say: up to the first letter that is no letter, digit, space, point,
// dash, apostrophe or ampersand, "Lido" of "Lido 🏝️", and nothing for a
// name of fewer than 3 letters or one that every story says.
func NameSaid(name string) string {
	end := strings.IndexFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" .-'&", r)
	})
	if end >= 0 {
		name = name[:end]
	}
	name = strings.TrimRight(strings.TrimSpace(name), ".-'&")
	if utf8.RuneCountInString(name) < 3 || everyStory(name) {
		return ""
	}
	return name
}

// says says whether words say name, in its case, as whole words.
func says(words, name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(words); {
		at := strings.Index(words[i:], name)
		if at < 0 {
			return false
		}
		start, end := i+at, i+at+len(name)
		if wordEdge(words[:start], true) && wordEdge(words[end:], false) {
			return true
		}
		i = start + 1
	}
	return false
}

// wordEdge says whether a word may end before rest, before true, or
// start after it: no letter or digit stands next to it.
func wordEdge(rest string, before bool) bool {
	var r rune
	var size int
	if before {
		r, size = utf8.DecodeLastRuneInString(rest)
	} else {
		r, size = utf8.DecodeRuneInString(rest)
	}
	return size == 0 || !unicode.IsLetter(r) && !unicode.IsDigit(r)
}
