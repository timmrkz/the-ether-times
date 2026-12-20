package review

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	thebrief "ethertimes/internal/brief"
	"ethertimes/internal/store"
)

// Tim's acts on the drafts of a story and on the brief as a whole, see
// the spec's Story and Redraft: which draft goes in, his own wording,
// which round of drafts the story shows after a Redraft, and the
// brief's title and opening line as he typed them. Each is a line in
// the decision log, and Z takes each back. The drafts themselves are the
// model's, written by internal/stories, and only ever added to.

// Pick puts the draft n of the story's drafts into the brief, or Tim's
// own wording for -1.
func (r *Review) Pick(brief, id string, n int) error {
	return r.act(brief, id, ptr(store.ActVariant), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before := mark{Picked: ptr(s.Picked), Mine: ptr(s.Mine)}
		switch {
		case n == -1 && s.HandEdit == nil:
			return mark{}, mark{}, errors.New("the story has no wording of Tim's own")
		case n == -1:
			s.Mine = true
		case n < 0 || n >= len(s.Drafts):
			return mark{}, mark{}, fmt.Errorf("the story has no draft %d", n)
		default:
			s.Picked, s.Mine = n, false
			if s.Drafts[n].Round != s.Round {
				before.Round = ptr(s.Round)
				s.Round = s.Drafts[n].Round
			}
		}
		after := mark{Picked: ptr(s.Picked), Mine: ptr(s.Mine)}
		if before.Round != nil {
			after.Round = ptr(s.Round)
		}
		return before, after, nil
	})
}

// Next picks the next draft of those the story shows, after the last the
// first, and Tim's own wording among them first, as V does on Today.
func (r *Review) Next(brief, id string) error {
	// An earlier brief takes no act, even one with no draft to go to.
	if err := r.Store.Newest(brief); err != nil {
		return err
	}
	b, err := r.Store.Brief(brief)
	if err != nil {
		return err
	}
	s, err := story(&b, id)
	if err != nil {
		return err
	}
	cards := Cards(s)
	if len(cards) < 2 {
		return nil
	}
	at := 0
	for i, c := range cards {
		if c.Picked {
			at = i
		}
	}
	return r.Pick(brief, id, cards[(at+1)%len(cards)].N)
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
// Draft pressed puts the story among those worked on in its list, an
// act of its own, see Work, and the drafts landing put it under those
// finished since it began, see landed, which Z takes back with the
// drafts.
func (r *Review) Redrafted(brief, id string, round int, asked string) error {
	// The line says what Tim asked, so the log keeps the instruction with
	// the redraft, see the spec's Redraft.
	return r.act(brief, id, ptr(store.ActRedraft), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before, after, err := shown(s, round)
		if err == nil {
			landed(b, s, &before, &after)
		}
		return before, after, err
	}, strings.TrimSpace(asked))
}

// Polished shows the round a polish of Tim's own wording wrote, see
// stories.Polish, and puts the polish into the brief in place of his
// wording, since he asked for it: his act, which Z takes back to his
// wording and the round before. His card moves onto the round, at the
// model's draft he typed into, as after a Redraft, and keeps its switch
// to the Original. Like Draft, the polish landing puts the story under
// those finished since it began, see landed.
func (r *Review) Polished(brief, id string, round int) error {
	return r.act(brief, id, ptr(store.ActPolish), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before, after, err := shown(s, round)
		if err != nil {
			return before, after, err
		}
		// The polish is picked even when Tim picked another card while
		// it ran: he asked for it.
		for i, d := range s.Drafts {
			if d.Round == round && !d.Kept {
				s.Picked = i
				break
			}
		}
		s.Mine = false
		after.Picked, after.Mine = ptr(s.Picked), ptr(s.Mine)
		landed(b, s, &before, &after)
		return before, after, nil
	}, "")
}

// Researched keeps what research found of a story, before the drafts it
// writes from that, ResearchDrafted. Research Tim asked for is a line of
// its own in the log. Undo passes over this line, see isAct, and takes
// back the drafts, which sets what research found aside. Research of a
// story taken into the brief, which he did not ask for, logs nothing.
func (r *Review) Researched(brief, id string, found store.Research, asked bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.Store.UpdateOpen(brief, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		s.Research = &found
		return nil
	}); err != nil {
		return err
	}
	if !asked {
		return nil
	}
	_, err := r.Store.Decisions().Append(store.Decision{Act: store.ActResearch, Brief: brief, Story: id})
	return err
}

