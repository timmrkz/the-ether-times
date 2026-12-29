// Package grammar takes a sentence apart: which word is a name and which a
// verb, what hangs on what, and from that what a question asks for, of what,
// who does it and to whom. It asks no language model. It is a small parser in
// plain Go with its weights in the program, model.bin, and it takes less than a
// millisecond, so it can be asked of every question and every sentence the app
// keeps.
//
// It is right about most questions and not about all, so it says which parts it is
// in doubt about, in Parts.Unsure, and the whole question always stays beside its
// parts.
//
// The parser is an arc-hybrid one with averaged perceptrons, after Matthew
// Honnibal's "Parsing English in 500 lines of Python". How its weights are made,
// and from which texts, is in the package teach under this one.
package grammar

// MostWords is the most words of a text that are read. A question is never
// that long, and what is longer has no parts.
const MostWords = 120

// Parts is a question taken apart. Each part is a phrase of the question
// itself, without the phrases that hang on it, and empty where the question
// has none.
type Parts struct {
	// Kind is how it asks: what, which, who, whose, whom, when, where, why,
	// how, how much, or yes for a question that yes or no answers.
	Kind string `json:"kind,omitempty"`
	// Asked is what the answer is, "requirements" in "What requirements does
	// HMRC set for smart contracts", empty where the kind says it already.
	Asked string `json:"asked,omitempty"`
	// Of is what Asked is of, or whose it is.
	Of string `json:"of,omitempty"`
	// Verb is what is done, as it stands in the question.
	Verb string `json:"verb,omitempty"`
	// Doer does it and Object has it done to it, whichever comes first.
	Doer   string `json:"doer,omitempty"`
	Object string `json:"object,omitempty"`
	// Rest is everything else the question names.
	Rest []string `json:"rest,omitempty"`
	// Unsure names the parts the parser is in doubt about, by their names in
	// JSON. About half of these are right all the same, of the others 9 of 10.
	Unsure []string `json:"unsure,omitempty"`
}

// Apart takes a question apart.
func Apart(question string) Parts { return weights().Apart(question) }

// Apart takes a question apart with the weights of m, the first where a text
// joins two.
func (m *Model) Apart(question string) Parts {
	all := words(question)
	if len(all) == 0 || len(all) > MostWords {
		return Parts{}
	}
	halves, _ := m.halves(all)
	w := plainWords(halves[0])
	k := &taker{}
	return m.sure(w, k, m.read(w, k).apart())
}
