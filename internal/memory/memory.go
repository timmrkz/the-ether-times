// Package memory is what the app learns of how the stories it told belong
// together, with no prompt and no language model.
//
// Every story is a point, where the embedding model puts its headline and its
// blurb, and a storyline is points with links between them. Most links come
// with the daily work: research on a story read a page an earlier one was told
// from, so somebody who wrote about the one named the other. What the user says
// of two stories, on Today or in the Laboratory, is a link too, or a wall. A
// new story is compared with every story of a storyline, so each link lets the
// app find chapters it would have missed, and a wall holds back what is like a
// story once kept out. See lines.go.
//
// The app says what it makes of two stories before the user does: by all the
// links and walls, by its own links, and by the two stories alone. So their
// answer says whether it learns, from the daily work and from them, see Score.
// What the app guesses is never a link: a storyline that grows by its own
// guesses gets worse.
//
// The user asked for it on 28 December 2026: "if we are not changing or moving
// in number space, and if we are not training a model, then we're just
// tinkering with a prompt again", and "the app can actually get better by being
// used by me, so that I don't just have to make a bunch of stuff on top". It is
// tried in the Laboratory, see docs/decisions/2026-12-28-a-memory-of-links.md.
package memory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// What is said of two stories: the later one continues the earlier one, or it
// does not. 0 is nothing said.
const (
	Yes = 1
	No  = 2
)

// Story names a story and the brief that tells it.
type Story struct {
	Brief string `json:"brief"`
	Story string `json:"story"`
}

// Case is two stories the user answered of, with what the app had said before.
type Case struct {
	Earlier Story `json:"earlier"`
	Later   Story `json:"later"`
	Guess
	// Said is what the user said, 0 once taken back, and SaidAt when. Seen says
	// they said it once before, so they knew the app's guess, and it counts for
	// nothing in Score.
	Said   int       `json:"said,omitempty"`
	SaidAt time.Time `json:"said_at,omitzero"`
	Seen   bool      `json:"seen,omitempty"`
}

// Guess is what the app says of two stories: Taught by all the links and walls,
// Own by the links it made itself, and Alone by the two stories alone. Close is
// how close the two lie, By the story of the earlier one's storyline that lies
// closest and Door how close, and Wall how close the story kept out lies that
// held it back, KeptOut.
type Guess struct {
	Taught  int     `json:"taught"`
	Own     int     `json:"own"`
	Alone   int     `json:"alone"`
	Close   float64 `json:"close"`
	Door    float64 `json:"door"`
	By      string  `json:"by"`
	Wall    float64 `json:"wall,omitempty"`
	KeptOut string  `json:"kept_out,omitempty"`
}

// Key names the two stories.
func (c Case) Key() string { return c.Earlier.Story + "/" + c.Later.Story }

// held is the memory as it is kept, in memory.json. The links and walls are in
// store.Data.Judged.
type held struct {
	Answered []Case `json:"answered"`
}

// Memory is the one that reads and writes the file.
type Memory struct {
	Store *store.Store
	mu    sync.Mutex
	space *space
	pages store.PerBrief[map[string]pages]
}

// newest is how many stories are compared, the newest: about two months of
// briefs. Every two are compared, which 400 take 0.1 s for.
const newest = 400

