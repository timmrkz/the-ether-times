package research

import (
	"cmp"
	"iter"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// general are words a name may be made of that say nothing of which news
// a page is about: nearly every page research reads holds one. A story
// whose names are all general has no subject, and takes every page.
var general = stories.GeneralNames

// subject is what a story is about, as names a text can be looked
// through for: names are its own, see namesOf, and beside the others its
// items write often, see besideOf. plain are its own that are everyday
// words too, Swarm or Curve, so only a page that writes one as a name by
// itself is about it, see alone. loose are words of its headline that are only
// parts of other names, see usage.loose: they say of no page that it is about
// the story, and are kept to know a page they let in before, see
// state.disown. One that is an everyday word too is not, since a page may write
// it for its own sake.
type subject struct {
	names, plain, beside, loose []string
}

// ways is in how many of the texts the app keeps a word stands: small in
// small letters, capital with a capital, named as a name in a sentence, and
// alone as one by itself at least every other time, see namesIn.
type ways struct{ small, capital, named, alone int32 }

// usage is how a word is written in the texts the app keeps, see
// Archive.usage.
type usage func(word string) ways

// everyday says a word is one of the language, not a name: other news
// writes it in small letters about as often as with a capital, or more.
// World is, 96 to 32 in the archive of 22 December 2026, and Galaxy is
// not, 0 to 21. A word the archive does not know is none, nor is one
// with a capital inside, LlamaLend, whoever writes it small.
func (u usage) everyday(word string) bool {
	if u == nil {
		return false
	}
	w := u(word)
	return w.small >= seldom && w.small*2 >= w.capital
}

// name says other news knows a word as a name.
func (u usage) name(word string) bool {
	if u == nil {
		return false
	}
	return u(word).capital >= seldom && !u.everyday(word)
}

// loose says a word is hardly ever more than a part of names: the ERC of
// ERC-8004, the Act of the CLARITY Act, the Bank of the Bank of Japan. A page
// that has it may be about any of them: for a story on one draft ERC every
// page on any ERC was its own, and the motive of ERC-8547 was told as the
// reason of it. In the report of 27 December 2026 ERC stood by itself on
// 11 % of the pages that name it, EIP on 10 %, Act on 6 %, South on none, and
// BNB on 26 %, Korea on 31 %, Aave on 44 %, Coinbase on 78 %.
func (u usage) loose(word string) bool {
	if u == nil {
		return false
	}
	w := u(word)
	return w.named >= oftenNamed && w.alone*6 < w.named
}

// inside says a word has a capital after its first letter, and small
// letters too.
func inside(word string) bool {
	_, n := utf8.DecodeRuneInString(word)
	return strings.ContainsFunc(word[n:], unicode.IsUpper) && strings.ContainsFunc(word, unicode.IsLower)
}

// seldom is the texts a word is in at least to say how it is written, and
// oftenNamed those it is a name in to say whether it is ever one alone.
const (
	seldom     = 2
	oftenNamed = 20
)

// namesIn are the words text writes as names, with a capital, in its
// sentences, and whether each stands by itself there, with no name at its
// side and none it is of, the Bank of Japan. A name with a number on it,
// ERC-8004, is its first part's, not by itself, and neither is a kind of
// thing, this ERC. A headline writes every word
// with a capital, so what reads like one says nothing, nor does the first
// word of a sentence.
func namesIn(text string) iter.Seq2[string, bool] {
	return func(yield func(string, bool) bool) {
		words := make([]string, 0, 64)
		for line := range strings.Lines(text) {
			for w := range strings.FieldsSeq(line) {
				words = append(words, w)
				if strings.IndexByte(".!?:;", w[len(w)-1]) < 0 {
					continue
				}
				if !namesOfSentence(words, yield) {
					return
				}
				words = words[:0]
			}
			if !namesOfSentence(words, yield) {
				return
			}
			words = words[:0]
		}
	}
}

// namesOfSentence yields the names of one sentence, see namesIn, and says
// whether more are wanted.
func namesOfSentence(words []string, yield func(string, bool) bool) bool {
	capitals := 0
	for _, w := range words {
		if capital(w) {
			capitals++
		}
	}
	if len(words) < sentenceLeast || capitals*2 > len(words) {
		return true
	}
	// The first word has its capital either way, so it is no name at the
	// side of another.
	at := func(i int) bool { return i > 0 && i < len(words) && capital(words[i]) }
	for i := 1; i < len(words); i++ {
		if !at(i) {
			continue
		}
		bare := bareWord(words[i])
		if name, number, ok := strings.Cut(bare, "-"); ok && number != "" && strings.Trim(number, "0123456789") == "" {
			if !yield(name, false) {
				return false
			}
			continue
		}
		beside := at(i-1) && !strings.HasSuffix(words[i-1], ",") || kindOf[words[i-1]]
		// A comma, or what else stands after a name, ends it.
		if !beside && strings.HasSuffix(words[i], bare) {
			beside = at(i+1) || i+1 < len(words) && words[i+1] == "of" && (at(i+2) || i+2 < len(words) && words[i+2] == "the" && at(i+3))
		}
		if !yield(bare, !beside) {
			return false
		}
	}
	return true
}

// kindOf are the words before one that is a kind of thing and no name of one:
// this ERC, an ETF.
var kindOf = map[string]bool{"a": true, "an": true, "another": true, "any": true, "each": true, "every": true, "no": true, "this": true}

// capital says the first letter or digit of w is a capital.
func capital(w string) bool {
	for _, r := range w {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.IsUpper(r)
		}
	}
	return false
}

