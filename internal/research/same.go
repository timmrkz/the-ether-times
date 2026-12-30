package research

import (
	"context"
	"regexp"
	"strings"
	"time"

	"ethertimes/internal/grammar"
	"ethertimes/internal/graph"
	"ethertimes/internal/stories"
	"ethertimes/internal/weigh"
)

// Whether two questions are the same one in other words, told without a language model.
//
// Two questions about one thing lie close in the number space whatever they ask of it:
// "how much did it shrink over the past month" and "over the past year" as close as two
// wordings of one. So the space is asked twice, once for what each is about and once for
// what it asks for, and what one says and the other doesn't is held against each other
// by itself. A question is a fact with a gap, so what the gap takes and the act beside
// it count too. How far each can be trusted was learned from pairs, never set by hand.

// sameAsk is what the embedding model is told, to place a question by what it asks for
// and not by what it is about.
const sameAsk = "Instruct: Represent only what is asked for: which person, thing, amount, day or place\nQuery: "

// The hints that two questions are the same.
const (
	sameNear  = iota // how close they lie
	sameGap          // how close they lie by what they ask for
	sameRest         // how close what only one says lies to what only the other says
	sameWords        // how many words only one of them has, a reworded question has more than a lookalike
	sameKind         // whether their gaps take one kind of thing
	sameAct          // whether their verbs mean one act
	sameHints
)

// posed is a question with what is held against another's.
type posed struct {
	text  string
	fact  graph.Fact
	marks map[string]bool
	words []string
	about []float32 // its point
}

// posedText is a question as it is placed in the number space.
func posedText(question string) string { return oneLine(question, 300) }

func poseOf(text string) posed {
	text = posedText(text)
	return posed{text: text, fact: graph.Ask("", text, time.Time{}), marks: marksOf(text), words: saidWords.FindAllString(text, -1)}
}

var (
	saidWords = regexp.MustCompile(`\$?[\p{L}\p{N}][\p{L}\p{N}.,%'’-]*[\p{L}\p{N}%]|[\p{L}\p{N}]`)
	digits    = regexp.MustCompile(`\d[\d,.]*`)
	months    = regexp.MustCompile(`\b(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)(?:uary|ruary|ch|il|e|y|ust|t|tember|ober|ember)?\b`)
)

// marksOf is the numbers and months of text: what is so of one day or one amount is not
// so of another.
func marksOf(text string) map[string]bool {
	out := map[string]bool{}
	for _, n := range digits.FindAllString(text, -1) {
		out[strings.ReplaceAll(strings.TrimRight(n, ".,"), ",", "")] = true
	}
	for _, m := range months.FindAllStringSubmatch(text, -1) {
		out[m[1]] = true
	}
	return out
}

// little are the words that say nothing of what a question is about.
var little = func() map[string]bool {
	out := map[string]bool{}
	for w := range strings.FieldsSeq(`a an the of in on for to and or is are was were be been being do does did what which who whom whose when where why
		how much many will would can could should has have had by with from at as it its this that these those their there into than then any specific exactly`) {
		out[w] = true
	}
	return out
}()

// alike says that two questions of one story ask for the same thing, by their words alone:
// what they ask for is of one kind, and most words of either that say anything stand in
// the other, or most of the shorter one where they tell of one act. Whom they are about is
// no sign, since every question of a story names that: "What is Upshift?" is another than
// "What did Upshift lose?".
func alike(a, b string) bool {
	x, y := telling(a), telling(b)
	both := 0
	for w := range x {
		if y[w] {
			both++
		}
	}
	if both == 0 || float64(both) < alikeShare*float64(min(len(x), len(y))) {
		return false
	}
	p, q := graph.Ask("", a, time.Time{}), graph.Ask("", b, time.Time{})
	if asksKind(p) != asksKind(q) {
		return false
	}
	act, other := p.Asks.Act.Word, q.Asks.Act.Word
	return float64(both) >= alikeShare*float64(max(len(x), len(y))) ||
		grammar.Lemma(act) != "be" && grammar.SameAct(act, other, grammar.Unplaced) >= 0.5 // being something is no act
}

// asksKind is what fills the gap of a question: an amount, a day, a reason, or who or
// what, which are one here since "which firm" and "who" ask the same. 0 where it has no
// such gap.
func asksKind(f graph.Fact) int {
	switch gap := gapOf(f); {
	case gap == nil:
		return 0
	case gap.Asked == "why":
		return 4
	case gap.Kinds.Amount > 0.5:
		return 1
	case gap.Kinds.Day > 0.5:
		return 2
	default:
		return 3
	}
}

