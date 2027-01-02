package memory

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/bubbles"
	"ethertimes/internal/lens"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Shone is a story told by its light, from the words of the memory and their connections, and how the
// light went through both spaces. Beside it stands the same story told in the articles' own sentences.
type Shone struct {
	// Headline is the title the lens lights the most.
	Headline string `json:"headline"`
	Steps    []Lit  `json:"steps"`
	// Blurb is the first blurb, no language model asked, and Written the writer's paragraph of it.
	Blurb   string `json:"blurb"`
	Written string `json:"written,omitempty"`
	// Sentences is the first blurb out of whole sentences, with pieces left out.
	Sentences string `json:"sentences"`
	// Anew is the same story told by the core alone, a line for each step, see Anew, and AnewWritten the writer's
	// paragraph of it. The Laboratory has both made.
	Anew        []Lit  `json:"anew,omitempty"`
	AnewWritten string `json:"anewWritten,omitempty"`
	// Sent is the user's own blurb of the story.
	Sent string `json:"sent,omitempty"`
	// Beats are the steps the light took, each a question asked and answered. They are the causation layer, the
	// questions that stood open at each. Information is what the light went through, and Moves the few kinds of steps
	// it can take, which a beat names one of.
	Beats       []lens.Beat  `json:"beats"`
	Information lens.Picture `json:"information"`
	Moves       Moves        `json:"moves"`
}

// Moves is the behavior space: its kinds of steps, and how often each follows each, in percent.
type Moves struct {
	Kinds   []string `json:"kinds"`
	Follows [][]int  `json:"follows"`
}

// UnmarshalJSON reads one the Laboratory kept. An earlier build may have told it with less: what it didn't know is
// empty, never missing.
func (s *Shone) UnmarshalJSON(b []byte) error {
	type plain Shone
	if err := json.Unmarshal(b, (*plain)(s)); err != nil {
		return err
	}
	for i := range s.Steps {
		if s.Steps[i].Parts == nil {
			s.Steps[i].Parts = []Part{}
		}
	}
	p := &s.Information
	if p.Bubbles == nil {
		p.Bubbles = [][]int{}
	}
	for len(p.Ways) < len(p.Glow) {
		p.Ways = append(p.Ways, []lens.Went{})
	}
	if s.Beats == nil {
		// It told a whole line at each step, and asked nothing.
		s.Beats = []lens.Beat{}
		for i := range s.Steps {
			s.Beats = append(s.Beats, lens.Beat{Line: i, Move: -1})
		}
		s.Moves = behavior
	}
	return nil
}

var behavior = Moves{lens.Kinds, lens.Follows}

// AnewBlurb is what the core alone told, its lines in a row.
func (s *Shone) AnewBlurb() string {
	lines := make([]string, len(s.Anew))
	for i, l := range s.Anew {
		lines[i] = l.Line
	}
	return strings.Join(lines, " ")
}

// Lit is one line the light told, the pages its connections came from, the one that gave most first, and
// how many they are.
type Lit struct {
	Line  string   `json:"line"`
	From  []string `json:"from"`
	Pages int      `json:"pages"`
	// Parts are the runs of words of the line that stand like that in one text, in their order.
	Parts []Part `json:"parts"`
	// Asks is the question the line answers, in the story of a number.
	Asks string `json:"asks,omitempty"`
	// Says is how many words of the line say something, and Near how many of those one sentence has, in any order.
	Says int `json:"says,omitempty"`
	Near int `json:"near,omitempty"`
}

// Part is that many words of a line, and the text they stand in.
type Part struct {
	Text  string `json:"text"`
	Words int    `json:"words"`
	From  string `json:"from"`
}

// namedPages is how many of the pages of a line are named.
const namedPages = 5

// Lenses tells stories by their light. What it learned it learned from briefs before the story's own,
// so a story is never told by what was learned from it. Its zero value is ready.
type Lenses struct {
	mu sync.Mutex
	// then is the memory as it stood when that brief was made, poured for it. The one of today also holds what was read
	// since, and of a page read again only what it says now.
	then *Information
	// of is the web and what was learned, for the brief told last.
	of  string
	web *lens.Web
	by  lens.Weights
	// forms is how lines are built, learned from all of that memory and from none of a story.
	forms *lens.Forms
}

