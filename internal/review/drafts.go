package review

import (
	"errors"
	"fmt"
	"strings"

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
// puts the model's words in place of his.
func (r *Review) Redrafted(brief, id string, round int, asked string) error {
	// The line says what Tim asked, so the log keeps the instruction with
	// the redraft, see the spec's Redraft.
	return r.act(brief, id, ptr(store.ActRedraft), func(b *store.Brief, s *store.Story) (mark, mark, error) {
		first := -1
		for i, d := range s.Drafts {
			if d.Round == round {
				first = i
				break
			}
		}
		if first < 0 {
			return mark{}, mark{}, fmt.Errorf("the story has no round %d of drafts", round)
		}
		before := mark{Round: ptr(s.Round), Picked: ptr(s.Picked), Mine: ptr(s.Mine)}
		s.Round, s.Picked = round, first
		return before, mark{Round: ptr(s.Round), Picked: ptr(s.Picked), Mine: ptr(s.Mine)}, nil
	}, strings.TrimSpace(asked))
}

// Edit keeps Tim's own wording of a story as he types it, at once, and
// puts it into the brief. It is logged once he is done, see EditDone,
// not once a letter, with the wording the story had before he started.
func (r *Review) Edit(brief, id, headline, blurb string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		s, err := story(b, id)
		if err != nil {
			return err
		}
		key := brief + "/" + id
		if _, ok := r.typing[key]; !ok {
			if r.typing == nil {
				r.typing = map[string]mark{}
			}
			r.typing[key] = mark{Edit: &editMark{D: s.HandEdit}, Mine: ptr(s.Mine)}
		}
		s.HandEdit = &store.Draft{Headline: oneLine(headline), Blurb: oneLine(blurb)}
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
		after = mark{Title: ptr(b.Title), Opening: ptr(b.OpeningEdit)}
		if *before.Title == *after.Title && *before.Opening == *after.Opening {
			return nil
		}
	} else {
		s, err := story(&b, id)
		if err != nil {
			return err
		}
		after = mark{Edit: &editMark{D: s.HandEdit}, Mine: ptr(s.Mine)}
		if same(before.Edit.D, s.HandEdit) && *before.Mine == s.Mine {
			return nil
		}
		if prop == (proposed{}) {
			prop = proposed{Default: s.Default, Votes: s.Votes, Simulations: simulations(&b), Score: s.Score}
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

// Retitle keeps the brief's title and opening line as Tim types them,
// "" for the brief's own, logged once he is done, see EditDone with "".
func (r *Review) Retitle(brief, title, opening string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Store.UpdateBrief(brief, func(b *store.Brief) error {
		key := brief + "/"
		if _, ok := r.typing[key]; !ok {
			if r.typing == nil {
				r.typing = map[string]mark{}
			}
			r.typing[key] = mark{Title: ptr(b.Title), Opening: ptr(b.OpeningEdit)}
		}
		b.Title, b.OpeningEdit = oneLine(title), oneLine(opening)
		return nil
	})
}

// oneLine is typed text on one line, every run of white space one space.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// Card is one draft of a story as its pane shows it.
type Card struct {
	// N is the draft's place among the story's drafts, -1 for Tim's own
	// wording.
	N        int    `json:"n"`
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
	Seconds  int    `json:"seconds"`
	Picked   bool   `json:"picked"`
	// Asked is what Tim asked of the round, empty for the first.
	Asked string `json:"asked"`
}

// Cards is the drafts the story's pane shows: Tim's own wording first,
// when he has one, then the drafts of the round shown.
func Cards(s *store.Story) []Card {
	out := []Card{}
	if s.HandEdit != nil {
		out = append(out, Card{N: -1, Headline: s.HandEdit.Headline, Blurb: s.HandEdit.Blurb, Seconds: thebrief.Seconds(*s.HandEdit), Picked: s.Mine})
	}
	for _, i := range s.Shown() {
		d := s.Drafts[i]
		out = append(out, Card{N: i, Headline: d.Headline, Blurb: d.Blurb, Seconds: thebrief.Seconds(d), Picked: !s.Mine && s.Picked == i, Asked: d.Asked})
	}
	return out
}