// sentenceLeast is the words a sentence has at least to say how it writes
// its names.
const sentenceLeast = 5

// subjectOf is the subject of a story from its headline and its items'
// text, finding for one told from a dashboard's numbers, and written how
// other news writes a word. It is worked out in Go, so it costs the
// model nothing.
func subjectOf(headline, text string, finding bool, written usage) subject {
	s := namesOf(headline, text, finding, written)
	s.beside = besideOf(append(slices.Clone(s.names), s.plain...), text, written)
	return s
}

// Names is who and what a headline is about, as its items' text writes
// them, finding for one told from a dashboard's numbers: Aave, Glamsterdam,
// none for a headline that names nobody. Of a name of two words each stands
// by itself too, Tornado Cash and Tornado, but for the general ones. first is
// a first word that may be one, "" for none: nothing says it is but its
// capital, which it has either way, and a text that never writes it small.
// Lido pauses staking and Deposits at Aave double both have one.
func Names(headline, text string, finding bool) (names []string, first string) {
	_, first = properIn(strings.Fields(headline), headline, text, nil)
	names = slices.DeleteFunc(namesOf(headline, text, finding, nil).names, func(n string) bool { return n == first })
	if !specific(first) {
		first = ""
	}
	return names, first
}

// subjectIn is the subject of the headline, and when that names nothing,
// as a post that says new borrows have been paused, what the items name:
// the title of the first, the story's own, then the titles of the
// others, each with a name the first says too, and last the first's own
// words, see subjectOfPost. A story left with no subject took every page
// of the archive that shares a word with it, and told their news.
func subjectIn(headline string, items []store.Item, text string, finding bool, written usage) subject {
	s := subjectOf(withoutLinks(headline), text, finding, written)
	if !s.none() || len(items) == 0 {
		return s
	}
	if s = subjectOf(withoutLinks(items[0].Title), text, finding, written); !s.none() {
		return s
	}
	var out subject
	head := items[0].Title + "\n" + items[0].OneLine() + "\n" + poster(items[0])
	for _, it := range items[1:] {
		o := subjectOf(withoutLinks(it.Title), text, finding, written)
		if slices.ContainsFunc(slices.Concat(o.names, o.plain), func(term string) bool { return mentioned(head, term) > 0 }) {
			out.names, out.plain, out.beside = append(out.names, o.names...), append(out.plain, o.plain...), o.beside
		}
	}
	if !out.none() {
		return out
	}
	return subjectOfPost(items[0], text, written)
}

