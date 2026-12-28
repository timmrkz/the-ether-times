package memory

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

var noon = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

// world is a store of briefs, one a day from noon on, with a language model that
// answers by what a test has it say of a pair, and points that are close where a
// headline starts with the same word.
type world struct {
	*Grower
	t    *testing.T
	days int
	// pairs is the answer on the older and the newer story, by the first words
	// of their headlines, for the two alone and with the memory after a slash.
	pairs map[string]string
	open  map[string]string
	asked []stories.Ask
	fail  string
}

const stranged = `{"is":"Z","raised":0,"answer":0,"open":0,"question":""}`

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, pairs: map[string]string{}, open: map[string]string{}}
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return noon.Add(time.Duration(w.days) * 24 * time.Hour) })
	if err != nil {
		t.Fatal(err)
	}
	w.Grower = &Grower{Store: st, Model: w.answer, Embed: points}
	return w
}

// day tells stories in a brief of the next day, each its headline, its ID the
// first word in small letters.
func (w *world) day(headlines ...string) string {
	w.t.Helper()
	at := noon.Add(time.Duration(w.days) * 24 * time.Hour)
	b, err := w.Store.NewBrief(at, at.Add(-24*time.Hour))
	if err != nil {
		w.t.Fatal(err)
	}
	w.days++
	if err := w.Store.UpdateBrief(b.ID, func(b *store.Brief) error {
		for _, h := range headlines {
			id := idOf(h)
			b.Items = append(b.Items, store.Item{ID: "i-" + id, URL: "https://x.com/a/status/" + id, Text: h + ", as its team wrote today."})
			b.Stories = append(b.Stories, store.Story{ID: id, Items: []string{"i-" + id}, State: store.StateBrief, Drafts: []store.Draft{{Headline: h, Blurb: "A blurb."}}})
			b.Order = append(b.Order, id)
		}
		return nil
	}); err != nil {
		w.t.Fatal(err)
	}
	return b.ID
}

func idOf(headline string) string {
	return strings.ToLower(strings.ReplaceAll(strings.Join(strings.Fields(headline)[:2], "-"), ",", ""))
}

func (w *world) grow() {
	w.t.Helper()
	if err := w.Grow(w.t.Context(), func() {}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) shows() Picture {
	w.t.Helper()
	p, err := Shows(w.Store)
	if err != nil {
		w.t.Fatal(err)
	}
	return p
}

func (w *world) say(a, b string, said store.Said) {
	w.t.Helper()
	if err := w.Store.Update(func(d *store.Data) error { d.Say(a, b, said); return nil }); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) answer(_ context.Context, a stories.Ask) (string, error) {
	w.asked = append(w.asked, a)
	if w.fail != "" && strings.Contains(a.User, w.fail) {
		return "", errors.New("the server is gone")
	}
	older, newer, pair := strings.Cut(a.User, "\nNewer news, ")
	if !pair {
		for _, about := range slices.Sorted(maps.Keys(w.open)) {
			if strings.Contains(a.User, about) {
				return w.open[about], nil
			}
		}
		return `{"open":[]}`, nil
	}
	newer, memory, _ := strings.Cut(newer, "\nWhat is known already.")
	for _, of := range slices.Sorted(maps.Keys(w.pairs)) {
		x, y, _ := strings.Cut(of, " then ")
		if strings.Contains(older, x) && strings.Contains(newer, y) {
			alone, known, both := strings.Cut(w.pairs[of], "/")
			if both && memory != "" {
				return known, nil
			}
			return alone, nil
		}
	}
	return stranged, nil
}

func goesOn(open int, question string) string {
	return fmt.Sprintf(`{"is":"A","raised":1,"answer":1,"open":%d,"question":%q}`, open, question)
}

func points(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		text = strings.TrimPrefix(text, stories.SameEvent(""))
		out[i] = make([]float32, 26)
		out[i][strings.ToLower(text)[0]-'a'] = 1
	}
	return out, nil
}

