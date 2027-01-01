package grammar

// Hung is a word of a sentence and what it hangs on: the act of its clause, the thing it says
// more of, the word it belongs to.
type Hung struct {
	// From and To are the bytes of the sentence it stands at.
	From, To int
	Text     string
	// Kind is its kind, NOUN, VERB, and As what it is to the word at On, nsubj for who does it,
	// by the names of Universal Dependencies. On is -1 for the word the sentence hangs on.
	Kind, As string
	On       int
}

// Hang is a sentence as its words, each hung on another. None for one that is too long to read.
func Hang(sentence string) []Hung {
	w := words(sentence)
	if len(w) == 0 || len(w) > MostWords {
		return nil
	}
	t := weights().read(plainWords(w), &taker{})
	out := make([]Hung, len(w))
	for i := range w {
		out[i] = Hung{From: w[i].from, To: w[i].to, Text: w[i].text, Kind: t.tags[i], As: t.labels[i], On: t.heads[i]}
		if t.heads[i] >= len(w) {
			out[i].On = -1
		}
	}
	return out
}
