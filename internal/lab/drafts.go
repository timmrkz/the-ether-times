package lab

import (
	"cmp"
	"context"
	"fmt"
	"hash/crc32"
	"slices"

	"ethertimes/internal/store"
)

// Wording is a draft as a report carries it.
type Wording struct {
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
}

// Pair is the drafts of one story written from two researches of it, by the same model
// and the same Write: Had from the research the brief has, New from one made anew.
// Without is why New has none.
type Pair struct {
	Had, New []Wording
	Without  string
	// Pages is how many pages the new research read.
	Pages int
}

// Sides are the drafts of a Pair as an outcome keeps them: First and Second are the two sides in an order
// that tells whoever reads them nothing, and New says which of them, 1 or 2, is the new
// one.
type Sides struct {
	First  []Wording `json:"first"`
	Second []Wording `json:"second"`
	New    int       `json:"new"`
}

// sidesOf are the drafts of p for the story id. Which stands first goes by the ID, so
// it is the same on every run.
func sidesOf(p Pair, id string) *Sides {
	if crc32.ChecksumIEEE([]byte("first "+id))%2 == 0 {
		return &Sides{First: p.New, Second: p.Had, New: 1}
	}
	return &Sides{First: p.Had, Second: p.New, New: 2}
}

const (
	// pairsMost is how many stories the test takes, and pairsBriefs of how many of the
	// latest briefs.
	pairsMost, pairsBriefs = 10, 3
	// pairsFrom is the first brief it takes one of. The stories before it were used to
	// find what was wrong with the new research.
	pairsFrom = "2026-12-30"
)

// researched is the stories of the latest briefs that the test takes: those in a brief
// with drafts from research that read pages with the language model, the way there was.
func researched(st *store.Store) []Case {
	ids, err := st.Briefs()
	if err != nil {
		return nil
	}
	slices.SortFunc(ids, func(a, b string) int { return cmp.Compare(b, a) })
	var out []Case
	for _, id := range ids[:min(len(ids), pairsBriefs)] {
		b, err := st.Brief(id)
		if err != nil || id < pairsFrom {
			continue
		}
		for _, s := range b.Stories {
			if len(out) == pairsMost {
				return out
			}
			found := s.Found()
			if !slices.Contains(b.Order, s.ID) || s.Own() || found == nil || len(found.Facts) == 0 || len(s.Drafts) == 0 ||
				slices.ContainsFunc(found.Trail, func(r store.Read) bool { return r.Taken }) {
				continue
			}
			out = append(out, Case{No: int(crc32.ChecksumIEEE([]byte(id + s.ID))), Brief: id, Story: s.ID})
		}
	}
	return out
}

// pairs writes the drafts of a story from both researches.
var pairs = Test{
	Key: "drafts", Tab: "Drafts",
	Name:    "Does the new research make better drafts?",
	Does:    "Researches up to 10 stories of your latest briefs again the new way, on a copy, and has drafts written from that and from the research you had. Your briefs stay as they are. The report carries both, without saying which is which.",
	Costs:   "Costs nothing. Nothing is searched for with Exa.",
	Seconds: 240,
	Pick:    researched,
	Says:    Words{Told: "Written both ways", Whole: "No drafts the new way"},
	Head:    "Drafts",
	Means:   "Drafts were written from both researches, or the new one found nothing to write from.",
	Try: func(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
		p, err := l.Drafts(ctx, a.Case)
		if err != nil {
			return Outcome{}, err
		}
		o := Outcome{Came: Told, Said: fmt.Sprintf("%d before, %d new, %d pages", len(p.Had), len(p.New), p.Pages), Why: p.Without, Sides: sidesOf(p, a.Story.ID)}
		if len(p.New) == 0 {
			o.Came = Whole
		}
		return o, nil
	},
}
