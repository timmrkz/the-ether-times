package stories

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/store"
)

// News of a hack says on which chain it happened, or else it is not a
// fact, as Tim put it on 20 December 2026: the app had taken a flaw in
// Black Check's contract into the brief by itself, and neither its item,
// the 13 pages research read nor any of its four drafts named a chain.
// So research asks for the chain where the items tie none to the hack,
// see HackQuestion, a draft that leaves out a chain its sources name is
// asked for again, see round, and the app takes no hack into the brief
// whose chain nothing names, see ToTakeIn. All of it is told in Go, from
// the words of the items, so it costs the model nothing.

// HackQuestion is what research asks of a hack whose items tie no
// chain to it, see HackedOn, beside the questions of Settings. Only a fact that names a
// chain answers it.
const HackQuestion = "On which chain did the hack happen?"

// loss is what news of a hack says happened, and onchain what it
// happened to, so a break-in at a company or a phone is no hack here: it
// happened on no chain. inTitle are the words that say so too in a title
// that tells of a hack, and say little in any other text. Hackers and theft
// are no loss: they stand in news of arrests and yearly sums, which
// happened on no one chain.
var (
	loss    = regexp.MustCompile(`(?i)\b(hacks?|hacked|exploit(s|ed|ers?|ing)?|drain(s|ed|ing)?|attackers?|stole|stolen|heist)\b`)
	onchain = regexp.MustCompile(`(?i)\b((smart )?contracts?|pools?|bridges?|vaults?|mint(s|ed)?|liquidity|on-?chain|nfts?|flash loans?)\b`)
	inTitle = regexp.MustCompile(`(?i)\b(protocols?|defi)\b`)
)

// A story is of a hack when its headline says so and names what was hit,
// or its text does hackNamed times, or when its text speaks of one, lossSaid times
// and once in lossOf words, and names what was hit hackSpoken times.
const (
	hackNamed  = 2
	hackSpoken = 5
	lossSaid   = 3
	lossOf     = 120
)

// Hack says s is news of a hack on a chain: a contract, a pool or a
// bridge drained. It reads the item that heads the story alone: one of
// many that recalls an old hack makes a whale's liquidation none.
// DefiLlama's list of hacks says so itself, in the title of its items.
func Hack(s store.Story, items map[string]store.Item) bool {
	if len(s.Items) == 0 {
		return false
	}
	it, ok := items[s.Items[0]]
	if !ok || it.Code || it.Kind == "finding" {
		return false
	}
	if listed(it) {
		return true
	}
	title, text := Headline(it), textOf(it)
	said, hit := len(loss.FindAllString(text, -1)), len(onchain.FindAllString(text, -1))
	return loss.MatchString(title) && (onchain.MatchString(title) || hit+len(inTitle.FindAllString(title, -1)) >= hackNamed) ||
		hit >= hackSpoken && said >= lossSaid && said*lossOf >= len(strings.Fields(text))
}

// listed says it is a hack DefiLlama lists, see internal/sources/events.
func listed(it store.Item) bool { return it.Kind == "event" && strings.Contains(it.Title, " hacked") }

// The chains a hack may have happened on, as news writes them. plain are
// names nothing else has, in any case, and words those that are also an
// everyday word, which are a chain only with their capital.
const (
	plainChains = `ethereum|solana|arbitrum|optimism|op mainnet|zksync|starknet|linea|unichain|polygon|bnb chain|bnb smart chain|bsc|` +
		`avalanche|tron|sui|aptos|hyperliquid|hyperevm|fantom|berachain|cronos|cardano|apechain|ronin|algorand|stellar|hedera|` +
		`robinhood chain|bitcoin|x layer|world chain|fraxtal|taiko|gnosis|soneium|polkadot|cosmos`
	wordChains = `Base|Ink|Scroll|Blast|Mode|Sonic|Sei|TON|NEAR|Near|Monad|Mantle|Plasma|Celo|Metis|BNB|Abstract|Katana|Plume|Zora|Lisk`
)

// onChain is a chain named as the place something is: on Base, a Solana
// pool, the Ethereum-based Panoptic. The Ethereum Foundation and a price
// of Ethereum name none.
var onChain = func() *regexp.Regexp {
	name := `((?i:` + plainChains + `)|` + wordChains + `)`
	return regexp.MustCompile(`\b(?i:on|across|between) (?:(?i:the|both) )?` + name + `\b|\b` + name +
		`(?:-based\b|(?:['’]s|-based)? (?i:chain|mainnet|network|blockchain|bridge|contracts?|pools?|protocol|tokens?|wallets?|nfts?|amm|l2|defi|dex)\b)`)
}()

// ChainsNamed is the chains text names as the place something is, in
// its own words, each once.
func ChainsNamed(text string) []string {
	var out []string
	for _, m := range onChain.FindAllStringSubmatch(text, -1) {
		name := m[1] + m[2]
		if !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, name) }) {
			out = append(out, name)
		}
	}
	return out
}

