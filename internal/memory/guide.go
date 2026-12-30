package memory

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/grammar"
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
// pair for good and stand over whatever the app chose, see Choices. What a press
// makes of its story is a write to it, and internal/review's, see review.Guided.

// Kinds is the kinds of choice the page has a tab for, in their order.
func Kinds() []string {
	return []string{store.ChoiceAnswers, store.ChoiceGoesOn, store.ChoiceEvent, store.ChoiceKnown}
}

// Side is one of the two things a card holds: its Words, More that explains
// them, and where they are from: Brief the brief that told them, or From who
// wrote them, a site or an author, on Page. Answer is where the Words say what was
// asked, nothing where the app is not sure which words do.
type Side struct {
	Words string    `json:"words"`
	More  string    `json:"more"`
	Brief string    `json:"brief"`
	From  string    `json:"from"`
	Page  string    `json:"page"`
	Day   time.Time `json:"day,omitzero"`

	Answer store.Letters `json:"answer,omitzero"`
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
	// Grew is the sentence a question grew from: "in what context is that question
	// asked?", as the user wrote on 29 December 2026.
	Grew  string `json:"grew"`
	One   Side   `json:"one"`
	Other Side   `json:"other"`
	// Open says its brief has not gone out, so a press reaches its story at once,
	// and Teaches that something was known of it before, so a press on it teaches
	// when to go by the next, see Trust.
	Open    bool `json:"open"`
	Teaches bool `json:"teaches"`
	// Everywhere says it was found in all the app holds, where nobody goes by what is
	// found yet, see research.FromEverywhere, and the presses teach when to.
	Everywhere bool `json:"everywhere"`
	// doubt is how little the app knew, from 0 to 0.5, and round how many of the
	// few the user turned down before this one.
	doubt float64
	round int
}

// On is what a press on c is of.
func (c Card) On() store.Press { return store.Press{Kind: c.Kind, About: c.About, Of: c.Of} }

// Deck is the next cards of each kind, how many there are in all, Waiting, and how
// many presses stand, Pressed, by the kind.
type Deck struct {
	Cards   map[string][]Card `json:"cards"`
	Waiting map[string]int    `json:"waiting"`
	Pressed map[string]int    `json:"pressed"`
}

const (
	// deckMost is how many cards of a kind the page is handed at once, so the next one is
	// there the moment one was answered.
	deckMost = 40
	// oneIn is that one card in so many is drawn by lot, see mixIn. It is a rule of
	// thumb.
	oneIn = 10
	// deckBriefs is how many briefs, the newest, the cards are of. Older ones
	// have no words left of what was not sent, see store.Forget.
	deckBriefs = 21
	// toldIn is the most briefs of store.ToldDays, two of a day at most.
	toldIn = 2 * store.ToldDays
)

// NoCards is a deck with no card, and none waiting of any kind.
func NoCards() Deck {
	d := Deck{Cards: map[string][]Card{}, Waiting: map[string]int{}, Pressed: map[string]int{}}
	for _, k := range Kinds() {
		d.Cards[k], d.Waiting[k], d.Pressed[k] = []Card{}, 0, 0
	}
	return d
}