// subjectOfPost is what an item is about by its own words. The headline
// of a post is only its first ones, cut before it named the one it tells
// of: "Ethereum node operators download client software and trust that it
// matches the public source …" went on to @mab_xyz, and 26 of the 30
// facts research kept of it were of other news, issue 553. So its first
// lines are read as a headline is, with the accounts it names and the
// one who posted it, who tells of their own work as we do. A name it
// gives only as an example, "clients, including Geth", is left out.
func subjectOfPost(it store.Item, text string, written usage) subject {
	words := strings.Fields(withoutExamples(withoutLinks(oneLine(it.Text, maxItemTold))))
	// No word of it is guessed a name for its capital alone, as a
	// headline's first is, so a sentence ends before it.
	s := namesOf("so. "+strings.Join(words, " "), text, true, written)
	for _, w := range words {
		if bare := bareWord(w); utf8.RuneCountInString(bare) >= shortest && specific(bare) && (strings.HasPrefix(strings.TrimLeft(w, "(.\"\u201c"), "@") || numbered(bare)) {
			s.names = append(s.names, bare)
		}
	}
	if by := poster(it); utf8.RuneCountInString(by) >= shortest && !allGeneral(by) {
		s.names = append(s.names, by)
	}
	slices.Sort(s.names)
	s.names = slices.Compact(s.names)
	s.beside = besideOf(append(slices.Clone(s.names), s.plain...), text, written)
	return s
}

// poster is the account an item was posted by, by its own name where the
// source gave one, empty for what is no post.
func poster(it store.Item) string {
	if it.Kind != "post" && it.Kind != "cast" {
		return ""
	}
	return strings.TrimPrefix(cmp.Or(it.Name, it.Author), "@")
}

// numbered says w is a name in small letters by its make, parts and a
// number, orb-devnet-1.
func numbered(w string) bool {
	first, _ := utf8.DecodeRuneInString(w)
	last, _ := utf8.DecodeLastRuneInString(w)
	return unicode.IsLetter(first) && unicode.IsDigit(last) && strings.Count(w, "-") > 1
}

// withoutLinks is text without its links: the t.co link a post was cut
// at is no name, and nothing else names it.
func withoutLinks(text string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(text), func(w string) bool { return strings.Contains(w, "://") }), " ")
}

// withoutExamples is text without the names listed after a word that
// says they are examples, "like" only after a comma, since "it looks
// like Morpho was hit" is about Morpho.
func withoutExamples(text string) string {
	var out []string
	listed, last, comma := false, "", false
	for w := range strings.FieldsSeq(text) {
		bare := bareWord(w)
		low := strings.ToLower(bare)
		switch {
		case low == "including" || low == "like" && comma || low == "as" && last == "such":
			listed = true
		case listed && (low == "and" || low == "or" || low == "&" || bare != low || strings.Contains(w, "@")):
			last = low
			continue
		default:
			listed = false
		}
		out, last, comma = append(out, w), low, strings.HasSuffix(w, ",")
	}
	return strings.Join(out, " ")
}

// subjectOfTerms is what a question of the note is about, by its terms.
func subjectOfTerms(terms []string, written usage) subject {
	var s subject
	firm := func(t string) bool { return !written.loose(t) }
	for _, t := range terms {
		// Beside another term a loose one says nothing, see usage.loose.
		if !firm(t) && slices.ContainsFunc(terms, firm) {
			continue
		}
		if written.everyday(t) {
			s.plain = append(s.plain, t)
		} else {
			s.names = append(s.names, t)
		}
	}
	return s
}

