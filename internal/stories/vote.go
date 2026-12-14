package stories

import (
	"cmp"
	"slices"

	"ethertimes/internal/store"
)

// The shares of the simulations that decide a story's default, see the
// spec's The vote: picked from 70 %, open from 30 %, left out under it.
const (
	pickedFrom = 0.7
	openFrom   = 0.3
)

// DefaultOf is what a share of support decides.
func DefaultOf(support float64) string {
	switch {
	case support >= pickedFrom:
		return store.DefaultPicked
	case support >= openFrom:
		return store.DefaultOpen
	}
	return store.DefaultLeftOut
}

// InBrief says a story is in the brief: Tim accepted it, or the votes
// picked it and he has not decided.
func InBrief(s store.Story) bool {
	return s.State == store.StateAccept || s.State == store.StateBrief || (s.State == "" && s.Default == store.DefaultPicked)
}

// Vote counts the simulations of b that picked from the pool fp: each
// story's votes, its support by lens, its average rank, its section by
// the most picks and its default, and puts what the votes newly picked
// at the end of the brief's order, by rank. What is in the
// order stays where Tim put it, and what is in it no more goes. A story
// out of the pool is left out. When fewer than least stories are in the
// brief, the open ones fill it up to least, the most votes first, then
// the best rank and the judge's score, as Tim chose on 11 December 2026:
// a brief is full more often than a majority of editors agrees.
func Vote(b *store.Brief, fp string, least int) {
	var sims []store.Simulation
	lensRuns := map[string]int{}
	for _, sim := range b.Simulations {
		if sim.Pool == fp {
			sims = append(sims, sim)
			lensRuns[sim.Lens]++
		}
	}
	type count struct {
		votes    int
		places   int
		byLens   map[string]int
		sections map[string]int
	}
	counts := map[string]*count{}
	for _, sim := range sims {
		for place, p := range sim.Picks {
			c := counts[p.Story]
			if c == nil {
				c = &count{byLens: map[string]int{}, sections: map[string]int{}}
				counts[p.Story] = c
			}
			c.votes++
			c.places += place + 1
			c.byLens[sim.Lens]++
			c.sections[p.Section]++
		}
	}
	pool, _ := Pool(b)
	inPool := map[string]bool{}
	for _, s := range pool {
		inPool[s.ID] = true
	}
	for i := range b.Stories {
		s := &b.Stories[i]
		s.Votes, s.Rank, s.Support = 0, 0, nil
		c := counts[s.ID]
		if !inPool[s.ID] || c == nil || len(sims) == 0 {
			s.Default = store.DefaultLeftOut
			continue
		}
		s.Votes = c.votes
		s.Rank = float64(c.places) / float64(c.votes)
		s.Support = map[string]float64{}
		for lens, n := range c.byLens {
			s.Support[lens] = float64(n) / float64(lensRuns[lens])
		}
		s.Default = DefaultOf(float64(c.votes) / float64(len(sims)))
		best := 0
		for _, sec := range Sections {
			if n := c.sections[sec.Key]; n > best {
				s.Section, best = sec.Key, n
			}
		}
	}
	fill(b, least)
	b.Voted = fp
	Order(b)
}

// fill picks open stories Tim has not decided until least are in the
// brief, the most votes first.
func fill(b *store.Brief, least int) {
	in := 0
	var open []*store.Story
	for i := range b.Stories {
		s := &b.Stories[i]
		switch {
		case InBrief(*s):
			in++
		case s.State == "" && s.Default == store.DefaultOpen:
			open = append(open, s)
		}
	}
	slices.SortStableFunc(open, func(a, b *store.Story) int { return Better(a, b) })
	for _, s := range open {
		if in >= least {
			return
		}
		s.Default = store.DefaultPicked
		in++
	}
}

// Better orders two stories the votes left out of the brief, the better
// first: the most editors, then the better place they gave it, then the
// judge's score. It is the order the close calls fill the brief in, and
// the order of Rejected on Today, so the top of Rejected is what would
// fill the brief next.
func Better(a, b *store.Story) int {
	return cmp.Or(cmp.Compare(b.Votes, a.Votes), cmp.Compare(a.Rank, b.Rank), cmp.Compare(b.Score, a.Score))
}