// pagesRead is how many pages the light learns from, out of all, as far apart as they come.
const pagesRead = 120

// linesRead is how many lines say how a line is built, and wordsTold how many words a story has at the most while no brief sent says so.
const (
	linesRead = 12000
	wordsTold = 100
)

// readCounts is how much a step of a page counts beside one the user sent.
const readCounts = .2

// Shine tells the story of brief. It reads what the app keeps and writes nothing.
func (x *Lenses) Shine(ctx context.Context, st Kept, brief, story string) (Shone, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	b, err := st.Brief(brief)
	if err != nil {
		return Shone{}, err
	}
	i := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == story })
	if i < 0 {
		return Shone{}, errors.New("the brief has no such story any more")
	}
	if err := x.ready(ctx, st, b); err != nil {
		return Shone{}, err
	}
	own := ownLines(b, b.Stories[i])
	if len(own) == 0 {
		return Shone{}, errors.New("the story has no words left to make a lens of")
	}
	_, step := trace.Start(ctx, "shine a light")
	defer step.End(nil)
	l := x.web.Grind(own)
	var near []string
	for _, t := range x.web.Near(l) {
		near = append(near, t.Of)
	}
	written := x.reader(st, near...)
	steps := x.web.Shine(l, x.by)
	name := ""
	var said []lens.Said
	if move, ok := movedIn(b, b.Stories[i]); ok {
		// Nobody wrote the words of a number, so the days it moved are its light.
		l, said = x.web.TellMove(move, b.Window.To, x.by, x.forms, written)
		name = b.Stories[i].Headline
	} else {
		said = x.web.Tell(l, wordsTold, x.by, x.forms, written)
	}
	out := Shone{Headline: name, Steps: []Lit{}, Sentences: strings.Join(x.web.Blurb(l, steps, x.by, written), " ")}
	var lines []string
	for _, s := range said {
		from := []string{}
		for _, t := range s.From {
			if !slices.Contains(from, t.Of) {
				from = append(from, t.Of)
			}
		}
		parts := []Part{}
		for _, p := range s.Parts {
			parts = append(parts, Part{p.Text, p.Words, p.From.Of})
		}
		out.Steps = append(out.Steps, Lit{Line: s.Line, From: from[:min(namedPages, len(from))], Pages: len(from), Parts: parts, Asks: s.Asks, Says: s.Says, Near: s.Near})
		lines = append(lines, s.Line)
	}
	out.Blurb = strings.Join(lines, " ")
	out.Information, out.Beats, out.Moves = x.web.Draw(l, said), x.web.Beats(l, said), behavior
	if t, ok := x.web.Headline(l); ok && out.Headline == "" {
		out.Headline = written(t)
	}
	out.Headline = cmp.Or(out.Headline, b.Stories[i].Headline)
	if slices.Contains(b.Order, story) {
		out.Sent = store.ToldAs(brief, &b.Stories[i]).Blurb
	}
	return out, nil
}

// reader gives a line as it was written, and keeps the texts it read.
func (x *Lenses) reader(st Kept, of ...string) func(bubbles.Telling) string {
	texts := x.then.Written(st, of...)
	return func(t bubbles.Telling) string {
		lines, ok := texts[t.Of]
		if !ok {
			// With it come the others of its brief, or a brief is read again for each of its pages.
			maps.Copy(texts, x.then.Written(st, x.then.beside(t.Of)...))
			lines = texts[t.Of]
			texts[t.Of] = lines // also when it is gone, or it is looked for again
		}
		if t.Line >= len(lines) {
			return ""
		}
		return lines[t.Line]
	}
}

// until is what the app keeps with no brief after id.
type until struct {
	Kept
	id string
}

func (u until) Briefs() ([]string, error) {
	ids, err := u.Kept.Briefs()
	return slices.DeleteFunc(ids, func(id string) bool { return id > u.id }), err
}

