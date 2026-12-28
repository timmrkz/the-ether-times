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
			b.Items = append(b.Items, store.Item{ID: "i-" + id, URL: "https://x.com/a/status/" + id, Text: h + ", as its team wrote https://t.co/2f0gsFGRfH today."})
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
	if err := w.Store.Update(func(d *store.Data) error { d.Judge(a, b, said); return nil }); err != nil {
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
	newer, memory, _ := cutKnown(newer)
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

// cutKnown takes what the memory holds off an ask.
func cutKnown(user string) (pair, known string, ok bool) {
	at := -1
	for _, head := range []string{"\nThe older news is part of a story told before:", "\nWhat the reader said of other pairs:"} {
		if i := strings.Index(user, head); i >= 0 && (at < 0 || i < at) {
			at = i
		}
	}
	if at < 0 {
		return user, "", false
	}
	return user[:at], user[at:], true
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
	w.pairs["Aave votes then Aave closes"] = goesOn(1, "")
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
	if len(p.Ask) != 1 || p.Ask[0] != want || len(p.Links) != 0 || p.Open[0].Answered != nil {
		t.Fatalf("to answer is\n%+v, want\n%+v, and the page tells of it in %+v and %+v", p.Ask, want, p.Links, p.Open)
	}
	w.say("aave-votes", "aave-closes", store.SaidOne)
	if p = w.shows(); len(p.Ask) != 0 || len(p.Links) != 1 {
		t.Errorf("answered, there are %+v to answer and the links %+v", p.Ask, p.Links)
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

// The way with the memory and the way without read the same words but for what
// the memory holds, and as many pairs each: what a link and an open question
// lead to, and as many of the next closest.
func TestBothWaysHaveTheSameChances(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.open["Zora says"] = `{"open":[{"question":"Aave to list Zora?","raised":1}]}`
	w.day("Base moves on now", "Celo grows a lot", "Lido asks for less", "Zora says it waits")
	w.day("Aave follows it now")
	w.pairs["Lido asks then Aave follows"] = stranged
	w.grow()
	w.say("lido-asks", "aave-follows", store.SaidOne)
	w.day("Aave ends it now")
	w.asked = nil
	w.grow()
	h, err := Last(w.Store)
	if err != nil {
		t.Fatal(err)
	}
	by, alone, with := map[string]string{}, 0, 0
	for _, l := range h.Looks {
		if l.New.Story != "aave-ends" {
			continue
		}
		by[l.Old.Story] = l.By
		if l.Alone != nil {
			alone++
		}
		if l.With() != nil {
			with++
		}
	}
	if by["aave-follows"] != ByCloseness || by["zora-says"] != ByQuestion || !slices.Contains(slices.Collect(maps.Values(by)), ByNext) || alone != with {
		t.Errorf("held against %v, %d without the memory and %d with it", by, alone, with)
	}
	asks := map[string]map[string]bool{}
	for _, a := range w.asked {
		if pair, known, _ := cutKnown(a.User); strings.Contains(pair, "Newer news") {
			if asks[a.System+pair] == nil {
				asks[a.System+pair] = map[string]bool{}
			}
			asks[a.System+pair][known] = true
		}
	}
	twice := 0
	for _, known := range asks {
		if len(known) == 2 {
			twice++
		}
	}
	if twice == 0 {
		t.Error("no pair was read with the same words, with what the memory holds and without")
	}
}

// The first pair there is was never read with a memory, so it decides nothing.
func TestAPairReadWithNothingHeldDecidesNothing(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.open["Aave votes"] = `{"open":[{"question":"Does it pass?","raised":1}]}`
	w.pairs["Aave votes then Aave closes"] = goesOn(1, "")
	w.day("Aave votes on it")
	w.day("Aave closes it now")
	w.grow()
	w.say("aave-votes", "aave-closes", store.SaidApart)
	if s := w.shows().Score; s.Said != 1 || s.Differ != 0 {
		t.Errorf("the answer says %+v", s)
	}
}

// Where the two ways read a pair differently the user's answer says which was
// right, and nothing on the page says so before there are enough of them.
func TestTheUsersAnswersDecide(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	h := Held{Open: map[string]Asks{}, Read: map[string]bool{}}
	goes, not := &Reading{Is: "A", Question: "What next?"}, &Reading{Is: "Z"}
	kinds := []struct {
		look Look
		said store.Said
	}{
		// The memory found and read these right.
		{Look{By: ByLink, Known: goes}, store.SaidOne},
		{Look{By: ByCloseness, Alone: goes, Known: not}, store.SaidApart},
		{Look{By: ByNext, Alone: goes}, store.SaidApart},
		// And this one wrong.
		{Look{By: ByNext, Alone: goes}, store.SaidOne},
	}
	at := 0
	add := func(l Look, said store.Said) {
		a, b := fmt.Sprintf("Old story%d", at), fmt.Sprintf("New story%d", at)
		l.Old, l.New = Story{w.day(a), idOf(a)}, Story{w.day(b), idOf(b)}
		at++
		l.At = noon.Add(time.Duration(at) * time.Hour)
		h.Looks = append(h.Looks, l)
		w.say(l.Old.Story, l.New.Story, said)
	}
	for i := range 16 {
		add(kinds[i%4].look, kinds[i%4].said)
	}
	// Read alike, and answered before it was read: neither decides.
	add(Look{By: ByCloseness, Alone: goes, Known: goes}, store.SaidOne)
	add(Look{By: ByLink, Known: goes, Said: store.SaidOne}, store.SaidOne)
	if err := h.keep(w.Store); err != nil {
		t.Fatal(err)
	}
	if s := w.shows().Score; s.Said != 17 || s.Differ != 16 || s.Verdict != "" || s.Won != 0 || len(s.Found) != 0 || s.Late.Of != 0 {
		t.Errorf("before there are enough it tells %+v", s)
	}
	for range 4 {
		add(kinds[0].look, kinds[0].said)
	}
	if err := h.keep(w.Store); err != nil {
		t.Fatal(err)
	}
	s := w.shows().Score
	if s.Differ != 20 || s.Won != 16 || s.Verdict != Better || s.Early != (Tally{8, 10}) || s.Late != (Tally{8, 10}) || s.Found[ByNext] != (Tally{4, 8}) {
		t.Errorf("with enough it says %+v", s)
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
		if _, memory, ok := cutKnown(a.User); ok {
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
	// One the model has no fitting answer for costs that pair alone.
	w.pairs["Base moves then Base stops"], w.asked = `{"is":"A","raised":0,"answer":0,"open":0,"question":""}`, nil
	stopped := errors.New("enough")
	ctx, end := context.WithCancelCause(t.Context())
	if err := w.Grow(ctx, func() { end(stopped) }); !errors.Is(err, context.Canceled) || w.shows().Left != 3 {
		t.Errorf("with a pair that has no answer it gives %v and leaves %d", err, w.shows().Left)
	}
	w.asked, w.fail = nil, "as its team wrote"
	if err := w.Grow(t.Context(), func() {}); err == nil || len(w.asked) != failsMost {
		t.Errorf("with a model that is gone it gives %v after %d asks", err, len(w.asked))
	}
}

// The sentences of other people and the links to them leave the file after 60
// days, also those of a story in no pair and with no growth, and the questions
// stay.
func TestSentencesAreForgottenAndQuestionsStay(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.open["Aave votes"] = `{"open":[{"question":"Does it pass?","raised":1}]}`
	w.open["Zora waits"] = `{"open":[{"question":"For whom?","raised":1}]}`
	w.pairs["Aave votes then Aave closes"] = goesOn(1, "")
	w.day("Aave votes on it", "Zora waits for one")
	w.day("Aave closes it now")
	w.grow()
	w.days += 58
	if err := Forget(w.Store); err != nil {
		t.Fatal(err)
	}
	if body, _ := w.Store.Memory(); !strings.Contains(string(body), "closes it now, as its team") || !strings.Contains(string(body), "https://x.com") {
		t.Errorf("before its time the file holds %s", body)
	}
	w.days += 5
	if err := Forget(w.Store); err != nil {
		t.Fatal(err)
	}
	body, err := w.Store.Memory()
	if err != nil {
		t.Fatal(err)
	}
	if p := w.shows(); strings.Contains(string(body), "as its team") || strings.Contains(string(body), "https") || len(p.Ask) != 1 || p.Ask[0].Question != "Does it pass?" || len(p.Open) != 2 {
		t.Errorf("after 63 days the file holds %s", body)
	}
}

// A damaged file begins anew.
func TestADamagedMemoryBeginsAnew(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.day("Aave votes on it")
	for _, body := range []string{"", "{", `{"looks":7}`} {
		if err := w.Store.KeepMemory([]byte(body)); err != nil {
			t.Fatal(err)
		}
		if w.shows().Left != 1 {
			t.Errorf("%q leaves %d to read", body, w.shows().Left)
		}
		if w.grow(); w.shows().Left != 0 {
			t.Errorf("%q cannot be grown from", body)
		}
	}
}

func TestTheLineThatDecides(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		differ, won int
		want        string
	}{{19, 19, ""}, {20, 15, Better}, {20, 14, Same}, {20, 6, Same}, {20, 5, Worse}, {40, 29, Same}, {40, 30, Better}} {
		pairs := make([]deciding, c.differ)
		for i := range c.won {
			pairs[i].won = true
		}
		var s Score
		if s.decide(pairs); s.Verdict != c.want {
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
