package data

import (
	"cmp"
	"iter"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A story says Arbitrum or @aave, and a dashboard wants arbitrum or
// parent#aave. Names turns the one into the other, once for every tool, from
// growthepie's list of the chains and DefiLlama's of every protocol. It never
// guesses: a name two things share is nobody's, and one that is an everyday word
// too, like Base, Safe or Foundation, counts only where the story says by other
// means that it is meant.

// The kinds of thing a tool can be asked about.
const (
	Chain       = "chain"
	App         = "app"
	Transaction = "transaction"
	Address     = "address"
)

// A Thing is what a tool is asked about, by its key, and its name: a chain by its
// key on growthepie, an app by its slug on DefiLlama, and a transaction or an
// address by the chain it is on and its hash, ethereum/0x….
type Thing struct{ Kind, Key, Name string }

// Names is the chains and the apps there are, by what a story may call them.
type Names struct {
	// starts is the names by their first word, the longest name first.
	starts map[string][]string
	named  map[string]Thing
	// handles are their accounts on X, in lower case, and sites the hosts of
	// their sites.
	handles, sites map[string]Thing
	// written is how often the texts the app has write a word small and with a
	// capital, see Written.
	written func(word string) (small, capital int)
	// locked is what is locked in each app, by its slug, funds the apps that are
	// funds, see fundOf, and counted the numbers growthepie has of each chain, by
	// its key.
	locked  map[string]lockedIn
	funds   map[string]bool
	counted map[string][]string
}

// lockedIn is the dollars locked in an app on every chain now, a week and a
// month before, 0 for not known.
type lockedIn struct{ now, week, month float64 }

// appLeast is the dollars locked in an app at least for it to be known by its
// name: of the 9,215 DefiLlama lists, 4,503 hold less, and many are called what
// anything could be. One it counts no money of, only fees or trades, is known.
const appLeast = 1e6

// ReadNames is the names of master, growthepie's list of the chains, and
// protocols, DefiLlama's of every protocol. Either may be nil.
func ReadNames(master, protocols []byte) (Names, error) {
	n := Names{named: map[string]Thing{}, handles: map[string]Thing{}, sites: map[string]Thing{}, locked: map[string]lockedIn{}, funds: map[string]bool{}, counted: map[string][]string{}}
	// A name, an account or a site of two things is nobody's, but a chain's is
	// the chain's: DefiLlama lists a protocol called Arbitrum too.
	put := func(in map[string]Thing, key string, t Thing) {
		was, ok := in[key]
		switch {
		case key == "" || ok && was.Kind == Chain && t.Kind == App:
		case ok && was != t:
			in[key] = Thing{}
		default:
			in[key] = t
		}
	}
	chains, err := chainThings(master)
	if err != nil {
		return Names{}, err
	}
	for _, c := range chains {
		n.counted[c.thing.Key] = c.counted
		for _, name := range c.names {
			put(n.named, name, c.thing)
		}
		put(n.handles, c.handle, c.thing)
		put(n.sites, c.site, c.thing)
	}
	apps, err := appThings(protocols)
	if err != nil {
		return Names{}, err
	}
	for _, a := range apps {
		n.locked[a.thing.Key], n.funds[a.thing.Key] = a.locked, a.fund
		for _, name := range a.names {
			put(n.named, name, a.thing)
		}
		put(n.handles, a.handle, a.thing)
		put(n.sites, a.site, a.thing)
	}
	n.starts = map[string][]string{}
	for name, t := range n.named {
		if t != (Thing{}) {
			w := firstWord(name)
			n.starts[w] = append(n.starts[w], name)
		}
	}
	for _, names := range n.starts {
		slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b)) })
	}
	return n, nil
}

// listedThing is a thing as a list has it.
type listedThing struct {
	thing        Thing
	names        []string
	handle, site string
	locked       lockedIn
	fund         bool
	counted      []string
}