// Drop lets go of the memory and of all that was learned, once whoever tells a story now is done.
func (x *Lenses) Drop() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.then, x.of, x.web, x.by, x.forms = nil, "", nil, lens.Weights{}, nil
}

// ready has x hold the memory as it stood when b was collected. A brief still being made takes in more posts and
// pages, and words are forgotten, so what changed since the story before is poured in and the web made again. What
// was learned stays: it comes from the briefs before b.
func (x *Lenses) ready(ctx context.Context, st Kept, b store.Brief) error {
	if x.of != b.ID {
		return x.learn(ctx, st, b)
	}
	p, err := x.then.Pour(ctx, until{st, b.ID})
	if p.In+p.Out > 0 {
		x.web = nil
	}
	if err == nil && x.web == nil {
		x.web = x.see(ctx, b)
	}
	return err
}

// see gathers the words of the memory into the web of b.
func (x *Lenses) see(ctx context.Context, b store.Brief) *lens.Web {
	_, step := trace.Start(ctx, "gather the words into bubbles")
	web := lens.See(x.then.Space(), func(t bubbles.Telling) bool { return !t.Day.After(b.Window.To) })
	step.Know(trace.Int("bubbles", web.Bubbles()))
	step.End(nil)
	return web
}

// learn makes the web as it stood when b was collected, and has the light learn from the briefs sent
// before and the pages that had come in. Pouring, gathering and learning are a step each.
func (x *Lenses) learn(ctx context.Context, st Kept, b store.Brief) error {
	then := until{st, b.ID}
	ids, err := then.Briefs()
	if err != nil {
		return err
	}
	x.then, x.of = &Information{}, ""
	if _, err := x.then.Pour(ctx, then); err != nil {
		return err
	}
	web := x.see(ctx, b)
	if err := x.follow(ctx, st, b, ids, web); err != nil {
		return err
	}
	_, building := trace.Start(ctx, "learn how lines are built")
	x.forms = web.LearnForms(ctx, linesRead, x.reader(st))
	building.End(ctx.Err())
	if err := ctx.Err(); err != nil {
		return err
	}
	x.of = b.ID
	weighed(ctx, "told from", x)
	return nil
}

// follow has the light learn in web from the briefs ids before b and the pages that had come in.
func (x *Lenses) follow(ctx context.Context, st Kept, b store.Brief, ids []string, web *lens.Web) (err error) {
	ctx, step := trace.Start(ctx, "learn how stories are told")
	defer step.EndWith(&err)
	var from []lens.Example
	for i := 0; i < web.Pages(); i += max(1, web.Pages()/pagesRead) {
		if e, ok := web.Page(i, readCounts); ok {
			from = append(from, e)
		}
	}
	read := len(from)
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		if id >= b.ID {
			break
		}
		was, err := st.Brief(id)
		if err != nil {
			// A damaged brief teaches nothing.
			continue
		}
		for _, s := range was.Ran() {
			e, ok := web.Sent(lens.Story{Own: ownLines(was, s), Sent: stories.Sentences(store.ToldAs(id, &s).Blurb)})
			if ok {
				from = append(from, e)
			}
		}
	}
	by := web.Learn(ctx, from)
	if err := ctx.Err(); err != nil {
		return err
	}
	web.LearnCuts(&by, from[read:], x.reader(st))
	x.web, x.by = web, by
	step.Know(trace.Int("stories", len(from)-read), trace.Int("pages", read))
	return nil
}

// ownLines is the lines s is made of, those of its items in their order and of what they link to.
func ownLines(b store.Brief, s store.Story) []string {
	var out []string
	for _, id := range s.Items {
		i := slices.IndexFunc(b.Items, func(it store.Item) bool { return it.ID == id })
		if i < 0 {
			continue
		}
		out = append(out, written(keptText{b.Items[i].Title, b.Items[i].Text, b.Items[i].At})...)
		for _, l := range b.Items[i].Linked {
			out = append(out, written(keptText{l.Title, l.Text, time.Time{}})...)
		}
	}
	return out
}
