package grammar

import "slices"

// According is whom a sentence says it has it from by its "according to", each thing by
// its words: what stands behind it, whose that is, whom it comes from and who did it, so
// "BETINT" and "report" of "according to BETINT's report" and "data" and "Arkham" of
// "according to data from Arkham". said is that it has one, whoever that is. It is read off
// how the words hang and not off a fact's places, since the "according to" at a sentence's
// end speaks of all of it and hangs on whichever word stands nearest.
func According(sentence string) (from [][]Word, said bool) {
	for w := range slices.Chunk(words(sentence), MostWords) {
		k := &taker{}
		t := weights().read(plainWords(w), k)
		t.names = nameChances(w, k)
		seen := make([]bool, len(w))
		var take func(i int)
		take = func(i int) {
			if seen[i] || t.day(i) {
				return
			}
			seen[i] = true
			if t.head(i) {
				var thing []Word
				for _, j := range t.span(i) {
					thing = append(thing, Word{Text: w[j].text, From: w[j].from, To: w[j].to, Name: t.names[j]})
				}
				from = append(from, thing)
			}
			for _, c := range t.kids[i] {
				switch t.labels[c] {
				case "nmod:poss", "obl:agent", "acl", "acl:relcl", "appos", "conj":
					take(c)
				case "nmod", "obl":
					if is(t.preposition(c), "of", "from", "by") {
						take(c)
					}
				}
			}
		}
		for i := range t.words {
			said = said || is(t.words[i], "according")
			if t.preposition(i) == "according" {
				take(i)
			}
		}
	}
	return from, said
}
