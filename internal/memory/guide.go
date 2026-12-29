package memory

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
)

// What the user guides on the page Memory. Every choice the app made among a few,
// see store.Choice, is a card there: what it was about, one of the few, and how
// near the user says the two are, in five steps. "My objective is not even to say
// whether it's right or wrong", as they said on 29 December 2026, but "one
// interface that's always the same", so they can give the most guidance in the
// shortest time. A tab holds the cards of one kind alone, since going from one
// kind of question to another is what tires.
//
// A press is a line of the decision log, store.Press. The two ends settle the
// pair for good and stand over whatever the app chose, see Choices. Each takes
// effect at once on a story whose brief has not gone out, see settle.

// Kinds is the kinds of choice the page has a tab for, in their order.
func Kinds() []string {
	return []string{store.ChoiceAnswers, store.ChoiceGoesOn, store.ChoiceEvent, store.ChoiceKnown}
}

// Side is one of the two things a card holds: its Words, More that explains
// them, and where they are from: Brief the brief that told them, or From who
// wrote them, a site or an author, on Page.
type Side struct {
	Words string    `json:"words"`
	More  string    `json:"more"`
	Brief string    `json:"brief"`
	From  string    `json:"from"`
	Page  string    `json:"page"`
	Day   time.Time `json:"day,omitzero"`
}

// Card is what the user is shown: how near does Of come to About.
type Card struct {
	Kind  string `json:"kind"`
	About string `json:"about"`
	Of    string `json:"of"`
	// Brief is the brief it is of, and Story the story, by its headline, where
	// About alone does not say what it is about.
	Brief string `json:"brief"`
	Story string `json:"story"`
	One   Side   `json:"one"`
	Other Side   `json:"other"`
	// open says its brief has not gone out, so a press reaches its story at once,
	// doubt how little the app knew, from 0 to 0.5, and round how many of the few
	// the user turned down before this one.
	open  bool
	doubt float64
	round int
}

// On is what a press on c is of.
func (c Card) On() store.Press { return store.Press{Kind: c.Kind, About: c.About, Of: c.Of} }

// Deck is the next cards of one kind, and how many there are in all, Waiting, of
// each kind, by the kind.
type Deck struct {
	Kind    string         `json:"kind"`
	Cards   []Card         `json:"cards"`
	Waiting map[string]int `json:"waiting"`
	// Pressed is how many presses of each kind stand.
	Pressed map[string]int `json:"pressed"`
}

const (
	// deckMost is how many cards the page is handed at once, so the next one is
	// there the moment one was answered.
	deckMost = 40
	// deckBriefs is how many briefs, the newest, the cards are of. Older ones
	// have no words left of what was not sent, see store.Forget.
	deckBriefs = 21
)

// NoCards is a deck of kind with no card, and none waiting of any.
func NoCards(kind string) Deck {
	d := Deck{Kind: kind, Cards: []Card{}, Waiting: map[string]int{}, Pressed: map[string]int{}}
	for _, k := range Kinds() {
		d.Waiting[k], d.Pressed[k] = 0, 0
	}
	return d
}

// Deck is the next cards of kind: those of the brief being made first, where a
// press still counts for what goes out, and of the rest the ones the app was in
// most doubt of, since those teach it most.
func (m *Memory) Deck(kind string) (Deck, error) {
	d := NoCards(kind)
	graded, err := m.graded()
	if err != nil {
		return d, err
	}
	for p := range graded {
		d.Pressed[p.Kind]++
	}
	told, _, err := m.told()
	if err != nil {
		return d, err
	}
	earlier := byStory(told)
	ids, err := m.Store.Briefs()
	if err != nil {
		return d, err
	}
	linked, err := m.linkedBefore(earlier)
	if err != nil {
		return d, err
	}
	var all []Card
	have := map[string]bool{}
	for _, id := range slices.Backward(ids[max(0, len(ids)-deckBriefs):]) {
		b, err := m.Store.Brief(id)
		if errors.Is(err, store.ErrDamaged) {
			continue
		}
		if err != nil {
			return d, err
		}
		chosen, err := m.Store.Choices(id)
		if err != nil {
			return d, err
		}
		w := m.wordsOf(&b, told)
		w.open = !b.Out() && id == ids[len(ids)-1]
		for _, c := range cardsOf(w, slices.Concat(linked[id], chosen), graded) {
			// A story that waited in Queued was asked of in two briefs, and the
			// newest counts.
			if key := asksOf(c.Kind, c.About, c.Of); !have[key] {
				have[key] = true
				all = append(all, c)
			}
		}
	}
	for _, c := range all {
		d.Waiting[c.Kind]++
		if c.Kind == kind {
			d.Cards = append(d.Cards, c)
		}
	}
	slices.SortStableFunc(d.Cards, func(a, b Card) int {
		return cmp.Or(cmp.Compare(a.round, b.round), cmp.Compare(one(b.open), one(a.open)), cmp.Compare(b.doubt, a.doubt))
	})
	d.Cards = d.Cards[:min(deckMost, len(d.Cards))]
	return d, nil
}

