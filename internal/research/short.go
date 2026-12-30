package research

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"ethertimes/engine/reader"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// shortMost is how many letters a line of the history of research has at
// most, a question as well as its answer, and shortFrom how many sentences
// the answer to one question is taken from.
const (
	shortMost = 64
	shortFrom = 3
)

// toShorten is one question of the history with the facts that answer it, the best
// first. picked says the one fact was chosen as the answer, and was not only tied to the
// question by the note on its page. told takes the words of the line and the fact they are
// of, none where no fact answers it.
type toShorten struct {
	question string
	facts    []store.Fact
	picked   bool
	told     func(answer string, fact *store.Fact)
}

// shorten gives what the run came to its short lines at its end: the questions of the note
// and why the story happened. The answer to a short question is as short, as the user asked
// on 25 December 2026, so it is the words the reading model marks in the sentence it is
// surest of, and never words of anybody else. Where it is sure of none, or not on this Mac,
// the line is how the sentence begins. A line is made anew in every run, so it follows its
// fact.
//
// A question whose facts were only tied to it, by the note taken on their page, is not
// found where the model reads them all and is sure of words in none, and the drafts tell
// none of them as its answer. Of 173 sentences three agents had marked as no answer to a
// question of research it was so of 95, and of 29 that answer it or a part of it of 4. A
// fact that was picked as the answer stays one.
func (r Run) shorten(ctx context.Context, st *state, c *Counts) error {
	for i, s := range st.toShorten() {
		if i == 0 {
			r.doing(StepSorting, "")
		}
		said := make([]string, len(s.facts))
		for n, f := range s.facts {
			said[n] = f.Words()
		}
		var read []reader.Mark
		if r.Mark != nil {
			var err error
			if read, err = r.Mark(ctx, s.question, said); ctx.Err() != nil {
				return ctx.Err()
			} else if err != nil || len(read) != len(said) {
				c.ShortFailed, read = true, nil
			}
		}
		best, answer, sure := &s.facts[0], said[0], 0.0
		for n, m := range read {
			if from, to, ok := Marked(m, said[n]); ok && m.Sure > sure {
				best, answer, sure = &s.facts[n], said[n][from:to], m.Sure
			}
		}
		if read != nil && sure == 0 && !s.picked {
			s.told("", nil)
			continue
		}
		s.told(inBrief(answer), best)
	}
	return nil
}

// inBrief is words on one line of the history, cut after a whole word where they are longer.
func inBrief(words string) string {
	line := oneLine(words, shortMost+1)
	if utf8.RuneCountInString(line) <= shortMost {
		return line
	}
	line = oneLine(line, shortMost-2)
	if at := strings.LastIndexByte(line, ' '); at > 0 {
		line = line[:at]
	}
	return strings.TrimRight(line, " ,.:") + " …"
}

// toShorten is what the run came to that the history has a line for. A question's best
// answer stands alone, since the drafts are handed it, and any other fact only where
// nobody picked one.
func (st *state) toShorten() []toShorten {
	var out []toShorten
	res := st.res
	for i := range res.Questions {
		q := &res.Questions[i]
		// Its reason is asked for below, by the words of the note.
		if !q.Asked() || q.Reason {
			continue
		}
		facts := stories.Answering(res, *q)
		if len(facts) == 0 {
			continue
		}
		slices.SortStableFunc(facts, func(a, b store.Fact) int { return closeness(b.Kind) - closeness(a.Kind) })
		best := slices.IndexFunc(facts, func(f store.Fact) bool { return f.ID == q.Best })
		if best >= 0 {
			facts = facts[best : best+1]
		}
		out = append(out, toShorten{q.Text, facts[:min(len(facts), shortFrom)], best >= 0, func(answer string, f *store.Fact) {
			if f == nil {
				q.Beside, q.Short = slices.Clone(q.Answer), store.Short{}
				if q.State == store.QuestionAnswered {
					q.State = store.QuestionUnfound
				}
				return
			}
			q.Short = store.Short{Asked: shortAsked(q.Text), Answer: answer, Fact: f.ID}
		}})
	}
	for i := range res.Bridges {
		b := &res.Bridges[i]
		why, ok := stories.ReasonToTell(res)
		if !ok || b.Fact != why.ID {
			continue
		}
		question := st.whyWords()
		q := st.reason()
		if q != nil && q.Asked() {
			question = q.Text
		} else {
			q = nil
		}
		// It was held to the pages already, so it is not taken back here.
		out = append(out, toShorten{question, []store.Fact{why}, true, func(answer string, _ *store.Fact) {
			b.Short = answer
			if q != nil {
				q.Short = store.Short{Asked: shortAsked(q.Text), Answer: answer, Fact: b.Fact}
			}
		}})
	}
	return out
}

// shortAsked is how the question text begins, empty where text is short itself: a
// question the user can read whole keeps its words.
func shortAsked(text string) string {
	if utf8.RuneCountInString(text) <= shortMost {
		return ""
	}
	return inBrief(text)
}