// none says the headline names nothing, so what the story is about is
// not known and any text may be about it.
func (s subject) none() bool { return len(s.names) == 0 && len(s.plain) == 0 }

// short is the letters a text has at most to be about what it names
// once, a post, and long the times a longer one names it. A news site
// ends its pages on the headlines of other news, so an article on
// Cardano named the Russian Duma once.
const (
	short = 1500
	long  = 2
)

// in says a page is about what the story is: its title or its link names
// it, or its text does, once in a short text and more in a long one, by
// one of its names, or by two of those beside them.
func (s subject) in(title, link, text string) bool {
	head, times := title+"\n"+link, long
	if len(text) <= short {
		times = 1
	}
	if slices.ContainsFunc(s.names, func(term string) bool { return mentioned(head, term) > 0 || mentioned(text, term) >= times }) {
		return true
	}
	if slices.ContainsFunc(s.plain, func(term string) bool {
		return linked(link, term) || alone(title, term) > 0 || alone(text, term) >= times
	}) {
		return true
	}
	beside := 0
	for _, term := range s.beside {
		if mentioned(head, term) > 0 || mentioned(text, term) >= times {
			beside++
		}
	}
	return beside > 1
}

// named says text names what the story is about at all, by one of its
// names or of its plain ones written as a name by itself.
func (s subject) named(text string) bool {
	return slices.ContainsFunc(s.names, func(term string) bool { return mentioned(text, term) > 0 }) ||
		slices.ContainsFunc(s.plain, func(term string) bool { return alone(text, term) > 0 })
}

// beyond is s without the names of lists, the lists of a dashboard the story was
// told from, where it names somebody beside them: USTB climbs in the fees of RWA,
// and no page about USTB has to say RWA. A story of a whole list is about that.
func (s subject) beyond(lists string) subject {
	of := func(name string) bool { return mentioned(lists, name) > 0 }
	out := s
	out.names, out.plain = slices.DeleteFunc(slices.Clone(s.names), of), slices.DeleteFunc(slices.Clone(s.plain), of)
	if out.none() {
		return s
	}
	return out
}

