package review

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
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
	// said is what the user said by hand, judged what they said of two stories
	// alone, see store.Data.Judged, and read the briefs read for a headline so
	// far, see continued.
	said   []store.Connected
	judged []store.Connected
	read   map[string]*store.Brief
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
	r := &runs{told: told, into: map[string]string{}, in: map[string]*[]string{}, said: said, read: map[string]*store.Brief{}}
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
func (r *Review) runs(brief string, s *store.Story) (*runs, error) {
	told, err := r.Store.Told()
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(told, func(t store.Told) bool { return t.Brief == brief && t.Story == s.ID }) {
		told = append(told, store.ToldAs(brief, s))
	}
	var said, judged []store.Connected
	r.Store.Read(func(d *store.Data) { said, judged = slices.Clone(d.Connected), slices.Clone(d.Judged) })
	all := runsOf(told, said)
	all.judged = judged
	return all, nil
}

// running is the stories of other days one with the story s of brief, the
// newest first: those of later briefs and those of earlier ones. A story a
// brief told and one of the same ID it was queued from are one, and the brief
// that tells it counts. Another story of the same day is no day before or
// after, so this one does not name it, and every other day does.
func (r *Review) running(brief string, s *store.Story) (later, earlier []Continued, err error) {
	all, err := r.runs(brief, s)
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
		if t.Brief == brief || t.Story == all.id(s.ID) || !slices.Contains(with, t.Story) {
			continue
		}
		c, err := r.continued(all, t, newest)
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
// brief lists it under, and the brief is read once for all of its stories.
func (r *Review) continued(all *runs, t store.Told, briefs []string) (Continued, error) {
	c := Continued{Brief: t.Brief, Story: t.Story, Headline: t.Headline, Sent: t.Sent, Open: !t.Sent && len(briefs) > 0 && briefs[len(briefs)-1] == t.Brief}
	if c.Headline != "" {
		return c, nil
	}
	b, ok := all.read[t.Brief]
	if !ok {
		read, err := r.Store.Brief(t.Brief)
		if errors.Is(err, store.ErrDamaged) {
			return c, nil
		}
		if err != nil {
			return c, err
		}
		b = &read
		all.read[t.Brief] = b
	}
	if s, err := story(b, t.Story); err == nil {
		c.Headline = rowOf(b, *s, nil, itemsAt(b)).Headline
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
	all, err := r.runs(brief, s)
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
		c, err := r.continued(all, t, briefs)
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
	// Judged says it is the answer of the two alone, store.Data.Judged, and not
	// the running story's, store.Data.Connected.
	Judged bool `json:"judged,omitempty"`
}

func (p saidPair) of(o saidPair) bool {
	return p.Judged == o.Judged && (p.A == o.A && p.B == o.B || p.A == o.B && p.B == o.A)
}

// runningSeen is how the app saw the story With beside the one the line names:
// Made when research had tied the two itself, Place among the closest it kept,
// from 1, 0 for none of them, and Close and Named as store.Near has them.
// Itself says the story the line names was the one taken out, and With is then
// the one research had tied it to, if it had.
type runningSeen struct {
	Itself bool    `json:"itself,omitempty"`
	With   string  `json:"with"`
	Brief  string  `json:"brief"`
	Made   bool    `json:"made,omitempty"`
	Place  int     `json:"place,omitempty"`
	Close  float64 `json:"close,omitempty"`
	Named  bool    `json:"named,omitempty"`
}

// Connect says the story id of brief and the story other of the brief in,
// another day's, are one running story, and so are all that are one with
// either. Z takes it back.
func (r *Review) Connect(brief, id, in, other string) error {
	if in == brief {
		return errors.New("a running story goes on over several days, and this one is of the same day")
	}
	return r.said(store.ActConnect, brief, id, in, other, func(all *runs) []saidPair {
		a, b := all.id(id), all.id(other)
		if slices.Contains(all.with(a), b) {
			return nil
		}
		return all.connecting(a, b)
	})
}

// connecting is what it says that the stories a and b are one now: of the two
// alone, and of the running stories they are in, whose stories nobody keeps
// apart any more.
func (r *runs) connecting(a, b string) []saidPair {
	return append(r.takenBack(r.with(a), r.with(b), true), saidPair{A: a, B: b, Said: store.SaidOne}, saidPair{A: a, B: b, Said: store.SaidOne, Judged: true})
}

// Judge keeps the user's answer of the story id of brief and the story other of
// the brief in, another day's: that the later goes on from the earlier, that
// they are two matters, or nothing any more. It is of these two alone, see
// store.Data.Judged, where the running story Today shows is a group. So it
// reaches Today where it says the same there: two that go on are connected as
// Connect does unless they are one already, and two that do not are taken apart
// only where they are the whole running story. Undo on Today passes over it. An answer in place of one before
// takes that one back first, and so does nothing any more.
func (r *Review) Judge(brief, id, in, other string, said store.Said) error {
	if in == brief {
		return errors.New("a running story goes on over several days, and this one is of the same day")
	}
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
	all, err := r.runs(brief, s)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all.told, func(t store.Told) bool { return t.Brief == in && t.Story == other }) {
		return errors.New("that brief does not tell this story")
	}
	x, y := all.id(id), all.id(other)
	var was store.Said
	r.Store.Read(func(d *store.Data) { was = d.JudgedAs(x, y) })
	if said == was {
		return nil
	}
	if was != store.SaidNothing {
		if err := r.judgedBack(x, y); err != nil {
			return err
		}
		if all, err = r.runs(brief, s); err != nil {
			return err
		}
	}
	if said == store.SaidNothing {
		return nil
	}
	pairs := []saidPair{{A: x, B: y, Said: said, Judged: true}}
	switch with := all.with(x); {
	case said == store.SaidOne && !slices.Contains(with, y):
		pairs = all.connecting(x, y)
	case said == store.SaidApart && slices.Contains(with, y) && len(with) == 2:
		pairs = append(pairs, saidPair{A: x, B: y, Said: said})
	}
	seen, err := r.seen(all, &b, s, in, other)
	if err != nil {
		return err
	}
	before, err := r.say(pairs)
	if err != nil {
		return err
	}
	return r.log(store.Decision{Act: store.ActJudge, Brief: brief, Story: id}, proposalOf(&b, s), mark{Running: &runningMark{Pairs: before}}, mark{Running: &runningMark{Pairs: pairs, Seen: seen}})
}

// judgedBack takes the answer Judge last kept of the stories x and y back, as an
// undo in the log, so what Today said of them before it stands again. An answer
// that a press on Today gave is not Judge's to take back.
func (r *Review) judgedBack(x, y string) error {
	acts, order, err := r.standing()
	if err != nil {
		return err
	}
	for _, seq := range slices.Backward(order) {
		if acts[seq].Act != store.ActJudge {
			continue
		}
		var m mark
		if err := json.Unmarshal(acts[seq].After, &m); err != nil {
			return fmt.Errorf("line %d of the log cannot be read: %w", seq, err)
		}
		if m.Running == nil || !slices.ContainsFunc(m.Running.Pairs, saidPair{A: x, B: y, Judged: true}.of) {
			continue
		}
		if err := r.stand(acts[seq], m.Running.Pairs, true); err != nil {
			return err
		}
		_, err := r.Store.Decisions().Undo(seq, "")
		return err
	}
	return nil
}

// Disconnect takes the story other of the brief in out of the running story it
// is in with the story id of brief, on every day, whether the app or the user
// had put it there, and research never puts it back. The others stay one
// without it. The story taken out may be id itself, the one that is open, since
// a wrong tie is met on the page of the story that does not belong, where
// taking the others out one by one would break what is right. Z takes it back.
func (r *Review) Disconnect(brief, id, in, other string) error {
	return r.said(store.ActDisconnect, brief, id, in, other, func(all *runs) []saidPair {
		with, out := all.with(id), all.id(other)
		if len(with) < 2 || !slices.Contains(with, out) {
			return nil
		}
		rest := slices.DeleteFunc(slices.Clone(with), func(x string) bool { return x == out })
		pairs := all.takenBack([]string{out}, rest, false)
		for i, x := range rest {
			pairs = append(pairs, saidPair{A: out, B: x, Said: store.SaidApart}, saidPair{A: out, B: x, Said: store.SaidApart, Judged: true})
			// They may have been one by way of the story taken out.
			if i > 0 {
				pairs = append(pairs, saidPair{A: rest[i-1], B: x, Said: store.SaidOne})
			}
		}
		return pairs
	})
}

// takenBack is what the user said before of a story of one and a story of two,
// that they are apart or that they are one, as nothing said any more. A story
// merged into another since counts as that one, under the ID it was said of.
func (r *runs) takenBack(one, two []string, apart bool) []saidPair {
	var out []saidPair
	for i, pairs := range [][]store.Connected{r.said, r.judged} {
		for _, c := range pairs {
			a, b := r.id(c.A), r.id(c.B)
			if c.Apart == apart && (slices.Contains(one, a) && slices.Contains(two, b) || slices.Contains(one, b) && slices.Contains(two, a)) {
				out = append(out, saidPair{A: c.A, B: c.B, Judged: i == 1})
			}
		}
	}
	return out
}

// said logs act on the stories id of brief and other of in with the pairs work
// gives, and keeps them. No pairs is no act. The brief takes no change, so one
// that went out, and an earlier one, take the act too.
func (r *Review) said(act, brief, id, in, other string, work func(all *runs) []saidPair) error {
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
	all, err := r.runs(brief, s)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all.told, func(t store.Told) bool { return t.Brief == in && t.Story == other }) {
		return errors.New("that brief does not tell this story")
	}
	pairs := work(all)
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
	err = r.Store.Update(func(d *store.Data) error {
		for _, p := range pairs {
			said, say := d.Said, d.Say
			if p.Judged {
				said, say = d.JudgedAs, d.Judge
			}
			before = append(before, saidPair{A: p.A, B: p.B, Said: said(p.A, p.B), Judged: p.Judged})
			say(p.A, p.B, p.Said)
		}
		return nil
	})
	return before, err
}