// DraftsLanded keeps when the drafts written from the last run of
// research on story id of brief landed, so its pane says when, as Tim
// chose on 17 December 2026. It is no act: Undo takes the drafts back,
// and the run keeps when they once landed.
func (r *Review) DraftsLanded(brief, id string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Store.UpdateOpen(brief, func(b *store.Brief) error {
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

// ResearchDrafted shows the round of drafts written from what research
// found, as Redrafted does, Tim's act. Undo takes the drafts back and
// sets the research aside with them, as he asked on 15 December 2026, so
// a research that went the wrong way steers no later Draft. Redo brings
// both back. The drafts landing put the story under those finished
// since it began in its list, see landed.
func (r *Review) ResearchDrafted(brief, id string, round int) error {
	return r.act(brief, id, ptr(store.ActRedraft), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		before, after, err := shown(s, round)
		if err == nil {
			landed(b, s, &before, &after)
		}
		before.Aside, after.Aside = ptr(true), ptr(false)
		return before, after, err
	})
}

// shown shows round of the story's drafts, and keeps Tim's own wording
// over the draft it was typed into.
func shown(s *store.Story, round int) (mark, mark, error) {
	first, kept := -1, -1
	for i, d := range s.Drafts {
		if d.Round != round {
			continue
		}
		if first < 0 {
			first = i
		}
		if d.Kept && s.HandEdit != nil && s.EditOf != nil {
			kept = i
		}
	}
	if first < 0 {
		return mark{}, mark{}, fmt.Errorf("the story has no round %d of drafts", round)
	}
	before := mark{Round: ptr(s.Round), Picked: ptr(s.Picked), Mine: ptr(s.Mine)}
	picked := first
	if kept >= 0 {
		before.Edit = &editMark{D: s.HandEdit, Of: s.EditOf}
		if !s.Mine && s.Picked == *s.EditOf {
			picked = kept
		}
		s.EditOf = ptr(kept)
	}
	s.Round, s.Picked = round, picked
	after := mark{Round: ptr(s.Round), Picked: ptr(s.Picked), Mine: ptr(s.Mine)}
	if kept >= 0 {
		after.Edit = &editMark{D: s.HandEdit, Of: s.EditOf}
	}
	return before, after, nil
}

// Edit keeps Tim's own wording of a story as he types it, at once, and
// puts it into the brief. Typed into a draft of the model's, it takes
// that draft's place, EditOf, so his card is the card he typed into and
// the model's words stay one switch away, see Cards. It is logged once
// he is done, see EditDone, not once a letter, with the wording the
// story had before he started.
func (r *Review) Edit(brief, id, headline, blurb string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Store.UpdateOpen(brief, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		key := brief + "/" + id
		if _, ok := r.typing[key]; !ok {
			if r.typing == nil {
				r.typing = map[string]mark{}
			}
			r.typing[key] = mark{Edit: &editMark{D: s.HandEdit, Of: s.EditOf}, Mine: ptr(s.Mine)}
			if !s.Mine && s.Picked >= 0 && s.Picked < len(s.Drafts) {
				s.EditOf = ptr(s.Picked)
			}
		}
		s.HandEdit = &store.Draft{Headline: oneLine(headline), Blurb: thebrief.Lines(blurb)}
		s.Mine = true
		return nil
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
		after = mark{Edit: &editMark{D: s.HandEdit, Of: s.EditOf}, Mine: ptr(s.Mine)}
		if same(before.Edit.D, s.HandEdit) && *before.Mine == s.Mine {
			return nil
		}
		if prop == (proposed{}) {
			prop = proposalOf(&b, s)
		}
		if s.Picked >= 0 && s.Picked < len(s.Drafts) {
			prop.Draft = &s.Drafts[s.Picked]
		}
	}
	return r.log(d, prop, before, after)
}

func same(a, b *store.Draft) bool {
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
	// his words and the model's, -1 for his own wording on a card of its
	// own. Edited says the card holds both, and offers the switch.
	N        int    `json:"n"`
	At       int    `json:"at"`
	Edited   bool   `json:"edited"`
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
	Seconds  int    `json:"seconds"`
	Picked   bool   `json:"picked"`
	// Asked is what Tim asked of the round, empty for the first.
	Asked string `json:"asked"`
	// Unstated are the numbers of the model's draft no source states,
	// as it writes them, which the card marks, see store.Draft. Tim's
	// words typed into a draft, or sentences dragged into it from
	// another, keep the marks of the round's drafts they still say, so
	// those he has not taken out yet stay marked as he edits, see
	// store.Story.MarksOn, and a card of his words alone has none.
	Unstated []string `json:"unstated"`
}

// Cards is the drafts the story's pane shows, the round shown. Tim's own
// wording stands on the card of the draft he typed into, in its place,
// as he asked on 11 December 2026, and that card switches back to the
// model's words while they are picked. His wording from a draft no
// longer shown, or from before it was kept where it started, stands
// first on a card of its own.
func Cards(s *store.Story) []Card {
	out := []Card{}
	shown := s.Shown()
	in := s.HandEdit != nil && s.EditOf != nil && slices.Contains(shown, *s.EditOf)
	if s.HandEdit != nil && !in {
		out = append(out, Card{N: -1, At: -1, Headline: s.HandEdit.Headline, Blurb: s.HandEdit.Blurb, Seconds: thebrief.Seconds(*s.HandEdit), Picked: s.Mine, Unstated: []string{}})
	}
	for _, i := range shown {
		d := s.Drafts[i]
		if in && i == *s.EditOf && (s.Mine || s.Picked != i) {
			out = append(out, Card{N: -1, At: i, Edited: true, Headline: s.HandEdit.Headline, Blurb: s.HandEdit.Blurb, Seconds: thebrief.Seconds(*s.HandEdit), Picked: s.Mine, Asked: d.Asked, Unstated: lines(s.MarksOn(s.HandEdit.Headline+"\n"+s.HandEdit.Blurb, d.Round))})
			continue
		}
		out = append(out, Card{N: i, At: i, Edited: in && i == *s.EditOf, Headline: d.Headline, Blurb: d.Blurb, Seconds: thebrief.Seconds(d), Picked: !s.Mine && s.Picked == i, Asked: d.Asked, Unstated: lines(d.Unstated)})
	}
	return out
}

// lines is text cut at its line breaks, never nil, so the card always
// has a list.
func lines(text string) []string {
	if text == "" {
		return []string{}
	}
	return strings.Split(text, "\n")
}
