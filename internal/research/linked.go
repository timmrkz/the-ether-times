package research

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Every question research closed leads to the sentence that closed it. When a later
// story asks the same in other words, that sentence is shown to the language model
// first, beside what a search of everything kept finds. The number space finds the
// question: of 60 asked again in other words, 59 were among the five nearest of 621.
// Whether it is the same question no hint of its wording could say, so the sentence
// is held against the new one as every other is. See
// docs/decisions/2026-12-30-a-question-leads-to-its-answer.md.

const (
	// linkedAsks is how many of the nearest known questions are followed, and
	// linkedShown how many of the sentences shown for a question come from them.
	linkedAsks, linkedShown = 4, 2
)

// Answered is one question a story had answered, and the sentences that did, the one
// the language model or the user picked alone where there is one.
type Answered struct {
	// Story raised it, and About names it, see store.AskedOf.
	Story, About, Text string
	By                 []Told
}

// Told is a sentence of a page.
type Told struct {
	Page  Page
	Words string
}

// AnsweredOf is the questions of the stories of b that were answered, those a story
// raised and those of the user's notes. Why a story happened is a question of that
// one alone, and one of Settings is asked of every story in the same words.
func AnsweredOf(b store.Brief) []Answered {
	var out []Answered
	of := pagesOf(b)
	for _, s := range b.Stories {
		found := s.Found()
		if found == nil {
			continue
		}
		for _, q := range found.Questions {
			if q.State != store.QuestionAnswered || q.Unsaid || q.Reason || !q.Own && !q.Note {
				continue
			}
			ids := q.Answer
			if q.Best > 0 {
				ids = []int{q.Best}
			}
			a := Answered{Story: s.ID, About: store.AskedOf(s.ID, q), Text: q.Text}
			for _, f := range found.Facts {
				if !slices.Contains(ids, f.ID) || f.Page == "" || strings.HasPrefix(f.Page, earlierScheme) {
					continue
				}
				page := of[f.Page]
				page.Link, page.Numbers = f.Page, f.Numbers
				a.By = append(a.By, Told{page, f.Quote})
			}
			if len(a.By) > 0 {
				out = append(out, a)
			}
		}
	}
	return out
}

// places holds the point of each known question, so each is placed once while the app
// is open. Its zero value is ready to use, and it is safe for runs at once.
type places struct {
	mu sync.Mutex
	at map[string][]float32
}

// of is the point of each of texts.
func (p *places) of(ctx context.Context, embed stories.Embed, texts []string) ([][]float32, error) {
	p.mu.Lock()
	var fresh []string
	for _, t := range texts {
		if p.at[t] == nil && !slices.Contains(fresh, t) {
			fresh = append(fresh, t)
		}
	}
	p.mu.Unlock()
	if len(fresh) > 0 {
		points, err := pointsOf(ctx, embed, fresh)
		if err != nil {
			return nil, err
		}
		p.mu.Lock()
		if p.at == nil {
			p.at = map[string][]float32{}
		}
		for i, t := range fresh {
			p.at[t] = points[i]
		}
		p.mu.Unlock()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = p.at[t]
	}
	return out, nil
}

// linked is what answered the questions nearest to q that other stories had answered,
// a sentence of each in turn, the nearest question's first. The points are kept with
// the archive, so a run places its own questions alone once the app has been asked.
func (r Run) linked(ctx context.Context, st *state, q store.Question) []found {
	asked := r.Archive.answered(st.id)
	if len(asked) == 0 || r.Embed == nil {
		return nil
	}
	texts := make([]string, 0, len(asked)+1)
	for _, a := range asked {
		texts = append(texts, oneLine(a.Text, 300))
	}
	at, err := r.Archive.placed.of(ctx, r.Embed, append(texts, oneLine(q.Text, 300)))
	if err != nil {
		return nil // The search of everything kept says what it finds without them.
	}
	type near struct {
		Answered
		lies float64
	}
	nearest := make([]near, len(asked))
	for i, a := range asked {
		nearest[i] = near{a, float64(stories.Dot(at[len(asked)], at[i]))}
	}
	slices.SortStableFunc(nearest, func(a, b near) int { return cmp.Compare(b.lies, a.lies) })
	nearest = nearest[:min(len(nearest), linkedAsks)]
	may, words := st.mayAnswer(q), r.Archive.asks(q.Text)
	var out []found
	for deep := 0; ; deep++ {
		more := false
		for _, a := range nearest {
			if deep >= len(a.By) {
				continue
			}
			more = true
			by := a.By[deep]
			if by.Page.Code || st.own[by.Page.Link] || st.read(by.Page.Link) {
				continue
			}
			said := r.pressed(st, q, []again{st.keptAt(by.Page, by.Words, q)})
			if len(said) == 0 {
				continue // The user said it's wrong for this question.
			}
			p := said[0]
			if !may(p) || slices.ContainsFunc(out, func(o found) bool { return o.page == p.page && o.words == p.words }) {
				continue
			}
			f := foundOf(p, words.share(p.title, p.words))
			f.linked, f.hints[hintLinked] = true, a.lies
			out = append(out, f)
		}
		if !more {
			return out
		}
	}
}

// answered is the known questions of every story but one.
func (a *Archive) answered(but string) []Answered {
	if a == nil {
		return nil
	}
	var out []Answered
	had := map[string]bool{}
	for _, all := range a.asked {
		for _, q := range all {
			if q.Story != but && !had[q.About] {
				had[q.About] = true
				out = append(out, q)
			}
		}
	}
	return out
}
