package runes

import (
	"slices"
	"strings"
	"unicode"
)

// NotEnglish says text is surely in another language than English: over
// a third of its letters are of another script, or it says the small words
// of another language, "der", "que", "için", more than twice as often as
// English ones. Of a text too short to tell, a list of names or numbers,
// or one in a language whose words it does not know, it says no, since
// what is left out for its language is not seen again. Links, handles,
// hashtags and tickers say nothing of the language.
//
// Tried on the 6,265 items and pages the report of 26 December 2026
// held, it named 7, and none of them was English.
func NotEnglish(text string) bool {
	var latin, foreign, words, english int
	var said [len(smallWords)]tally
	count := func(w string) {
		for _, r := range w {
			switch {
			case r <= unicode.MaxASCII:
				if r|0x20 >= 'a' && r|0x20 <= 'z' {
					latin++
				}
			case !unicode.IsLetter(r):
			case unicode.Is(unicode.Latin, r):
				latin++
			case !unicode.Is(unicode.Common, r):
				foreign++
			}
		}
		w, ok := wordOf(w)
		if !ok {
			return
		}
		words++
		in := languages[w]
		if in&inEnglish != 0 {
			english++
		}
		for l := 0; in != 0 && l < len(said); l++ {
			switch {
			case in&(1<<l) == 0:
			case in&inEnglish != 0:
				said[l].shared++
			default:
				said[l].add(w)
			}
		}
	}
	for w := range strings.FieldsFuncSeq(text, IsSpace) {
		// Chinese and Japanese put no space before or after a link or a
		// handle, so only its own letters are left out, never the
		// sentence it runs into.
		if strings.ContainsAny(w[:1], "@#$") {
			w = strings.TrimLeftFunc(w[1:], func(r rune) bool { return r <= unicode.MaxASCII })
		}
		if i := strings.Index(w, "://"); i >= 0 {
			count(strings.TrimRightFunc(w[:i], func(r rune) bool { return r <= unicode.MaxASCII }))
			w = strings.TrimLeftFunc(w[i:], func(r rune) bool { return r <= unicode.MaxASCII })
		}
		count(w)
	}
	if foreign >= 10 && 2*foreign > latin {
		return true
	}
	for _, t := range said {
		if t.different == len(t.first) && t.n > 2*(english-t.shared) && 10*t.n >= words {
			return true
		}
	}
	return false
}

// tally is how often a text says the small words of one language, and
// the first few different ones: one word said often is a name. shared is
// how often it says one that English has too, like the Polish "do" and
// "to", which tells neither language from the other.
type tally struct {
	n, different, shared int
	first                [3]string
}

func (t *tally) add(w string) {
	t.n++
	if t.different < len(t.first) && !slices.Contains(t.first[:t.different], w) {
		t.first[t.different] = w
		t.different++
	}
}

// wordOf is w in small letters without what stands around it, and up to
// its apostrophe, and whether it is a word: letters and hyphens alone, so
// no hash, version or amount.
func wordOf(w string) (string, bool) {
	other := func(r rune) bool { return !unicode.IsLetter(r) }
	w = strings.TrimFunc(w, other)
	if i := strings.IndexAny(w, "'’"); i > 0 {
		w = w[:i]
	}
	if w == "" || strings.ContainsFunc(w, func(r rune) bool { return other(r) && r != '-' }) {
		return "", false
	}
	return strings.ToLower(w), true
}

// inEnglish marks a small word of English in languages, whose other bits
// are the places in smallWords.
const inEnglish = 1 << 31

// languages is each small word with the languages that say it.
var languages = func() map[string]uint32 {
	out := map[string]uint32{}
	for l, words := range smallWords {
		for _, w := range strings.Fields(words) {
			out[w] |= 1 << l
		}
	}
	for _, w := range strings.Fields(englishWords) {
		out[w] |= inEnglish
	}
	return out
}()

// englishWords is the words English says most, and those of other
// languages below that an English post on crypto says as often, "I do", "a
// mint", "a pro account".
const englishWords = "the of and to in for is on that with as are by from it be has have at an was will this or its their which not i a do no may care mint pro"

// smallWords is the words a text of each language can hardly do without,
// of the languages in Latin letters that crypto is written in most. Those
// in other letters are told by their script.
var smallWords = [...]string{
	// German
	"der die das und ist nicht mit für von den dem ein eine zu auf im sich auch werden bei wie über aus nach sind oder durch einen",
	// French
	"le la les des et est une un du pour dans que qui sur pas avec au par plus ce sont aux cette",
	// Spanish
	"el la los las de que y en un una por con para del se es su al como más lo este",
	// Portuguese
	"o os de que e em um uma para com não do da dos das no na por mais se ao foi sua",
	// Italian
	"il di che e la per un una in del della con non sono gli le dei si alla nel più",
	// Dutch
	"de het een en van dat op te voor met niet zijn aan door ook naar uit bij worden",
	// Swedish
	"och att det som en på är av för den med till inte ett har från om kan",
	// Danish and Norwegian
	"og at det som en på er af for den med til ikke et har fra om kan",
	// Polish
	"i w na z do się nie że jest to o od po dla jak przez oraz są",
	// Czech
	"a v na se je že s z do o k pro jako jsou od nebo který",
	// Romanian
	"și în de la cu pe din pentru că nu este un o a care mai sunt",
	// Hungarian
	"a az és hogy nem egy is van meg ez csak volt mint vagy",
	// Turkish
	"ve bir bu için ile da de olarak çok daha olan gibi kadar sonra",
	// Indonesian and Malay
	"yang dan di untuk dengan ini dari pada adalah dalam akan tidak ke atau itu",
	// Vietnamese
	"và của là các cho có được trong một không với những này đã",
	// Tagalog
	"ang ng sa mga na ay para at ito hindi kung may",
}