// HackedOn is the chains the items of s say the hack happened on: those
// DefiLlama lists it on, a small chain the app knows no name of too, or
// those the item that heads it names in its title or in a sentence that
// tells of the loss. A chain named anywhere else is only mentioned: an
// item on Binance's loss of October recalled BNB Chain's of 2022. nil
// when none says it.
func HackedOn(s store.Story, items map[string]store.Item) []string {
	if len(s.Items) == 0 {
		return nil
	}
	first := items[s.Items[0]]
	head := textOf(first)
	for _, id := range s.Items {
		what, on, ok := listedOn(items[id])
		// Another hack than the story's may have been joined to it.
		if ok && strings.Contains(head, what) {
			return on
		}
	}
	var told strings.Builder
	for sentence := range strings.SplitSeq(sentenceEnd.ReplaceAllString(first.Title+"\n"+first.Text, "\n"), "\n") {
		if loss.MatchString(sentence) {
			told.WriteString(sentence + "\n")
		}
	}
	return ChainsNamed(told.String())
}

// sentenceEnd is where one sentence ends and the next begins.
var sentenceEnd = regexp.MustCompile(`[.!?]["”’)]*\s+`)

// listedOn is the first word of what was hacked and the chains of a hack
// DefiLlama lists, which its title ends on.
func listedOn(it store.Item) (what string, on []string, ok bool) {
	i := strings.LastIndex(it.Title, " on ")
	if !listed(it) || i < 0 {
		return "", nil, false
	}
	return strings.Fields(it.Title)[0], strings.Split(it.Title[i+len(" on "):], " and "), true
}

// FoundOn is the chains research found the hack happened on, in the facts
// that answer HackQuestion once it is answered.
func FoundOn(res *store.Research) []string {
	if res == nil {
		return nil
	}
	var text strings.Builder
	for _, q := range res.Questions {
		if q.Text != HackQuestion || q.State != store.QuestionAnswered {
			continue
		}
		for _, f := range res.Facts {
			if slices.Contains(q.Answer, f.ID) {
				text.WriteString(f.Words() + "\n")
			}
		}
	}
	return ChainsNamed(text.String())
}

// hackOn is the chains the sources of the hack s say it happened on, its
// items' or else those research found.
func hackOn(s store.Story, items map[string]store.Item) []string {
	if on := HackedOn(s, items); len(on) > 0 {
		return on
	}
	return FoundOn(s.Found())
}

// hackText is what the drafting and the fact check of a hack read after
// its sources: the chains it happened on, which the facts research kept
// may leave out. "" for any other story.
func hackText(s store.Story, items map[string]store.Item) string {
	if !Hack(s, items) {
		return ""
	}
	if on := hackOn(s, items); len(on) > 0 {
		return "\nThe sources say this hack happened on: " + cut(strings.Join(on, ", "), chainsMost) + ".\n"
	}
	return ""
}

// chainsMost is how long the list of a hack's chains may be, in letters.
const chainsMost = 200

// hackRule is what the drafting of a hack is told, after its sources:
// that every draft says on which chain it happened, on, or, where no
// source ties a chain to it, that no draft guesses one.
func hackRule(on []string) string {
	if len(on) == 0 {
		return "\nThis is news of a hack. Say on which chain it happened only where a source says this hack happened there. A chain a source only mentions is not it, and where none says it, name none.\n"
	}
	return "\nThis is news of a hack. Every draft says on which chain it happened, by name, in its headline or its blurb, as the sources state it.\n"
}

// chainMissing is what an ask again adds when a draft of a hack named
// none of the chains on.
func chainMissing(on []string) string {
	return "\n\nA draft you wrote does not say on which chain the hack happened. Every draft says it. The sources say " + cut(strings.Join(on, ", "), chainsMost) + "."
}

// aliases are the names one chain has, in small letters.
var aliases = [][]string{{"bnb chain", "bnb smart chain", "bsc", "bnb", "binance"}, {"optimism", "op mainnet"}, {"arbitrum one", "arbitrum"}}

// saysWhere says d names one of on, the chains its hack happened on, by
// any of its names. A story that is no hack, or whose chain no source
// says, has no on, and every draft passes.
func saysWhere(d store.Draft, on []string) bool {
	text := d.Headline + "\n" + d.Blurb
	return len(on) == 0 || slices.ContainsFunc(on, func(c string) bool {
		if holdsWord(text, c) {
			return true
		}
		low := strings.ToLower(c)
		if i := slices.IndexFunc(aliases, func(names []string) bool { return slices.Contains(names, low) }); i >= 0 {
			return slices.ContainsFunc(aliases[i], func(n string) bool { return holdsWord(strings.ToLower(text), n) })
		}
		// Written small by a post, on ethereum, and large by the draft.
		return c == low && holdsWord(strings.ToLower(text), c)
	})
}

// holdsWord says word stands in text by itself, with its own capitals.
func holdsWord(text, word string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], word)
		if j < 0 || word == "" {
			return false
		}
		start, end := i+j, i+j+len(word)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !inWord(before) && !inWord(after) {
			return true
		}
		i = end
	}
}

func inWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// chainlessHack says s is a hack of which nothing names a chain as a
// place, no item of it and nothing research found. It asks less than
// hackOn: a chain only mentioned is enough for the app to take the hack
// in, and its research then asks which it was.
func chainlessHack(s store.Story, items map[string]store.Item) bool {
	if !Hack(s, items) || len(hackOn(s, items)) > 0 || len(ChainsNamed(ResearchFile(s.Found()))) > 0 {
		return false
	}
	return !slices.ContainsFunc(s.Items, func(id string) bool { return len(ChainsNamed(textOf(items[id]))) > 0 })
}