// A story of a later brief is held against the earlier ones once, the question
// it answers joins the two by their sentences, and the question the older one
// had left open is answered.
func TestALaterStoryAnswersWhatAnEarlierOneLeftOpen(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.open["Aave votes"] = `{"open":[{"question":"Does the vote on the bridge pass?","raised":1},{"question":"Who pays?","raised":1}]}`
	w.pairs["Aave votes then Aave closes"] = goesOn(0, "How did it end?") + "/" + goesOn(1, "")
	first := w.day("Aave votes on its bridge", "Base has a new name")
	w.grow()
	if p := w.shows(); len(p.Links) != 0 || len(p.Open) != 2 || p.Stories != 2 || p.Left != 0 {
		t.Fatalf("after the first day it shows %+v", p)
	}
	second := w.day("Aave closes its bridge")
	if p := w.shows(); p.Left != 1 {
		t.Fatalf("a new story leaves %d to read", p.Left)
	}
	w.grow()
	p := w.shows()
	want := Link{
		New: Shown{Story{second, "aave-closes"}, "Aave closes its bridge"}, Old: Shown{Story{first, "aave-votes"}, "Aave votes on its bridge"},
		Question: "Does the vote on the bridge pass?", By: ByCloseness, Foreseen: true,
		Raised: Fact{"Aave votes on its bridge, as its team wrote today.", "https://x.com/a/status/aave-votes"},
		Answer: Fact{"Aave closes its bridge, as its team wrote today.", "https://x.com/a/status/aave-closes"},
	}
	if len(p.Links) != 1 || p.Links[0] != want || len(p.Ask) != 1 {
		t.Fatalf("the link is\n%+v, want\n%+v", p.Links, want)
	}
	if len(p.Open) != 2 || p.Open[0].Answered == nil || p.Open[0].Answered.Story.Story != "aave-closes" || p.Open[1].Answered != nil {
		t.Errorf("the open questions are %+v", p.Open)
	}
	n := len(w.asked)
	w.grow()
	if len(w.asked) != n {
		t.Errorf("read again it asked %d times", len(w.asked)-n)
	}
}

// What the user says of two stories, on Today or in the Laboratory, makes and
// cuts links, takes the pair off the list to answer, and says which reading was
// right where the memory changed it. What was said before a pair was read says
// nothing of how it was read.
func TestTheUsersWordSaysWhichReadingWasRight(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for _, name := range []string{"Aave", "Base", "Celo", "Dai"} {
		w.open[name] = `{"open":[{"question":"What next?","raised":1}]}`
	}
	w.pairs["Aave votes then Aave closes"] = stranged + "/" + goesOn(1, "")
	w.pairs["Base moves then Base stops"] = goesOn(0, "Why?") + "/" + stranged
	w.pairs["Celo grows then Celo falls"] = goesOn(0, "How much?")
	w.day("Aave votes on it", "Base moves on now", "Celo grows a lot", "Dai is one")
	w.day("Aave closes it now", "Base stops it now", "Celo falls a lot", "Dai is other")
	w.say("dai-is", "aave-votes", store.SaidApart)
	w.grow()
	p := w.shows()
	if len(p.Ask) != 3 || p.Ask[2].New.Headline != "Celo falls a lot" || len(p.Links) != 2 {
		t.Fatalf("to answer are %+v, links %+v", p.Ask, p.Links)
	}
	w.say("aave-votes", "aave-closes", store.SaidOne)
	w.say("base-moves", "base-stops", store.SaidOne)
	w.say("celo-grows", "celo-falls", store.SaidApart)
	p = w.shows()
	s := p.Score
	if s.Said != 3 || s.Right != 1 || s.Differ != 2 || s.Won != 1 || s.Verdict != "" || s.Found[ByCloseness] != (Tally{2, 3}) {
		t.Errorf("the answers say %+v", s)
	}
	if len(p.Ask) != 0 || len(p.Links) != 2 || slices.ContainsFunc(p.Links, func(l Link) bool { return l.Said != store.SaidOne }) {
		t.Errorf("after the answers there are %+v to answer and the links %+v", p.Ask, p.Links)
	}
}