// graded is the presses that stand, by what they are of.
func (m *Memory) graded() (map[store.Press]int, error) {
	pressed, err := m.Store.Decisions().Presses()
	if err != nil {
		return nil, err
	}
	out := map[store.Press]int{}
	for _, p := range pressed {
		out[p.On()] = p.Grade
	}
	return out, nil
}

func byStory(told []store.Told) map[string]store.Told {
	out := map[string]store.Told{}
	for _, t := range told {
		out[t.Story] = t
	}
	return out
}

// cardsOf is one card for each choice of the brief of w the user has not settled.
func cardsOf(w words, chosen []store.Choice, graded map[store.Press]int) []Card {
	var out []Card
	b := w.brief
	for _, c := range append(chosenLast(chosen), closed(b, chosen)...) {
		of, round := next(c, graded)
		if of < 0 {
			continue
		}
		card := Card{Kind: c.Kind, About: c.About, Of: c.Of[of], Brief: b.ID, open: w.open, round: round, doubt: 0.5 - math.Abs(c.Sure-0.5)}
		if c.Doubted {
			card.doubt = 0.5
		}
		if w.fill(&card) {
			out = append(out, card)
		}
	}
	return out
}

// linkedBefore is the links the Laboratory had the language model make on 29
// December 2026, before links were choices, by the brief of the later story, so
// the user has storylines to guide from the first day.
func (m *Memory) linkedBefore(earlier map[string]store.Told) (map[string][]store.Choice, error) {
	read, err := m.laboratory()
	if err != nil {
		return nil, err
	}
	out := map[string][]store.Choice{}
	for _, r := range read {
		c := store.Choice{Kind: store.ChoiceGoesOn, About: r.Story, Of: r.Of, Best: slices.Index(r.Of, r.On) + 1, Sure: 0.5, By: store.ChosenByModel}
		out[earlier[r.Story].Brief] = append(out[earlier[r.Story].Brief], c)
	}
	return out, nil
}

// next is which of the few of c the user is asked of next, and how many they were
// asked of before, -1 for none: the app's pick first, then the others in their
// order, until they say of one that it comes near.
func next(c store.Choice, graded map[store.Press]int) (of, round int) {
	of = -1
	for i := range c.Of {
		// The app's pick comes before the first.
		at := i
		if c.Best > 0 && c.Best <= len(c.Of) {
			switch {
			case i == 0:
				at = c.Best - 1
			case i < c.Best:
				at = i - 1
			}
		}
		grade, is := graded[store.Press{Kind: c.Kind, About: c.About, Of: c.Of[at]}]
		switch {
		case !is && of < 0:
			of = at
		case is && grade >= 0:
			return -1, 0
		case is:
			round++
		}
	}
	return of, round
}

// asksOf names what a card asks. A post is held against several others, each a
// question of its own, and anything else against a few at once.
func asksOf(kind, about, of string) string {
	if kind == store.ChoiceEvent {
		about += "\n" + of
	}
	return kind + "\n" + about
}

// chosenLast is the last choice made of each thing asked, those the weights were
// sure of left out.
func chosenLast(chosen []store.Choice) []store.Choice {
	var out []store.Choice
	seen := map[string]bool{}
	for _, c := range slices.Backward(chosen) {
		key := c.Kind + "\n" + c.About
		if len(c.Of) == 1 {
			key = asksOf(c.Kind, c.About, c.Of[0])
		}
		if !seen[key] && (c.By != store.ChosenByWeights || 1-c.Sure >= inDoubt) {
			seen[key] = true
			out = append(out, c)
		}
	}
	return out
}

