package review

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Tim's acts on the drafts of a story and on the brief as a whole, see
// the spec's Story and Redraft: which draft goes in, his own wording,
// which round of drafts the story shows after a Redraft, and the
// brief's title and opening line as he typed them. Each is a line in
// the decision log, and Z takes each back. The drafts themselves are the
// model's, written by internal/stories, and only ever added to.

// Pick puts the draft n of the story's drafts into the brief, or for -1
// Tim's own wording on the card at, see Card's At. Whichever card is
// picked becomes the card in hand, see store.Story.Hand, and every other
// card keeps his words.
func (r *Review) Pick(brief, id string, n, at int) error {
	return r.act(brief, id, ptr(store.ActVariant), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := mark{Picked: ptr(s.Picked), Mine: ptr(s.Mine), Edit: editNow(s)}
		switch {
		case n == -1:
			s.Hand(ofCard(at))
			if s.HandEdit == nil {
				return mark{}, mark{}, errors.New("the story has no wording of Tim's own on that card")
			}
			s.Mine = true
		case n < 0 || n >= len(s.Drafts):
			return mark{}, mark{}, fmt.Errorf("the story has no draft %d", n)
		default:
			s.Hand(n)
			s.Picked, s.Mine = n, false
			if s.Drafts[n].Round != s.Round {
				before.Round = ptr(s.Round)
				s.Round = s.Drafts[n].Round
			}
		}
		after := mark{Picked: ptr(s.Picked), Mine: ptr(s.Mine), Edit: editNow(s)}
		if before.Round != nil {
			after.Round = ptr(s.Round)
		}
		return before, after, nil
	})
}

// ofCard is the draft Tim's wording on the card at stands on, see Card's
// At: the card's own place, or for his words on a card of their own the
// draft they were typed into, -1 for none.
func ofCard(at int) int {
	if at < 0 {
		return -2 - at
	}
	return at
}

// Redrafted shows the round of drafts a Redraft wrote, as Tim asked with
// asked, and picks its first draft: his act, which Z takes back to the
// round and the draft before. It goes in unless his own wording is in:
// that stays in the brief until he picks a draft, so a redraft never
// puts the model's words in place of his. His card stays as it was, as
// he asked on 12 December 2026: the round carries the draft he typed
// into at its place, see stories.Redraft, and his wording moves onto
// it, picked if it was, with its switch to the Original.
//
// Write pressed puts the story under those done in its list, an act of
// its own, see Work, and so do the drafts landing, see landed, which Z
// takes back with the drafts.
func (r *Review) Redrafted(brief, id string, round int, asked string) error {
	// The line says what Tim asked, so the log keeps the instruction with
	// the redraft, see the spec's Redraft.
	return r.landing(brief, id, store.ActRedraft, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before, after, err := shown(s, round)
		if err == nil {
			landed(b, s, &before, &after)
		}
		return before, after, err
	}, strings.TrimSpace(asked))
}

// CaughtUp shows the round of drafts the app wrote of a story that moved on
// after its research, see stories.Outgrown: the app's own act, which Z takes
// back to the drafts before. The story keeps its place, and one Tim marked done
// or chose the words of meanwhile keeps what it shows too, so nothing changes
// under his hand. Write gives it the new facts then.
func (r *Review) CaughtUp(brief, id string, round int) error {
	return r.landing(brief, id, store.ActAutoRedraft, func(_ *store.Brief, s *store.Story) (mark, mark, error) {
		if s.Done || stories.Tended(s) {
			return mark{}, mark{}, nil
		}
		return shown(s, round)
	})
}

// ErrCardChanged is a polish of words Tim changed while it was written.
var ErrCardChanged = errors.New("you changed the card while it was being polished, so your words stay. Press Polish again to polish them")

