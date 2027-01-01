package lens

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/bubbles"
	"ethertimes/internal/grammar"
)

var day = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

// kept is a space and the lines poured into it, as they were written.
type kept struct {
	space bubbles.Space
	lines map[string][]string
}

func (k *kept) pour(of string, at time.Time, lines ...string) {
	if k.lines == nil {
		k.lines = map[string][]string{}
	}
	k.lines[of] = lines
	t := bubbles.Text{Of: of, Day: at}
	for _, l := range lines {
		t.Lines = append(t.Lines, grammar.Words(l))
	}
	k.space.Pour(t)
}

// till is what had come out by at.
func till(at time.Time) func(bubbles.Telling) bool {
	return func(t bubbles.Telling) bool { return !t.Day.After(at) }
}

func (k *kept) written(t bubbles.Telling) string { return k.lines[t.Of][t.Line] }

// pages are news that have no rare word in common, told the same way: what happened, what it cost
// and when it began.
func pages() *kept {
	k := &kept{}
	for i := range 40 {
		a, b, c := fmt.Sprintf("Alpha%d", i), fmt.Sprintf("beta%d", i), fmt.Sprintf("gamma%d", i)
		k.pour("page"+a, day,
			fmt.Sprintf("%s opens its %s vault", a, b),
			fmt.Sprintf("%s opened the %s vault to everyone on Monday.", a, b),
			fmt.Sprintf("The %s vault costs the %s team a third of its money.", b, c),
			fmt.Sprintf("It began as a test of the %s team in the spring of last year.", c))
	}
	return k
}

// sent is how the user told page i: what happened and what it cost, never when it began.
func sent(w *Web, i int) Example {
	e, ok := w.Sent(Story{
		Own:  []string{fmt.Sprintf("Alpha%d opens its beta%d vault", i, i), fmt.Sprintf("The gamma%d team runs it.", i)},
		Sent: []string{fmt.Sprintf("Alpha%d opened the beta%d vault to everyone.", i, i), fmt.Sprintf("The beta%d vault costs the gamma%d team a third of its money.", i, i)},
	})
	if !ok {
		panic("the story sent was found in no line")
	}
	return e
}

func learned(t *testing.T) (*kept, *Web, Weights) {
	t.Helper()
	k := pages()
	w := See(&k.space, till(day.Add(time.Hour)))
	var from []Example
	for i := range 30 {
		from = append(from, sent(w, i))
	}
	by := w.Learn(from)
	w.LearnCuts(&by, from, k.written)
	return k, w, by
}

// The light keeps to its story, tells it in the order the user does and ends where they do, on a story
// it never saw.
func TestTheLightTellsAStoryTheWayTheUserDoes(t *testing.T) {
	t.Parallel()
	k, w, by := learned(t)
	l := w.Grind([]string{"Alpha35 opens its beta35 vault", "The gamma35 team runs it."})
	steps := w.Shine(l, by)
	var told []string
	for _, s := range steps {
		told = append(told, k.written(s.Telling))
	}
	want := []string{"Alpha35 opened the beta35 vault to everyone on Monday.", "The beta35 vault costs the gamma35 team a third of its money."}
	if !slices.Equal(told, want) {
		t.Fatalf("the light told\n%s", strings.Join(told, "\n"))
	}
	if steps[0].Left <= steps[1].Left {
		t.Errorf("telling took no light: %.2f, then %.2f", steps[0].Left, steps[1].Left)
	}
	head, ok := w.Headline(steps)
	if !ok || k.written(head) != "Alpha35 opens its beta35 vault" {
		t.Errorf("its headline is %v %v", head, ok)
	}
	if blurb := w.Blurb(l, steps, by, k.written); len(blurb) != 2 || !strings.HasPrefix(blurb[0], "Alpha35 opened the beta35 vault") {
		t.Errorf("the first blurb is %q", blurb)
	}
}