// closed is the questions of b that the plan of a run closed by a fact with
// nobody holding them against sentences, as every run before 29 December 2026
// did: right for 22 of 51, so in as much doubt as can be.
func closed(b *store.Brief, chosen []store.Choice) []store.Choice {
	held := map[string]bool{}
	for _, c := range chosen {
		held[c.About] = held[c.About] || c.Kind == store.ChoiceAnswers
	}
	var out []store.Choice
	for i := range b.Stories {
		found := b.Stories[i].Found()
		if found == nil {
			continue
		}
		for _, q := range found.Questions {
			if q.State != store.QuestionAnswered || !q.Own && !q.Note || q.Reason {
				continue
			}
			if c := closedBy(b.Stories[i].ID, q, found.Facts); !held[c.About] && len(c.Of) > 0 {
				out = append(out, c)
			}
		}
	}
	return out
}

// closedBy is the choice the plan made of facts for q of story.
func closedBy(story string, q store.Question, facts []store.Fact) store.Choice {
	c := store.Choice{Kind: store.ChoiceAnswers, About: store.AskedOf(story, q.ID), Sure: 0.5, By: store.ChosenByModel}
	for _, f := range facts {
		if slices.Contains(q.Answer, f.ID) && f.Quote != "" {
			c.Of, c.Best = append(c.Of, sentenceOf(f).ID()), 1
		}
	}
	return c
}

func sentenceOf(f store.Fact) store.Sentence { return store.Sentence{Words: f.Quote, Page: f.Page} }

// words finds what the IDs of a choice of brief stand for.
type words struct {
	brief *store.Brief
	// open says it is the brief being made.
	open    bool
	stories map[string]*store.Story
	items   map[string]*store.Item
	earlier map[string]store.Told
	fact    func(id string, earlier map[string]store.Told) (store.Known, bool)
}

func (m *Memory) wordsOf(b *store.Brief, told []store.Told) words {
	w := words{brief: b, stories: map[string]*store.Story{}, items: map[string]*store.Item{}, earlier: byStory(told), fact: m.factOf}
	for i := range b.Stories {
		w.stories[b.Stories[i].ID] = &b.Stories[i]
	}
	for i := range b.Items {
		w.items[b.Items[i].ID] = &b.Items[i]
	}
	return w
}

// fill puts the words of both sides on c, and says false where one has none left.
func (w words) fill(c *Card) bool {
	switch c.Kind {
	case store.ChoiceAnswers:
		story, id, _ := strings.Cut(c.About, "?")
		s := w.stories[story]
		if s == nil || s.Found() == nil {
			return false
		}
		q, of, ok := questionOf(s.Found(), id, c.Of)
		if !ok {
			return false
		}
		c.Story, c.One = w.told(s).Words, Side{Words: q.Text}
		c.Other = onPage(Side{Words: of.Words, More: of.Title, Day: of.Day}, of.Page)
	case store.ChoiceGoesOn:
		s, of := w.stories[c.About], w.earlier[c.Of]
		if s == nil {
			return false
		}
		c.One, c.Other = w.told(s), Side{Words: of.Headline, More: of.Blurb, Brief: of.Brief}
	case store.ChoiceKnown:
		s := w.stories[c.About]
		k, ok := w.fact(c.Of, w.earlier)
		if s == nil || !ok {
			return false
		}
		c.One, c.Other = w.told(s), onPage(Side{Words: k.Quote, Day: k.Day}, k.Page)
	case store.ChoiceEvent:
		c.One, c.Other = post(w.items[c.About]), post(w.items[c.Of])
	}
	return c.One.Words != "" && c.Other.Words != ""
}

// onPage is s from the page at link. What research read of an earlier brief is
// from that brief, and no page.
func onPage(s Side, link string) Side {
	if of, ok := strings.CutPrefix(link, "brief:"); ok {
		s.Brief, _, _ = strings.Cut(of, "/")
		return s
	}
	s.From, s.Page = siteOf(link), link
	return s
}