func chainThings(doc []byte) ([]listedThing, error) {
	if doc == nil {
		return nil, nil
	}
	var v struct {
		Chains map[string]struct {
			Name       string   `json:"name"`
			Short      string   `json:"name_short"`
			Deployment string   `json:"deployment"`
			Twitter    string   `json:"twitter"`
			Site       string   `json:"website"`
			Counted    []string `json:"supported_metrics"`
		} `json:"chains"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	var out []listedThing
	for key, c := range v.Chains {
		if c.Deployment != "PROD" || growthepieSums[key] || !slug.MatchString(key) {
			continue
		}
		name, short := clip(c.Name), strings.TrimSuffix(clip(c.Short), " L1")
		// Robinhood alone, its account and its site are the company.
		company := name == short+" Chain"
		if company {
			short = name
		}
		t := Thing{Chain, key, cmp.Or(short, name)}
		l := listedThing{thing: t, names: []string{t.Name}, counted: c.Counted}
		if name != t.Name && name != "" {
			l.names = append(l.names, name)
		}
		// OP Mainnet is Optimism to everybody, and to its key.
		if known := keyName(key, "_"); !company && !strings.Contains(known, " ") && !slices.ContainsFunc(l.names, func(n string) bool { return strings.EqualFold(n, known) }) {
			l.names = append(l.names, known)
		}
		if !company {
			l.handle, l.site = accountOf(c.Twitter), siteOf(c.Site)
		}
		// @arbitrum is Arbitrum One, whose key it is, and not Nova too.
		if _, other := v.Chains[l.handle]; other && l.handle != key {
			l.handle = ""
		}
		out = append(out, l)
	}
	return out, nil
}

func appThings(doc []byte) ([]listedThing, error) {
	if doc == nil {
		return nil, nil
	}
	type protocol struct {
		Name       string   `json:"name"`
		Category   string   `json:"category"`
		Parent     string   `json:"parentProtocol"`
		Site       string   `json:"url"`
		Apart      bool     `json:"excludeTvlFromParent"`
		Deprecated bool     `json:"deprecated"`
		Now        *float64 `json:"tvl"`
		Week       *float64 `json:"tvlPrevWeek"`
		Month      *float64 `json:"tvlPrevMonth"`
	}
	var v struct {
		Protocols []protocol `json:"protocols"`
		Parents   []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			Site    string `json:"url"`
			Twitter string `json:"twitter"`
		} `json:"parentProtocols"`
		// Chains is every chain it knows, so Solana is taken for no app.
		Chains []string `json:"chains"`
	}
	if err := decode(doc, &v); err != nil {
		return nil, err
	}
	if err := listedMost(len(v.Protocols) + len(v.Parents)); err != nil {
		return nil, err
	}
	var out []listedThing
	of := map[string]lockedIn{}
	for _, p := range v.Protocols {
		if p.Deprecated || p.Category == "Chain" || p.Category == "Rollup" || p.Category == "CEX" || p.Now != nil && *p.Now < appLeast {
			continue
		}
		in := lockedIn{or0(p.Now), or0(p.Week), or0(p.Month)}
		if p.Parent != "" {
			sum := of[p.Parent]
			if !p.Apart {
				sum = lockedIn{sum.now + in.now, sum.week + in.week, sum.month + in.month}
			}
			of[p.Parent] = sum
		}
		l := listedThing{thing: Thing{App, slugOf(p.Name), clip(p.Name)}, locked: in, fund: p.Category == fundCategory}
		l.names = []string{l.thing.Name}
		// A part's site is mostly its project's, which has it below.
		if p.Parent == "" {
			l.site = siteOf(p.Site)
		}
		out = append(out, l)
	}
	for _, p := range v.Parents {
		in, ok := of[p.ID]
		key, isParent := strings.CutPrefix(p.ID, "parent#")
		if !ok || !isParent {
			continue
		}
		name := clip(p.Name)
		// A part of the project's own name or slug is told by the project.
		out = slices.DeleteFunc(out, func(l listedThing) bool { return l.thing.Name == name || l.thing.Key == key })
		out = append(out, listedThing{thing: Thing{App, key, name}, names: []string{name}, handle: accountOf(p.Twitter), site: siteOf(p.Site), locked: in})
	}
	// Two of one name have one slug too, so neither can be told from the other.
	bySlug := map[string]int{}
	for _, l := range out {
		bySlug[l.thing.Key]++
	}
	return slices.DeleteFunc(out, func(l listedThing) bool {
		return bySlug[l.thing.Key] > 1 || !slug.MatchString(l.thing.Key) || l.thing.Name == "" || slices.Contains(v.Chains, l.thing.Name)
	}), nil
}

// slugOf is the slug DefiLlama makes from a protocol's name.
func slugOf(name string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ToLower(name), " ", "-"), "'", "")
}

// accountOf is an account on X in lower case, from a handle or its page.
func accountOf(s string) string {
	s = strings.TrimSuffix(s, "/")
	s = strings.TrimPrefix(s[strings.LastIndex(s, "/")+1:], "@")
	if !handleOK.MatchString(s) {
		return ""
	}
	return strings.ToLower(s)
}

var handleOK = regexp.MustCompile(`^[A-Za-z0-9_]{2,15}$`)

// siteOf is the host of a site that is all of it, "" for a page on another's,
// like a project that lives on github.com.
func siteOf(address string) string {
	if u, err := url.Parse(address); err != nil || strings.Trim(u.Path, "/") != "" {
		return ""
	}
	return hostOf(address)
}

// hostOf is the host of an address, without the www. or app. in front.
func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	return strings.TrimPrefix(strings.TrimPrefix(host, "www."), "app.")
}

// A name counts as an everyday word when it is written small more than once for
// every commonShare times it is written with a capital: in 5,895 items of
// December 2026 that was so of base and foundation, and not of circle, 10 times
// to 90, most of them in links.
const commonShare = 5

// counts says growthepie has that number of a chain. It answers 403 for one it has
// not, such as what is secured on Ethereum itself. Where its list does not say, it
// may.
func (n Names) counts(chain, number string) bool {
	return len(n.counted[chain]) == 0 || slices.Contains(n.counted[chain], number)
}

// Written is n with how the texts the app collected write a word, which says
// which names are everyday words, so no list of words is kept that would miss
// the next one.
func (n Names) Written(usage func(word string) (small, capital int)) Names {
	n.written = usage
	return n
}

// common says name is an everyday word.
func (n Names) common(name string) bool {
	if n.written == nil || strings.Contains(name, " ") {
		return false
	}
	small, capital := n.written(name)
	return small > 0 && small*commonShare > capital
}

// sentenceEnd is where one sentence of a text ends and the next begins.
var sentenceEnd = regexp.MustCompile(`\n|[.!?;] `)

// linkIn is a link in a text.
var linkIn = regexp.MustCompile(`https?://[^\s"'<>()\]]+`)

// A textWord is a word of a text: where it starts, and the mark before it, # or @ or $, 0 for
// none. A word after a dot, a dash, a slash or an underscore is a part of
// another and none of its own.
type textWord struct {
	text string
	at   int
	mark rune
}

func words(text string) iter.Seq[textWord] {
	in := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
	return func(yield func(textWord) bool) {
		before := ' '
		for i := 0; i < len(text); {
			r, size := utf8.DecodeRuneInString(text[i:])
			if !in(r) {
				before, i = r, i+size
				continue
			}
			end := i
			for end < len(text) {
				r, size := utf8.DecodeRuneInString(text[end:])
				if !in(r) {
					break
				}
				end += size
			}
			w := textWord{text: text[i:end], at: i}
			joined := false
			switch before {
			case '#', '@', '$':
				w.mark = before
			case '.', '-', '/':
				joined = i >= 2 && !unicode.IsSpace(rune(text[i-2]))
			}
			if !joined && !yield(w) {
				return
			}
			i, before = end, ' '
		}
	}
}

// firstWord is a name up to its first letter that is no part of a word.
func firstWord(name string) string {
	for w := range words(name) {
		return w.text
	}
	return ""
}

// What stands around an everyday word where it is a chain or an app.
var (
	beforeChain = regexp.MustCompile(`(?i)\b(on|onto)\s*$`)
	afterChain  = regexp.MustCompile(`(?i)^\s*(chain|network|mainnet|L2|layer 2)\b`)
	afterApp    = regexp.MustCompile(`^\s*([Pp]rotocol|DAO|Labs|Finance)\b`)
)

// In is what text is about that a tool can be asked of: the chains and the apps
// it names, links to or whose account on X it has, the most named first, and then
// the transactions and the addresses in it.
func (n Names) In(text string) []Thing {
	times := map[Thing]int{}
	var order []Thing
	found := func(t Thing) {
		if t == (Thing{}) {
			return
		}
		if times[t]++; times[t] == 1 {
			order = append(order, t)
		}
	}
	for _, link := range linkIn.FindAllString(text, -1) {
		u, err := url.Parse(strings.TrimRight(link, ".,;:!?"))
		if err != nil {
			continue
		}
		host := hostOf(u.String())
		if host == "x.com" || host == "twitter.com" {
			account, _, _ := strings.Cut(strings.TrimPrefix(u.Path, "/"), "/")
			found(n.handles[strings.ToLower(account)])
			continue
		}
		for host != "" {
			if t, ok := n.sites[host]; ok {
				found(t)
				break
			}
			_, host, _ = strings.Cut(host, ".")
		}
	}
	type doubted struct {
		thing Thing
		line  int
	}
	var doubt []doubted
	chainIn := map[int]bool{}
	for i, line := range sentenceEnd.Split(linkIn.ReplaceAllString(text, " "), -1) {
		upTo := 0
		for w := range words(line) {
			if w.mark == '@' {
				found(n.handles[strings.ToLower(w.text)])
				continue
			}
			if w.at < upTo || w.mark == '$' {
				continue
			}
			name, long := n.at(line, w)
			if name == "" {
				continue
			}
			upTo = w.at + long
			t, rest := n.named[name], line[upTo:]
			meant := !n.common(name) || w.mark == '#'
			if t.Kind == Chain {
				meant = meant || beforeChain.MatchString(line[:w.at]) || afterChain.MatchString(rest)
			} else {
				meant = meant || afterApp.MatchString(rest)
			}
			if !meant {
				doubt = append(doubt, doubted{t, i})
				continue
			}
			chainIn[i] = chainIn[i] || t.Kind == Chain
			found(t)
		}
	}
	// "Arbitrum, Optimism, Base and Linea" are chains all four, and what the
	// story linked to or named surely elsewhere is what it means here too.
	for _, d := range doubt {
		if times[d.thing] > 0 || d.thing.Kind == Chain && chainIn[d.line] {
			found(d.thing)
		}
	}
	slices.SortStableFunc(order, func(a, b Thing) int { return cmp.Compare(times[b], times[a]) })
	for _, h := range handlesOf(text) {
		order = append(order, h.thing())
	}
	return order
}

// at is the longest name that line has at the word w, and how long it stands
// there, "" for none. BlackRock's BUIDL is BlackRock BUIDL, and a name written
// small in its list, like cap, is no name in a text.
func (n Names) at(line string, w textWord) (name string, long int) {
	for _, name := range n.starts[w.text] {
		if name == strings.ToLower(name) {
			continue
		}
		for _, owned := range []string{" ", "'s ", "’s "} {
			written := strings.Replace(name, " ", owned, 1)
			after, there := strings.CutPrefix(line[w.at:], written)
			if r, _ := utf8.DecodeRuneInString(after); there && !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
				return name, len(written)
			}
		}
	}
	return "", 0
}
