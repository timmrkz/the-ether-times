package prompts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"ethertimes/engine"
	"ethertimes/internal/research"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"

	"github.com/spf13/afero"
)

// Runner asks the questions of a set.
type Runner struct {
	Folder *Folder
	// Ask is the language model, and Model what tells it from another, the
	// file and its size, since an answer kept is only that model's.
	Ask   func(context.Context, engine.Question) (engine.Answer, error)
	Model string
	// Slots is how many questions the model answers at once.
	Slots int
	// Files and Kept are where answers are kept to be used again, so the
	// version before is asked once however often the one after changes. Kept
	// empty keeps none.
	Files afero.Fs
	Kept  string
	// Told is told each answer as it comes, nil tells nobody.
	Told func(done, of int)
}

// Run asks every question of the set times times and gives the answers in the
// order of the set. A question the model could not answer is an answer that
// says so: only ctx's end, and a model that cannot be reached at all, end the
// run.
func (r *Runner) Run(ctx context.Context, set Set, times int) ([]Answer, error) {
	total := len(set.Stories) * times
	var out []Answer
	err := stories.SideBySide(ctx, max(r.Slots, 1), func(i int) (func(context.Context) Answer, bool) {
		if i >= total {
			return nil, false
		}
		s, time := set.Stories[i%len(set.Stories)], i/len(set.Stories)
		return func(ctx context.Context) Answer {
			a := Answer{Brief: s.Brief, ID: s.ID, Time: time}
			err := r.one(ctx, set.Prompt, &a)
			if err != nil {
				a.Failed = err.Error()
			}
			return a
		}, true
	}, func(i int, a Answer) error {
		out = append(out, a)
		if r.Told != nil {
			r.Told(i+1, total)
		}
		// The first few failing means the model, not the stories.
		if len(out) == broken && allFailed(out) {
			return fmt.Errorf("the first %d questions all failed, the last with: %s", broken, a.Failed)
		}
		return nil
	})
	return out, err
}

// broken is how many questions have to fail from the start for the run to end.
const broken = 3

func allFailed(answers []Answer) bool {
	for _, a := range answers {
		if a.Failed == "" {
			return false
		}
	}
	return true
}

// one asks for a, in a folder of its own, so no answer sees another.
func (r *Runner) one(ctx context.Context, prompt string, a *Answer) error {
	st, err := r.Folder.Before(a.Brief)
	if err != nil {
		return err
	}
	q := &asker{Runner: r, a: a, asked: map[string]int{}}
	defer func() { a.Asked = hash(slices.Sorted(maps.Keys(q.asked))...) }()
	e := &stories.Editor{Store: st, Model: q.ask}
	switch prompt {
	case Judge:
		return q.judge(ctx, e)
	case Write:
		round, _, _, err := e.Redraft(ctx, a.Brief, a.ID, "")
		if err != nil {
			return err
		}
		b, err := st.Brief(a.Brief)
		if err != nil {
			return err
		}
		for _, s := range b.Stories {
			for _, d := range s.Drafts {
				if s.ID == a.ID && d.Round == round {
					a.Drafts = append(a.Drafts, Draft{Red: d.Unstated})
					a.Drafts[len(a.Drafts)-1].Headline, a.Drafts[len(a.Drafts)-1].Blurb = d.Headline, d.Blurb
				}
			}
		}
		if len(a.Drafts) == 0 {
			return errors.New("it wrote no draft")
		}
		return nil
	case Plan:
		return q.plan(ctx, st)
	}
	return fmt.Errorf("there is no prompt %q to test, only %s, %s and %s", prompt, Judge, Write, Plan)
}

// plan asks what the story raises after the first turn of its research.
func (q *asker) plan(ctx context.Context, st *store.Store) error {
	b, err := st.Brief(q.a.Brief)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == q.a.ID })
	if i < 0 || !research.Replans(b.Stories[i]) {
		return fmt.Errorf("%s: the brief has no such story to plan the research of", q.a.ID)
	}
	var items []store.Item
	of := stories.ItemsOf(&b, b.Stories[i])
	for _, id := range b.Stories[i].Items {
		if it, ok := of[id]; ok {
			items = append(items, it)
		}
	}
	raised, err := research.Run{Model: q.ask}.Replan(ctx, b.Stories[i], items)
	for _, r := range raised {
		q.a.Raised = append(q.a.Raised, Raised(r))
	}
	return err
}

// asker is the model as the app's code asks it for one answer.
type asker struct {
	*Runner
	a *Answer
	// mu guards what follows, since the app may ask two questions at once.
	mu    sync.Mutex
	asked map[string]int
}

