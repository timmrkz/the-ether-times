// Package memory is what the app learns of how the stories it told belong
// together.
//
// Every story is a point, where the embedding model puts its headline and its
// blurb, and a storyline is points with links between them. Some links come
// with the daily work: research on a story read a page an earlier one was told
// from, so somebody who wrote about the one named the other. The language model
// makes the rest once Grow is pressed, see grow.go. It is one question that
// never changes, and no answer of the user's is put into it. What the user says
// of two stories, on Today or in the Laboratory, is a link too, or keeps the two
// apart. A new story is compared with every story of a storyline, by the rule
// Today has, so each link lets the app find chapters it would have missed. One
// that lies closer to a story kept out of the storyline is kept out with it. See
// lines.go.
//
// The app says what it makes of two stories before the user does: by all it
// learned, by its own links alone, and as Today does it with nothing learned.
// Each time it goes by what was told up to the later of the two. So their answer
// says whether it learns, see Score. What the app guesses is never a link.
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

	"ethertimes/internal/research"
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

// Guess is what the app says of two stories: Taught by all it learned, Own by
// the links it made itself, and Today as Today does it, with nothing learned.
// Close is how close the two lie. Where Taught is not Today, By is the closest
// story of the storyline that led it to a Yes, KeptOut the closest one kept out
// that led it to a No, and Through every story that had a part in it.
type Guess struct {
	Taught  int      `json:"taught"`
	Own     int      `json:"own"`
	Today   int      `json:"today"`
	Close   float64  `json:"close"`
	By      string   `json:"by,omitempty"`
	KeptOut string   `json:"kept_out,omitempty"`
	Through []string `json:"through,omitempty"`
}

// Key names the two stories.
func (c Case) Key() string { return c.Earlier.Story + "/" + c.Later.Story }

// held is the memory as it is kept, in memory.json. What the user said is in
// store.Data.Judged too, which is what the app learns from.
type held struct {
	Answered []Case    `json:"answered"`
	Read     []Reading `json:"read,omitempty"`
}

// Memory is the one that reads and writes the file.
type Memory struct {
	Store *store.Store
	mu    sync.Mutex
	space *space
	pages store.PerBrief[map[string]pages]
	// asked is the two stories on the page, which stay there until they are
	// answered, however the order changes meanwhile: the user reads them, and
	// Grow made another pair the first one under their eyes, as they said on 29
	// December 2026.
	asked string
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
	sp, err := m.placed(ctx, embed, told)
	if err != nil {
		return err
	}
	read, err := m.readings()
	if err != nil {
		return err
	}
	sp.take(read)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.space = sp
	return nil
}