// Place puts the stories told where embed says, so what is asked next can be
// worked out from the numbers alone.
func (m *Memory) Place(ctx context.Context, embed stories.Embed) error {
	told, err := m.told()
	if err != nil {
		return err
	}
	told = told[:min(newest, len(told))]
	texts := make([]string, len(told))
	for i, s := range told {
		texts[i] = stories.SameEvent(s.Headline + "\n" + s.Blurb)
	}
	var points [][]float32
	if len(texts) > 0 {
		if points, err = embed(ctx, texts); err != nil {
			return err
		}
	}
	if len(points) != len(texts) {
		return fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	read, err := m.pagesOf(told)
	if err != nil {
		return err
	}
	sp := spaceOf(told, points, read)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.space = sp
	return nil
}

// pagesOf is the pages of each of told. A damaged brief gives none.
func (m *Memory) pagesOf(told []store.Told) (map[string]pages, error) {
	out := map[string]pages{}
	var briefs []string
	for _, t := range told {
		if !slices.Contains(briefs, t.Brief) {
			briefs = append(briefs, t.Brief)
		}
	}
	for _, id := range briefs {
		of, err := m.pages.Of(m.Store, id, pagesOf)
		if err != nil && !errors.Is(err, store.ErrDamaged) {
			return nil, err
		}
		for story, p := range of {
			// The newest telling of one that waited in Queued counts.
			if _, ok := out[story]; !ok {
				out[story] = p
			}
		}
	}
	m.pages.Keep(briefs)
	return out, nil
}

// told is the stories every brief tells that have words, the newest first, and
// the newest telling of one that waited in Queued alone.
func (m *Memory) told() ([]store.Told, error) {
	all, err := m.Store.Told()
	if err != nil {
		return nil, err
	}
	var out []store.Told
	seen := map[string]bool{}
	for _, s := range slices.Backward(all) {
		if s.Headline != "" && !seen[s.Story] {
			seen[s.Story] = true
			out = append(out, s)
		}
	}
	return out, nil
}

// read is the memory as it is kept, empty where there is none, and where the
// file is damaged, since what the user said is in the store and in the decision
// log too.
func (m *Memory) read() (held, error) {
	body, err := m.Store.Memory()
	if err != nil {
		return held{}, fmt.Errorf("what the app learned cannot be read: %w", err)
	}
	var h held
	if json.Unmarshal(body, &h) != nil {
		h = held{}
	}
	return h, nil
}

// judged is the user's links and walls, what they said of every two stories.
func (m *Memory) judged() (judged []store.Connected) {
	m.Store.Read(func(d *store.Data) { judged = slices.Clone(d.Judged) })
	return judged
}

// ErrGone is an answer to two stories that are not asked of any more.
var ErrGone = errors.New("these two are not asked of any more")

// Say keeps what the user says of the two stories key names, 0 for nothing any
// more, once also has made it the link or the wall it is.
func (m *Memory) Say(key string, said int, also func(Case) error) error {
	if said < 0 || said > No {
		return errors.New("that is no answer to it")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	h, err := m.read()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(h.Answered, func(c Case) bool { return c.Key() == key })
	if i < 0 {
		if said == 0 || m.space == nil {
			return ErrGone
		}
		next := m.space.next(m.judged())
		at := slices.IndexFunc(next, func(c Case) bool { return c.Key() == key })
		if at < 0 {
			return ErrGone
		}
		h.Answered, i = append(h.Answered, next[at]), len(h.Answered)
	}
	c := &h.Answered[i]
	c.Seen = c.Seen || c.Said != 0
	c.Said, c.SaidAt = said, m.Store.Now()
	if said == 0 {
		c.SaidAt = time.Time{}
	}
	if err := also(*c); err != nil {
		return err
	}
	body, err := json.MarshalIndent(h, "", " ")
	if err != nil {
		return err
	}
	if err := m.Store.KeepMemory(body); err != nil {
		return fmt.Errorf("what the app learned could not be kept: %w", err)
	}
	return nil
}

// Shown is a story as the page shows it, in the words that were compared.
type Shown struct {
	Story
	Headline string `json:"headline"`
	Blurb    string `json:"blurb"`
}

// Asked is two stories as the page asks of them. It never says what the app
// said.
type Asked struct {
	Key     string `json:"key"`
	Earlier Shown  `json:"earlier"`
	Later   Shown  `json:"later"`
}

// Said is the answer the user gave last: theirs, the app's, and what led it
// there. By is the headline of the linked story that lay closest, "" where that
// is the earlier one itself, and KeptOut of the one a wall stands for, where
// that changed the app's guess.
type Said struct {
	Key     string `json:"key"`
	You     int    `json:"you"`
	App     int    `json:"app"`
	By      string `json:"by"`
	KeptOut string `json:"kept_out"`
}

// Picture is the memory as the page shows it: the next two stories, nil for
// none, the answer given last, nil for none, how many storylines it knows and
// of how many stories, how many links the app made itself, Own, and how many
// the user did, Yours, and how the app does.
type Picture struct {
	Next    *Asked `json:"next"`
	Last    *Said  `json:"last"`
	Lines   int    `json:"lines"`
	Stories int    `json:"stories"`
	Own     int    `json:"own"`
	Yours   int    `json:"yours"`
	Score   Score  `json:"score"`
}

// Shows is the memory as the page shows it. Nothing is asked before Place.
func (m *Memory) Shows() (Picture, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, err := m.read()
	if err != nil {
		return Picture{}, err
	}
	answered := slices.DeleteFunc(h.Answered, func(c Case) bool { return c.Said == 0 })
	slices.SortStableFunc(answered, func(a, b Case) int { return a.SaidAt.Compare(b.SaidAt) })
	p := Picture{Score: score(answered)}
	if m.space == nil {
		return p, nil
	}
	judged := m.judged()
	p.Lines, p.Stories = m.space.lines(judged, true).known()
	p.Own = len(m.space.read)
	for _, c := range judged {
		if !c.Apart {
			p.Yours++
		}
	}
	if next := m.space.next(judged); len(next) > 0 {
		p.Next = &Asked{Key: next[0].Key(), Earlier: m.space.shown(next[0].Earlier), Later: m.space.shown(next[0].Later)}
	}
	if len(answered) > 0 {
		c := answered[len(answered)-1]
		p.Last = &Said{Key: c.Key(), You: c.Said, App: c.Taught}
		if c.Taught != c.Alone && c.Taught == No {
			p.Last.KeptOut = m.space.headline(c.KeptOut)
		} else if c.Taught == Yes && c.By != c.Earlier.Story {
			p.Last.By = m.space.headline(c.By)
		}
	}
	return p, nil
}

// Score is what the answers say so far, those counted that were given before
// the app's guess was seen.
type Score struct {
	// Said is how many, and Yes how many of them were a Yes.
	Said int `json:"said"`
	Yes  int `json:"yes"`
	// Taught is how the app did with all the links and walls, Own with those it
	// made itself, and Alone with none.
	Taught Did `json:"taught"`
	Own    Did `json:"own"`
	Alone  Did `json:"alone"`
	// Differ is how often it says one thing with them and another with none,
	// Won how often it was right with them, and Verdict what that proves, "" for nothing
	// yet.
	Differ  int    `json:"differ"`
	Won     int    `json:"won"`
	Verdict string `json:"verdict"`
}

// Did is how often a guess was right, how many of the stories that go on it
// found, and how many of the others it let in.
type Did struct {
	Right int `json:"right"`
	Found int `json:"found"`
	LetIn int `json:"let_in"`
}

func (d *Did) count(guess, said int) {
	switch {
	case guess == said && said == Yes:
		d.Right, d.Found = d.Right+1, d.Found+1
	case guess == said:
		d.Right++
	case guess == Yes:
		d.LetIn++
	}
}

// What the answers prove, by lines set before the first of them, so nobody can
// choose one once they have seen the numbers. From fewest deciding answers on,
// it learns once a coin would have won as many of them one time in 200 at most.
// The page is looked at after every answer, and over 100 of them a coin passes
// that somewhere one time in 40. A memory right on 7 of 10 of them passes 19 times in
// 20. Where most of them say nothing either way, it does not learn.
const (
	fewest = 20
	most   = 100
	chance = 1.0 / 200
	Better = "better"
	Same   = "same"
	Worse  = "worse"
)

// score counts the cases answered.
func score(answered []Case) Score {
	var s Score
	for _, c := range answered {
		if c.Seen {
			continue
		}
		s.Said++
		if c.Said == Yes {
			s.Yes++
		}
		s.Taught.count(c.Taught, c.Said)
		s.Own.count(c.Own, c.Said)
		s.Alone.count(c.Alone, c.Said)
		if c.Taught != c.Alone {
			s.Differ++
			if c.Taught == c.Said {
				s.Won++
			}
		}
	}
	switch {
	case s.Differ < fewest:
	case byChance(s.Won, s.Differ) <= chance:
		s.Verdict = Better
	case byChance(s.Differ-s.Won, s.Differ) <= chance:
		s.Verdict = Worse
	case s.Differ >= most:
		s.Verdict = Same
	}
	return s
}

// byChance is how often a coin thrown n times wins won times or more.
func byChance(won, n int) float64 {
	// at is how likely exactly k of n is, from k = 0 on.
	at, sum := 1.0, 0.0
	for range n {
		at /= 2
	}
	for k := range n + 1 {
		if k >= won {
			sum += at
		}
		at = at * float64(n-k) / float64(k+1)
	}
	return sum
}