// Polished puts a polish on the card it was made from, see stories.Polish,
// in place of its words, as Tim's own wording there: his act, which Z
// takes back to the words before. Every other card stays as it is, and so
// does what he picked, as he asked on 21 December 2026, issue 417: the
// polish goes into the brief when its card is the one picked. On a
// model's draft the card becomes his, its switch putting the Original
// back, as when he types into it. Words he changed on the card meanwhile
// are never lost under the polish, which is given up, ErrCardChanged.
// Like Write, the polish landing puts the story under those done, see
// landed.
func (r *Review) Polished(brief, id string, p stories.Polished) error {
	return r.landing(brief, id, store.ActPolish, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		at, ok := polishedCard(s, p)
		if !ok {
			return mark{}, mark{}, ErrCardChanged
		}
		before := mark{Mine: ptr(s.Mine), Edit: editNow(s)}
		// The card in the brief, which stays the one in hand.
		in := s.StandsOn()
		s.Hand(at)
		s.HandEdit = &p.Draft
		if at >= 0 {
			s.EditOf = &at
		}
		if in == at {
			s.Mine = true
		} else {
			s.Hand(in)
		}
		after := mark{Mine: ptr(s.Mine), Edit: editNow(s)}
		landed(b, s, &before, &after)
		return before, after, nil
	}, "")
}

// WordsChecked puts what the fact check found of Tim's own sentences on
// his cards of the story, see stories.CheckWords, and says whether a mark
// changed: a sentence the sources say otherwise is marked, see
// store.Draft's Unstated, and one they no longer do, since his note says
// more now, loses its mark. It changes no word of his and is no act, so
// the log has no line of it, and a sentence he changed meanwhile is left
// alone.
func (r *Review) WordsChecked(brief, id string, found []stories.Checked) (bool, error) {
	b, err := r.Store.Brief(r.Store.Home(brief, id))
	if err != nil {
		return false, err
	}
	if s, err := story(&b, id); err != nil || !markWords(s, found) {
		return false, err
	}
	return true, r.onWork(brief, id, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		markWords(s, found)
		return nil
	})
}

// markWords marks found on every wording of Tim's of s, and says whether
// that changed a mark.
func markWords(s *store.Story, found []stories.Checked) bool {
	changed := false
	mark := func(d store.Draft) store.Draft {
		text := d.Headline + "\n" + d.Blurb
		var marks []string
		if d.Unstated != "" {
			marks = strings.Split(d.Unstated, "\n")
		}
		for _, c := range found {
			has := slices.Contains(marks, c.Text)
			switch {
			case has && !c.Differs:
				marks = slices.DeleteFunc(marks, func(m string) bool { return m == c.Text })
			case !has && c.Differs && strings.Contains(text, c.Text):
				marks = append(marks, c.Text)
			}
		}
		was := d.Unstated
		d.Unstated = strings.Join(marks, "\n")
		changed = changed || d.Unstated != was
		return d
	}
	if s.HandEdit != nil {
		d := mark(*s.HandEdit)
		s.HandEdit = &d
	}
	s.Edits = slices.Clone(s.Edits)
	for i := range s.Edits {
		s.Edits[i].Draft = mark(s.Edits[i].Draft)
	}
	return changed
}

// polishedCard is the card the polish p goes on, as At in stories.Polished,
// false when Tim changed his words on it since the polish began. Drafts
// that landed meanwhile moved his card onto their round, see shown, where
// it is known by its words.
func polishedCard(s *store.Story, p stories.Polished) (int, bool) {
	if same(s.On(p.At), p.His) {
		return p.At, true
	}
	if p.His != nil {
		for _, at := range s.Edited() {
			if same(s.On(at), p.His) {
				return at, true
			}
		}
	}
	return 0, false
}