// placed is the space of told, the newest first.
func (m *Memory) placed(ctx context.Context, embed stories.Embed, told []store.Told) (*space, error) {
	texts := make([]string, len(told))
	for i, s := range told {
		texts[i] = research.Compared(s.Headline, s.Blurb)
	}
	var points [][]float32
	if len(texts) > 0 {
		var err error
		if points, err = embed(ctx, texts); err != nil {
			return nil, err
		}
	}
	if len(points) != len(texts) {
		return nil, fmt.Errorf("the embedding model gave %d points for %d texts", len(points), len(texts))
	}
	read, err := m.pagesOf(told)
	if err != nil {
		return nil, err
	}
	return spaceOf(told, points, read), nil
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
// the newest telling of one that waited in Queued alone. One merged into another
// is told by that one.
func (m *Memory) told() ([]store.Told, error) {
	all, err := m.Store.Told()
	if err != nil {
		return nil, err
	}
	var out []store.Told
	seen := map[string]bool{}
	for _, s := range all {
		for _, id := range s.Merged {
			seen[id] = seen[id] || id != s.Story
		}
	}
	for _, s := range slices.Backward(all) {
		if s.Headline != "" && !seen[s.Story] {
			seen[s.Story] = true
			out = append(out, s)
		}
	}
	return out, nil
}

// read is the memory as it is kept, empty where there is none. A damaged file
// is set aside and it begins anew.
func (m *Memory) read() (held, error) {
	body, err := m.Store.Memory()
	if err != nil {
		return held{}, fmt.Errorf("what the app learned cannot be read: %w", err)
	}
	var h held
	if len(body) > 0 && json.Unmarshal(body, &h) != nil {
		if err := m.Store.SetMemoryAside(); err != nil {
			return held{}, fmt.Errorf("what the app learned is damaged and cannot be set aside: %w", err)
		}
		return held{}, nil
	}
	return h, nil
}

// answers is the answers that stand, the first first: not one taken back, nor
// one the user has since said something else of on Today.
func (h held) answers(judged []store.Connected) (out []Case) {
	now := store.Data{Judged: judged}
	for _, c := range h.Answered {
		as := now.JudgedAs(c.Earlier.Story, c.Later.Story)
		if c.Said == Yes && as == store.SaidOne || c.Said == No && as == store.SaidApart {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b Case) int { return a.SaidAt.Compare(b.SaidAt) })
	return out
}

// judged is what the user said of every two stories.
func (m *Memory) judged() (judged []store.Connected) {
	m.Store.Read(func(d *store.Data) { judged = slices.Clone(d.Judged) })
	return judged
}

// ErrGone is an answer to two stories that are not asked of any more.
var ErrGone = errors.New("these two are not asked of any more")

// Say keeps what the user says of the two stories key names, 0 for nothing any
// more, once also has kept it in store.Data.Judged.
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
		next := m.space.next(m.judged(), nil)
		at := slices.IndexFunc(next, func(c Case) bool { return c.Key() == key })
		if at < 0 {
			return ErrGone
		}
		h.Answered, i = append(h.Answered, next[at]), len(h.Answered)
	}
	if said == 0 {
		// Taken back, it is asked again at once.
		m.asked = key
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
	return m.keep(h)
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
// is the earlier one itself, and KeptOut of the one the user kept out, each
// where what it learned changed the app's guess.
type Said struct {
	Key     string `json:"key"`
	You     int    `json:"you"`
	App     int    `json:"app"`
	By      string `json:"by"`
	KeptOut string `json:"kept_out"`
}

// Picture is the memory as the page shows it: the next two stories, nil for
// none, the answer given last, nil for none, how many storylines it knows and
// of how many stories, how many links the app made itself, Own, how many of
// those Today does not see without them, New, how many the user made, Yours, and
// how the app does.
type Picture struct {
	// Read says the stories told were placed, and Lines to Yours count
	// nothing before that.
	Read    bool   `json:"read"`
	Next    *Asked `json:"next"`
	Last    *Said  `json:"last"`
	Lines   int    `json:"lines"`
	Stories int    `json:"stories"`
	Own     int    `json:"own"`
	New     int    `json:"new"`
	Yours   int    `json:"yours"`
	Score   Score  `json:"score"`
	// The model has read all but Left of the All stories it has something to
	// read beside, see Grow.
	Left int `json:"left"`
	All  int `json:"all"`
}

// Shows is the memory as the page shows it. Nothing is asked before Place.
func (m *Memory) Shows() (Picture, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, err := m.read()
	if err != nil {
		return Picture{}, err
	}
	judged := m.judged()
	answered := h.answers(judged)
	p := Picture{Score: score(answered)}
	if m.space == nil {
		return p, nil
	}
	p.Read = true
	p.Lines, p.Stories = m.space.linked("", judged, true).known()
	own := map[[2]int]bool{}
	for _, l := range slices.Concat(m.space.read, m.space.took) {
		if !own[l] && !slices.Contains(m.space.ties, l) {
			p.New++
		}
		own[l] = true
	}
	p.Own = len(own)
	left, all := m.space.left(h.Read)
	p.Left, p.All = len(left), all
	for _, c := range judged {
		if !c.Apart {
			p.Yours++
		}
	}
	if next := m.space.next(judged, answered); len(next) > 0 {
		c := next[max(0, slices.IndexFunc(next, func(c Case) bool { return c.Key() == m.asked }))]
		m.asked = c.Key()
		p.Next = &Asked{Key: m.asked, Earlier: m.space.shown(c.Earlier), Later: m.space.shown(c.Later)}
	}
	if len(answered) > 0 {
		c := answered[len(answered)-1]
		p.Last = &Said{Key: c.Key(), You: c.Said, App: c.Taught, By: m.space.headline(c.By), KeptOut: m.space.headline(c.KeptOut)}
	}
	return p, nil
}

// Score is what the answers say so far, those counted that were given before
// the app's guess was seen.
type Score struct {
	// Said is how many, and Yes how many of them were a Yes.
	Said int `json:"said"`
	Yes  int `json:"yes"`
	// Taught is how the app did with all it learned, Own with the links it
	// made itself, and Today as Today does it.
	Taught Did `json:"taught"`
	Own    Did `json:"own"`
	Today  Did `json:"today"`
	// Differ is of how many storylines it said another thing with what it
	// learned than Today does, Won how often it was right then, and Verdict what
	// that proves, "" for nothing yet.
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
// choose one once they have seen the numbers. An answer decides where the app
// said another thing with what it learned than Today does. One link can lead to
// many such answers, all right or all wrong, so a storyline decides once, by its
// first. From fewest on it learns once a coin would have won as many one time in
// 200 at most, and once that is so it stays so. The page is looked at after every
// answer, and on the way to most a coin passes one time in 50. A memory right on
// 8 of 10 passes nearly always, and one right on 7 of 10 three times in 4. Where
// most of them say nothing either way, it does not learn.
const (
	fewest = 10
	most   = 60
	chance = 1.0 / 200
	Better = "better"
	Same   = "same"
	Worse  = "worse"
)

// decided is the stories that had a part in an answer that decided.
type decided map[string]bool

// by says c decides too.
func (d decided) by(c Case) bool {
	return !c.Seen && c.Taught != c.Today && !slices.ContainsFunc(c.Through, func(id string) bool { return d[id] })
}

func (d decided) add(c Case) {
	for _, id := range c.Through {
		d[id] = true
	}
}

// deciding says which cases would decide after those answered.
func deciding(answered []Case) func(Case) bool {
	d := decided{}
	for _, c := range answered {
		if d.by(c) {
			d.add(c)
		}
	}
	return d.by
}

// score counts the cases answered, the first first.
func score(answered []Case) Score {
	var s Score
	d := decided{}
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
		s.Today.count(c.Today, c.Said)
		if !d.by(c) {
			continue
		}
		d.add(c)
		s.Differ++
		if c.Taught == c.Said {
			s.Won++
		}
		if s.Verdict == "" {
			s.Verdict = verdict(s.Won, s.Differ)
		}
	}
	return s
}

func verdict(won, of int) string {
	switch {
	case of < fewest:
		return ""
	case byChance(won, of) <= chance:
		return Better
	case byChance(of-won, of) <= chance:
		return Worse
	case of >= most:
		return Same
	}
	return ""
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
