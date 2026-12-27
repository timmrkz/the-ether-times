package research

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// countedOut opens a question for names with what, where it says how many there
// are or asks for the names themselves: what are the fifteen tickers. Any other
// what, like the implications for other protocols, asks for no name.
const countedOut = `what (?:are|were) the (?:names of|\d+|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|fifteen|twenty)`

// asksWho is a question for names: which of a kind of things that each have
// one, or who those things are, after whose it is, see held. A question of
// which users, which changes or who may do something is none, since an answer
// needs no name.
var asksWho = regexp.MustCompile(`(?i)^(?:[^:]{1,60}: )?(?:(?:and|at|by|for|from|in|of|on|through|to|with) )?(?:which|who (?:are|is|was|were) (?:the|these|those)|` + countedOut + `) (?:[^\s?]+ ){0,5}?(?:` +
	`addresses|apps?|assets?|banks?|blockchains?|brokers?|chains?|clients?|compan(?:y|ies)|custodians?|developers?|equities|exchanges?|firms?|funds?|institutions?|issuers?|labs?|makers?|models?|networks?|platforms?|projects?|protocols?|providers?|rollups?|stablecoins?|stocks?|teams?|tickers?|tokens?|venues?|wallets?)\b`)

// asksCounted is a question's opening by countedOut, whose what asks for names.
var asksCounted = regexp.MustCompile(`(?i)\b` + countedOut + `\b`)

// asksMore is what makes a question of which one of something else too, which
// a fact with no name may answer.
var asksMore = regexp.MustCompile(`(?i)\b(?:how|what|when|where|why|numbers?|date|day|version|share|percentage)\b`)

// offers is a question that names some of what it asks for, Bybit or Coinbase,
// so its own names may be the answer.
var offers = regexp.MustCompile(`\p{Lu}\S*,? or \p{Lu}|\be\.g\.|\b(?:such as|like|other than|besides|apart from|except)\b`)

// asksNames says question asks for names it does not offer, and for nothing
// else.
func asksNames(question string) bool {
	return asksWho.MatchString(question) && !asksMore.MatchString(asksCounted.ReplaceAllString(question, "")) && !offers.MatchString(question)
}

// writtenSmall are names written in small letters.
var writtenSmall = map[string]bool{"ether": true, "bitcoin": true, "gold": true, "silver": true, "oil": true}

// nobody are words with a capital that name no one of a kind.
var nobody = func() map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(`ai amm api app apps crypto dao defi etf etfs i id l1 l2 l2s nft nfts q1 q2 q3 q4 rwa rwas tvl usd utc web3
		january february march april may june july august september october november december
		jan feb mar apr jun jul aug sep sept oct nov dec
		monday tuesday wednesday thursday friday saturday sunday`) {
		out[w] = true
	}
	return out
}()

// nameless says that question asks for names and the fact f gives none it did
// not have itself, so f does not answer it, whatever the model ties to it:
// "users can send JPYSC to self-custody wallets" closed which wallets take it,
// report of 26 December 2026. In doubt it names one, since a right
// answer refused is lost: a line in the capitals of a headline does, and so
// does the first word of a sentence other news does not write small, see
// usage.everyday.
func nameless(question string, f store.Fact, written usage) bool {
	return asksNames(question) && namesNone(question, f, written)
}

// namesNone says f gives no name question does not have.
func namesNone(question string, f store.Fact, written usage) bool {
	asked := map[string]bool{}
	for _, w := range stories.Words(question) {
		asked[single(w)] = true
	}
	for line := range strings.Lines(f.Before + "\n" + f.Words() + "\n" + f.Quote) {
		words := strings.Fields(line)
		if headlined(words) {
			return false
		}
		first := true
		for _, w := range words {
			bare := bareWord(w)
			if bare == "" {
				continue
			}
			known := slices.ContainsFunc(stories.Words(bare), func(part string) bool { return asked[single(part)] })
			if !known && !nobody[strings.ToLower(bare)] && (atName(w) || nameLike(bare, first, written)) {
				return false
			}
			first = strings.ContainsAny(w[len(w)-1:], ".!?:")
		}
	}
	return true
}

// atName says the word w names an account, @rainbowdotme, as posts name an app.
func atName(w string) bool {
	return strings.HasPrefix(strings.TrimLeft(w, "(.\"“"), "@")
}

// nameLike says the bare word w may be a name: it has a capital, one that
// starts a sentence only where it is no word of the language, it is a name
// written small, see writtenSmall, or an address on a chain or a site, 0x6b17 or
// ether.fi.
func nameLike(w string, first bool, written usage) bool {
	r, _ := utf8.DecodeRuneInString(w)
	switch {
	case strings.HasPrefix(w, "0x"), writtenSmall[strings.ToLower(w)]:
		return true
	case unicode.IsUpper(r):
		return !first || !written.everyday(w)
	case inside(w):
		return true
	}
	name, end, dotted := strings.Cut(w, ".")
	return dotted && unicode.IsLetter(r) && len(name) > 1 && len(end) > 1
}

// headlined says most of the words of a line start with a capital, so a
// capital in it says nothing.
func headlined(words []string) bool {
	up, letters := 0, 0
	for _, w := range words {
		if r, _ := utf8.DecodeRuneInString(bareWord(w)); unicode.IsLetter(r) {
			letters++
			if unicode.IsUpper(r) {
				up++
			}
		}
	}
	return letters > 3 && up*10 > letters*6
}

// single is a word without the s of more than one.
func single(w string) string {
	if len(w) > 3 {
		return strings.TrimSuffix(w, "s")
	}
	return w
}