// Researched keeps what research found of a story, before the drafts it
// writes from that, ResearchDrafted. Research Tim asked for is a line of
// its own in the log. Undo passes over this line, see isAct, and takes
// back the drafts, which sets what research found aside. Research of a
// story taken into the brief, which he did not ask for, logs nothing. of is
// the items the run began from: once one of them was taken out of the story
// nothing is kept, stories.ErrParted, see stories.Parted.
func (r *Review) Researched(brief, id string, found store.Research, asked bool, of []string) error {
	return afterSend(func() error {
		r.mu.Lock()
		defer r.mu.Unlock()
		holds := brief
		if err := r.Store.UpdateWork(brief, id, func(b *store.Brief) error {
			holds = b.ID
			s, err := story(b, id)
			if err != nil {
				return err
			}
			if stories.Parted(*s, of) {
				return stories.ErrParted
			}
			s.Research = &found
			// What the user said of an answer while this run went on stands.
			r.guided(id, &found)
			return nil
		}); err != nil {
			return err
		}
		if !asked {
			return nil
		}
		_, err := r.Store.Decisions().Append(store.Decision{Act: store.ActResearch, Brief: holds, Story: id})
		return err
	})
}

// Picked keeps on story id of brief the pages its drafts read whole, which
// Write picked of what a stopped research had read, and the facts it found to be
// of other matters, see research.Run.Pick. It is no act, and Undo of that Write
// leaves it. Research that went on or was set aside meanwhile keeps its own.
func (r *Review) Picked(brief, id string, found store.Research) error {
	return r.onWork(brief, id, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		if now := s.Found(); now != nil && now.Runs == found.Runs && now.Turns == found.Turns {
			now.Facts, now.NewsPages, now.NewsPicked = found.Facts, found.NewsPages, found.NewsPicked
		}
		return nil
	})
}

// DraftsLanded keeps when the drafts written from the last run of
// research on story id of brief landed, so its pane says when, as Tim
// chose on 17 December 2026. It is no act: Undo takes the drafts back,
// and the run keeps when they once landed.
func (r *Review) DraftsLanded(brief, id string, at time.Time) error {
	return r.onWork(brief, id, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		if s.Research != nil && len(s.Research.Ran) > 0 {
			s.Research.Ran[len(s.Research.Ran)-1].Drafted = at
		}
		return nil
	})
}

// GoesOn keeps the stories of earlier briefs that the story id of brief goes
// on from, see memory.From, and those closest to it, with what research
// found. It is no act.
func (r *Review) GoesOn(brief, id string, from []store.Continued, near []store.Near) error {
	return r.onWork(brief, id, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		if found := s.Found(); found != nil {
			found.Continues, found.Near = from, near
		}
		return nil
	})
}

// Knew keeps what of an earlier part of its storyline the reader of story id of
// brief needs, nil for nothing, with what its research found, for its drafts to
// say, see memory.Before. It is no act.
func (r *Review) Knew(brief, id string, known *store.Known) error {
	return r.onWork(brief, id, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		if found := s.Found(); found != nil {
			found.Known = known
		}
		return nil
	})
}

// NothingSaid keeps at the last run of research on story id of brief that
// nothing says what the story is, so no drafts were written from it, see
// stories.ErrNothingSaid. The research log at the foot of the pane shows
// it, as every other thing a run came to that is no page. It is no act.
func (r *Review) NothingSaid(brief, id string, at time.Time) error {
	return r.unwritten(brief, id, store.Step{What: store.StepWords, Words: "What the story is, to write drafts from", At: at})
}

// NoStoryYet is NothingSaid for a story of a number research found neither
// who moved nor why, see stories.NoStoryYet.
func (r *Review) NoStoryYet(brief, id string, at time.Time) error {
	return r.unwritten(brief, id, store.Step{What: store.StepStory, Words: "Who moved the number, or why did it move?", At: at})
}

