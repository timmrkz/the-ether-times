package lab

import (
	"context"
	"hash/crc32"
	"slices"

	"ethertimes/internal/store"
)

// Wording is a draft as a report carries it.
type Wording struct {
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
}

// Side is the drafts of one story written from one research of it, and what Write was
// handed for them, ask by ask, so every sentence of a draft can be held against it.
type Side struct {
	Drafts []Wording `json:"drafts"`
	Asks   []string  `json:"asks"`
}

// Pair is the drafts of one story written from two researches of it, by the same model
// and the same Write: Had from the research the brief has, New from one made anew.
type Pair struct {
	Had, New Side
	// Without is why New has no drafts, "" where it has.
	Without string
	// Pages is how many pages the new research read.
	Pages int
	// NoteSince says the story's note is another than the one the research before read.
	NoteSince bool
}

// Sides are the drafts of a Pair as an outcome keeps them: First and Second are the two
// sides in an order that tells whoever reads them nothing, and New says which of them, 1
// or 2, is the new one. Only the report carries them, no page shows them.
type Sides struct {
	First     Side `json:"first"`
	Second    Side `json:"second"`
	New       int  `json:"new"`
	NoteSince bool `json:"note_since,omitempty"`
}

// sidesOf are the drafts of p for the story id. Which stands first goes by the ID, so
// it is the same on every run.
func sidesOf(p Pair, id string) *Sides {
	if crc32.ChecksumIEEE([]byte("first "+id))%2 == 0 {
		return &Sides{First: p.New, Second: p.Had, New: 1, NoteSince: p.NoteSince}
	}
	return &Sides{First: p.Had, Second: p.New, New: 2, NoteSince: p.NoteSince}
}

const (
	// pairsMost is how many stories the test takes, all of one brief.
	pairsMost = 16
	// pairsFrom is the first day it takes a brief of, whose stories were researched since. Those
	// before it, the 8 the user compared on 30 December 2026 among them, were used to find
	// what was wrong with the new research, and one of them may wait in Queued for a later
	// brief.
	pairsFrom = "2026-12-31"
)

// before says s has drafts from research that found something the way there was, whose
// pages the language model noted, all of it since pairsFrom.
func before(s store.Story) bool {
	found := s.Found()
	return found != nil && len(found.Facts) > 0 && len(s.Drafts) > 0 && !found.TookIn() &&
		len(found.Ran) > 0 && store.DayOf(found.Ran[0].Start) >= pairsFrom
}

// researched is the stories the test takes, those of the first brief since pairsFrom that has
// any, in its own order. One brief, so that a brief made later adds nothing to what was
// counted.
func researched(st *store.Store) []Case {
	ids, err := st.Briefs()
	if err != nil {
		return nil
	}
	var out []Case
	for _, id := range slices.Sorted(slices.Values(ids)) {
		if id < pairsFrom {
			continue
		}
		b, err := st.Brief(id)
		if err != nil {
			continue
		}
		for _, of := range b.Order {
			i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == of })
			if i < 0 || b.Stories[i].Own() || !before(b.Stories[i]) {
				continue
			}
			if len(out) == pairsMost {
				return out
			}
			out = append(out, Case{No: int(crc32.ChecksumIEEE([]byte(id + of))), Brief: id, Story: of})
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// pairs writes the drafts of a story from both researches. Its key has the day of its first
// brief, so what was kept of the comparison before is not carried on.
var pairs = Test{
	Key: "drafts-31-dec", Tab: "Drafts",
	Name:    "Does the new research make better drafts?",
	Does:    "Researches the stories of your first brief since 31 December again the new way, on a copy, and has drafts written from that and from the research you had. Your briefs stay as they are. The report carries both, for you to say which are better without knowing which is which.",
	Costs:   "Costs nothing. Nothing is searched for with Exa.",
	Seconds: 300,
	Pick:    researched,
	Says:    Words{Told: "Written both ways", Whole: "Written one way"},
	Head:    "What came of it",
	Means:   "Written both ways is a story with drafts from both researches. Written one way is one that got none from the new research, and the line says why.",
	Try: func(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
		if !before(a.Story) {
			return Outcome{Came: Gone, Why: "It was researched again since"}, nil
		}
		p, err := l.Drafts(ctx, a.Case)
		if err != nil {
			return Outcome{}, err
		}
		o := Outcome{Came: Told, Said: "Ready to compare", Why: p.Without, Sides: sidesOf(p, a.Story.ID)}
		if len(p.New.Drafts) == 0 {
			o.Came = Whole
		}
		return o, nil
	},
}