// told is s as its brief tells it, or its headline before it has a draft.
func (w words) told(s *store.Story) Side {
	t := store.ToldAs(w.brief.ID, s)
	return Side{Words: cmp.Or(t.Headline, s.Headline), More: t.Blurb, Brief: w.brief.ID}
}

// postMost is how much of a post a card shows.
const postMost = 600

func post(it *store.Item) Side {
	if it == nil {
		return Side{}
	}
	text := strings.TrimSpace(it.Text)
	if r := []rune(text); len(r) > postMost {
		text = strings.TrimSpace(string(r[:postMost])) + "…"
	}
	s := Side{Words: strings.TrimSpace(it.Title), More: text, From: cmp.Or(it.Name, it.Author, siteOf(it.URL)), Page: it.URL, Day: it.At}
	if s.Words == "" {
		s.Words, s.More = s.More, ""
	}
	return s
}

// questionOf is the question id of found and the sentence of it was held against or
// closed by.
func questionOf(found *store.Research, id, of string) (store.Question, store.Sentence, bool) {
	at := slices.IndexFunc(found.Questions, func(q store.Question) bool { return fmt.Sprint(q.ID) == id })
	if at < 0 {
		return store.Question{}, store.Sentence{}, false
	}
	q := found.Questions[at]
	if i := slices.IndexFunc(q.Held, func(s store.Sentence) bool { return s.ID() == of }); i >= 0 {
		return q, q.Held[i], true
	}
	if i := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return sentenceOf(f).ID() == of }); i >= 0 {
		return q, sentenceOf(found.Facts[i]), true
	}
	return q, store.Sentence{}, false
}

// factOf is the fact id names, see store.Known.ID, of a story told before.
func (m *Memory) factOf(id string, earlier map[string]store.Told) (store.Known, bool) {
	story, no, _ := strings.Cut(id, "/")
	t, ok := earlier[story]
	if !ok {
		return store.Known{}, false
	}
	b, err := m.Store.Brief(t.Brief)
	if err != nil {
		return store.Known{}, false
	}
	at := slices.IndexFunc(b.Stories, func(s store.Story) bool { return s.ID == story })
	if at < 0 || b.Stories[at].Found() == nil {
		return store.Known{}, false
	}
	for _, f := range b.Stories[at].Found().Facts {
		if fmt.Sprint(f.ID) == no {
			k := store.Known{Brief: t.Brief, Story: story, Fact: f.ID, Quote: f.Quote, Before: f.Before, Page: f.Page}
			k.Day = m.dayOf(k)
			return k, true
		}
	}
	return store.Known{}, false
}

func siteOf(link string) string {
	_, rest, ok := strings.Cut(link, "://")
	if !ok {
		return ""
	}
	host, _, _ := strings.Cut(rest, "/")
	return strings.TrimPrefix(host, "www.")
}

// Press keeps what the user said on the card p is of, in place of what they said
// of it before, and has it count for the story at once, see settle.
func (m *Memory) Press(brief string, p store.Press) error {
	if !slices.Contains(Kinds(), p.Kind) || p.About == "" || p.Of == "" || p.Grade < store.GradeWrong || p.Grade > store.GradeRight {
		return fmt.Errorf("a press of the kind %q and the grade %d is none of the page's", p.Kind, p.Grade)
	}
	m.pressing.Lock()
	defer m.pressing.Unlock()
	before, err := m.standing(p)
	if err != nil {
		return err
	}
	if p.Was = store.SaidNothing; p.Kind == store.ChoiceGoesOn {
		if p.Was, err = m.sayStories(before, p); err != nil {
			return err
		}
	}
	after, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if _, err := m.Store.Decisions().Append(store.Decision{Act: store.ActGuide, After: after}); err != nil {
		return err
	}
	return m.settle(brief, p)
}

// Unpress takes the press on the card p is of back.
func (m *Memory) Unpress(brief string, p store.Press) error {
	m.pressing.Lock()
	defer m.pressing.Unlock()
	was, err := m.standing(p)
	if err != nil || was.Seq == 0 {
		return err
	}
	if _, err := m.Store.Decisions().Undo(was.Seq, ""); err != nil {
		return err
	}
	if p.Kind == store.ChoiceGoesOn {
		_, err := m.sayStories(was, store.Press{About: p.About, Of: p.Of})
		return err
	}
	return m.settle(brief, p)
}