// unwritten keeps at the last run of research on story id of brief the step
// that says why no drafts were written from it.
func (r *Review) unwritten(brief, id string, step store.Step) error {
	return r.onWork(brief, id, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		if s.Research == nil || len(s.Research.Ran) == 0 {
			return nil
		}
		ran := &s.Research.Ran[len(s.Research.Ran)-1]
		if step.What == store.StepStory {
			step.Answer = s.Research.Nobody
		}
		ran.Steps = append(ran.Steps, step)
		return nil
	})
}

// What the fact check checked, in the research log: a round's drafts, and
// the polish of a card, which is held to the card's own words.
const (
	draftsChecked = "Do the sources say what the drafts say?"
	polishChecked = "Does the polish say what its card said?"
)

// checkEnds is what the research log says of a check that did not end whole.
var checkEnds = map[stories.CheckEnd]string{
	stories.CheckUnanswered: "The check did not answer",
	stories.CheckUnmended:   "Checked, but what it doubted could not be put right",
	stories.CheckNotAgain:   "Checked, but not again after it was put right",
}

// FactChecked keeps at the last run of research on story id of brief how
// the fact check of its new drafts, or of a polish, ended, as took has it:
// how far it got, and each sentence that stayed though the sources do not
// say it. Drafts nobody checked looked like checked ones, issue 597. A
// check with nothing to say is said only over an earlier one that had
// something, so the log never leaves standing what the new drafts are past.
// It is no act, and nothing on the cards says it.
func (r *Review) FactChecked(brief, id string, took stories.Result, polish bool, at time.Time) error {
	return r.onWork(brief, id, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		if s.Research == nil || len(s.Research.Ran) == 0 {
			return nil
		}
		ran := &s.Research.Ran[len(s.Research.Ran)-1]
		step := store.Step{What: store.StepCheck, Words: draftsChecked, At: at}
		if polish {
			step.Words = polishChecked
		}
		var steps []store.Step
		// The pane lists the newest first, so the first sentence goes last.
		for _, text := range slices.Backward(took.NoSource) {
			one := step
			one.Answer = text
			steps = append(steps, one)
		}
		if end := checkEnds[took.CheckEnd]; end != "" {
			step.Failed, step.Short = true, end
			steps = append(steps, step)
		}
		if len(steps) == 0 {
			for _, was := range slices.Backward(ran.Steps) {
				if was.What != step.What || was.Words != step.Words {
					continue
				}
				if !was.Found {
					step.Found = true
					steps = append(steps, step)
				}
				break
			}
		}
		ran.Steps = append(ran.Steps, steps...)
		return nil
	})
}

// ResearchDrafted shows the round of drafts written from what research
// found, as Redrafted does, Tim's act. Undo takes the drafts back and
// sets the research aside with them, as he asked on 15 December 2026, so
// a research that went the wrong way steers no later Write. Redo brings
// both back. The drafts landing put the story under those done in
// its list, see landed.
func (r *Review) ResearchDrafted(brief, id string, round int) error {
	return r.landing(brief, id, store.ActRedraft, func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before, after, err := shown(s, round)
		if err == nil {
			landed(b, s, &before, &after)
		}
		before.Aside, after.Aside = ptr(true), ptr(false)
		return before, after, err
	})
}

