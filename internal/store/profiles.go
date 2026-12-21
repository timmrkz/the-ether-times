package store

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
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
	for _, tok := range tokens(text) {
		out = addProfile(out, network, text[tok.Start+1:tok.End])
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
// one line, without the letters that print nothing, and as long as a
// tag's name may be, MaxTagName, empty for none. Read again, it stays
// as it is.
func AccountName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == utf8.RuneError || !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			return -1
		}
		return r
	}, name)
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

// Account is an account on X the app reads as a source, its handle and
// its own name, empty when the app knows none.
type Account struct {
	Handle, Name string
}

// MetIn is every account the app met in story, an item of items by its
// ID, each once, in the order of the Met words and then of the story's
// items: the authors of its posts and casts, those its posts and casts
// mention, those its items, the pages they link to and the pages
// research read and took a fact from link to, and the accounts of
// sources whose name or handle its words say. A source's name names it
// where the account met has none.
func MetIn(story Story, items map[string]Item, sources []Account) []Met {
	names := map[string]string{}
	for _, a := range sources {
		if a.Name != "" {
			names[Key(a.Handle)] = a.Name
		}
	}
	var out []Met
	add := func(link, name, how string) {
		network, handle, err := ParseProfile(link)
		if err != nil || slices.ContainsFunc(out, func(m Met) bool { return strings.EqualFold(m.Link, link) }) {
			return
		}
		if name == "" && network == PaidX {
			name = names[Key(handle)]
		}
		out = append(out, Met{Link: link, Name: name, How: how})
	}
	var said []Item
	for _, id := range story.Items {
		if it, ok := items[id]; ok {
			said = append(said, it)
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
	words := storyWords(story, said)
	lower := strings.ToLower(words)
	for _, a := range sources {
		link, err := ProfileOf(PaidX, a.Handle)
		if err != nil {
			continue
		}
		// A handle is said in any case, OpenZeppelin as the account
		// writes it or not, and only a handle long enough to be no
		// common word.
		byHandle := utf8.RuneCountInString(a.Handle) >= 5 && says(lower, strings.ToLower(a.Handle))
		if byHandle || says(words, NameSaid(a.Name)) {
			add(link, a.Name, MetNamed)
		}
	}
	return out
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

// storyWords is what story says: its headline, the headline and blurb
// of the draft picked, and the titles and texts of its items.
func storyWords(story Story, items []Item) string {
	var b strings.Builder
	b.WriteString(story.Headline)
	if d, ok := story.Wording(); ok {
		b.WriteString("\n" + d.Headline + "\n" + d.Blurb)
	}
	for _, it := range items {
		b.WriteString("\n" + it.Title + "\n" + it.Text)
	}
	return b.String()
}

// NameSaid is the part of an account's own name a story's words would
// say: up to the first letter that is no letter, digit, space, point,
// dash, apostrophe or ampersand, "Lido" of "Lido 🏝️", and nothing for a
// name of fewer than 3 letters or one that is Ethereum itself, which
// every story says.
func NameSaid(name string) string {
	end := strings.IndexFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" .-'&", r)
	})
	if end >= 0 {
		name = name[:end]
	}
	name = strings.TrimRight(strings.TrimSpace(name), ".-'&")
	if utf8.RuneCountInString(name) < 3 || slices.Contains([]string{"ethereum", "eth", "ether"}, strings.ToLower(name)) {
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