// standing is the press that stands on what p is of, with no Seq for none.
func (m *Memory) standing(p store.Press) (store.Pressed, error) {
	pressed, err := m.Store.Decisions().Presses()
	if err != nil {
		return store.Pressed{}, err
	}
	at := slices.IndexFunc(pressed, func(was store.Pressed) bool { return was.On() == p.On() })
	if at < 0 {
		return store.Pressed{}, nil
	}
	return pressed[at], nil
}

// sayStories has the two stories p is of go by it as they go by Connect and Take
// this story out on Today, in place of the press before, and gives what the user
// had said of them by hand. What they said there since a press stands.
func (m *Memory) sayStories(before store.Pressed, p store.Press) (was store.Said, err error) {
	err = m.Store.Update(func(d *store.Data) error {
		now := d.Said(p.About, p.Of)
		was = now
		if before.Seq != 0 && before.Says() != store.SaidNothing && now == before.Says() {
			was = before.Was
		}
		to := p.Says()
		if to == store.SaidNothing {
			to = was
		}
		if to != now {
			d.Say(p.About, p.Of, to)
		}
		return nil
	})
	return was, err
}

// Briefs is every brief, the oldest first, see store.Briefs.
func (m *Memory) Briefs() ([]string, error) { return m.Store.Briefs() }

// Choices is what was chosen for brief with what the user pressed over it: what
// they say answers, goes on or belongs is the one chosen, by them, and what they
// say does not is chosen no more. Whoever learns from a choice, or goes by it,
// reads it here. A tool whose sentence they say is wrong gave no answer either.
func (m *Memory) Choices(brief string) ([]store.Choice, error) {
	chosen, err := m.Store.Choices(brief)
	if err != nil {
		return nil, err
	}
	graded, err := m.graded()
	if err != nil || len(graded) == 0 {
		return chosen, err
	}
	refused := map[string]bool{}
	for i := range chosen {
		chosen[i] = pressedOver(chosen[i], graded)
		if c := chosen[i]; c.Kind == store.ChoiceAnswers {
			refused[c.About] = c.By == store.ChosenByUser && c.Best == 0
		}
	}
	for i := range chosen {
		if c := &chosen[i]; c.Kind == store.ChoiceAsks && refused[c.About] {
			c.Best, c.By = 0, store.ChosenByUser
		}
	}
	return chosen, nil
}

func pressedOver(c store.Choice, graded map[store.Press]int) store.Choice {
	wrong := 0
	for i, of := range c.Of {
		switch graded[store.Press{Kind: c.Kind, About: c.About, Of: of}] {
		case store.GradeRight:
			c.Best, c.Sure, c.By = i+1, 1, store.ChosenByUser
			return c
		case store.GradeWrong:
			wrong++
			if c.Best == i+1 {
				c.Best, c.Sure, c.By = 0, 1, store.ChosenByUser
			}
		}
	}
	if wrong > 0 && wrong == len(c.Of) {
		c.Sure, c.By = 1, store.ChosenByUser
	}
	// One nobody goes by is gone by once the user moves it closer.
	if c.Doubted && c.Best > 0 && graded[store.Press{Kind: c.Kind, About: c.About, Of: c.Of[c.Best-1]}] <= store.GradeLeft {
		c.Best = 0
	}
	return c
}

// Grades is how near the user said each sentence comes to the question about, by
// the sentence's ID, for research to go by, see research.Run.Graded.
func (m *Memory) Grades(about string) (map[string]int, error) {
	graded, err := m.graded()
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for p, grade := range graded {
		if p.Kind == store.ChoiceAnswers && p.About == about {
			out[p.Of] = grade
		}
	}
	return out, nil
}