// shown shows round of the story's drafts, and keeps Tim's own wording
// over the draft it was typed into: every card he edited in the round
// shown before moves onto the draft the new round carried for it, see
// stories.Redraft, the one picked staying picked.
func shown(s *store.Story, round int) (mark, mark, error) {
	// The first new draft is picked, a card of his only where he had it
	// picked, see below.
	first, fresh := -1, -1
	var kept []int
	for i, d := range s.Drafts {
		if d.Round != round {
			continue
		}
		if first < 0 {
			first = i
		}
		if d.Kept {
			kept = append(kept, i)
		} else if fresh < 0 {
			fresh = i
		}
	}
	if first < 0 {
		return mark{}, mark{}, fmt.Errorf("the story has no round %d of drafts", round)
	}
	before := mark{Round: ptr(s.Round), Picked: ptr(s.Picked), Mine: ptr(s.Mine), Edit: editNow(s)}
	picked := first
	if fresh >= 0 {
		picked = fresh
	}
	// Each card he edited goes onto the kept draft with the same words,
	// each kept draft taken once.
	moved, taken := map[int]int{}, map[int]bool{}
	for _, o := range s.Edited() {
		for _, k := range kept {
			if !taken[k] && s.Drafts[k].Headline == s.Drafts[o].Headline && s.Drafts[k].Blurb == s.Drafts[o].Blurb {
				moved[o], taken[k] = k, true
				break
			}
		}
	}
	if s.EditOf != nil && s.HandEdit != nil {
		if k, ok := moved[*s.EditOf]; ok {
			if !s.Mine && s.Picked == *s.EditOf {
				picked = k
			}
			s.EditOf = ptr(k)
		}
	}
	for i, e := range s.Edits {
		if k, ok := moved[e.Of]; ok {
			s.Edits = slices.Clone(s.Edits)
			s.Edits[i].Of = k
		}
	}
	s.Round, s.Picked = round, picked
	// The draft picked is the card in hand, unless his wording is in.
	if !s.Mine {
		s.Hand(s.Picked)
	}
	after := mark{Round: ptr(s.Round), Picked: ptr(s.Picked), Mine: ptr(s.Mine), Edit: editNow(s)}
	return before, after, nil
}

// Edit keeps Tim's own wording of a story as he types it, at once, and
// puts it into the brief. Typed into a draft of the model's, it takes
// that draft's place, EditOf, so his card is the card he typed into and
// the model's words stay one switch away, see Cards. at is the card he
// typed into, see Card's At, as he had it: drafts that landed before his
// first words were kept picked another, and his words stay on his card
// all the same, issue 498. It is logged once he is done, see EditDone,
// not once a letter, with the wording the story had before he started.
func (r *Review) Edit(brief, id string, at int, headline, blurb string) error {
	return r.edit(brief, id, ofCard(at), func(store.Draft, bool) (store.Draft, error) {
		return store.Draft{Headline: headline, Blurb: blurb}, nil
	})
}

// edit is Edit with the draft typed into, of, the one picked for none of
// the story's, and the wording worked out from the one there was, false
// when there was none.
func (r *Review) edit(brief, id string, of int, wording func(was store.Draft, ok bool) (store.Draft, error)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Store.UpdateOpen(brief, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		if of < 0 || of >= len(s.Drafts) {
			of = s.Picked
		} else {
			of = carried(s, of)
		}
		// Typed into a draft of the model's.
		model := !s.Mine && of >= 0 && of < len(s.Drafts)
		was, ok := s.Wording()
		if model {
			was = s.Drafts[of]
		}
		d, err := wording(was, ok || model)
		if err != nil {
			return err
		}
		key := brief + "/" + id
		if _, ok := r.typing[key]; !ok {
			if r.typing == nil {
				r.typing = map[string]mark{}
			}
			r.typing[key] = mark{Edit: editNow(s), Mine: ptr(s.Mine)}
			// His words go on the card of the draft he typed into, and
			// his words on every other card stay.
			if model {
				s.Hand(of)
				s.EditOf = ptr(of)
			}
		}
		// What a polish of his words made up stays marked as he types on,
		// until he takes it out, see store.Story.MarksOn.
		made := ""
		if s.Mine && s.HandEdit != nil {
			made = s.HandEdit.Unstated
		}
		s.HandEdit = &store.Draft{Headline: oneLine(d.Headline), Blurb: thebrief.Lines(d.Blurb), Unstated: made}
		s.Mine = true
		return nil
	})
}