// Order keeps the brief's order to the stories in the brief: what is in
// it stays where it is, what is in it no more goes, and what newly is
// goes at the end, by its rank.
func Order(b *store.Brief) {
	byID := map[string]*store.Story{}
	for i := range b.Stories {
		byID[b.Stories[i].ID] = &b.Stories[i]
	}
	var order []string
	placed := map[string]bool{}
	for _, id := range b.Order {
		if s := byID[id]; s != nil && InBrief(*s) && !placed[id] {
			order = append(order, id)
			placed[id] = true
		}
	}
	var fresh []*store.Story
	for i := range b.Stories {
		if s := &b.Stories[i]; InBrief(*s) && !placed[s.ID] {
			fresh = append(fresh, s)
		}
	}
	slices.SortStableFunc(fresh, func(a, b *store.Story) int {
		return cmp.Compare(rankOf(a), rankOf(b))
	})
	for _, s := range fresh {
		order = append(order, s.ID)
	}
	b.Order = order
}

// rankOf is a story's rank, after every ranked one for one no
// simulation picked.
func rankOf(s *store.Story) float64 {
	if s.Votes == 0 {
		return 1e9 - float64(s.Score)
	}
	return s.Rank
}

// Agreement is how the default selection compares with what Tim
// published, over the last briefs that went out, see the spec's
// Agreement.
type Agreement struct {
	// Briefs is how many briefs it is counted over.
	Briefs int `json:"briefs"`
	// Had is the share of Tim's picks the default had, Kept the share of
	// the default he kept, both from 0 to 1.
	Had  float64 `json:"had"`
	Kept float64 `json:"kept"`
	// Lenses is the same for each lens's simulations.
	Lenses []LensAgreement `json:"lenses"`
}

// LensAgreement is the agreement of one lens's picks.
type LensAgreement struct {
	Lens string  `json:"lens"`
	Had  float64 `json:"had"`
	Kept float64 `json:"kept"`
}

// AgreementBriefs is how many of the last briefs that went out the
// agreement is counted over.
const AgreementBriefs = 20

// Agree compares the default selection of each brief that went out with
// what Tim published in it, the newest AgreementBriefs of briefs.
func Agree(briefs []store.Brief) Agreement {
	var a Agreement
	type tally struct{ both, picks, defaults int }
	all := tally{}
	lenses := map[string]*tally{}
	var names []string
	for i := len(briefs) - 1; i >= 0 && a.Briefs < AgreementBriefs; i-- {
		b := briefs[i]
		if !b.Out() {
			continue
		}
		a.Briefs++
		// A story of Tim's own was never the votes' to pick, so it is not
		// counted as one they missed.
		published := map[string]bool{}
		for _, id := range b.Order {
			published[id] = true
		}
		for _, s := range b.Stories {
			if s.Own() {
				delete(published, s.ID)
			}
		}
		for _, s := range b.Stories {
			def := s.Default == store.DefaultPicked
			if def {
				all.defaults++
			}
			if published[s.ID] {
				all.picks++
				if def {
					all.both++
				}
			}
		}
		for _, sim := range b.Simulations {
			t := lenses[sim.Lens]
			if t == nil {
				t = &tally{}
				lenses[sim.Lens] = t
				names = append(names, sim.Lens)
			}
			t.picks += len(published)
			for _, p := range sim.Picks {
				t.defaults++
				if published[p.Story] {
					t.both++
				}
			}
		}
	}
	share := func(n, of int) float64 {
		if of == 0 {
			return 0
		}
		return float64(n) / float64(of)
	}
	a.Had, a.Kept = share(all.both, all.picks), share(all.both, all.defaults)
	slices.Sort(names)
	for _, n := range names {
		t := lenses[n]
		a.Lenses = append(a.Lenses, LensAgreement{Lens: n, Had: share(t.both, t.picks), Kept: share(t.both, t.defaults)})
	}
	return a
}

// AgreementOf is the agreement over the newest briefs that went out, see
// Agree.
func AgreementOf(st *store.Store) (Agreement, error) {
	sent, err := briefsBefore(st, "", AgreementBriefs, true)
	if err != nil {
		return Agreement{}, err
	}
	slices.Reverse(sent)
	return Agree(sent), nil
}
