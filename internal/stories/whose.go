package stories

import (
	"regexp"
	"slices"
	"strings"
)

// A right number given to the wrong thing is a wrong fact that reads like
// a right one. "@Securitize added $16.6 billion in tokenized assets" went
// out on 23 December 2026, and its source says "Securitize reports that
// tokenized assets added $16.6 billion", the whole market. The model reads
// over who only told a number, so Go doubts that by itself, see onlyTold.
// Everything else a number can be given to wrongly the fact check's look
// tells, see backed.go.

// numberLines is the sentences of sources that hold an amount of text. A
// whole line would let what it says of another number count for this one.
func numberLines(sources, text string) []string {
	want := amounts(text)
	if len(want) == 0 {
		return nil
	}
	return slices.DeleteFunc(Sentences(sources), func(s string) bool {
		has := amounts(s)
		return !slices.ContainsFunc(want, func(a amount) bool { return holds(has, a) })
	})
}

// linesBeside is the lines of sources to read right under text for whose
// its numbers are, numbersBeside at most. One that says who by name comes
// first. One that goes on from the sentence before it, "He has sold 29,850
// $ETH", says nothing of who, so it is read with that one where there is
// one: a quote of research stands alone.
func linesBeside(sources, text string) []string {
	want := amounts(text)
	if len(want) == 0 {
		return nil
	}
	var named, goesOn []string
	before := ""
	for _, s := range Sentences(sources) {
		has := amounts(s)
		if slices.ContainsFunc(want, func(a amount) bool { return holds(has, a) }) {
			words := nameWords(strings.TrimLeft(s, `-0123456789. `))
			switch {
			case len(words) == 0 || !slices.Contains(itself, words[0]) && words[0] != "this" && words[0] != "that":
				named = append(named, s)
			case before != "" && !strings.HasPrefix(s, "-"):
				named = append(named, before+" "+s)
			default:
				goesOn = append(goesOn, s)
			}
		}
		before = s
	}
	named = append(named, goesOn...)
	return named[:min(len(named), numbersBeside)]
}

// tells are the words by which a line says who gives a number, before
// what it is of.
const tells = `(?:says|said|reports|reported|counts|counted|estimates|estimated|finds|found|pegs|pegged|shows|showed|notes|noted|measures|measured|tracks|tracked|calculates|calculated)`

// tellerNamed is a line's teller, by its name, and the first words of
// what it tells, past the day it told it on.
var tellerNamed = regexp.MustCompile(`(?:^|[-.;:,"“”(] ?|\band )(@?\p{Lu}[\p{L}\p{N}&-]*(?: \p{Lu}[\p{L}\p{N}&-]*){0,3}) ` + tells +
	`(?:,? (?:on|in) [^"“”]{3,40}?(?:, \d{4})?,)? (?:that )?((?:[\p{L}\p{N}'’-]+ ?){1,2})`)

// tellsWord is one of tells alone.
var tellsWord = regexp.MustCompile(`^` + tells + `$`)

// itself are the words by which a teller speaks of itself.
var itself = []string{"it", "its", "it’s", "it's", "they", "their", "we", "our", "he", "his", "she", "her",
	"the company", "the firm", "the protocol", "the platform", "the exchange", "the network", "the project", "the bank", "the fund"}

// onlyTold says a line of lines tells that text gives a number to who only
// told it: text begins with the name of the line's teller and goes on to
// say it did, holds or lost something, where the line says the teller
// speaks of something else than itself. It is a doubt and no more: "Coinbase
// reported record revenue" is of its own.
func onlyTold(text string, lines []string) bool {
	said := nameWords(text)
	for _, line := range lines {
		for _, m := range tellerNamed.FindAllStringSubmatch(line, -1) {
			teller, of := nameWords(m[1]), nameWords(m[2])
			if len(of) == 0 || len(said) <= len(teller) || !slices.Equal(said[:len(teller)], teller) || tellsWord.MatchString(said[len(teller)]) {
				continue
			}
			if of[0] == teller[0] || slices.Contains(itself, of[0]) || slices.Contains(itself, strings.Join(of, " ")) {
				continue
			}
			return true
		}
	}
	return false
}

// nameWords is the words of text in lower case, without the @ of a tag,
// the marks around them and the 's of an owner.
func nameWords(text string) []string {
	words := strings.Fields(strings.ToLower(text))
	for i, w := range words {
		w = strings.Trim(w, `@.,:;"“”()`)
		words[i] = strings.TrimSuffix(strings.TrimSuffix(w, "’s"), "'s")
	}
	return words
}