// What came in after a story's day is not there for it.
func TestTheWebIsAsItStoodThatDay(t *testing.T) {
	t.Parallel()
	k := pages()
	k.pour("later", day.Add(48*time.Hour), "Alpha1 closed the beta1 vault again on Wednesday.")
	w := See(&k.space, till(day.Add(time.Hour)))
	if got := w.Pages(); got != 40 {
		t.Errorf("the web of that day holds %d pages", got)
	}
	// Words only the later page has are none of this web, however a story came by them.
	w.Sent(Story{Own: []string{"Alpha1 closed the vault again on Wednesday."}, Sent: []string{"Alpha1 closed the vault again on Wednesday."}})
	w.Shine(w.Grind([]string{"Alpha1 closed again on Wednesday"}), Weights{Weights: start().Weights, behavior: &Behavior{}})
}

// Nobody told it anything and the memory knows nothing: no light, and nothing that fails.
func TestALensOnNothingTellsNothing(t *testing.T) {
	t.Parallel()
	_, w, by := learned(t)
	for name, of := range map[string]*Web{"words nobody said": w, "an empty memory": See(&bubbles.Space{}, till(day))} {
		l := of.Grind([]string{"Zebras walk."})
		if steps := of.Shine(l, by); len(steps) != 0 {
			t.Errorf("%s told %v", name, steps)
		}
		of.Draw(l, nil)
	}
}

// Both pictures have a brightness for each word at each step and the lens before, all words lie in the
// frame, and the same telling is always drawn the same.
func TestBothSpacesAreDrawnAsTheLightWentThroughThem(t *testing.T) {
	t.Parallel()
	k, w, by := learned(t)
	l := w.Grind([]string{"Alpha35 opens its beta35 vault", "The gamma35 team runs it."})
	steps := w.Shine(l, by)
	told, actions := w.Speak(l, steps, by, nil, k.written)
	information, behavior := w.Draw(l, told), actions.Draw(told)
	if again := w.Draw(l, told); !slices.Equal(information.Words, again.Words) || !slices.Equal(information.Ties, again.Ties) {
		t.Error("the same telling was drawn in another way")
	}
	for name, p := range map[string]Picture{"information": information, "behavior": behavior} {
		if len(p.Glow) != len(told)+1 {
			t.Fatalf("%s has %d moments of %d", name, len(p.Glow), len(told)+1)
		}
		for k, g := range p.Glow {
			most := 0
			if len(g) != len(p.Words) {
				t.Fatalf("%s lights %d of %d words", name, len(g), len(p.Words))
			}
			for _, x := range g {
				most = max(most, x)
			}
			if k > 0 && most != 100 {
				t.Errorf("no word of %s is bright at step %d", name, k)
			}
		}
		for _, s := range p.Words {
			if s.X < -1 || s.X > 1 || s.Y < -1 || s.Y > 1 {
				t.Errorf("%s has %q out of the frame at %.2f, %.2f", name, s.Word, s.X, s.Y)
			}
		}
		for _, b := range p.Bubbles {
			if len(b) < 3 || slices.Max(b) >= len(p.Words) {
				t.Errorf("%s has the bubble %v of %d words", name, b, len(p.Words))
			}
		}
		for _, tie := range p.Ties {
			if tie.A >= len(p.Words) || tie.B >= len(p.Words) || tie.Strong < 0 || tie.Strong > 1 {
				t.Errorf("%s has the tie %+v", name, tie)
			}
		}
	}
}

// A line is told over the connections of several pages, and a number of another thing never comes in.
func TestALineIsToldFromTheWordsOfSeveralPages(t *testing.T) {
	t.Parallel()
	k := pages()
	k.pour("first", day, "Vaultco pays the Gateway team 40 million dollars.", "Nothing else was said.")
	k.pour("second", day, "Vaultco pays the Gateway team 40 million dollars in March.", "Nothing else was said.")
	k.pour("third", day, "Yesterday Vaultco pays the Gateway team 40 million dollars in March.", "Nothing else was said.")
	k.pour("fourth", day, "Today Vaultco pays the Gateway team 40 million dollars in March.", "Nothing else was said.")
	k.pour("fifth", day, "On Monday Vaultco pays the Gateway team 40 million dollars in March.", "Nothing else was said.")
	k.pour("other", day, "Zenbank pays 90 million dollars.", "Nothing else was said.")
	w := See(&k.space, till(day.Add(time.Hour)))
	l := w.Grind([]string{"Vaultco pays Gateway"})
	said, _ := w.Speak(l, make([]Step, 1), Weights{behavior: &Behavior{}}, nil, k.written)
	if len(said) != 1 {
		t.Fatalf("it told %+v", said)
	}
	if got := said[0].Line; !strings.HasPrefix(got, "Vaultco pays the Gateway team 40 million dollars") || strings.Contains(got, "90") {
		t.Errorf("it told %q", got)
	}
	if len(said[0].From) < 3 {
		t.Errorf("its connections came from %v", said[0].From)
	}
}