// stand gives each of pairs, those of the act d, what the last act that still
// stands said of it, once Undo took d back or Redo did it again. Each brief has
// its own Undo and a running story goes over several, so another day's act may
// have come after d, and what was said before d alone would bring back what
// that one took away. Called with r.mu held.
func (r *Review) stand(d store.Decision, pairs []saidPair, undo bool) error {
	acts, order, err := r.standing()
	if err != nil {
		return err
	}
	order = slices.DeleteFunc(order, func(x int64) bool { return x == d.Seq })
	if !undo {
		order = append(order, d.Seq)
	}
	now := make([]saidPair, len(pairs))
	for i, p := range pairs {
		now[i] = saidPair{A: p.A, B: p.B, Judged: p.Judged}
	}
	for _, seq := range order {
		var m mark
		if err := json.Unmarshal(acts[seq].After, &m); err != nil {
			return fmt.Errorf("line %d of the log cannot be read: %w", seq, err)
		}
		if m.Running == nil {
			continue
		}
		for _, p := range m.Running.Pairs {
			for i := range now {
				if now[i].of(p) {
					now[i].Said = p.Said
				}
			}
		}
	}
	_, err = r.say(now)
	return err
}

// standing is the acts of the log that say something of two stories, by their
// line, and the lines of those that were not taken back, the last one last.
func (r *Review) standing() (acts map[int64]store.Decision, order []int64, err error) {
	all, err := r.Store.Decisions().All()
	if err != nil {
		return nil, nil, err
	}
	acts = map[int64]store.Decision{}
	gone := func(seq int64) {
		order = slices.DeleteFunc(order, func(x int64) bool { return x == seq })
	}
	for _, o := range all {
		switch _, known := acts[o.Undoes]; {
		case ofRunning(o.Act) || o.Act == store.ActJudge:
			acts[o.Seq], order = o, append(order, o.Seq)
		case o.Act == store.ActUndo:
			gone(o.Undoes)
		case o.Act == store.ActRedo && known:
			gone(o.Undoes)
			order = append(order, o.Undoes)
		}
	}
	return acts, order, nil
}

// seen is how research saw the story s of b beside the story other of the brief
// in: the later of the two kept it.
func (r *Review) seen(all *runs, b *store.Brief, s *store.Story, in, other string) (*runningSeen, error) {
	out := &runningSeen{With: other, Brief: in}
	later, earlier := s, other
	if in == b.ID {
		*out = runningSeen{Itself: true}
		if found := s.Found(); found != nil {
			for _, c := range found.Continues {
				if slices.Contains(all.with(s.ID), all.id(c.Story)) {
					out.With, out.Brief, earlier = c.Story, c.Brief, c.Story
				}
			}
		}
	}
	if in > b.ID {
		o, err := r.Store.Brief(in)
		if errors.Is(err, store.ErrDamaged) {
			return out, nil
		}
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

// OfRunning says the act changed a running story and no words, see ofRunning.
func (s Step) OfRunning() bool { return ofRunning(s.Act) }