// alikeShare is how much of the words of one question have to stand in the other.
const alikeShare = 0.6

// telling is the words of a question that say anything, see little and stem.
func telling(question string) map[string]bool {
	out := map[string]bool{}
	for _, w := range saidWords.FindAllString(question, -1) {
		if w = strings.ToLower(w); !little[w] {
			out[stem(w)] = true
		}
	}
	return out
}

// stem is a word without the ending its place in the sentence gave it.
func stem(w string) string {
	w = strings.ToLower(w)
	for _, end := range []string{"'s", "’s", "ing", "ed", "es", "s"} {
		if short, ok := strings.CutSuffix(w, end); ok && len(short) > 2 {
			return short
		}
	}
	return w
}

// rest is what a says and b doesn't, in its order.
func (a posed) rest(b posed) []string {
	in := map[string]bool{}
	for _, w := range b.words {
		in[stem(w)] = true
	}
	var out []string
	for _, w := range a.words {
		if !little[strings.ToLower(w)] && !in[stem(w)] {
			out = append(out, w)
		}
	}
	return out
}

// otherDay says that one of the two has a number or a month the other lacks.
func otherDay(a, b posed) bool {
	if len(a.marks) != len(b.marks) {
		return true
	}
	for m := range a.marks {
		if !b.marks[m] {
			return true
		}
	}
	return false
}

// likeness is how sure it is that q and each of known are the same question, from 0 to
// 1, and 0 for one of another day or amount. All have their points.
func likeness(ctx context.Context, embed stories.Embed, q posed, known []posed) ([]float64, error) {
	texts := []string{sameAsk + q.text}
	for _, k := range known {
		texts = append(texts, sameAsk+k.text)
	}
	type left struct {
		words int
		at    [2]int // of what only the one and only the other says among texts, 0 for nothing
	}
	rests := make([]left, len(known))
	for i, k := range known {
		for side, words := range [][]string{q.rest(k), k.rest(q)} {
			if len(words) > 0 {
				rests[i].words, rests[i].at[side] = rests[i].words+len(words), len(texts)
				texts = append(texts, strings.Join(words, " "))
			}
		}
	}
	points, err := pointsOf(ctx, embed, texts)
	if err != nil {
		return nil, err
	}
	out := make([]float64, len(known))
	for i, k := range known {
		if strings.EqualFold(q.text, k.text) {
			out[i] = 1
			continue
		}
		if otherDay(q, k) {
			continue
		}
		h := make([]float64, sameHints)
		h[sameNear] = float64(stories.Dot(q.about, k.about))
		h[sameGap] = float64(stories.Dot(points[0], points[i+1]))
		switch a, b := rests[i].at[0], rests[i].at[1]; {
		case a == 0 && b == 0:
			h[sameRest] = 1
		case a == 0 || b == 0:
			h[sameRest] = 0.6 // About as close as two phrases by lot.
		default:
			h[sameRest] = float64(stories.Dot(points[a], points[b]))
		}
		h[sameWords] = float64(min(rests[i].words, sameWordsMost))
		h[sameKind] = 0.5
		if a, b := gapOf(q.fact), gapOf(k.fact); a != nil && b != nil {
			h[sameKind] = a.Kinds.Same(b.Kinds)
		}
		h[sameAct] = grammar.SameAct(q.fact.Asks.Act.Word, k.fact.Asks.Act.Word, grammar.Unplaced)
		out[i] = sameStart.Chance(h)
	}
	return out, nil
}

// gapOf is the place the question f asks for, nil where it asks for none.
func gapOf(f graph.Fact) *grammar.Place {
	for i := range f.Asks.Places {
		if f.Asks.Places[i].Asked != "" {
			return &f.Asks.Places[i]
		}
	}
	return nil
}

// sameWordsMost is how many words of difference count, since more say no more.
const sameWordsMost = 8

// sameStart is what the hints are worth, and sameSure from where on two questions are
// taken for one. They come from 4,276 pairs: questions written again in other words,
// lookalikes that ask something else in nearly the same words, and the nearest pairs of
// those the app had raised. Held out by the known question, 96 of 322 were known again at
// that bar, 3 of 361 lookalikes taken for one, and none of the 485 raised pairs without
// another number. One below it is not lost: its answer is shown beside what the search
// finds, and the language model says. See
// docs/decisions/2026-12-30-a-question-leads-to-its-answer.md.
var sameStart = weigh.Weights{Of: []float64{-4.49, 22.78, 5.31, 0.45, 0.32, -0.93}, Usual: -20.57}

const sameSure = 0.9