// What a site has on all its pages is no news, however well it fits the lens.
func TestWhatASiteSaysEverywhereIsNotTold(t *testing.T) {
	t.Parallel()
	k := pages()
	for i := range 3 {
		k.pour(fmt.Sprintf("https://news.example/%d", i), day, "A title", fmt.Sprintf("Vaultco opened room%d to everyone.", i), "Vaultco pays Newsdesk for every link.")
	}
	w := See(&k.space, till(day.Add(time.Hour)))
	for _, l := range w.Near(w.Grind([]string{"Vaultco pays Newsdesk"})) {
		if said := k.written(l); strings.Contains(said, "every link") {
			t.Errorf("it lights %q", said)
		}
	}
}

// market is pages of two affairs of one shop: robbers came to it, and it gives coins away.
func market() *kept {
	k := pages()
	// A word few pages hold is one that says something, so there are many of other news.
	for i := range 400 {
		k.pour(fmt.Sprintf("other%d", i), day, "Other news", fmt.Sprintf("Delta%d meets epsilon%d.", i, i))
	}
	for i := range 6 {
		k.pour(fmt.Sprintf("theft%d", i), day, "A shop",
			fmt.Sprintf("robbers broke Bigmart locks%d", i), "police seek Bigmart robbers", fmt.Sprintf("locks at Bigmart let robbers and police in%d", i))
		k.pour(fmt.Sprintf("gift%d", i), day, "A shop",
			fmt.Sprintf("claim Bigmart points today%d", i), "Bigmart points open an airdrop", fmt.Sprintf("claim the airdrop with Bigmart points%d", i))
	}
	return k
}

// Light on a name knows which side of it the story is about, and that a line is about another.
func TestLightKnowsTheSideOfANameItsStoryIsOn(t *testing.T) {
	t.Parallel()
	k := market()
	w := See(&k.space, till(day.Add(time.Hour)))
	s := w.begin(w.Grind([]string{"police seek Bigmart robbers"}), &Behavior{})
	for l := range w.lines {
		switch said := k.written(w.lines[l].Telling); said {
		case "police seek Bigmart robbers":
			if x := s.strays(uint32(l)); x != 0 {
				t.Errorf("%.2f of the light on its own line %q is of another side", x, said)
			}
		case "Bigmart points open an airdrop":
			if x := s.strays(uint32(l)); x < .99 {
				t.Errorf("%.2f of the light on %q is of another side, all of it is", x, said)
			}
		}
	}
}

// The words of one affair are drawn in one bubble, those of the other in another.
func TestTheBubblesOfAStoryAreDrawn(t *testing.T) {
	t.Parallel()
	k := market()
	w := See(&k.space, till(day.Add(time.Hour)))
	p := w.Draw(w.Grind([]string{"police seek Bigmart robbers", "claim the airdrop with points"}), nil)
	at := func(word string) int {
		return slices.IndexFunc(p.Words, func(s Spot) bool { return s.Word == word })
	}
	within := func(words ...string) bool {
		return slices.ContainsFunc(p.Bubbles, func(b []int) bool {
			return !slices.ContainsFunc(words, func(word string) bool { return !slices.Contains(b, at(word)) })
		})
	}
	if !within("police", "robbers") || !within("airdrop", "points") || within("police", "airdrop") {
		t.Errorf("the words %+v lie in the bubbles %v", p.Words, p.Bubbles)
	}
}