// settle has the story of brief that p is about go by what the user pressed: the
// answer of its question, or what its reader needs from before. A brief that went
// out stays as it was sent.
func (m *Memory) settle(brief string, p store.Press) error {
	if p.Kind != store.ChoiceAnswers && p.Kind != store.ChoiceKnown {
		return nil
	}
	graded, err := m.graded()
	if err != nil {
		return err
	}
	story, id, _ := strings.Cut(p.About, "?")
	c, held, err := m.chosenOf(p, brief, m.Store.Home(brief, story))
	if err != nil {
		return err
	}
	var known *store.Known
	if over := pressedOver(c, graded); p.Kind == store.ChoiceKnown && over.Best > 0 {
		told, _, err := m.told()
		if err != nil {
			return err
		}
		if k, ok := m.factOf(over.Of[over.Best-1], byStory(told)); ok {
			known = &k
		}
	}
	err = m.Store.UpdateWork(brief, story, func(b *store.Brief) error {
		for i := range b.Stories {
			found := b.Stories[i].Found()
			if b.Stories[i].ID != story || found == nil {
				continue
			}
			if p.Kind == store.ChoiceKnown {
				found.Known = known
				continue
			}
			for j := range found.Questions {
				if q := &found.Questions[j]; fmt.Sprint(q.ID) == id {
					if !held {
						c = closedBy(b.Stories[i].ID, *q, found.Facts)
					}
					answer(found, q, c, graded)
				}
			}
		}
		return nil
	})
	if errors.Is(err, store.ErrOut) || errors.Is(err, store.ErrSending) {
		return nil
	}
	return err
}

// chosenOf is the last choice of what p is of, in one of briefs, and says whether
// there is one.
func (m *Memory) chosenOf(p store.Press, briefs ...string) (store.Choice, bool, error) {
	for _, brief := range slices.Backward(briefs) {
		all, err := m.Store.Choices(brief)
		if err != nil {
			return store.Choice{}, false, err
		}
		for _, c := range slices.Backward(all) {
			if c.Kind == p.Kind && c.About == p.About {
				return c, true, nil
			}
		}
	}
	return store.Choice{}, false, nil
}

// step is how much surer one press beside the middle makes an answer, or less
// sure. Write is handed the two surest of a story, see stories.answersText.
const step = 0.25

// answer has q of found answered as c says with the presses over it: by the
// sentence the user says is right, by the app's pick where they did not say it is
// wrong, and else by none, so research goes on looking.
func answer(found *store.Research, q *store.Question, c store.Choice, graded map[store.Press]int) {
	c = pressedOver(c, graded)
	if c.Best == 0 || c.Best > len(c.Of) {
		q.Best, q.Sure = 0, 0
		if c.By == store.ChosenByUser && q.State == store.QuestionAnswered {
			q.State = store.QuestionOpen
		}
		return
	}
	of := c.Of[c.Best-1]
	fact := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return sentenceOf(f).ID() == of })
	if at := slices.IndexFunc(q.Held, func(s store.Sentence) bool { return s.ID() == of }); at >= 0 {
		s := q.Held[at]
		if fact < 0 {
			fact = slices.IndexFunc(found.Facts, func(f store.Fact) bool {
				return f.Page == s.Page && f.Beside == "" && strings.Contains(f.Quote, s.Words)
			})
		}
		if fact < 0 {
			last := 0
			for _, f := range found.Facts {
				last = max(last, f.ID)
			}
			found.Facts, fact = append(found.Facts, store.Fact{ID: last + 1, Quote: s.Words, Page: s.Page, Kind: research.KindOf(s.Page)}), len(found.Facts)
		}
		q.Day = s.Day
	}
	if fact < 0 {
		return
	}
	q.Best, q.State = found.Facts[fact].ID, store.QuestionAnswered
	q.Sure = min(1, max(0, c.Sure+step*float64(graded[store.Press{Kind: c.Kind, About: c.About, Of: of}])))
	if !slices.Contains(q.Answer, q.Best) {
		q.Answer = append(q.Answer, q.Best)
	}
}

// Page is the page the card p is of links to, "" for none.
func (m *Memory) Page(brief string, p store.Press) (string, error) {
	b, err := m.Store.Brief(brief)
	if err != nil {
		return "", err
	}
	told, _, err := m.told()
	if err != nil {
		return "", err
	}
	w, c := m.wordsOf(&b, told), Card{Kind: p.Kind, About: p.About, Of: p.Of}
	if !w.fill(&c) {
		return "", nil
	}
	return c.Other.Page, nil
}