// Deck is the next cards of every kind: those of the brief being made first, where
// a press still counts for what goes out, then those that teach, and of those the
// ones the app was in most doubt of, which teach it most. One in ten is drawn by lot.
func (m *Memory) Deck() (Deck, error) {
	d := NoCards()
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
	marks, err := m.Marks()
	if err != nil {
		return d, err
	}
	facts, reads := m.factsOf(), m.readsOf(ids)
	have := map[string]bool{}
	for _, id := range slices.Backward(ids[max(0, len(ids)-deckBriefs):]) {
		chosen, err := m.Store.Choices(id)
		if err != nil {
			return d, err
		}
		w := reads.wordsOf(id, earlier)
		w.fact = facts
		if id == ids[len(ids)-1] {
			b, err := w.read()
			if err != nil {
				return d, err
			}
			w.open = b != nil && !b.brief.Out()
		}
		cards, err := cardsOf(w, slices.Concat(linked[id], chosen), graded)
		if err != nil {
			return d, err
		}
		for _, c := range cards {
			// A story that waited in Queued was asked of in two briefs, and the
			// newest counts.
			if key := asksOf(c.Kind, c.About, c.Of); !have[key] {
				have[key] = true
				d.Waiting[c.Kind]++
				d.Cards[c.Kind] = append(d.Cards[c.Kind], c)
			}
		}
	}
	for kind, cards := range d.Cards {
		slices.SortStableFunc(cards, func(a, b Card) int {
			return cmp.Or(cmp.Compare(a.round, b.round), cmp.Compare(one(b.Open), one(a.Open)), cmp.Compare(one(b.Teaches), one(a.Teaches)), cmp.Compare(b.doubt, a.doubt))
		})
		mixIn(cards, d.Pressed[kind])
		d.Cards[kind] = cards[:min(deckMost, len(cards))]
		if kind == store.ChoiceAnswers {
			markIn(d.Cards[kind], marks.Cut)
		}
	}
	return d, nil
}

