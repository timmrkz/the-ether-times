package stories

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// Lesson is a story that went out as the model that writes learns from it, see
// internal/learning: what Write would ask it, and the words the user sent.
type Lesson struct {
	Story  string `json:"story"`
	System string `json:"system"`
	User   string `json:"user"`
	Answer []Said `json:"answer"`
}

// Said is a part of a lesson's answer, one after the other. Learn is false for
// what the model is not to learn from: the marks around the words, and a sentence
// its sources, as the lesson holds them, do not state: one with a number, a name or a
// day they lack, or one the fact check doubts, like a reason nobody gives. Taught, it
// would teach the model to make things up.
type Said struct {
	Text  string `json:"text"`
	Learn bool   `json:"learn"`
}

// ErrNoLesson is a story that teaches nothing: one of the user's own, one without
// a blurb, or one none of whose sentences its sources hold.
var ErrNoLesson = errors.New("nothing to learn from this story")

// Teaches says whether s, a story that went out, may be a lesson at all: it is not
// the user's own, which has nothing it was written from, and has a blurb.
func Teaches(s store.Story) bool {
	sent, ok := s.Chosen()
	return ok && !s.Own() && strings.TrimSpace(sent.Blurb) != ""
}

// Anew is s, a story of the brief id, as research left it: its news pointed at and
// the pages picked that tell it, but without the user's note and with no draft. A
// story of before any of that, or of before research, has it made up for as far as
// what was kept goes. Nothing is kept of it.
func (e *Editor) Anew(ctx context.Context, id string, s store.Story) (store.Story, error) {
	if e.Model == nil {
		return s, ErrNoModel
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return s, err
	}
	in, err := e.reading(id, b)
	if err != nil {
		return s, err
	}
	var r store.Research
	if found := s.Found(); found != nil {
		r = *found
	}
	s.Research, s.Note = &r, ""
	s.Drafts, s.HandEdit, s.EditOf, s.Edits, s.Mine = nil, nil, nil, nil, false
	if lines := newsLines(s, in.items); len(lines) > 1 && !slices.Contains(lines, s.News) {
		// Where the model points at none the story goes without, as in Settle.
		if s.News, err = e.pointed(ctx, lines, DataStory(s, in.items)); ctx.Err() != nil {
			return s, ctx.Err()
		}
	}
	r.NewsPages, err = Nearest(ctx, e.Embed, b.Items, s, e.Store.PagesOf(s.ID))
	if errors.Is(err, ErrUnmeasured) {
		err = nil
	}
	return s, err
}

// LessonOf is the lesson of s, a story that went out with the brief id, asked for
// on day. anew is s as Anew has it, and the ask holds at most letters. The user's
// other blurbs are not in it: they stand in an ask to show how the user writes,
// and here that is what is learned. One the fact check did not answer for is
// no lesson.
func (e *Editor) LessonOf(ctx context.Context, id string, s, anew store.Story, day time.Time, letters int) (Lesson, error) {
	b, err := e.Store.Brief(id)
	if err != nil {
		return Lesson{}, err
	}
	in, err := e.reading(id, b)
	if err != nil {
		return Lesson{}, err
	}
	if !Teaches(s) {
		return Lesson{}, ErrNoLesson
	}
	s = named(s, in.tags)
	sent, _ := s.Chosen()
	// A draft from before the angles, or typed from nothing, told what happened.
	key := sent.Angle
	if s.Mine && s.EditOf != nil && *s.EditOf >= 0 && *s.EditOf < len(s.Drafts) {
		key = cmp.Or(key, s.Drafts[*s.EditOf].Angle)
	}
	angle := Angles[max(slices.IndexFunc(Angles, func(a Angle) bool { return a.Key == key }), 0)]
	set := e.settings()
	read, items := whole(anew, in.items, e.Store.PagesOf(s.ID), nil)
	a := fitTo(DraftAsk(read, set.brief, set.style, "", []Angle{angle}, set.words, day, items, in.names, "", nil), letters)
	l := Lesson{Story: s.ID, System: a.System, User: a.User}
	stated, days, holds := unstatedRule(a.User), allDays(a.User), map[string]bool{}
	for _, w := range Words(a.User) {
		holds[w] = true
	}
	said := sentencesOfDrafts([]store.Draft{{Headline: sent.Headline, Blurb: sent.Blurb}})
	rulings, ok := e.look(ctx, &Result{}, wordsCheck(read, said, sent.Blurb, items, in.names, nil))
	if !ok {
		return Lesson{}, cmp.Or(ctx.Err(), errUnchecked)
	}
	learns := false
	say := func(text string, before string) {
		at := slices.IndexFunc(said, func(s sentence) bool { return s.text == text })
		made := at < 0 || rulings[at].doubted() || stated(store.Draft{Blurb: text}) != "" || slices.ContainsFunc(Paged{}.namesTold(text), func(name []string) bool {
			return slices.ContainsFunc(name, func(w string) bool { return !holds[w] })
		}) || slices.ContainsFunc(allDays(text), func(d time.Time) bool { return !slices.Contains(days, d) })
		learns = learns || !made
		l.Answer = append(l.Answer, Said{Text: before + inJSON(text), Learn: !made})
	}
	mark := func(text string) { l.Answer = append(l.Answer, Said{Text: text}) }
	mark(`{"aim":"","drafts":[{"angle":"` + angle.Key + `","headline":"`)
	say(strings.TrimSpace(sent.Headline), "")
	mark(`","blurb":"`)
	before := ""
	for _, sentence := range Sentences(sent.Blurb) {
		say(sentence, before)
		before = " "
	}
	mark(`"}]}`)
	if !learns {
		return Lesson{}, ErrNoLesson
	}
	return l, nil
}

// allDays is every day text names with its year, a deadline too.
func allDays(text string) []time.Time {
	return daysNamed(text, func(string) bool { return false })
}

// inJSON is text as a JSON string holds it, without the marks around it.
func inJSON(text string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", "", "\t", " ").Replace(text)
}

// WriteAnew is a round of drafts of anew, a story of the brief id as Anew has it,
// as Write would have written it on day, with numbers no source states said on
// each. Nothing is checked or left out after the model wrote, since a test of the
// writer is about what it writes, and nothing is kept.
func (e *Editor) WriteAnew(ctx context.Context, id string, anew store.Story, day time.Time) ([]store.Draft, error) {
	if e.Model == nil {
		return nil, ErrNoModel
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return nil, err
	}
	// With the blurb that went out among its examples, the model would only copy it.
	b.Stories = slices.DeleteFunc(slices.Clone(b.Stories), func(o store.Story) bool { return o.ID == anew.ID })
	in, err := e.reading(id, b)
	if err != nil {
		return nil, err
	}
	set := e.settings()
	read, items := whole(anew, in.items, e.Store.PagesOf(anew.ID), nil)
	var r Result
	return e.round(ctx, anew.ID, set, set.variants, &r, nil, func(angles []Angle) Ask {
		return DraftAsk(read, set.brief, set.style, in.blurbs, angles, set.words, day, items, in.names, "", nil)
	})
}
