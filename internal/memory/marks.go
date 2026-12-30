package memory

import (
	"context"
	"slices"
	"sync"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The words of a sentence that answer its question are marked in it by the reading model,
// see research.Run.Mark. Where the user marks others, or says Right and leaves them, that
// says how often the model marks right by itself. They teach it nothing: tried the way
// they would come, it took more of them than anybody makes, see docs/LEARNING.md.

// LearntMarks is the kind of the Learnt that is of them, which has no cards of its own.
const LearntMarks = "marks"

// marked is what the page had the reading model mark, until the app quits.
type marked struct {
	mu    sync.Mutex
	cards map[markedOn]store.Letters
}

// Unmarked is the cards of Answers the page is dealt that have no answer marked, and that
// the page had the reading model read none of yet. Most are of before the app had it.
func (m *Memory) Unmarked() ([]Card, error) {
	d, err := m.Deck()
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(d.Cards[store.ChoiceAnswers], func(c Card) bool {
		return c.Other.Answer != (store.Letters{}) || m.marked.has(markedOn{c.One.Words, c.Other.Words})
	}), nil
}

// MarkCards has the reading model mark the answer in each of cards and gives where. What it
// marked is on the card from then on, until the app quits.
func (m *Memory) MarkCards(ctx context.Context, read stories.Read, cards []Card) ([]CardMark, error) {
	out := []CardMark{}
	for _, c := range cards {
		on := markedOn{c.One.Words, c.Other.Words}
		got, err := read(ctx, on.question, []string{on.sentence})
		if err != nil {
			return out, err
		}
		var at store.Letters
		if len(got) == 1 {
			if from, to, ok := research.Marked(got[0], on.sentence); ok {
				at = store.LettersOf(on.sentence, from, to)
				out = append(out, CardMark{c.About, c.Of, at})
			}
		}
		m.marked.put(on, at)
	}
	return out, nil
}

// CardMark is where the answer stands in the sentence of the card on Answers of About and Of.
type CardMark struct {
	About  string        `json:"about"`
	Of     string        `json:"of"`
	Answer store.Letters `json:"answer"`
}

// markedOn is a question and a sentence the page had the reading model mark.
type markedOn struct{ question, sentence string }

func (k *marked) has(on markedOn) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	_, ok := k.cards[on]
	return ok
}

func (k *marked) put(on markedOn, at store.Letters) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.cards == nil {
		k.cards = map[markedOn]store.Letters{}
	}
	k.cards[on] = at
}

// markIn puts on each of cards what the page had the model mark in it.
func (k *marked) markIn(cards []Card) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for i, c := range cards {
		if c.Other.Answer == (store.Letters{}) {
			cards[i].Other.Answer = k.cards[markedOn{c.One.Words, c.Other.Words}]
		}
	}
}

// learntOfMarks is how often the user left the words the app had marked, by the newest
// brief that asks each. chosen is the choices of each of ids.
func (m *Memory) learntOfMarks(ids []string, chosen [][]store.Choice) (Learnt, error) {
	l := Learnt{Kind: LearntMarks, Judged: []Judged{}}
	pressed, err := m.Store.Decisions().Presses()
	if err != nil {
		return l, err
	}
	pressed = slices.DeleteFunc(pressed, func(p store.Pressed) bool { return p.Answer() == store.Letters{} })
	l.Pressed = len(pressed)
	for i, id := range slices.Backward(ids) {
		j := Judged{Brief: id}
		pressed = slices.DeleteFunc(pressed, func(p store.Pressed) bool {
			if !slices.ContainsFunc(chosen[i], func(c store.Choice) bool { return c.About == p.About && slices.Contains(c.Of, p.Of) }) {
				return false
			}
			j.Of++
			if p.Answer() == p.Shown {
				j.Same++
			}
			return true
		})
		if j.Of > 0 {
			l.Judged = append(l.Judged, j)
		}
	}
	slices.Reverse(l.Judged)
	return l, nil
}