// Two did the same and not as much of it, so each keeps its own number, whoever is told of first.
func TestANumberStaysWithTheOneItIsOf(t *testing.T) {
	t.Parallel()
	k, _, by := learned(t)
	for i := range 4 {
		k.pour(fmt.Sprintf("funds%d", i), day, "Larkfund and Millfund raise money",
			"Larkfund attracted $1.5 million, and Millfund brought in $8.7 million.")
		k.pour(fmt.Sprintf("more%d", i), day, "Larkfund and Millfund raise money",
			"Larkfund brought in $1.5 million, and Millfund lost clients.")
	}
	w := See(&k.space, till(day.Add(time.Hour)))
	l := w.Grind([]string{"Larkfund and Millfund raise money", "Larkfund attracted money, and Millfund brought in more."})
	said, _ := w.Speak(l, make([]Step, 1), by, nil, k.written)
	if len(said) != 1 {
		t.Fatalf("it told %d lines", len(said))
	}
	line := said[0].Line
	for name, amount := range map[string]string{"Larkfund": "1.5", "Millfund": "8.7"} {
		if at := strings.Index(line, name); at >= 0 {
			if next := strings.IndexAny(line[at:], "0123456789"); next < 0 || !strings.HasPrefix(line[at+next:], amount) {
				t.Errorf("%s raised %s, and it told %q", name, amount, line)
			}
		}
	}
}

func TestPartsThatBringTheSameSmallWordsSayThemOnce(t *testing.T) {
	t.Parallel()
	s := &speaker{order: order{}}
	up := limb{id: "case up", text: "up to", as: "case"}
	l := limb{text: "years", kids: []limb{up, {id: "nummod five", text: "five", as: "nummod", kids: []limb{up}, votes: map[[2]string]float64{{"case up", ""}: 1}}},
		votes: map[[2]string]float64{{"case up", ""}: 1, {"nummod five", ""}: 1, {"case up", "nummod five"}: 1}}
	if got := s.say(l); got != "Up to five years." {
		t.Errorf("it says %q", got)
	}
}

// A limb can stand for a word no line has in writing. An article before one ended the telling, on a story of 31
// December 2026.
func TestALimbWithNoWordIsPassedOver(t *testing.T) {
	t.Parallel()
	s := &speaker{order: order{}}
	kid := func(id, text string) limb { return limb{id: id, text: text, as: id} }
	l := limb{text: "years", kids: []limb{kid("det", "an"), kid("amod", "")},
		votes: map[[2]string]float64{{"det", ""}: 1, {"amod", ""}: 1, {"det", "amod"}: 1}}
	if got := s.say(l); got != "A years." {
		t.Errorf("it says %q", got)
	}
}

// toldOnce is the one line told of the lens own in k.
func toldOnce(t *testing.T, k *kept, own ...string) (*Web, Said, Actions) {
	t.Helper()
	w := See(&k.space, till(day.Add(time.Hour)))
	said, actions := w.Speak(w.Grind(own), make([]Step, 1), Weights{behavior: &Behavior{}}, nil, k.written)
	if len(said) != 1 {
		t.Fatalf("it told %+v", said)
	}
	return w, said[0], actions
}

// What several pages each add to the same act is told in one line. The user saw lines of the memory that were one
// article's, word for word, since a page that left a word out lost its say.
func TestALineJoinsWhatSeveralPagesSay(t *testing.T) {
	t.Parallel()
	k := market()
	for i, said := range []string{
		"Vaultco pays Gateway on Friday.", "Vaultco pays Gateway on Friday after a vote of owners.", "The board met and Vaultco pays Gateway on Friday.",
		"Vaultco pays Gateway for servers.", "Yesterday Vaultco pays Gateway for servers.", "Vaultco pays Gateway for servers and cables.",
	} {
		k.pour(fmt.Sprintf("page%d", i), day, "Money", said)
	}
	_, said, _ := toldOnce(t, k, "Vaultco pays Gateway for servers on Friday")
	if !strings.Contains(said.Line, "on Friday") || !strings.Contains(said.Line, "for servers") {
		t.Errorf("it told %q", said.Line)
	}
	if len(said.Parts) < 2 {
		t.Errorf("no text has %q, and its parts are %+v", said.Line, said.Parts)
	}
}