// ask answers the way the app's own wiring does, see editor in
// cmd/ethertimes-app/today.go.
func (q *asker) ask(ctx context.Context, a stories.Ask) (string, error) {
	answer, err := q.answer(ctx, a)
	if err != nil || a.Choices == nil {
		return answer.Text, err
	}
	odds, err := json.Marshal(answer.Odds)
	return string(odds), err
}

// answer is the model's, kept from an earlier run or asked for now. Each is
// sampled by a seed of the story's time and of how often this one was asked
// already, so a second time is another answer, and two versions that ask the
// same get the same: what differs between them is the prompt's doing alone.
func (q *asker) answer(ctx context.Context, a stories.Ask) (engine.Answer, error) {
	ask := engine.Question{
		Messages:  a.Messages(),
		Schema:    []byte(a.Schema),
		MaxTokens: a.MaxTokens, Think: a.Think, Seed: a.Seed, Temperature: a.Temperature, Choices: a.Choices,
	}
	raw, err := json.Marshal(ask)
	if err != nil {
		return engine.Answer{}, err
	}
	same := hash(string(raw))
	q.mu.Lock()
	for _, m := range ask.Messages {
		q.a.Letters += len([]rune(m.Content))
	}
	q.asked[same]++
	ask.Seed += int64(q.a.Time*seeds + q.asked[same])
	q.mu.Unlock()
	kept := filepath.Join(q.Kept, hash(q.Model, same, strconv.FormatInt(ask.Seed, 10))+".json")
	var answer engine.Answer
	if q.Kept != "" {
		if raw, err := afero.ReadFile(q.Files, kept); err == nil && json.Unmarshal(raw, &answer) == nil {
			return answer, nil
		}
	}
	if answer, err = q.Ask(ctx, ask); err != nil || q.Kept == "" {
		return answer, err
	}
	// Kept is only a saving, so an answer that cannot be written is one
	// asked for again.
	if raw, err := json.Marshal(answer); err == nil && q.Files.MkdirAll(q.Kept, 0o700) == nil {
		_ = afero.WriteFile(q.Files, kept, raw, 0o600)
	}
	return answer, nil
}

// seeds is how many times a question may be asked again in one answer.
const seeds = 1000

// tries is how often the judge is asked when its answer does not fit, as in
// the app.
const tries = 2

// judge asks for the score. The answer holds one, and how likely each of the
// others was there, so one question says nearly what many would: what the
// model wrote before the score, the section and the chain, is one draw of it.
func (q *asker) judge(ctx context.Context, e *stories.Editor) error {
	ask, parse, err := e.ToJudge(q.a.Brief, q.a.ID)
	if err != nil {
		return err
	}
	ask.Choices = scores
	for range tries {
		answer, asked := q.answer(ctx, ask)
		if asked != nil {
			return asked
		}
		var j stories.Standing
		if j, err = parse(answer.Text); err != nil {
			continue
		}
		at := place(answer.Text)
		if at < 0 || at >= len(answer.Odds) || len(answer.Odds[at]) != len(scores) {
			return errors.New("the server did not say how likely each score was")
		}
		q.a.Odds, q.a.Event, q.a.Reach = answer.Odds[at], j.Event, j.Reach
		q.a.Elsewhere, q.a.Hack = j.Elsewhere, j.Hack
		return nil
	}
	return err
}

// scores is every score, in the order of Answer.Odds.
var scores = []string{"1", "2", "3", "4", "5"}

// place is which of the numbers from 1 to 5 in the answer is the story's
// score, -1 for none. Others may stand around it, its reach, and before it the
// score of each further event of a story of many items.
func place(answer string) int {
	at := -1
	for i, m := range scored.FindAllStringSubmatch(answer, -1) {
		if m[1] == "score" {
			at = i
		}
	}
	return at
}

var scored = regexp.MustCompile(`"?(\w*)"?\s*:\s*[1-5]\s*[,}\]]`)

// Forget removes the answers kept longer than an item's words are, by now.
// Whoever names the folder may keep other files in it, which stay.
func (r *Runner) Forget(now time.Time) error {
	files, err := afero.ReadDir(r.Files, r.Kept)
	if err != nil {
		// No folder yet has nothing to forget.
		return nil
	}
	for _, f := range files {
		if now.Sub(f.ModTime()) > keep && ours.MatchString(f.Name()) {
			if err := r.Files.Remove(filepath.Join(r.Kept, f.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// ours is the name of a kept answer, a hash.
var ours = regexp.MustCompile(`^[0-9a-f]{64}\.json$`)