// missing is whom told, the story's headline and items, writes most, the
// aboutMost of them, and text never names. A headline names more than whom it is
// about, a venue or a partner thanked, and that a page leaves one of those out
// says nothing. Nor does one that leaves out an account in small letters,
// @titanbuilderxyz, which news calls by its name, or the word a headline opens
// with, "Active addresses". A name and its parts are one: a page that says Buterin
// names Vitalik Buterin. A word told writes small as well, the Bug of a headline
// that has every word with a capital, a page may write small too. It is never nil, see store.Fact.Unnamed.
func (s subject) missing(text, told string) []string {
	var all []whom
	terms := slices.Compact(slices.Sorted(slices.Values(slices.Concat(s.names, s.plain))))
	slices.SortStableFunc(terms, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	for _, name := range terms {
		i := slices.IndexFunc(all, func(a whom) bool { return names(a.names[0], name) })
		if i < 0 {
			if name == strings.ToLower(name) || opens(told, name) {
				continue
			}
			i = len(all)
			all = append(all, whom{})
		}
		all[i].names = append(all[i].names, name)
		all[i].told = max(all[i].told, s.count(told, name))
	}
	slices.SortStableFunc(all, func(a, b whom) int { return cmp.Compare(b.told, a.told) })
	out := []string{}
	for _, a := range all[:min(len(all), aboutMost)] {
		if !slices.ContainsFunc(a.names, func(name string) bool { return s.writes(text, told, name) }) {
			out = append(out, a.names...)
		}
	}
	return out
}

// has says name is one of s.
func (s subject) has(name string) bool {
	return slices.Contains(s.names, name) || slices.Contains(s.plain, name)
}

// count is how often text writes name, one of s.
func (s subject) count(text, name string) int {
	if slices.Contains(s.names, name) {
		return mentioned(text, name)
	}
	return alone(text, name)
}

// writes says text writes name, one of s, small where told does too, see missing.
func (s subject) writes(text, told, name string) bool {
	low := strings.ToLower(name)
	small := func(text string) bool {
		return low != name && slices.ContainsFunc(strings.Fields(text), func(w string) bool { return bareWord(w) == low })
	}
	return s.count(text, name) > 0 || small(told) && small(text)
}

// whom is one a story is about, by every name of it, the longest first, and how
// often the story writes the one it writes most.
type whom struct {
	names []string
	told  int
}

// opens says name is one word with a capital at its front alone, which text
// writes only where a sentence begins, so nothing tells it from any other word.
func opens(text, name string) bool {
	r, size := utf8.DecodeRuneInString(name)
	if !unicode.IsUpper(r) || name[size:] != strings.ToLower(name[size:]) || strings.Contains(name, " ") {
		return false
	}
	fields := strings.Fields(text)
	for i := 1; i < len(fields); i++ {
		if last, _ := utf8.DecodeLastRuneInString(fields[i-1]); bareWord(fields[i]) == name && (last == ',' || unicode.IsLetter(last) || unicode.IsDigit(last)) {
			return false
		}
	}
	return true
}

// aboutMost is how many names a story is taken to be about, see missing.
const aboutMost = 2

// mentioned is how often text names term, or one of what term names many
// of, a headline's "Tokenized Stocks" one stock on a page, or the land of
// a people, the Russian Duma's Russia and South Korean banks' South Korea.
func mentioned(text, term string) int {
	n := named(text, term)
	if one := strings.TrimSuffix(term, "s"); one != term {
		n = max(n, named(text, one))
	}
	if strings.HasSuffix(term, "ian") || strings.HasSuffix(term, "ean") {
		n += named(text, strings.TrimSuffix(term, "n"))
	}
	return n
}

// linked says a part of the address between its dots and slashes is
// term: lighter.xyz and /protocol/lighter are Lighter's, and
// /swarm-entropy-framework is not Swarm's.
func linked(link, term string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(link, func(r rune) bool { return strings.ContainsRune("./?=&#:", r) }), func(part string) bool {
		return strings.EqualFold(part, term)
	})
}

// alone is how often text writes term as a name by itself, with its
// capital and no other name's word at its side: the Swarm Entropy
// Framework is not Swarm, nor is a swarm of agents.
func alone(text, term string) int {
	n := 0
	fields := strings.Fields(text)
	named := func(i int) bool { return i >= 0 && i < len(fields) && capital(fields[i]) }
	for i, w := range fields {
		if bareWord(w) == term && !named(i-1) && !named(i+1) {
			n++
		}
	}
	return n
}

// run is words a headline writes as names side by side. place says it
// names the chain something is on.
type run struct {
	words []string
	place bool
}

