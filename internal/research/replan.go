package research

import (
	"context"
	"slices"

	"ethertimes/internal/store"
)

// Replanned is a question the plan of a story's first turn raised when it was
// asked again, see Replan. Known says a fact the plan had read answers it
// already, and Found that one a later turn read does.
type Replanned struct {
	Text         string
	Known, Found bool
}

// Replan asks the plan of the first turn of s again, on what that turn had
// read, and says of each question it raises whether the facts answer it: those
// it was raised from, or those the run found after it. It is for the test of
// the prompts, see internal/prompts, and reads no page and writes nothing. A
// story researched in one turn has nothing found after it, see Replans.
func (r Run) Replan(ctx context.Context, s store.Story, items []store.Item) ([]Replanned, error) {
	res, later := firstTurn(s)
	var settings []string
	for _, q := range res.Questions {
		if q.OfSettings() {
			settings = append(settings, q.Text)
		}
	}
	had := slices.Clone(res.Facts)
	if _, err := r.ask(ctx, newState(&res, s, items, settings, nil)); err != nil {
		return nil, err
	}
	var out []Replanned
	raised := slices.DeleteFunc(res.Questions, func(q store.Question) bool { return !q.Own })
	for _, q := range raised {
		out = append(out, Replanned{Text: q.Text})
	}
	// First by what the plan had read alone, then what is left by all of it,
	// or a later page that only repeats a fact would count as found.
	for _, facts := range [][]store.Fact{had, append(slices.Clone(had), later...)} {
		st := &state{res: &store.Research{Core: res.Core, Facts: facts}}
		for i, q := range raised {
			if !out[i].Known {
				st.res.Questions = append(st.res.Questions, q)
			}
		}
		if len(st.res.Questions) == 0 {
			break
		}
		answers, err := r.stating(ctx, st)
		if err != nil {
			return nil, err
		}
		for i, q := range raised {
			by := func(facts []store.Fact) bool {
				return slices.ContainsFunc(facts, func(f store.Fact) bool { return slices.Contains(answers[q.ID], f.ID) })
			}
			switch {
			case by(later) && len(facts) > len(had):
				out[i].Found = true
			case by(had):
				out[i].Known = true
			}
		}
	}
	return out, nil
}

// Replans says Replan can say something of s: its first turn found facts, and
// so did a later one.
func Replans(s store.Story) bool {
	if s.Found() == nil {
		return false
	}
	res, later := firstTurn(s)
	return len(res.Facts) > 0 && len(later) > 0
}

// firstTurn is the research of s as the plan of its first turn read it, as
// near as what is kept says, and the facts found after that. What only a later
// turn knew is gone: its pages are links to read again, the links they gave
// are not there, and neither are the questions the story raised, nor a link
// found for one of them. A fact the file had no room for later is lost.
func firstTurn(s store.Story) (store.Research, []store.Fact) {
	res := clone(*s.Research)
	later := map[string]bool{}
	var again []store.Lead
	for _, p := range res.Trail {
		if p.Turn <= 1 {
			continue
		}
		later[p.Link] = true
		if p.Lead != nil {
			l := *p.Lead
			l.Link, l.For = p.Link, slices.Clone(l.For)
			again = append(again, l)
		}
	}
	res.Trail = slices.DeleteFunc(res.Trail, func(p store.Read) bool { return p.Turn > 1 })
	var found []store.Fact
	res.Facts = slices.DeleteFunc(res.Facts, func(f store.Fact) bool {
		if later[f.Page] {
			found = append(found, f)
		}
		return later[f.Page]
	})
	res.Questions = slices.DeleteFunc(res.Questions, func(q store.Question) bool { return q.Own || q.State == store.QuestionAside })
	asked := map[int]bool{}
	for i := range res.Questions {
		// Only a plan closes a question, and this is the first.
		q := &res.Questions[i]
		asked[q.ID], q.State = true, store.QuestionOpen
		q.Answer = slices.DeleteFunc(q.Answer, func(id int) bool {
			return !slices.ContainsFunc(res.Facts, func(f store.Fact) bool { return f.ID == id })
		})
	}
	res.Frontier = append(again, res.Frontier...)
	for i := range res.Frontier {
		l := &res.Frontier[i]
		had := len(l.For)
		l.For = slices.DeleteFunc(l.For, func(id int) bool { return !asked[id] })
		if later[l.From] || had > 0 && len(l.For) == 0 {
			l.Link = ""
		}
	}
	res.Frontier = slices.DeleteFunc(res.Frontier, func(l store.Lead) bool { return l.Link == "" })
	// Written as a run ends.
	res.Background, res.Sides, res.Bridges = "", nil, nil
	return res, found
}
