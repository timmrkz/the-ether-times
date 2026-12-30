package research

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"ethertimes/internal/graph"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// A question research answered leads to its answer. When a later story asks it again,
// in the same words or in others, the answer kept is taken as it is: nothing is searched
// and no language model asked. The number space finds the known questions nearest to it,
// and same.go says how sure it is that one of them is the same. Where that is not sure
// enough, the sentences of the nearest are shown to the language model beside what a
// search of everything kept finds. See
// docs/decisions/2026-12-30-a-question-leads-to-its-answer.md.

const (
	// linkedAsks is how many of the nearest known questions are looked at, and
	// linkedShown how many of their answers are shown beside the search's own.
	linkedAsks, linkedShown = 4, 2
)

// Answered is one question a story had answered, and the sentence picked as its answer.
type Answered struct {
	// Story raised it, and About names it, see store.AskedOf.
	Story, About, Text string
	Page, Words        string
	Numbers            []store.Number
}

// AnsweredOf is the questions of the stories of b that have an answer, those a story
// raised and those of the user's notes. One closed without a pick has none anybody
// stands for. Why a story happened is a question of that one alone, and one of Settings
// is asked of every story in the same words.
func AnsweredOf(b store.Brief) []Answered {
	var out []Answered
	for _, s := range b.Stories {
		found := s.Found()
		if found == nil {
			continue
		}
		for _, q := range found.Questions {
			if q.State != store.QuestionAnswered || q.Best == 0 || q.Unsaid || q.Reason || !q.Own && !q.Note {
				continue
			}
			at := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return f.ID == q.Best })
			if at < 0 {
				continue
			}
			if f := found.Facts[at]; f.Page != "" && !strings.HasPrefix(f.Page, earlierScheme) {
				out = append(out, Answered{Story: s.ID, About: store.AskedOf(s.ID, q), Text: q.Text, Page: f.Page, Words: f.Quote, Numbers: f.Numbers})
			}
		}
	}
	return out
}

// led is a known question and its answer, as the run may use it.
type led struct {
	Answered

	found
}

// leading is the known questions whose answer may answer q. One of a page the run has
// read is left out, since that page was asked already, and so is an answer the user said
// is wrong for q.
func (r Run) leading(st *state, q store.Question) []led {
	if r.Known == nil {
		return nil
	}
	var from []Answered
	var all []again
	for _, a := range r.Archive.answered(st.id) {
		page := r.Archive.page(a.Page)
		if page.Code || st.own[a.Page] || st.read(a.Page) {
			continue
		}
		page.Numbers = a.Numbers
		from, all = append(from, a), append(all, st.keptAt(page, a.Words, q))
	}
	graded := map[string]int{}
	if r.Graded != nil && len(all) > 0 {
		graded = r.Graded(store.AskedOf(st.id, q))
	}
	may, words := st.mayAnswer(q), r.Archive.asks(q.Text)
	var out []led
	for i, p := range all {
		if p.pressed = graded[from[i].id()]; p.pressed == store.GradeWrong || !may(p) {
			continue
		}
		f := foundOf(p, words.share(p.title, p.words))
		f.linked = true
		out = append(out, led{from[i], f})
	}
	return out
}

// id names the sentence that answers a.
func (a Answered) id() string { return store.Sentence{Words: a.Words, Page: a.Page}.ID() }

// wrong says that the user called the answer of a wrong, or a itself a bad question.
// Of a brief that went out nothing else says so, since that one stays as it was sent.
func (r Run) wrong(a Answered) bool {
	if r.Graded == nil {
		return false
	}
	graded := r.Graded(a.About)
	return graded[""] == store.GradeWrong || graded[a.id()] == store.GradeWrong
}

// nearest is the linkedAsks of known whose question lies nearest to q, the surest to be
// the same question first, each with how sure that is as its hint.
func (r Run) nearest(ctx context.Context, q store.Question, known []led) ([]found, error) {
	if len(known) == 0 {
		return nil, nil
	}
	texts := make([]string, len(known))
	for i, k := range known {
		texts[i] = posedText(k.Text)
	}
	at, err := pointsOf(ctx, r.Known, texts)
	if err != nil {
		return nil, err
	}
	asked := poseOf(q.Text)
	its, err := pointsOf(ctx, r.Embed, []string{asked.text})
	if err != nil {
		return nil, err
	}
	asked.about = its[0]
	type near struct {
		at   int
		lies float32
	}
	order := make([]near, len(known))
	for i := range known {
		order[i] = near{i, stories.Dot(asked.about, at[i])}
	}
	slices.SortStableFunc(order, func(a, b near) int { return cmp.Compare(b.lies, a.lies) })
	var out []found
	var poses []posed
	for _, n := range order {
		if len(out) == linkedAsks {
			break
		}
		k := known[n.at]
		if r.wrong(k.Answered) {
			continue
		}
		p := poseOf(k.Text)
		p.about = at[n.at]
		k.hints = slices.Clone(k.hints)
		out, poses = append(out, k.found), append(poses, p)
	}
	same, err := likeness(ctx, r.Embed, asked, poses)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].hints[hintLinked] = same[i]
	}
	slices.SortStableFunc(out, func(a, b found) int { return cmp.Compare(b.hints[hintLinked], a.hints[hintLinked]) })
	return out, nil
}

// stands says that the answer f still is the last word on q: no fact of a later day
// fills the place q asks for with something else.
func (r Run) stands(f found, q store.Question) bool {
	asks := graph.Ask("", q.Text)
	kept := graph.Compare(asks, graph.Take(graph.Fact{Words: f.words, Title: f.title}), r.Verbs).Filled
	return !slices.ContainsFunc(r.Archive.Knows().Find(asks, rememberNamed), func(n graph.Near) bool {
		return n.Fact.Day.After(f.day) && n.Says.Is == graph.Fills && !graph.OneAnswer(n.Says.Filled, kept)
	})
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
