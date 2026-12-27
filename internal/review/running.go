package review

import (
	"cmp"
	"errors"
	"slices"

	"ethertimes/internal/store"
)

// A running story is told over several days, a story in each brief, and is one
// group: nobody links two of its days, and the day alone gives each its place,
// as the user chose on 27 December 2026. So a day that was missed goes between
// two others by being connected with either, and every day shows the same
// story, those that went out too.
//
// Which stories are one is worked out each time, from what research found,
// kept with each story, and from what the user said, which stands over it, see
// store.Connected. It says two stories are one going on over days, never that
// they tell of the same actor, so nothing of one reaches the drafts of
// another. See docs/decisions/2026-12-27-connected-by-hand.md.

// Continued is a story of another day in the running story a pane shows. Open
// says its brief is the newest and has not gone out.
type Continued struct {
	Brief    string `json:"brief"`
	Story    string `json:"story"`
	Headline string `json:"headline"`
	Sent     bool   `json:"sent,omitempty"`
	Open     bool   `json:"open,omitempty"`
}

// Connectable is a story of another day the user may connect the one open
// with, with the words its brief tells it in.
type Connectable struct {
	Continued
	Blurb string `json:"blurb"`
}

// runs is the running stories as they stand.
type runs struct {
	told []store.Told
	// into is where a story merged into another is found.
	into map[string]string
	// in is the running story of each story, by ID, shared by all in it.
	in map[string]*[]string
}

func (r *runs) id(id string) string {
	for range len(r.into) {
		next, ok := r.into[id]
		if !ok {
			break
		}
		id = next
	}
	return id
}

// with is every story one with id, id among them.
func (r *runs) with(id string) []string {
	if g := r.in[r.id(id)]; g != nil {
		return *g
	}
	return []string{r.id(id)}
}

// runsOf puts the stories told into their running stories: first those the
// user said are one, then those research found, from the oldest brief on, but
// never two in one where the user said that any of the one is not any of the
// other, so a story taken out does not come back by way of a third.
func runsOf(told []store.Told, said []store.Connected) *runs {
	r := &runs{told: told, into: map[string]string{}, in: map[string]*[]string{}}
	for _, t := range told {
		for _, m := range t.Merged {
			if m != t.Story {
				r.into[m] = t.Story
			}
		}
	}
	apart := map[[2]string]bool{}
	for _, c := range said {
		if c.Apart {
			a, b := r.id(c.A), r.id(c.B)
			apart[[2]string{a, b}], apart[[2]string{b, a}] = true, true
		}
	}
	join := func(a, b string) {
		one, other := r.with(a), r.with(b)
		if slices.Contains(one, r.id(b)) {
			return
		}
		for _, x := range one {
			if slices.ContainsFunc(other, func(y string) bool { return apart[[2]string{x, y}] }) {
				return
			}
		}
		all := slices.Concat(one, other)
		for _, x := range all {
			r.in[x] = &all
		}
	}
	for _, c := range said {
		if !c.Apart {
			join(c.A, c.B)
		}
	}
	for _, t := range told {
		for _, from := range t.From {
			join(t.Story, from)
		}
	}
	return r
}

// runs is the running stories as they stand, with the story s of brief among
// them, which its brief may not tell.
func (r *Review) runs(brief string, s *store.Story) (*runs, []store.Connected, error) {
	told, err := r.Store.Told()
	if err != nil {
		return nil, nil, err
	}
	if !slices.ContainsFunc(told, func(t store.Told) bool { return t.Brief == brief && t.Story == s.ID }) {
		told = append(told, store.ToldAs(brief, s))
	}
	var said []store.Connected
	r.Store.Read(func(d *store.Data) { said = slices.Clone(d.Connected) })
	return runsOf(told, said), said, nil
}

// running is the stories of other days one with the story s of brief, the
// newest first: those of later briefs and those of earlier ones. A story a
// brief told and one of the same ID it was queued from are one, and the brief
// that tells it counts.
func (r *Review) running(brief string, s *store.Story) (later, earlier []Continued, err error) {
	all, _, err := r.runs(brief, s)
	if err != nil {
		return nil, nil, err
	}
	with := all.with(s.ID)
	if len(with) < 2 {
		return nil, nil, nil
	}
	newest, err := r.Store.Briefs()
	if err != nil {
		return nil, nil, err
	}
	for _, t := range slices.Backward(all.told) {
		if t.Story == all.id(s.ID) || !slices.Contains(with, t.Story) {
			continue
		}
		c, err := r.continued(t, newest)
		if err != nil {
			return nil, nil, err
		}
		if t.Brief > brief {
			later = append(later, c)
		} else {
			earlier = append(earlier, c)
		}
	}
	return later, earlier, nil
}

