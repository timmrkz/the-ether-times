package review

import (
	"errors"
	"slices"
	"time"

	"ethertimes/internal/store"
)

// What the user says of a link on the page Memory, as it counts for a story. The
// press itself is kept by internal/memory, and what it makes of the story is made
// here, by the rules an act on Today goes by.

// closerBy is how much surer one press beside the middle makes an answer, or less
// sure. Write is handed the two surest of a story, see stories.answersText.
const closerBy = 0.25

// Guided has every question of the story id of brief go by what the user said of
// its sentences, see Review.Said, however often it is called: a press taken back
// leaves the question as the app had it. A brief that went out, or an earlier one,
// stays as it is.
func (r *Review) Guided(brief, id string) error {
	err := r.onWork(brief, id, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		r.guided(id, s.Found())
		return nil
	})
	if errors.Is(err, store.ErrOut) || errors.Is(err, store.ErrSending) || errors.Is(err, store.ErrEarlier) {
		return nil
	}
	return err
}

func (r *Review) guided(id string, found *store.Research) {
	if r.Said == nil || found == nil {
		return
	}
	for i := range found.Questions {
		if q := &found.Questions[i]; !q.Reason {
			answered(found, q, r.Said(store.AskedOf(id, *q)))
		}
	}
}

// answered has q of found go by grades, how near the user said each sentence comes
// to answering it, by the sentence's ID. Right makes it the answer, Wrong takes it
// out of the answers, so research looks on, and one beside the middle makes the
// answer more or less sure. A question they said is a bad one, Wrong under no ID, is
// set aside: research looks on for no answer, Write is handed none, and it is not
// raised again. All else stays as the app had it, which is kept with
// the question for a press taken back.
func answered(found *store.Research, q *store.Question, grades map[string]int) {
	was := asWas(found, q)
	graded := func(s store.Sentence) int { return grades[s.ID()] }
	// A fact may hold more than the sentence it was found by.
	of := func(f store.Fact) int {
		if g := graded(f.Sentence()); g != store.GradeLeft {
			return g
		}
		for _, s := range q.Held {
			if g := graded(s); g != store.GradeLeft && s.In(f) {
				return g
			}
		}
		return store.GradeLeft
	}
	if grades[""] == store.GradeWrong {
		q.State = store.QuestionAside
	} else if to, there := rightOf(found, q, graded, of); there {
		if to.ID == 0 {
			to.ID = found.LastFact() + 1
			found.Facts = append(found.Facts, to)
			was.Added = to.ID
		}
		q.State, q.Best, q.Sure, q.Unsaid, q.Short = store.QuestionAnswered, to.ID, 1, false, store.Short{}
		if !slices.Contains(q.Answer, to.ID) {
			q.Answer = append(slices.Clone(q.Answer), to.ID)
		}
		q.Day = dayOf(q, to)
	} else if q.State == store.QuestionAnswered {
		wrong := func(id int) bool {
			i := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return f.ID == id })
			return i >= 0 && of(found.Facts[i]) == store.GradeWrong
		}
		best := q.Best
		if q.Answer = slices.DeleteFunc(slices.Clone(q.Answer), wrong); best > 0 && wrong(best) {
			q.Best, q.Sure, best = 0, 0, 0
		}
		if q.Best != was.Best || len(q.Answer) == 0 && len(was.Answer) > 0 {
			q.State, q.Short = store.QuestionOpen, store.Short{}
		}
		if i := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return f.ID == best }); best > 0 && i >= 0 {
			q.Sure = min(1, max(0, q.Sure+closerBy*float64(of(found.Facts[i]))))
		}
	}
	if now := q.Stood(); !now.Same(was.Stood) {
		was.Now = now
		q.Was = &was
	}
}

// asWas puts q as the app had it before the user said anything of it, and gives
// that. What research made of it since they did stands: it is the app's now.
func asWas(found *store.Research, q *store.Question) store.Guided {
	if was := q.Was; was != nil && was.Now.Same(q.Stood()) {
		q.State, q.Answer, q.Best, q.Sure, q.Day, q.Unsaid, q.Short = was.State, was.Answer, was.Best, was.Sure, was.Day, was.Unsaid, was.Short
		if was.Added > 0 {
			found.Facts = slices.DeleteFunc(slices.Clone(found.Facts), func(f store.Fact) bool { return f.ID == was.Added })
		}
	}
	q.Was = nil
	return store.Guided{Stood: q.Stood()}
}

// rightOf is the fact the user says answers q, with no ID where the file has none
// that holds it yet.
func rightOf(found *store.Research, q *store.Question, graded func(store.Sentence) int, of func(store.Fact) int) (store.Fact, bool) {
	for _, f := range found.Facts {
		if (slices.Contains(q.Answer, f.ID) || f.ID == q.Best) && of(f) == store.GradeRight {
			return f, true
		}
	}
	for _, s := range q.Held {
		if graded(s) != store.GradeRight {
			continue
		}
		for _, f := range found.Facts {
			if f.Beside == "" && s.In(f) {
				return f, true
			}
		}
		return store.Fact{Quote: s.Words, Page: s.Page, Kind: s.Kind, Unnamed: s.Unnamed}, true
	}
	return store.Fact{}, false
}

// dayOf is when the page of f was, as q has it.
func dayOf(q *store.Question, f store.Fact) (day time.Time) {
	for _, s := range q.Held {
		if s.In(f) {
			day = s.Day
		}
	}
	return day
}

// SayGoesOn says of the story id of brief and the story other of an earlier brief, in,
// that the one goes on from the other, SaidOne, as Connect does, or that it does
// not, SaidApart, as Take this story out does, and gives the line of the log Z
// takes back, 0 where nothing had to change. Two that were not one before are kept
// apart, so nothing makes them one later.
func (r *Review) SayGoesOn(brief, id, in, other string, says store.Said) (int64, error) {
	if says == store.SaidOne {
		return r.connect(brief, id, in, other)
	}
	return r.said(store.ActDisconnect, brief, id, in, other, func(all *runs) []saidPair {
		one, two := all.id(id), all.id(other)
		if !slices.Contains(all.with(one), two) {
			if slices.ContainsFunc(all.said, func(c store.Connected) bool {
				a, b := all.id(c.A), all.id(c.B)
				return c.Apart && (a == one && b == two || a == two && b == one)
			}) {
				return nil
			}
			return []saidPair{{A: one, B: two, Said: store.SaidApart}}
		}
		// The later one goes, unless the user tied it to the rest by hand.
		if all.tied(one, two) {
			return all.takeOut(one, two)
		}
		return all.takeOut(two, one)
	})
}

// tied says the user connected the story id with one of its running story other
// than but.
func (r *runs) tied(id, but string) bool {
	return slices.ContainsFunc(r.said, func(c store.Connected) bool {
		a, b := r.id(c.A), r.id(c.B)
		return !c.Apart && (a == id && b != but || b == id && a != but)
	})
}

// TakeBack takes back the act of the line seq on brief, and nothing where Z did
// already.
func (r *Review) TakeBack(brief string, seq int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	bk, err := r.bookOf(brief)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(bk.done, func(d store.Decision) bool { return d.Seq == seq })
	if i < 0 {
		return nil
	}
	_, err = r.undoAt(brief, bk, i)
	return err
}
