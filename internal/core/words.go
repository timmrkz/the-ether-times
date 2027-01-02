package core

import (
	"math"
	"strings"

	"ethertimes/internal/grammar"
)

// A Word is one of the Words of a Vocabulary.
type Word uint32

// Vocabulary is every word once, and what hearing it in its lines told of it. Whatever reads, ties, lights or practises
// with words takes them from here, so a word is counted once and weighs the same everywhere.
type Vocabulary struct {
	// Words are spelled as they are most often written inside a sentence, and Heard is how often each was.
	Words []string
	Heard []float32

	all, lines float32
	word       map[string]Word
	spelled    []map[string]int
	// close is how often each word was written onto the one before it, "%", and onto the one behind it, "$".
	close [][2]float32
	// joined is how much oftener two words were written onto one another than with a space between, where either is ever
	// written onto another, and ends how often a word was the last of a sentence.
	joined map[[2]Word]int32
	ends   []float32
}

func newVocabulary() *Vocabulary {
	return &Vocabulary{word: map[string]Word{}, joined: map[[2]Word]int32{}}
}

// At is the node of a word, made where there is none.
func (v *Vocabulary) At(spelled string) Word {
	key := strings.ToLower(spelled)
	u, ok := v.word[key]
	if !ok {
		u = Word(len(v.Words))
		v.word[key] = u
		v.Words, v.Heard, v.spelled = append(v.Words, spelled), append(v.Heard, 0), append(v.spelled, map[string]int{})
		v.close, v.ends = append(v.close, [2]float32{}), append(v.ends, 0)
	}
	return u
}

// Find is the node of a word, if there is one.
func (v *Vocabulary) Find(spelled string) (Word, bool) {
	u, ok := v.word[strings.ToLower(spelled)]
	return u, ok
}

// Says is how much a word says, by how seldom it is heard: in bits, of a line that has it.
func (v *Vocabulary) Says(u Word) float32 {
	return max(0, float32(math.Log2(float64((v.lines+1)/(v.Heard[u]+1)))))
}

// hear takes in the words of a line and how they are written there.
func (v *Vocabulary) hear(line string) []Word {
	words, head, from := grammar.Words(line), short(line), 0
	at := make([]Word, len(words))
	v.lines++
	for k, word := range words {
		at[k] = v.At(word)
		v.Heard[at[k]]++
		v.all++
		if !head && k > 0 {
			v.spelled[at[k]][word]++
			if had := v.Words[at[k]]; word != had && v.spelled[at[k]][word] > v.spelled[at[k]][had] {
				v.Words[at[k]] = word
			}
		}
		next := strings.Index(line[from:], word)
		if next < 0 {
			continue
		}
		if next == 0 && k > 0 {
			v.close[at[k]][0]++
			v.close[at[k-1]][1]++
			v.joined[[2]Word{at[k-1], at[k]}]++
		} else if k > 0 && (v.close[at[k-1]][1] > 0 || v.close[at[k]][0] > 0) {
			v.joined[[2]Word{at[k-1], at[k]}]--
		}
		from += next + len(word)
	}
	if n := len(at); n > 0 && !head {
		v.ends[at[n-1]]++
	}
	return at
}

// onto says b is written onto a, with no space between them: as the two mostly were, or as each is beside others.
func (v *Vocabulary) onto(a, b Word) bool {
	if n := v.joined[[2]Word{a, b}]; n != 0 {
		return n > 0
	}
	return v.close[a][1]/(v.Heard[a]+1)+v.close[b][0]/(v.Heard[b]+1) >= .9 // once is no habit
}

// shortens says the mark u, which mostly ends a sentence, stands within one: it makes the word before it short, "Dec. 18".
func (v *Vocabulary) shortens(u Word) bool { return v.ends[u] > v.Heard[u]/2 }

// fused says a word joins the one before it and the one behind it to one thing, as "'s" and a dash do.
func (v *Vocabulary) fused(u Word) bool {
	n := v.Heard[u]
	return v.close[u][0] > n*.6 && v.close[u][1] > n*.6 || v.Words[u] == "'s" || v.Words[u] == "’s"
}