// continued is t as a pane names it. One with no draft has the headline its
// brief lists it under.
func (r *Review) continued(t store.Told, briefs []string) (Continued, error) {
	c := Continued{Brief: t.Brief, Story: t.Story, Headline: t.Headline, Sent: t.Sent, Open: !t.Sent && len(briefs) > 0 && briefs[len(briefs)-1] == t.Brief}
	if c.Headline != "" {
		return c, nil
	}
	b, err := r.Store.Brief(t.Brief)
	if errors.Is(err, store.ErrDamaged) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if s, err := story(&b, t.Story); err == nil {
		c.Headline = rowOf(&b, *s, nil, itemsAt(&b)).Headline
	}
	return c, nil
}

// Connectable is the stories of other days the story id of brief may be
// connected with, those not one with it yet: the closest research found first,
// see store.Research.Near, since of the ones the app missed most are among the
// first two, then the newest.
func (r *Review) Connectable(brief, id string) ([]Connectable, error) {
	b, err := r.Store.Brief(brief)
	if err != nil {
		return nil, err
	}
	s, err := story(&b, id)
	if err != nil {
		return nil, err
	}
	all, _, err := r.runs(brief, s)
	if err != nil {
		return nil, err
	}
	briefs, err := r.Store.Briefs()
	if err != nil {
		return nil, err
	}
	out, with := []Connectable{}, all.with(id)
	for _, t := range slices.Backward(all.told) {
		// One with no draft yet has no words to be found by, but for those of
		// the brief being made.
		if t.Brief == brief || slices.Contains(with, t.Story) || t.Headline == "" && t.Brief != briefs[len(briefs)-1] {
			continue
		}
		c, err := r.continued(t, briefs)
		if err != nil {
			return nil, err
		}
		if c.Headline != "" {
			out = append(out, Connectable{Continued: c, Blurb: t.Blurb})
		}
	}
	place := func(c Connectable) int {
		if found := s.Found(); found != nil {
			if i := nearAt(found.Near, c.Story); i >= 0 {
				return i
			}
			return len(found.Near)
		}
		return 0
	}
	slices.SortStableFunc(out, func(a, b Connectable) int { return cmp.Compare(place(a), place(b)) })
	return out, nil
}

func nearAt(near []store.Near, id string) int {
	return slices.IndexFunc(near, func(n store.Near) bool { return n.Story == id })
}

// runningMark is what the user had said of pairs of stories before an act, or
// says after it. Seen is how the app saw the two stories the act names, so the
// log says what the app missed or got wrong, and Undo passes over it.
type runningMark struct {
	Pairs []saidPair   `json:"pairs"`
	Seen  *runningSeen `json:"seen,omitempty"`
}

type saidPair struct {
	A    string     `json:"a"`
	B    string     `json:"b"`
	Said store.Said `json:"said,omitempty"`
}

// runningSeen is how the app saw the story With beside the one the line names:
// Made when research had tied the two itself, Place among the closest it kept,
// from 1, 0 for none of them, and Close and Named as store.Near has them.
type runningSeen struct {
	With  string  `json:"with"`
	Brief string  `json:"brief"`
	Made  bool    `json:"made,omitempty"`
	Place int     `json:"place,omitempty"`
	Close float64 `json:"close,omitempty"`
	Named bool    `json:"named,omitempty"`
}

// Connect says the story id of brief and the story other of the brief in,
// another day's, are one running story, and so are all that are one with
// either. Z takes it back.
func (r *Review) Connect(brief, id, in, other string) error {
	if in == brief {
		return errors.New("a running story goes on over several days, and this one is of the same day")
	}
	return r.said(store.ActConnect, brief, id, in, other, func(all *runs, said func(a, b string) store.Said) []saidPair {
		one, two := all.with(id), all.with(other)
		if slices.Contains(one, all.id(other)) {
			return nil
		}
		pairs := []saidPair{{A: all.id(id), B: all.id(other), Said: store.SaidOne}}
		for _, a := range one {
			for _, b := range two {
				if said(a, b) == store.SaidApart && !(a == pairs[0].A && b == pairs[0].B) {
					pairs = append(pairs, saidPair{A: a, B: b})
				}
			}
		}
		return pairs
	})
}