// A link of a close story and a question left open lead to stories that are not
// close themselves, and those are read with the memory alone.
func TestLinksAndOpenQuestionsFindWhatIsNotClose(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.day("Lido asks for less", "Zora says it waits")
	w.day("Aave follows it now")
	w.say("lido-asks", "aave-follows", store.SaidOne)
	w.open["Zora says"] = `{"open":[{"question":"Aave to list Zora?","raised":1}]}`
	// Read once with nothing close, the pair is there only by a question of its own.
	w.open["Lido asks"] = `{"open":[{"question":"Aave to follow?","raised":1}]}`
	w.grow()
	w.day("Aave ends it now")
	w.asked = nil
	w.grow()
	h, err := Last(w.Store)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]string{}
	for _, l := range h.Looks {
		if l.New.Story == "aave-ends" {
			by[l.Old.Story] = l.By
			if (l.Alone == nil) != (l.By != ByCloseness) || l.Known == nil && l.By != ByCloseness {
				t.Errorf("%s, found by %s, was read alone %v, with the memory %v", l.Old.Story, l.By, l.Alone, l.Known)
			}
		}
	}
	if !maps.Equal(by, map[string]string{"aave-follows": ByCloseness, "lido-asks": ByLink, "zora-says": ByQuestion}) {
		t.Errorf("held against %v", by)
	}
}

// What the user said of other pairs goes into an ask, and of the pair itself
// never, or the reading would only say it again.
func TestAnAskNeverHoldsItsOwnAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.pairs["Aave votes then Aave closes"] = goesOn(0, "How did it end?")
	w.day("Aave votes on it")
	w.day("Aave closes it now")
	w.grow()
	w.say("aave-votes", "aave-closes", store.SaidOne)
	w.day("Aave opens it again")
	w.say("aave-closes", "aave-opens", store.SaidApart)
	w.asked = nil
	w.grow()
	seen := 0
	for _, a := range w.asked {
		if _, memory, ok := strings.Cut(a.User, "What is known already."); ok {
			seen++
			if !strings.Contains(memory, "“Aave votes on it”, then “Aave closes it now”: goes on") || strings.Contains(memory, "opens") || strings.Contains(memory, "another matter") {
				t.Errorf("the memory is given as %s", memory)
			}
		}
	}
	if seen != 2 {
		t.Errorf("%d asks held the memory, want 2", seen)
	}
}

// A story that goes wrong costs no other and is read the next time, one stopped
// goes on from there, and a model that answers nothing ends it.
func TestAStoryThatFailsWaitsForTheNextGrowth(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.day("Aave votes on it", "Base moves on now", "Celo grows a lot", "Dai is one", "Ens is two")
	w.fail = "Base moves"
	if err := w.Grow(t.Context(), func() {}); err == nil || w.shows().Left != 1 {
		t.Fatalf("with one that fails it gives %v and leaves %d", err, w.shows().Left)
	}
	w.fail = ""
	w.grow()
	if w.shows().Left != 0 {
		t.Error("the one that failed was not read again")
	}
	w.day("Aave closes it now", "Base stops it now", "Celo falls a lot", "Dai has other plans", "Ens has it")
	ctx, stop := context.WithCancel(t.Context())
	if err := w.Grow(ctx, stop); !errors.Is(err, context.Canceled) || w.shows().Left != 4 {
		t.Errorf("stopped after one it gives %v and leaves %d", err, w.shows().Left)
	}
	w.asked, w.fail = nil, "as its team wrote"
	if err := w.Grow(t.Context(), func() {}); err == nil || len(w.asked) != failsMost {
		t.Errorf("with a model that is gone it gives %v after %d asks", err, len(w.asked))
	}
}