// namesOf is the names a story is about: those its headline holds
// that its items' text writes as a name, together where the headline
// writes them together, Tornado Cash, and each alone but for the general
// ones. One that is an everyday word elsewhere, see usage.everyday, is
// in plain, and only where no other name is at its side: World Chain is
// not the World of World Liberty Financial. A chain it only says
// something is on is left out beside other names: a hack on Base is not
// about Base. None for a headline with none.
func namesOf(headline, text string, finding bool, written usage) subject {
	fields := strings.Fields(headline)
	proper, guess := properIn(fields, headline, text, written)
	var own, places subject
	for _, r := range runsOf(fields, proper) {
		to := &own
		if r.place {
			to = &places
		}
		if len(r.words) > 1 && slices.ContainsFunc(r.words, specific) {
			to.names = append(to.names, strings.Join(r.words, " "))
		}
		for _, w := range r.words {
			switch {
			case utf8.RuneCountInString(w) < shortest || !specific(w):
			case written.loose(w):
				to.loose = append(to.loose, w)
			case !written.everyday(w):
				to.names = append(to.names, w)
			case !slices.ContainsFunc(r.words, func(o string) bool { return o != w && specific(o) }):
				// Swarm by itself, and Curve Finance is Curve.
				to.plain = append(to.plain, w)
			}
		}
	}
	for _, w := range fields {
		if name := handle(w); name != "" {
			own.names = append(own.names, name)
		}
	}
	own.plain = slices.DeleteFunc(own.plain, func(w string) bool { return w == guess })
	if len(own.names) == 1 && own.names[0] == guess {
		own.names = nil
	}
	// A story that has no name but loose ones is about those, and not about
	// the chain it is on: a new ERC on Base is no news of Base.
	if own.none() && len(own.loose) == 0 {
		own = places
	}
	if own.none() {
		own.names = slices.Clone(own.loose)
	}
	own.loose = slices.DeleteFunc(own.loose, func(w string) bool { return written.everyday(w) || slices.Contains(own.names, w) })
	// What a finding counts, weekly transactions, is counted of every
	// chain, so it is no topic.
	if !finding && !own.none() {
		own.names = append(own.names, topics(opening(fields, proper, written), text)...)
	}
	return own
}

// properIn are the words of a headline that are names, as its items'
// text writes them, see properNames. The first word of a sentence has
// its capital either way. It is a name when other news knows it as one,
// or when it is a sign in capitals, RARI. The headline's first is one too
// when the items never write it small, but then a guess, so never the
// only name of the story.
func properIn(fields []string, headline, text string, written usage) (proper map[string]bool, guess string) {
	proper = properNames(text + "\n" + headline)
	low, opens, first := small(text), true, true
	for _, w := range fields {
		bare := bareWord(w)
		if bare == "" {
			continue
		}
		r, _ := utf8.DecodeRuneInString(bare)
		if opens && unicode.IsUpper(r) && !proper[bare] {
			if written.name(bare) || sign(bare, headline) {
				proper[bare] = true
			} else if first && !low[strings.ToLower(bare)] {
				proper[bare], guess = true, bare
			}
		}
		opens, first = strings.ContainsAny(w[len(w)-1:], ".!?:"), false
	}
	return proper, guess
}

// runsOf are the names of a headline's words, those in proper, each with
// the words beside it.
func runsOf(fields []string, proper map[string]bool) []run {
	var runs []run
	var now []string
	// on says the names that follow are the chains something is on.
	on := false
	end := func() {
		if len(now) > 0 {
			on = on && len(stories.ChainsNamed("on "+strings.Join(now, " "))) > 0
			runs = append(runs, run{words: now, place: on})
		}
		now = nil
	}
	for _, w := range fields {
		bare := bareWord(w)
		if proper[bare] {
			now = append(now, bare)
		} else {
			end()
			switch strings.ToLower(bare) {
			case "on":
				on = true
			case "and", "":
			default:
				on = false
			}
		}
		// A comma or a full stop after a name ends it.
		if !strings.HasSuffix(w, bare) {
			end()
		}
	}
	end()
	return runs
}

// opening is the words of a headline before its first name that is no
// everyday word.
func opening(fields []string, proper map[string]bool, written usage) string {
	var out []string
	for _, w := range fields {
		bare := bareWord(w)
		if proper[bare] && !written.everyday(bare) {
			break
		}
		out = append(out, bare)
	}
	return strings.Join(out, " ")
}

// handle is the name in the handle of an account, the Succinct of
// @SuccinctLabs, empty for any other word or a handle without one.
func handle(w string) string {
	bare := bareWord(w)
	i := strings.LastIndexFunc(bare, unicode.IsUpper)
	if !strings.Contains(w, "@") || i < shortest || specific(bare[i:]) {
		return ""
	}
	return bare[:i]
}

// allGeneral says a name is made of general words alone.
func allGeneral(name string) bool { return !slices.ContainsFunc(strings.Fields(name), specific) }

