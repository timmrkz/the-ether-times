package stories

import (
	"cmp"
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"time"

	"ethertimes/internal/store"
)

// The settings the editor reads, beside store.EditorialBrief,
// store.Lenses and store.Temperature.
const (
	// SimulationsSetting is how many simulations pick the brief.
	SimulationsSetting = "simulations"
	// StoryCountMin and StoryCountMax are what a brief aims for.
	StoryCountMin = "story_count_min"
	StoryCountMax = "story_count_max"
)

// The stages of the work after a collection, as Progress names them.
const (
	StageGroup    = "group"
	StageJudge    = "judge"
	StageSimulate = "simulate"
	StageDraft    = "draft"
)

// Progress is how far the work after a collection has come: the stage,
// and Done of Total in it, 0 of 0 for grouping, which is quick.
type Progress struct {
	Stage string `json:"stage"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// Result is what the work did.
type Result struct {
	Brief string `json:"brief"`
	// Stories is how many stories the items made, new and old.
	Stories int `json:"stories"`
	// Judged and Simulated are how many judgements and simulations were
	// made, and Unfit how many answers did not fit, twice.
	Judged    int `json:"judged"`
	Simulated int `json:"simulated"`
	// Drafted is how many stories got their first drafts, and Drafts
	// how many drafts those got in all, which the log says, so a round
	// with more drafts than Settings asks shows there.
	Drafted int `json:"drafted"`
	Drafts  int `json:"drafts"`
	// DraftAsks is how often the model was asked for those drafts, and
	// OffWords how many of the blurbs it wrote were left out for their
	// words, so the log shows what holding blurbs to Settings' words
	// costs.
	DraftAsks int `json:"draft_asks"`
	OffWords  int `json:"off_words"`
	// Copies is how many drafts were left out as copies of others, see
	// copied.
	Copies int `json:"copies"`
	// Echoes is how many drafts were left out for sharing phrases with
	// another of their round, see echoed.
	Echoes int `json:"echoes"`
	// FactChecks is how often the fact check was asked of drafts,
	// FactCheckFails how often its answer did not come or did not read,
	// so the drafts went unchecked, and Unbacked how many drafts it found
	// to claim what no source states, see checked.
	FactChecks     int `json:"fact_checks"`
	FactCheckFails int `json:"fact_check_fails"`
	Unbacked       int `json:"unbacked"`
	Unfit          int `json:"unfit"`
	// Repeats are the stories this run found to be news a recent brief
	// ran, and how, for the log.
	Repeats []Repeat `json:"repeats,omitempty"`
	// Elsewhere is how many stories this run's judge found are not about
	// Ethereum, and Joins the stories it joined to another that tells
	// the same news, for the log.
	Elsewhere int      `json:"elsewhere"`
	Joins     []Joined `json:"joins,omitempty"`
	// Paired is how many pairs the question which stories tell the same
	// news named, Apart how many of them the second question found to
	// be different news, and Held how many stayed apart because Tim
	// acted on both, so a report shows why two stories were not joined.
	Paired int `json:"paired"`
	Apart  int `json:"apart"`
	Held   int `json:"held"`
	// NoModel says no language model is there to ask: the items were
	// grouped by what they share, and nothing was judged.
	NoModel bool `json:"no_model"`
	// Stopped says it was stopped. What it did is kept, and the next run
	// carries on from there.
	Stopped bool `json:"stopped"`
}

// Recent is how many briefs that went out a story is covered by.
const Recent = 7

// decisionBriefs is how many of the newest briefs Tim's decisions are
// read from, as examples for the model.
const decisionBriefs = 14

// Editor is the work after a collection on the open brief: group, judge,
// join the stories that tell the same news, simulate and vote, and draft what the brief holds, each step written before the next starts, so a quit
// or a crash loses nothing and a step can run again.
type Editor struct {
	Store *store.Store
	// Model asks the local model, nil when there is none: then items are
	// grouped by what they share and nothing is judged.
	Model Model
	// Pages reads what a link of Tim's note leads to, for a redraft, nil
	// when nothing is read: then the note goes to the model as he wrote
	// it.
	Pages Pages
	// Seed gives each simulation its seed, a random one when nil.
	Seed func() int64
}

func (e *Editor) seed() int64 {
	if e.Seed != nil {
		return e.Seed()
	}
	return rand.Int64N(1<<31) + 1
}

// settings are what the editor reads of Settings for one run.
type settings struct {
	brief       string
	style       string
	variants    int
	words       int
	sims        int
	temperature float64
	least, most int
	lenses      []Lens
}

func (e *Editor) settings() settings {
	var s settings
	e.Store.Read(func(d *store.Data) {
		s = settings{brief: d.Text(store.EditorialBrief), style: d.Text(store.HouseStyle), variants: d.Int(VariantsSetting), words: BlurbWords(d.Int(BlurbWordsSetting)), sims: d.Int(SimulationsSetting), temperature: d.Float(store.Temperature),
			least: d.Int(StoryCountMin), most: d.Int(StoryCountMax), lenses: Lenses(d.Text(store.Lenses))}
	})
	s.sims = min(max(s.sims, 1), 32)
	s.variants = DraftsWanted(s.variants)
	s.most = max(s.most, 1)
	s.least = min(max(s.least, 1), s.most)
	if len(s.lenses) == 0 {
		s.lenses = []Lens{{Name: TimLens}}
	}
	return s
}

// Shown is the ID of the brief Today shows: the newest, also once it
// went out, so the brief that was sent stays on Today, read only, until
// the next collection opens the next one, as Tim chose on 11 December
// 2026. "" when there is none yet.
func Shown(st *store.Store) (string, error) {
	ids, err := st.Briefs()
	if err != nil || len(ids) == 0 {
		return "", err
	}
	return ids[len(ids)-1], nil
}

// Current is the ID of the brief the work is on: the newest that has not
// started going out, "" when there is none.
func Current(st *store.Store) (string, error) {
	ids, err := st.Briefs()
	if err != nil {
		return "", err
	}
	for i := len(ids) - 1; i >= 0; i-- {
		b, err := st.Brief(ids[i])
		if err != nil {
			return "", err
		}
		if !b.Out() {
			return b.ID, nil
		}
		break
	}
	return "", nil
}

// briefsBefore reads the briefs before id, newest first: at most n, and
// only those that went out when sent says so.
func briefsBefore(st *store.Store, id string, n int, sent bool) ([]store.Brief, error) {
	ids, err := st.Briefs()
	if err != nil {
		return nil, err
	}
	var out []store.Brief
	for i := len(ids) - 1; i >= 0 && len(out) < n; i-- {
		if ids[i] == id {
			continue
		}
		b, err := st.Brief(ids[i])
		if err != nil {
			return nil, err
		}
		if !sent || b.Out() {
			out = append(out, b)
		}
	}
	return out, nil
}

// Run does the work on the current brief, telling told how far it came,
// from the goroutine that runs it.
func (e *Editor) Run(ctx context.Context, told func(Progress)) (Result, error) {
	tell := func(p Progress) {
		if told != nil {
			told(p)
		}
	}
	id, err := Current(e.Store)
	if err != nil || id == "" {
		return Result{}, err
	}
	r := Result{Brief: id}
	set := e.settings()

	tell(Progress{Stage: StageGroup})
	if err := e.group(ctx, id, &r); err != nil {
		return e.ended(ctx, r, err)
	}
	b, err := e.Store.Brief(id)
	if err != nil {
		return r, err
	}
	r.Stories = len(b.Stories)
	if e.Model == nil {
		r.NoModel = true
		return r, nil
	}
	if err := e.judge(ctx, id, set, &r, tell); err != nil {
		return e.ended(ctx, r, err)
	}
	if err := e.join(ctx, id, set, &r, tell); err != nil {
		return e.ended(ctx, r, err)
	}
	if err := e.simulate(ctx, id, set, &r, tell); err != nil {
		return e.ended(ctx, r, err)
	}
	if err := e.draft(ctx, id, set, &r, tell); err != nil {
		return e.ended(ctx, r, err)
	}
	return r, nil
}

// ended is the run that ended with err, which is no failure when it was
// stopped.
func (e *Editor) ended(ctx context.Context, r Result, err error) (Result, error) {
	if ctx.Err() != nil {
		r.Stopped = true
		return r, nil
	}
	// The brief went out while the work ran: what went out stays as it
	// was, and the next collection opens the next brief.
	if errors.Is(err, store.ErrOut) {
		return r, nil
	}
	return r, err
}

// group puts every item in no story into one, and marks what recent
// briefs covered. A model that cannot be asked leaves the pairs in
// between apart, and grouping goes on.
func (e *Editor) group(ctx context.Context, id string, r *Result) error {
	b, err := e.Store.Brief(id)
	if err != nil {
		return err
	}
	var same func(ctx context.Context, a, b string) (bool, error)
	if e.Model != nil {
		same = Same(e.Model)
	}
	plan, err := Plan(ctx, &b, same)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if plan, err = Plan(ctx, &b, nil); err != nil {
			return err
		}
	}
	recent, err := briefsBefore(e.Store, id, Recent, true)
	if err != nil {
		return err
	}
	// What recent briefs told, worked out on this copy of the brief with
	// the plan in it, and put into the brief as it is by then.
	Apply(&b, plan)
	covers, err := Covers(ctx, &b, recent, same)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if covers, err = Covers(ctx, &b, recent, nil); err != nil {
			return err
		}
	}
	var marked []Repeat
	err = e.Store.UpdateOpen(id, func(b *store.Brief) error {
		Apply(b, plan)
		marked = MarkCovered(b, covers)
		return nil
	})
	if err == nil {
		r.Repeats = append(r.Repeats, marked...)
	}
	return err
}

// judge judges every story whose judgement is not of what it is now. A
// story the judge finds is the same news as one the last briefs ran is
// covered by it, as one grouping found by a link or by its words is, so
// news told in other words than the brief's is not suggested again.
func (e *Editor) judge(ctx context.Context, id string, set settings, r *Result, tell func(Progress)) error {
	b, err := e.Store.Brief(id)
	if err != nil {
		return err
	}
	sent, err := briefsBefore(e.Store, id, Recent, true)
	if err != nil {
		return err
	}
	ran := RanIn(sent)
	var todo []store.Story
	for _, s := range b.Stories {
		// A story of Tim's own has no items to judge: he chose it.
		if !s.Own() && s.Judged != Judged(s, set.brief, ran.Text) {
			todo = append(todo, s)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	recent, err := briefsBefore(e.Store, id, decisionBriefs, false)
	if err != nil {
		return err
	}
	decisions := Decisions(append([]store.Brief{b}, recent...))
	items := map[string]store.Item{}
	for _, it := range b.Items {
		items[it.ID] = it
	}
	covered := coveredHeadlines(b, recent)
	names := e.sourceNames()
	today := e.Store.Now()
	tell(Progress{Stage: StageJudge, Total: len(todo)})
	for i, s := range todo {
		if err := ctx.Err(); err != nil {
			return err
		}
		ask := JudgeAsk(s, set.brief, decisions, ran, covered[s.Covers], today, items, names)
		j, err := askFor(ctx, e.Model, ask, func(answer string) (Judgement, error) {
			j, err := ParseJudgement(answer)
			if err == nil && j.Repeats > len(ran.Stories) {
				err = errors.New("it repeats a story the last briefs did not run")
			}
			return j, err
		}, tries)
		switch {
		case errors.Is(err, ErrNoFit):
			r.Unfit++
		case err != nil:
			return err
		default:
			out := Elsewhere(j.Chain, s, items)
			fp := Judged(s, set.brief, ran.Text)
			var marked *Repeat
			err := e.Store.UpdateOpen(id, func(b *store.Brief) error {
				marked = nil
				for k := range b.Stories {
					if st := &b.Stories[k]; st.ID == s.ID && Judged(*st, set.brief, ran.Text) == fp {
						st.Section, st.Score, st.Why = j.Section, j.Score, j.Why
						st.Elsewhere = out
						// What grouping found by a link stays: a link is
						// surer than the model.
						if j.Repeats > 0 && !st.Covered {
							st.Covered, st.Covers, st.CoveredBy = true, ran.Stories[j.Repeats-1], store.CoveredJudge
							marked = &Repeat{Story: st.ID, Covers: st.Covers, By: store.CoveredJudge}
						}
						st.Update = st.Covered && j.Update
						// Judged as it reads now, with what it covers,
						// so the story is not judged again for the
						// judge's own answer.
						st.Judged = Judged(*st, set.brief, ran.Text)
					}
				}
				return nil
			})
			if err != nil {
				return err
			}
			if marked != nil {
				r.Repeats = append(r.Repeats, *marked)
			}
			if out {
				r.Elsewhere++
			}
			r.Judged++
		}
		tell(Progress{Stage: StageJudge, Done: i + 1, Total: len(todo)})
	}
	return nil
}

// coveredHeadlines is the headline every story of recent a story of b
// covers went out with, by brief/story.
func coveredHeadlines(b store.Brief, recent []store.Brief) map[string]string {
	out := map[string]string{}
	for _, s := range b.Stories {
		if s.Covers != "" {
			out[s.Covers] = ""
		}
	}
	for _, r := range recent {
		for i := range r.Stories {
			if _, ok := out[r.ID+"/"+r.Stories[i].ID]; ok {
				out[r.ID+"/"+r.Stories[i].ID] = wording(&r.Stories[i])
			}
		}
	}
	return out
}

// sourceNames is every source's name, as the model reads where an item
// came from.
func (e *Editor) sourceNames() map[int64]Source {
	names := map[int64]Source{}
	e.Store.Read(func(d *store.Data) {
		for _, s := range d.Sources {
			names[s.ID] = Source{Name: cmp.Or(s.Name, s.Address), Note: s.Note}
		}
	})
	return names
}

// simulate runs the simulations the pool still lacks, keeping each as it
// is made, and votes once they are all made.
func (e *Editor) simulate(ctx context.Context, id string, set settings, r *Result, tell func(Progress)) error {
	b, err := e.Store.Brief(id)
	if err != nil {
		return err
	}
	pool, fp := Pool(&b)
	if b.Voted == fp {
		// The votes are in: they are counted again, which asks no model,
		// so the brief follows a change of the fewest stories it aims
		// for, and a brief voted before the vote filled it up is filled.
		return e.Store.UpdateOpen(id, func(b *store.Brief) error {
			if _, now := Pool(b); now == fp {
				Vote(b, fp, set.least)
			}
			return nil
		})
	}
	have := 0
	for _, sim := range b.Simulations {
		if sim.Pool == fp {
			have++
		}
	}
	if len(pool) > 0 && have < set.sims {
		recent, err := briefsBefore(e.Store, id, decisionBriefs, false)
		if err != nil {
			return err
		}
		decisions := Decisions(append([]store.Brief{b}, recent...))
		items := map[string]store.Item{}
		for _, it := range b.Items {
			items[it.ID] = it
		}
		today := e.Store.Now()
		tell(Progress{Stage: StageSimulate, Done: have, Total: set.sims})
		for k := have; k < set.sims; k++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			lens := set.lenses[k%len(set.lenses)]
			started := e.Store.Now()
			// An answer that does not fit is asked again with a seed of its
			// own, since the same seed and the same words would most
			// likely sample the same answer, and the seed kept is the one
			// that answered.
			var seed int64
			var picks []store.Pick
			err := ErrNoFit
			for try := 0; try < tries && errors.Is(err, ErrNoFit); try++ {
				seed = e.seed()
				order := Shuffle(pool, seed)
				ask := SimulationAsk(order, lens, set.brief, decisions, set.least, set.most, today, items, seed, set.temperature)
				picks, err = askFor(ctx, e.Model, ask, func(answer string) ([]store.Pick, error) { return ParsePicks(answer, order) }, 1)
			}
			switch {
			case errors.Is(err, ErrNoFit):
				r.Unfit++
			case err != nil:
				return err
			default:
				sim := store.Simulation{Lens: lens.Name, Seed: seed, Temperature: set.temperature,
					Duration: e.Store.Now().Sub(started), Picks: picks, Pool: fp}
				err := e.Store.UpdateOpen(id, func(b *store.Brief) error {
					b.Simulations = slices.DeleteFunc(b.Simulations, func(s store.Simulation) bool { return s.Pool != fp })
					b.Simulations = append(b.Simulations, sim)
					return nil
				})
				if err != nil {
					return err
				}
				r.Simulated++
			}
			tell(Progress{Stage: StageSimulate, Done: k + 1, Total: set.sims})
		}
	}
	return e.Store.UpdateOpen(id, func(b *store.Brief) error {
		if _, now := Pool(b); now != fp {
			// Judged again meanwhile: the next run votes on what is
			// there then.
			return nil
		}
		Vote(b, fp, set.least)
		return nil
	})
}

// Timing is how long the simulations of a brief took, for Settings, which
// shows it beside the number of simulations.
type Timing struct {
	Simulations int           `json:"simulations"`
	Took        time.Duration `json:"took"`
	At          time.Time     `json:"at"`
}

// SimulationTiming is how long the simulations of the newest brief that
// has some took, nothing before the first.
func SimulationTiming(st *store.Store) (Timing, error) {
	ids, err := st.Briefs()
	if err != nil {
		return Timing{}, err
	}
	for i := len(ids) - 1; i >= 0; i-- {
		b, err := st.Brief(ids[i])
		if err != nil {
			return Timing{}, err
		}
		if len(b.Simulations) == 0 {
			continue
		}
		var t Timing
		for _, s := range b.Simulations {
			t.Simulations++
			t.Took += s.Duration
		}
		t.At = b.Window.To
		return t, nil
	}
	return Timing{}, nil
}

// wording is the headline s went out with.
func wording(s *store.Story) string {
	d, _ := s.Wording()
	return d.Headline
}