// The sentences of other people leave the file after 60 days, the questions
// stay.
func TestSentencesAreForgottenAndQuestionsStay(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.open["Aave votes"] = `{"open":[{"question":"Does it pass?","raised":1}]}`
	w.pairs["Aave votes then Aave closes"] = stranged + "/" + goesOn(1, "")
	w.day("Aave votes on it")
	w.day("Aave closes it now")
	w.grow()
	w.days += 61
	w.day("Base moves on now")
	w.grow()
	body, err := w.Store.Memory()
	if err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); strings.Contains(string(body), "as its team wrote today") != strings.Contains(string(body), "Base moves on now, as") || strings.Contains(string(body), "it, as its team") || len(p.Links) != 1 || p.Links[0].Question != "Does it pass?" {
		t.Errorf("after 61 days the file holds %s", body)
	}
}

func TestTheAnswersDecide(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		differ, won int
		want        string
	}{{19, 19, ""}, {20, 15, Better}, {20, 14, Leaning}, {20, 10, Same}, {20, 6, Same}, {20, 5, Worse}, {40, 29, Leaning}, {40, 30, Better}} {
		s := Score{Differ: c.differ, Won: c.won}
		if s.decide(); s.Verdict != c.want {
			t.Errorf("%d of %d right says %q, want %q", c.won, c.differ, s.Verdict, c.want)
		}
	}
}

func TestAnAnswerIsHeldToTheSentencesThereAre(t *testing.T) {
	t.Parallel()
	older, newer, open := []Fact{{Words: "one"}, {Words: "two"}}, []Fact{{Words: "three"}}, []Question{{Text: "Left open?"}}
	for answer, want := range map[string]string{
		`{"is":"A","raised":2,"answer":1,"open":0,"question":" What\n next? "}`: "What next? two three 0",
		`{"is":"C","raised":1,"answer":1,"open":1,"question":""}`:               "Left open? one three 1",
		`{"is":"E","raised":1,"answer":1,"open":1,"question":"What next?"}`:     "   0",
		`{"is":"A","raised":3,"answer":1,"open":0,"question":"What next?"}`:     "",
		`{"is":"A","raised":1,"answer":0,"open":0,"question":"What next?"}`:     "",
		`{"is":"A","raised":1,"answer":1,"open":2,"question":"What next?"}`:     "",
		`{"is":"A","raised":1,"answer":1,"open":0,"question":""}`:               "",
		`{"is":"AB","raised":1,"answer":1,"open":0,"question":"What next?"}`:    "",
		`A`: "",
	} {
		got, r := "", (*Reading)(nil)
		if r, _ = parseReading(answer, older, newer, open); r != nil {
			got = fmt.Sprintf("%s %s %s %d", r.Question, r.Raised.Words, r.Answer.Words, r.Open)
		}
		if got != want {
			t.Errorf("%s is read as %q, want %q", answer, got, want)
		}
	}
}

func FuzzParseReading(f *testing.F) {
	f.Add(`{"is":"A","raised":2,"answer":1,"open":1,"question":"What next?"}`)
	f.Add(stranged)
	older, newer, open := []Fact{{Words: "one"}, {Words: "two"}}, []Fact{{Words: "three"}}, []Question{{Text: "Left open?"}}
	f.Fuzz(func(t *testing.T, answer string) {
		r, err := parseReading(answer, older, newer, open)
		if (r == nil) == (err == nil) {
			t.Fatalf("%q gave %v and %v", answer, r, err)
		}
		if r.Goes() && (r.Raised.Words == "" || r.Answer.Words == "" || len([]rune(r.Question)) > questionRunes || strings.ContainsAny(r.Question, "\n\r")) {
			t.Fatalf("%q was read as %+v", answer, r)
		}
	})
}

func FuzzParseOpen(f *testing.F) {
	f.Add(`{"open":[{"question":"What next?","raised":1}]}`)
	f.Fuzz(func(t *testing.T, answer string) {
		got, _ := parseOpen(answer, []Fact{{Words: "one"}}, 2)
		if len(got) > 2 || slices.ContainsFunc(got, func(q Question) bool { return q.Text == "" || q.Fact.Words != "one" }) {
			t.Fatalf("%q was read as %+v", answer, got)
		}
	})
}