// specific says a word of a name is no general one.
func specific(w string) bool { return !general[strings.ToLower(w)] }

// sign says w is written in capitals in a headline that is not: the sign
// of a token, or letters that stand for a name.
func sign(w, headline string) bool {
	return utf8.RuneCountInString(w) >= shortest && w == strings.ToUpper(w) && specific(w) &&
		strings.ContainsFunc(w, unicode.IsLetter) && len(strings.FieldsFunc(headline, func(r rune) bool { return !unicode.IsLower(r) })) > 1
}

// shortest is the letters a name has at least to stand alone, and often
// how many times the items write a name for it to stand beside the
// story's own, see besideOf.
const (
	shortest = 3
	often    = 3
)

// besideOf are the other names the items' text writes at least often
// times and never small, the coin of a story whose headline only says a
// coin lost its peg. One of them alone says little, since pages about
// other news name the same exchange or judge, so a page has to name two. A
// loose word says nothing even so, see usage.loose.
func besideOf(own []string, text string, written usage) []string {
	low := small(text)
	count := map[string]int{}
	for _, w := range strings.Fields(text) {
		count[bareWord(w)]++
	}
	var out []string
	for _, w := range slices.Sorted(maps.Keys(properNames(text))) {
		l := strings.ToLower(w)
		known := func(term string) bool { return names(term, w) }
		if count[w] < often || utf8.RuneCountInString(w) < shortest || general[l] || low[l] || written.loose(w) || slices.ContainsFunc(own, known) || slices.ContainsFunc(out, known) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// small are the words text writes in small letters.
func small(text string) map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsFuncSeq(text, notLetter) {
		if w == strings.ToLower(w) {
			out[w] = true
		}
	}
	return out
}

// topics are the pairs of plain words side by side in the opening of a
// headline, before its first name, that its items say at least twice,
// tokenized stocks: such a story is about those, whatever it names later.
func topics(opening, text string) []string {
	low := strings.ToLower(text)
	var out []string
	last := ""
	for _, w := range strings.Fields(strings.ToLower(opening)) {
		if utf8.RuneCountInString(w) < 4 || strings.ContainsFunc(w, notLetter) {
			last = ""
			continue
		}
		if pair := last + " " + w; last != "" && strings.Count(low, pair) > 1 {
			out = append(out, pair)
		}
		last = w
	}
	return out
}

func notLetter(r rune) bool { return !unicode.IsLetter(r) }

// bareWord is w without the marks around it and the 's after it.
func bareWord(w string) string {
	w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, s := range []string{"'s", "\u2019s", "'S", "\u2019S"} {
		w = strings.TrimSuffix(w, s)
	}
	// SEC-tracked is of the SEC.
	if name, rest, ok := strings.Cut(w, "-"); ok && rest != "" && unicode.IsLower([]rune(rest)[0]) && utf8.RuneCountInString(name) > 1 && strings.ToUpper(name) == name && !strings.ContainsFunc(name, notLetter) {
		return name
	}
	return w
}

// properNames are the words text writes as a name: in capitals inside a
// sentence, or with a capital after its first letter, bopAMM. The first
// word of a sentence is none by its capital, and nor is any word of a
// line that writes most of its words so, a headline in title case or a
// post in capitals.
func properNames(text string) map[string]bool {
	out := map[string]bool{}
	for line := range strings.Lines(text) {
		fields := strings.Fields(line)
		if headlined(fields) {
			continue
		}
		first := true
		for _, w := range fields {
			bare := bareWord(w)
			r, _ := utf8.DecodeRuneInString(bare)
			switch {
			case bare == "":
			case unicode.IsDigit(r):
			case !first && unicode.IsUpper(r):
				out[bare] = true
			case inside(bare):
				out[bare] = true
			}
			if bare != "" {
				first = strings.ContainsAny(w[len(w)-1:], ".!?:")
			}
		}
	}
	return out
}