// Disconnect takes the story other of the brief in out of the running story it
// is in with the story id of brief, on every day, whether the app or the user
// had put it there, and research never puts it back. The others stay one
// without it. Z takes it back.
func (r *Review) Disconnect(brief, id, in, other string) error {
	return r.said(store.ActDisconnect, brief, id, in, other, func(all *runs, said func(a, b string) store.Said) []saidPair {
		with, out := all.with(id), all.id(other)
		if !slices.Contains(with, out) || out == all.id(id) {
			return nil
		}
		rest := slices.DeleteFunc(slices.Clone(with), func(x string) bool { return x == out })
		var pairs []saidPair
		for i, x := range rest {
			pairs = append(pairs, saidPair{A: out, B: x, Said: store.SaidApart})
			// They may have been one by way of the story taken out.
			if i > 0 && said(rest[i-1], x) != store.SaidOne {
				pairs = append(pairs, saidPair{A: rest[i-1], B: x, Said: store.SaidOne})
			}
		}
		return pairs
	})
}

// said logs act on the stories id of brief and other of in with the pairs work
// gives, and keeps them. No pairs is no act. The brief takes no change, so one
// that went out, and an earlier one, take the act too.
func (r *Review) said(act, brief, id, in, other string, work func(all *runs, said func(a, b string) store.Said) []saidPair) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, err := r.Store.Brief(brief)
	if err != nil {
		return err
	}
	s, err := story(&b, id)
	if err != nil {
		return err
	}
	all, _, err := r.runs(brief, s)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all.told, func(t store.Told) bool { return t.Brief == in && t.Story == other }) {
		return errors.New("that brief does not tell this story")
	}
	var pairs []saidPair
	r.Store.Read(func(d *store.Data) { pairs = work(all, d.Said) })
	if len(pairs) == 0 {
		return nil
	}
	seen, err := r.seen(all, &b, s, in, other)
	if err != nil {
		return err
	}
	// What is typed and not logged yet goes in before the act, see actHeld.
	// An earlier brief has nothing typed.
	prop := proposalOf(&b, s)
	if r.Store.Newest(brief) == nil && !b.Out() {
		if err := r.noteDone(brief, *s, prop); err != nil {
			return err
		}
		if err := r.typed(brief, id, prop); err != nil {
			return err
		}
	}
	before, err := r.say(pairs)
	if err != nil {
		return err
	}
	return r.log(store.Decision{Act: act, Brief: brief, Story: id}, prop, mark{Running: &runningMark{Pairs: before}}, mark{Running: &runningMark{Pairs: pairs, Seen: seen}})
}

// say keeps pairs, and gives what was said of each before.
func (r *Review) say(pairs []saidPair) (before []saidPair, err error) {
	return before, r.Store.Update(func(d *store.Data) error {
		for _, p := range pairs {
			before = append(before, saidPair{A: p.A, B: p.B, Said: d.Said(p.A, p.B)})
			d.Say(p.A, p.B, p.Said)
		}
		return nil
	})
}

// seen is how research saw the story s of b beside the story other of the brief
// in: the later of the two kept it.
func (r *Review) seen(all *runs, b *store.Brief, s *store.Story, in, other string) (*runningSeen, error) {
	out := &runningSeen{With: other, Brief: in}
	later, earlier := s, other
	if in > b.ID {
		o, err := r.Store.Brief(in)
		if err != nil {
			return nil, err
		}
		if later, err = story(&o, other); err != nil {
			return nil, err
		}
		earlier = s.ID
	}
	found := later.Found()
	if found == nil {
		return out, nil
	}
	out.Made = slices.ContainsFunc(found.Continues, func(c store.Continued) bool { return all.id(c.Story) == all.id(earlier) })
	if i := nearAt(found.Near, earlier); i >= 0 {
		out.Place, out.Close, out.Named = i+1, found.Near[i].Close, found.Near[i].Named
	}
	return out, nil
}

// ofRunning says the act changes a running story and no brief, so it can be
// taken back on every brief, see reach.
func ofRunning(act string) bool { return act == store.ActConnect || act == store.ActDisconnect }