// mixIn puts at every tenth place of cards, counted on from the pressed ones before,
// the one a lot draws of those that would come later. With the doubtful ones alone
// the user would never meet a pick the app is sure of and wrong about, and what they
// say would make it look worse than it is. A card keeps its lot, so it is drawn
// again until it is answered, and one whose question was asked before is not drawn.
func mixIn(cards []Card, pressed int) {
	for at := oneIn - 1 - pressed%oneIn; at < min(deckMost, len(cards)); at += oneIn {
		drawn := at
		for i := at; i < len(cards); i++ {
			c := cards[i]
			if c.round == 0 && c.Teaches && (!cards[drawn].Teaches || cards[drawn].round > 0 || lotOf(c.About, c.Of) < lotOf(cards[drawn].About, cards[drawn].Of)) {
				drawn = i
			}
		}
		c := cards[drawn]
		copy(cards[at+1:drawn+1], cards[at:drawn])
		cards[at] = c
	}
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
func cardsOf(w words, chosen []store.Choice, graded map[store.Press]int) ([]Card, error) {
	var out []Card
	all := chosenLast(chosen)
	// Nothing goes by what the plan closed in a brief that went out, and nothing
	// was known of it to learn from.
	if w.open {
		b, err := w.read()
		if err != nil {
			return nil, err
		}
		all = append(all, closed(b.brief, chosen)...)
	}
	for _, c := range all {
		// Nobody is asked what answers a question the user said is a bad one.
		if c.Kind == store.ChoiceAnswers && graded[worthOf(c.About)] == store.GradeWrong {
			continue
		}
		of, round := next(c, graded)
		if of < 0 {
			continue
		}
		card := Card{Kind: c.Kind, About: c.About, Of: c.Of[of], Brief: w.id, Open: w.open, Teaches: len(c.Hints) > 0, Everywhere: research.FromEverywhere(c), round: round, doubt: 0.5 - math.Abs(c.Sure-0.5)}
		if c.Doubted {
			card.doubt = 0.5
		}
		full, err := w.fill(&card)
		if err != nil {
			return nil, err
		}
		if full {
			out = append(out, card)
		}
	}
	return out, nil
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

// worthOf is what the user pressed on where they said of the question about, see
// store.AskedOf, whether it is worth asking.
func worthOf(about string) store.Press {
	story, _, _ := strings.Cut(about, "?")
	return store.Press{Kind: store.ChoiceWorth, About: story, Of: about}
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
	c := store.Choice{Kind: store.ChoiceAnswers, About: store.AskedOf(story, q), Sure: 0.5, By: store.ChosenByModel}
	for _, f := range facts {
		if slices.Contains(q.Answer, f.ID) && f.Quote != "" {
			c.Of, c.Best = append(c.Of, f.Sentence().ID()), 1
		}
	}
	return c
}

// words finds what the IDs of a choice of the brief id stand for.
type words struct {
	id string
	// open says it is the brief being made.
	open    bool
	earlier map[string]store.Told
	fact    func(id string, earlier map[string]store.Told) (store.Known, bool)
	// read is the brief, nil for a damaged one. It is read once something of it is
	// needed that the index of what was told does not say, since the page waits.
	read func() (*read, error)
	// post is the post with an ID, of its brief or, where it says a brief told the
	// same before, of the one that told it, nil for none.
	post func(id string) (*store.Item, error)
}

// read is a brief, its stories and its items by their IDs.
type read struct {
	brief   *store.Brief
	stories map[string]*store.Story
	items   map[string]*store.Item
}

// reads is the briefs, the oldest first, each read once and only when asked for.
type reads struct {
	ids  []string
	of   map[string]func() (*read, error)
	fact func(id string, earlier map[string]store.Told) (store.Known, bool)
}

func (m *Memory) readsOf(ids []string) reads {
	r := reads{ids: ids, of: map[string]func() (*read, error){}, fact: m.factOf}
	for _, id := range ids {
		r.of[id] = sync.OnceValues(func() (*read, error) { return m.readOf(id) })
	}
	return r
}

func (r reads) wordsOf(id string, earlier map[string]store.Told) words {
	return words{id: id, earlier: earlier, fact: r.fact, read: r.of[id], post: func(post string) (*store.Item, error) { return r.post(id, post) }}
}

// post is the post with an ID of the brief id or of the last before it that had it.
func (r reads) post(id, post string) (*store.Item, error) {
	at := slices.Index(r.ids, id)
	for _, before := range slices.Backward(r.ids[max(0, at-toldIn) : at+1]) {
		b, err := r.of[before]()
		if err != nil {
			return nil, err
		}
		if b != nil && b.items[post] != nil {
			return b.items[post], nil
		}
	}
	return nil, nil //nolint:nilnil // Its brief is gone.
}

func (m *Memory) readOf(id string) (*read, error) {
	b, err := m.Store.Brief(id)
	if errors.Is(err, store.ErrDamaged) {
		return nil, nil //nolint:nilnil // Nothing of it can be shown.
	}
	if err != nil {
		return nil, err
	}
	r := &read{brief: &b, stories: map[string]*store.Story{}, items: map[string]*store.Item{}}
	for i := range b.Stories {
		r.stories[b.Stories[i].ID] = &b.Stories[i]
	}
	for i := range b.Items {
		r.items[b.Items[i].ID] = &b.Items[i]
	}
	return r, nil
}

// fill puts the words of both sides on c, and says false where one has none left.
func (w words) fill(c *Card) (bool, error) {
	if t, there := w.earlier[c.About]; c.Kind == store.ChoiceGoesOn && there && t.Brief == w.id {
		c.One, c.Other = tells(t), tells(w.earlier[c.Of])
		return c.Other.Words != "", nil
	}
	r, err := w.read()
	if err != nil || r == nil {
		return false, err
	}
	s := r.stories[c.About]
	switch c.Kind {
	case store.ChoiceAnswers:
		story, _, _ := strings.Cut(c.About, "?")
		s = r.stories[story]
		if s == nil || s.Found() == nil {
			return false, nil
		}
		q, of, ok := questionOf(s, c.About, c.Of)
		if !ok {
			return false, nil
		}
		c.Story, c.Grew, c.One = w.told(s).Words, bare(grewFrom(s, q)), Side{Words: q.Text}
		c.Other = onPage(Side{Words: bare(of.Words), More: of.Title, Day: of.Day}, of.Page)
		// Of a sentence that lost what stood around it the letters stand elsewhere.
		if _, _, ok := of.Answer.In(c.Other.Words); ok && c.Other.Words == of.Words {
			c.Other.Answer = of.Answer
		}
	case store.ChoiceGoesOn:
		if s == nil {
			return false, nil
		}
		c.One, c.Other = w.told(s), tells(w.earlier[c.Of])
	case store.ChoiceKnown:
		k, ok := w.fact(c.Of, w.earlier)
		if s == nil || !ok {
			return false, nil
		}
		c.One, c.Other = w.told(s), onPage(Side{Words: k.Quote, Day: k.Day}, k.Page)
	case store.ChoiceEvent:
		if c.One, err = w.event(c.About); err != nil {
			return false, err
		}
		if c.Other, err = w.event(c.Of); err != nil {
			return false, err
		}
	}
	return c.One.Words != "" && c.Other.Words != "", nil
}

// markIn marks the answer in the sentence of each of cards that the reading model marked
// none in. It reads the grammar of both, so only of the cards that are dealt.
func markIn(cards []Card, cut *grammar.Cutter) {
	for i, c := range cards {
		if c.Other.Answer != (store.Letters{}) {
			continue
		}
		cards[i].Other.Answer = answerIn(cut, c.One.Words, c.Other.Words)
	}
}

// answerIn is where words say what question asks, nothing where the grammar is not
// sure, or where it would be the whole sentence, since that marks nothing in it.
func answerIn(cut *grammar.Cutter, question, words string) store.Letters {
	a, ok := cut.AnswerIn(question, words)
	if !ok || a.Chance < grammar.Sure || a.Text == strings.TrimRight(words, " .!") {
		return store.Letters{}
	}
	return store.LettersOf(words, a.From, a.To)
}

// event is one side of a pair of posts: a post, or what a brief told of a story,
// see store.Again.ID.
func (w words) event(id string) (Side, error) {
	if brief, story, ok := strings.Cut(id, "/"); ok {
		if t, there := w.earlier[story]; there && t.Brief == brief {
			return tells(t), nil
		}
	}
	it, err := w.post(id)
	return post(it), err
}

// grewFrom is the sentence q of s grew from, "" where nothing says so. A question of
// before 29 December 2026 has the number of its fact alone.
func grewFrom(s *store.Story, q store.Question) string {
	if q.Grew.Words != "" {
		return q.Grew.Words
	}
	facts := s.Found().Facts
	if i := slices.IndexFunc(facts, func(f store.Fact) bool { return q.From > 0 && f.ID == q.From }); i >= 0 {
		return facts[i].Quote
	}
	return ""
}

// kept is a sentence as the page of an earlier brief lists it: the kind of its
// page, and its words in quotes.
var kept = regexp.MustCompile(`^\((?:[a-z]+)\) ("(?:[^"\\]|\\.)*")$`)

// bare is words without what the page of an earlier brief puts around them.
func bare(words string) string {
	if in := kept.FindStringSubmatch(words); in != nil {
		if out, err := strconv.Unquote(in[1]); err == nil {
			return out
		}
	}
	return words
}

// tells is t as its brief tells it.
func tells(t store.Told) Side { return Side{Words: t.Headline, More: t.Blurb, Brief: t.Brief} }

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
	t := store.ToldAs(w.id, s)
	t.Headline = cmp.Or(t.Headline, s.Headline)
	return tells(t)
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

// questionOf is the question about of s, see store.AskedOf, and the sentence of it
// was held against or closed by.
func questionOf(s *store.Story, about, of string) (store.Question, store.Sentence, bool) {
	found := s.Found()
	at := slices.IndexFunc(found.Questions, func(q store.Question) bool { return store.AskedOf(s.ID, q) == about })
	if at < 0 {
		return store.Question{}, store.Sentence{}, false
	}
	q := found.Questions[at]
	if i := slices.IndexFunc(q.Held, func(s store.Sentence) bool { return s.ID() == of }); i >= 0 {
		return q, q.Held[i], true
	}
	if i := slices.IndexFunc(found.Facts, func(f store.Fact) bool { return f.Sentence().ID() == of }); i >= 0 {
		return q, found.Facts[i].Sentence(), true
	}
	return q, store.Sentence{}, false
}

// factsOf is factOf for the many cards of a deck, each brief read once: read again for
// every card, the page opened slower with every day, 1 s after 21 made-up briefs.
func (m *Memory) factsOf() func(id string, earlier map[string]store.Told) (store.Known, bool) {
	found := map[string]map[string][]store.Fact{}
	return func(id string, earlier map[string]store.Told) (store.Known, bool) {
		return m.factIn(id, earlier, func(brief string) map[string][]store.Fact {
			if _, there := found[brief]; !there {
				found[brief] = m.foundFor(brief)
			}
			return found[brief]
		})
	}
}

// factOf is the fact id names, see store.Known.ID, of a story told before.
func (m *Memory) factOf(id string, earlier map[string]store.Told) (store.Known, bool) {
	return m.factIn(id, earlier, m.foundFor)
}

// foundFor is the facts research found for the stories of brief, none for a brief
// that cannot be read.
func (m *Memory) foundFor(brief string) map[string][]store.Fact {
	b, err := m.Store.Brief(brief)
	if err != nil {
		return nil
	}
	out := map[string][]store.Fact{}
	for i := range b.Stories {
		if f := b.Stories[i].Found(); f != nil {
			out[b.Stories[i].ID] = f.Facts
		}
	}
	return out
}

func (m *Memory) factIn(id string, earlier map[string]store.Told, foundFor func(brief string) map[string][]store.Fact) (store.Known, bool) {
	story, no, _ := strings.Cut(id, "/")
	t, ok := earlier[story]
	if !ok {
		return store.Known{}, false
	}
	for _, f := range foundFor(t.Brief)[story] {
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

// Press keeps what the user said on the card p is of, in place of what they said of
// it before. What it makes of the story is internal/review's, see review.Guided.
func (m *Memory) Press(brief string, p store.Press) error {
	if err := Pressable(p); err != nil {
		return err
	}
	after, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if _, err = m.Store.Decisions().Append(store.Decision{Act: store.ActGuide, After: after}); err != nil {
		return err
	}
	return m.keepMark(brief, p)
}

// worthPressed is p as a press on whether a question is worth asking has to be.
func worthPressed(p store.Press) store.Press {
	on := worthOf(p.Of)
	on.Grade = p.Grade
	return on
}

// Pressable refuses a press that is of no card of the page.
func Pressable(p store.Press) error {
	for _, m := range []store.Letters{p.Marked, p.Shown} {
		if m != (store.Letters{}) && (p.Kind != store.ChoiceAnswers || p.Grade <= store.GradeLeft || m.From < 0 || m.To <= m.From) {
			return fmt.Errorf("a press of the kind %q and the grade %d marks no answer from %d to %d", p.Kind, p.Grade, m.From, m.To)
		}
	}
	if !slices.Contains(Kinds(), p.Kind) && (p.Kind != store.ChoiceWorth || p != worthPressed(p)) || p.About == "" || p.Of == "" || p.Grade < store.GradeWrong || p.Grade > store.GradeRight {
		return fmt.Errorf("a press of the kind %q and the grade %d is none of the page's", p.Kind, p.Grade)
	}
	return nil
}

// Unpress takes the press was back.
func (m *Memory) Unpress(was store.Pressed) error {
	_, err := m.Store.Decisions().Undo(was.Seq, "")
	return err
}

// Standing is the press that stands on what p is of, with no Seq for none.
func (m *Memory) Standing(p store.Press) (store.Pressed, error) {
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

// ToldIn is the brief that tells the story id, "" for none.
func (m *Memory) ToldIn(id string) (string, error) {
	told, _, err := m.told()
	return byStory(told)[id].Brief, err
}

// Settled is what was chosen for every brief with what the user pressed over it:
// what they say answers, goes on or belongs is the one chosen, by them, and what
// they say does not is chosen no more. Whoever learns from a choice, or goes by
// it, reads it here. What they say of a sentence a tool gave holds for the tool
// too, so their presses on Answers teach whom to go by as well, see
// research.AsksOf. The presses are of when it was made, so the log is read once
// however many briefs are asked of.
type Settled struct {
	in     *store.Store
	graded map[store.Press]int
}

// Settled is what was chosen with the presses that stand now.
func (m *Memory) Settled() (Settled, error) {
	graded, err := m.graded()
	return Settled{m.Store, graded}, err
}

// Briefs is every brief, the oldest first, see store.Briefs.
func (s Settled) Briefs() ([]string, error) { return s.in.Briefs() }

// Choices is what was chosen for brief.
func (s Settled) Choices(brief string) ([]store.Choice, error) {
	chosen, err := s.in.Choices(brief)
	for i, c := range chosen {
		chosen[i] = settled(c, s.graded)
	}
	return chosen, err
}

// settled is c with what the user pressed over it, a choice among what the tools
// said by their presses on those sentences.
func settled(c store.Choice, graded map[store.Press]int) store.Choice {
	as, ok := asAnswers(c)
	if !ok {
		return pressedOver(c, graded)
	}
	as = pressedOver(as, graded)
	c.Best, c.Sure, c.By = as.Best, as.Sure, as.By
	return c
}

// asAnswers is the choice c among what the tools said as one among the sentences
// themselves, as the user presses on them, false for any other kind.
func asAnswers(c store.Choice) (store.Choice, bool) {
	if c.Kind != store.ChoiceAsks || len(c.Said) != len(c.Of) {
		return c, false
	}
	c.Kind, c.Of = store.ChoiceAnswers, c.Said
	return c, true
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
		c.Best, c.Sure, c.By = 0, 1, store.ChosenByUser
	}
	// One nobody goes by is gone by once the user moves it closer.
	if c.Doubted && c.Best > 0 && graded[store.Press{Kind: c.Kind, About: c.About, Of: c.Of[c.Best-1]}] <= store.GradeLeft {
		c.Best = 0
	}
	return c
}

// Grades is how near the user said each sentence comes to the question about, by
// the sentence's ID, for research to go by, see research.Run.Graded, and under no ID
// what they said of the question itself.
func (m *Memory) Grades(about string) (map[string]int, error) {
	graded, err := m.graded()
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	if grade, is := graded[worthOf(about)]; is {
		out[""] = grade
	}
	for p, grade := range graded {
		if p.Kind == store.ChoiceAnswers && p.About == about {
			out[p.Of] = grade
		}
	}
	return out, nil
}

// Rights are the sentences the user said are right for a question of any story but that of
// about, by the sentence's ID, for research to count them as a voice, see
// research.Run.Right. A story asks one thing again in other words, so what they said of
// one of its questions says too much of the next.
func (m *Memory) Rights(about string) (map[string]bool, error) {
	graded, err := m.graded()
	if err != nil {
		return nil, err
	}
	story, _, _ := strings.Cut(about, "?")
	out := map[string]bool{}
	for p, grade := range graded {
		if of, _, _ := strings.Cut(p.About, "?"); p.Kind == store.ChoiceAnswers && of != story && grade == store.GradeRight {
			out[p.Of] = true
		}
	}
	return out, nil
}

// Needed is what the reader of story of brief needs from before, by what was chosen
// for it and what the user said of that, nil for nothing.
func (m *Memory) Needed(brief, story string) (*store.Known, error) {
	graded, err := m.graded()
	if err != nil {
		return nil, err
	}
	for _, in := range []string{m.Store.Home(brief, story), brief} {
		all, err := m.Store.Choices(in)
		if err != nil {
			return nil, err
		}
		for _, c := range slices.Backward(all) {
			if c.Kind != store.ChoiceKnown || c.About != story {
				continue
			}
			if c = pressedOver(c, graded); c.Best < 1 {
				return nil, nil
			}
			told, _, err := m.told()
			if err != nil {
				return nil, err
			}
			k, ok := m.factOf(c.Of[c.Best-1], byStory(told))
			if !ok {
				return nil, nil
			}
			apart, err := m.Apart(story, k.Story)
			if err != nil || apart {
				return nil, err
			}
			return &k, nil
		}
	}
	return nil, nil
}

// Page is the page the card p is of links to, "" for none.
func (m *Memory) Page(brief string, p store.Press) (string, error) {
	told, _, err := m.told()
	if err != nil {
		return "", err
	}
	ids, err := m.Store.Briefs()
	if err != nil || !slices.Contains(ids, brief) {
		return "", err
	}
	c := Card{Kind: p.Kind, About: p.About, Of: p.Of}
	if full, err := m.readsOf(ids).wordsOf(brief, byStory(told)).fill(&c); err != nil || !full {
		return "", err
	}
	return c.Other.Page, nil
}