// carried is where the draft of of s stands in the round shown: a round
// that landed carried a draft he had edited into itself, see
// stories.Redraft, and words typed over the one before go on it, as those
// kept before the landing do, see shown. A draft carried nowhere is
// itself.
func carried(s *store.Story, of int) int {
	was := s.Drafts[of]
	if was.Round == s.Round {
		return of
	}
	for _, i := range s.Shown() {
		if d := s.Drafts[i]; d.Kept && d.Headline == was.Headline && d.Blurb == was.Blurb {
			return i
		}
	}
	return of
}

// EditEmail keeps what the user typed into a story where it stands in
// the email, as Edit keeps what is typed into its card: typed is what
// the email reads there now and shown what it read when the story was
// kept last, or gone into, see brief.Typed. draft is the one the email
// showed there, see PreviewField: drafts that landed under the caret
// picked another, and the words stay on a card of the one typed over,
// issue 510.
func (r *Review) EditEmail(brief, id string, draft int, shown, typed thebrief.Words) error {
	tags := thebrief.Tags(r.Store)
	return r.edit(brief, id, draft, func(was store.Draft, ok bool) (store.Draft, error) {
		if !ok {
			return was, fmt.Errorf("the email has no words of the story %s to type into", id)
		}
		return thebrief.Typed(was, tags, shown, typed), nil
	})
}

// EditDone logs the wording Tim typed into a story, or into the brief's
// title and opening line for "", once he left the field.
func (r *Review) EditDone(brief, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.typed(brief, id, proposed{})
}

// typed logs what was typed into the story id, or the brief for "",
// since the last time, as a hand edit. Called with r.mu held.
func (r *Review) typed(brief, id string, prop proposed) error {
	// An earlier brief takes no act, see noteDone.
	if err := r.Store.Newest(brief); err != nil {
		return err
	}
	key := brief + "/" + id
	before, ok := r.typing[key]
	if !ok {
		return nil
	}
	delete(r.typing, key)
	b, err := r.Store.Brief(brief)
	if err != nil {
		return err
	}
	var after mark
	d := store.Decision{Act: store.ActHandEdit, Brief: brief, Story: id}
	if id == "" {
		after = mark{Title: ptr(b.Title)}
		if *before.Title == *after.Title {
			return nil
		}
	} else {
		s, err := story(&b, id)
		if err != nil {
			return err
		}
		after = mark{Edit: editNow(s), Mine: ptr(s.Mine)}
		if same(before.Edit.D, s.HandEdit) && *before.Mine == s.Mine && sameOf(before.Edit.Of, s.EditOf) {
			return nil
		}
		if prop == (proposed{}) {
			prop = proposalOf(&b, s)
		}
		// The draft his words took the place of, which drafts that landed
		// meanwhile no longer have picked.
		of := s.Picked
		if s.EditOf != nil {
			of = *s.EditOf
		}
		if of >= 0 && of < len(s.Drafts) {
			prop.Draft = &s.Drafts[of]
		}
	}
	return r.log(d, prop, before, after)
}

// same says two wordings read alike. Their marks are the app's, which a
// check of them may change at any moment, never words of the user's.
func same(a, b *store.Draft) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	x, y := *a, *b
	x.Unstated, y.Unstated, x.Mended, y.Mended = "", "", "", ""
	x.Checked, y.Checked = 0, 0
	return x == y
}

func sameOf(a, b *int) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// Retitle keeps the brief's title, the email's subject, as Tim types it,
// "" for the brief's own, logged once he is done, see EditDone with "".
func (r *Review) Retitle(brief, title string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Store.UpdateOpen(brief, func(b *store.Brief) error {
		key := brief + "/"
		if _, ok := r.typing[key]; !ok {
			if r.typing == nil {
				r.typing = map[string]mark{}
			}
			r.typing[key] = mark{Title: ptr(b.Title)}
		}
		b.Title = oneLine(title)
		return nil
	})
}