// One report on twenty sites is one voice, and two sites with words of their own are two.
func TestTheSameWordsAreOneVoice(t *testing.T) {
	t.Parallel()
	k := market()
	for i := range 20 {
		k.pour(fmt.Sprintf("copy%d", i), day, "Money", "Vaultco pays Gateway in Lisbon.")
	}
	k.pour("own", day, "Money", "Gateway engineers moved servers from Porto once Vaultco paid.")
	w := See(&k.space, till(day.Add(time.Hour)))
	copies, own := 0.0, 0.0
	for _, l := range w.speaker(w.Grind([]string{"Vaultco pays Gateway in Lisbon"}), Weights{behavior: &Behavior{}}, k.written).lines {
		if l.Of == "own" {
			own = l.voice
		} else if strings.HasPrefix(l.Of, "copy") {
			copies += l.voice
		}
	}
	if copies > 1.001 || copies < .8 || own < .8 {
		t.Errorf("twenty copies are %.2f voices, and the one in words of its own %.2f", copies, own)
	}
}

// A line that lost its "no" says the opposite.
func TestANoIsNeverLostOnTheWay(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Banks", "Zenbank no longer needs Gateway licences.")
	k.pour("two", day, "Banks", "Zenbank does not need Gateway licences.")
	_, said, _ := toldOnce(t, k, "Zenbank Gateway licences")
	if !strings.Contains(said.Line, "no longer") && !strings.Contains(said.Line, "not") {
		t.Errorf("it told %q", said.Line)
	}
}

func TestPartsSayWhichTextHasWhichWords(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Money", "Vaultco pays the Gateway team.")
	k.pour("two", day, "Money", "It sends 40 million in March.")
	w := See(&k.space, till(day.Add(time.Hour)))
	for _, c := range []struct {
		line string
		want []string
	}{
		{"Vaultco pays the Gateway team.", []string{"one: Vaultco pays the Gateway team"}},
		{"Vaultco pays the Gateway team 40 million in March.", []string{"one: Vaultco pays the Gateway team", "two: 40 million in March"}},
		// A word no text has is in no part.
		{"Zyx, the Gateway team.", []string{"one: the Gateway team"}},
		{"Zyx.", nil},
		{"", nil},
	} {
		var got []string
		for _, p := range w.Parts(c.line) {
			got = append(got, p.From.Of+": "+p.Text)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q is %q, not %q", c.line, got, c.want)
		}
	}
}

// Light comes to a word from one it came to before, never brighter than it was there, and both pictures hold
// every way it went.
func TestLightFadesAlongItsWays(t *testing.T) {
	t.Parallel()
	k := market()
	for i, said := range []string{"Vaultco pays the Gateway team 40 million dollars in March.", "Vaultco pays the Gateway team for servers in Lisbon.", "Vaultco pays the Gateway team 40 million dollars after a vote in Lisbon."} {
		k.pour(fmt.Sprintf("more%d", i), day, "Money", said)
	}
	w, said, actions := toldOnce(t, k, "Vaultco pays Gateway in Lisbon")
	for i, way := range said.Ways {
		if i == 0 {
			if way.On != -1 || way.Light != 1 || !way.Held {
				t.Errorf("the light fell on %+v", way)
			}
			continue
		}
		if way.On < 0 || way.On >= i {
			t.Fatalf("the light came to %q from nowhere, %+v", way.Word, way)
		}
		if on := said.Ways[way.On]; !on.Held || way.Light > on.Light {
			t.Errorf("light %+v came from %+v", way, on)
		}
	}
	p := w.Draw(w.Grind([]string{"Vaultco pays Gateway in Lisbon"}), []Said{said})
	if len(p.Ways) != 2 || len(p.Ways[0]) != 0 || len(p.Ways[1]) != len(said.Ways)-1 {
		t.Errorf("of %d ways it drew %v", len(said.Ways)-1, p.Ways)
	}
	b := actions.Draw([]Said{said})
	if at := slices.IndexFunc(b.Words, func(s Spot) bool { return s.Word == said.Ways[0].Word }); at < 0 || b.Glow[1][at] != 100 {
		t.Errorf("the act %q is not lit in %+v", said.Ways[0].Word, b)
	}
}
