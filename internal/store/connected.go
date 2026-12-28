package store

import (
	"cmp"
	"slices"
)

// Connected is what the user said by hand of the stories A and B, by their
// IDs, A before B: that they are one running story, told over several days, or
// with Apart that they are not, as they asked on 27 December 2026. A story
// queued into the next brief keeps its ID, so what was said follows it.
//
// What research finds stays with the story, Research.Continues, and which
// stories are one is worked out from both, see running.go in
// internal/review. It is kept here
// and not in a brief, since it is of two briefs, and one that went out never
// changes. See docs/decisions/2026-12-27-connected-by-hand.md.
type Connected struct {
	A     string `json:"a"`
	B     string `json:"b"`
	Apart bool   `json:"apart,omitempty"`
	Newer Newer  `json:",embed"`
}

// Said is what was said of two stories, or nothing.
type Said string

// What was said.
const (
	SaidNothing Said = ""
	SaidOne     Said = "one"
	SaidApart   Said = "apart"
)

func pairOf(a, b string) (string, string) { return min(a, b), max(a, b) }

// Said is what the user said of the stories a and b, for the running stories
// Today shows.
func (d *Data) Said(a, b string) Said { return saidOf(d.Connected, a, b) }

// Say keeps what the user says of a and b in place of what they said before.
func (d *Data) Say(a, b string, said Said) { d.Connected = saying(d.Connected, a, b, said) }

// JudgedAs is what the user answered of the stories a and b alone, see
// Data.Judged.
func (d *Data) JudgedAs(a, b string) Said { return saidOf(d.Judged, a, b) }

// Judge keeps the answer said of a and b in place of the one before.
func (d *Data) Judge(a, b string, said Said) { d.Judged = saying(d.Judged, a, b, said) }

func saidOf(pairs []Connected, a, b string) Said {
	a, b = pairOf(a, b)
	for _, c := range pairs {
		if c.A == a && c.B == b {
			return c.said()
		}
	}
	return SaidNothing
}

func (c Connected) said() Said {
	if c.Apart {
		return SaidApart
	}
	return SaidOne
}

func saying(pairs []Connected, a, b string, said Said) []Connected {
	a, b = pairOf(a, b)
	pairs = slices.DeleteFunc(slices.Clone(pairs), func(c Connected) bool { return c.A == a && c.B == b })
	if said != SaidNothing {
		pairs = append(pairs, Connected{A: a, B: b, Apart: said == SaidApart})
	}
	slices.SortFunc(pairs, func(x, y Connected) int { return cmp.Or(cmp.Compare(x.A, y.A), cmp.Compare(x.B, y.B)) })
	return pairs
}

// Told is a story in a brief, or in the one being made, as the running stories
// read it, from the brief's index: its words as the brief tells it, Sent once
// that brief went out, none for a story with no draft, whose headline may be
// the title of a post, which Forget takes out, the stories merged into it, and
// those of earlier briefs research found it goes on from, by their IDs.
type Told struct {
	Brief    string   `json:"-"`
	Sent     bool     `json:"-"`
	Story    string   `json:"story"`
	Headline string   `json:"headline,omitempty"`
	Blurb    string   `json:"blurb,omitempty"`
	Merged   []string `json:"merged,omitempty"`
	From     []string `json:"from,omitempty"`
}

// ToldAs is the story st of brief as that brief tells it, or would.
func ToldAs(brief string, st *Story) Told {
	t := Told{Brief: brief, Story: st.ID, Merged: slices.Clone(st.Merged)}
	if d, ok := st.Chosen(); ok {
		t.Headline, t.Blurb = d.Headline, d.Blurb
	}
	if found := st.Found(); found != nil {
		for _, c := range found.Continues {
			t.From = append(t.From, c.Story)
		}
	}
	return t
}

// Told is the stories every brief tells, the oldest brief first, each brief's
// in its order. A damaged brief gives those it had when it was last counted.
func (s *Store) Told() ([]Told, error) {
	s.briefs.Lock()
	defer s.briefs.Unlock()
	ids, err := s.everyBrief()
	if err != nil {
		return nil, err
	}
	var out []Told
	for _, id := range ids {
		x, err := s.indexOf(id)
		if err != nil {
			return nil, err
		}
		for _, t := range x.Told {
			t.Brief, t.Sent = id, x.Step == StepSent
			out = append(out, t)
		}
	}
	return out, nil
}