// oneLine is typed text on one line, every run of white space one space.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Card is one draft of a story as its pane shows it.
type Card struct {
	// N is what picking the card puts in the brief: the draft's place
	// among the story's drafts, -1 for Tim's own wording. At is the
	// draft the card stands for, which stays while it switches between
	// his words and the model's. His own wording on a card of its own
	// has At below 0, -2 less the draft it was typed into, -1 for none,
	// see ofCard. Edited says the card holds both, and offers the
	// switch.
	N        int    `json:"n"`
	At       int    `json:"at"`
	Edited   bool   `json:"edited"`
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
	Seconds  int    `json:"seconds"`
	Picked   bool   `json:"picked"`
	// Asked is what Tim asked of the round, empty for the first.
	Asked string `json:"asked"`
	// Unstated are the numbers no source states, as the card writes them,
	// and its sentences the sources say otherwise, which the card marks,
	// see store.Draft. Tim's
	// words typed into a draft, or sentences dragged into it from
	// another, keep the marks of the round's drafts they still say, so
	// those he has not taken out yet stay marked as he edits, see
	// store.Story.MarksOn, and so do those a polish of his words made
	// up. A card of his words alone has only the last.
	Unstated []string `json:"unstated"`
	// Was is what the card read before the polish it shows, so it marks
	// what the polish changed, nil for words that are no polish, see
	// store.Draft's From.
	Was *store.Words `json:"was"`
}

// noRound is the round of no draft: his words on a card of their own keep
// the marks of a polish of them alone.
const noRound = -1

// Cards is the drafts the story's pane shows, the round shown. Tim's own
// wording stands on the card of the draft he typed into, in its place,
// as he asked on 11 December 2026, on every card he typed into, as he
// asked on 21 December 2026. The card in hand switches back to the
// model's words while they are picked. His wording from a draft no
// longer shown, or from before it was kept where it started, stands
// first on a card of its own.
func Cards(s *store.Story) []Card {
	out := []Card{}
	shown := s.Shown()
	type words struct {
		of   int
		d    store.Draft
		hand bool
	}
	var his []words
	if s.HandEdit != nil {
		of := -1
		if s.EditOf != nil {
			of = *s.EditOf
		}
		his = append(his, words{of, *s.HandEdit, true})
	}
	for _, e := range s.Edits {
		his = append(his, words{e.Of, e.Draft, false})
	}
	on := func(i int) *words {
		for k := range his {
			if his[k].of == i {
				return &his[k]
			}
		}
		return nil
	}
	for _, w := range his {
		if !slices.Contains(shown, w.of) {
			out = append(out, Card{N: -1, At: -2 - w.of, Headline: w.d.Headline, Blurb: w.d.Blurb, Seconds: thebrief.Seconds(w.d), Picked: w.hand && s.Mine, Unstated: lines(s.MarksOn(w.d, noRound)), Was: was(w.d)})
		}
	}
	for _, i := range shown {
		d := s.Drafts[i]
		w := on(i)
		if w != nil && (!w.hand || s.Mine || s.Picked != i) {
			out = append(out, Card{N: -1, At: i, Edited: true, Headline: w.d.Headline, Blurb: w.d.Blurb, Seconds: thebrief.Seconds(w.d), Picked: w.hand && s.Mine, Asked: d.Asked, Unstated: lines(s.MarksOn(w.d, d.Round)), Was: was(w.d)})
			continue
		}
		out = append(out, Card{N: i, At: i, Edited: w != nil, Headline: d.Headline, Blurb: d.Blurb, Seconds: thebrief.Seconds(d), Picked: !s.Mine && s.Picked == i, Asked: d.Asked, Unstated: lines(d.Unstated)})
	}
	return out
}

// was is what a card of the wording d read before its polish, nil when d
// is none.
func was(d store.Draft) *store.Words {
	if d.From == (store.Words{}) {
		return nil
	}
	return &d.From
}

// lines is text cut at its line breaks, never nil, so the card always
// has a list.
func lines(text string) []string {
	if text == "" {
		return []string{}
	}
	return strings.Split(text, "\n")
}
