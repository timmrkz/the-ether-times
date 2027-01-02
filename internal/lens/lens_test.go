package lens

import (
	"context"
	"fmt"
	"maps"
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
	by := w.Learn(t.Context(), from)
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
	head, ok := w.Headline(l)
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
		if told := tells(of, l, by); len(told) != 0 {
			t.Errorf("%s told %v", name, told)
		}
		of.Draw(l, nil)
	}
}

// tells is the lines told of l in w, by how the lines of w are built.
func tells(w *Web, l Lens, by Weights, k ...*kept) []Said {
	written := func(bubbles.Telling) string { return "" }
	if len(k) > 0 {
		written = k[0].written
	}
	return w.Tell(l, 30, by, w.LearnForms(context.Background(), 1000, written), written)
}

// The picture has a brightness for each word at each beat and the lens before, all words lie in the frame, and the
// same telling is always drawn the same.
func TestTheInformationIsDrawnAsTheLightWentThroughIt(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Money", "Vaultco pays the Gateway team 40 million dollars in March.", "The Gateway team runs servers in Lisbon.")
	w := See(&k.space, till(day.Add(time.Hour)))
	l := w.Grind([]string{"Vaultco pays the Gateway team in Lisbon."})
	told := tells(w, l, Weights{behavior: &Behavior{}}, k)
	p, beats := w.Draw(l, told), w.Beats(l, told)
	if again := w.Draw(l, told); !slices.Equal(p.Words, again.Words) || !slices.Equal(p.Ties, again.Ties) {
		t.Error("the same telling was drawn in another way")
	}
	if len(beats) < 3 || len(p.Glow) != len(beats)+1 || len(p.Ways) != len(beats)+1 {
		t.Fatalf("there are %d moments and %d ways of %d beats", len(p.Glow), len(p.Ways), len(beats))
	}
	for k, g := range p.Glow {
		if len(g) != len(p.Words) {
			t.Fatalf("it lights %d of %d words", len(g), len(p.Words))
		}
		if k == 0 {
			continue
		}
		b := beats[k-1]
		if at := slices.IndexFunc(p.Words, func(s Spot) bool { return s.Word == b.Answer }); at < 0 || g[at] < b.Light {
			t.Errorf("the answer of %+v is not lit", b)
		}
		if b.Move < -1 || b.Move >= len(Kinds) || b.Slot != "" && (b.Move < 0 || len(b.Open) == 0 || b.Open[0].Slot != b.Slot) {
			t.Errorf("the beat is %+v", b)
		}
	}
	for _, s := range p.Words {
		if s.X < -1 || s.X > 1 || s.Y < -1 || s.Y > 1 {
			t.Errorf("%q is out of the frame at %.2f, %.2f", s.Word, s.X, s.Y)
		}
	}
	for _, b := range p.Bubbles {
		if len(b) < 3 || slices.Max(b) >= len(p.Words) {
			t.Errorf("there is the bubble %v of %d words", b, len(p.Words))
		}
	}
	for _, tie := range p.Ties {
		if tie.A >= len(p.Words) || tie.B >= len(p.Words) || tie.Strong < 0 || tie.Strong > 1 {
			t.Errorf("there is the tie %+v", tie)
		}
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
	said := tells(w, l, by, k)
	if len(said) == 0 {
		t.Fatal("it told nothing")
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

// first is the first line told of the lens own in k.
func first(t *testing.T, k *kept, own ...string) Said {
	t.Helper()
	w := See(&k.space, till(day.Add(time.Hour)))
	said := tells(w, w.Grind(own), Weights{behavior: &Behavior{}}, k)
	if len(said) == 0 {
		t.Fatal("it told nothing")
	}
	return said[0]
}

// Who did it, to what and since when are told by pages that each say only a part, in one line none of them has. The
// user saw lines of the memory that were one article's, word for word.
func TestALineJoinsWhatSeveralPagesSay(t *testing.T) {
	t.Parallel()
	k := market()
	for i, said := range []string{
		"Vaultco hired the Gateway team.", "Vaultco hired the large Gateway team.", "Vaultco hired the Gateway team of Lisbon.", "The board met and Vaultco hired the Gateway team of Lisbon.",
	} {
		k.pour(fmt.Sprintf("page%d", i), day, "Money", said)
	}
	said := first(t, k, "Vaultco hired the Gateway team of Lisbon")
	if !strings.HasPrefix(said.Line, "Vaultco hired the") || !strings.Contains(said.Line, "Gateway team of Lisbon") {
		t.Errorf("it told %q", said.Line)
	}
	if len(said.From) < 3 {
		t.Errorf("it is told by %v", said.From)
	}
}

// What one page says of somebody another page named is told with it, and never what somebody else did.
func TestALineGoesOnWithWhatAnotherPageKnows(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ one, two, want string }{
		"who did it did more":     {"Vaultco hired the Gateway team.", "Vaultco opened offices in Lisbon.", "Vaultco hired the Gateway team and opened offices in Lisbon."},
		"what it ends with":       {"Zenbank sued the Gateway.", "The Gateway lost 40 servers in Lisbon.", "Zenbank sued the Gateway, which lost 40 servers in Lisbon."},
		"somebody else":           {"Vaultco hired the Gateway team.", "Zenbank opened offices in Lisbon.", ""},
		"one of two is not both":  {"Vaultco and Zenbank hired the Gateway team.", "Zenbank opened offices in Lisbon.", ""},
		"what nothing speaks for": {"Vaultco hired the Gateway team.", "Nothing suggests that Vaultco opened offices in Lisbon.", ""},
	} {
		k := market()
		k.pour("one", day, "Money", c.one)
		k.pour("two", day, "Offices", c.two)
		w := See(&k.space, till(day.Add(time.Hour)))
		var got []string
		for _, s := range tells(w, w.Grind([]string{c.one, c.two}), Weights{behavior: &Behavior{}}, k) {
			if pages := map[string]bool{}; len(s.From) > 1 {
				for _, f := range s.From {
					pages[f.Of] = true
				}
				if pages["one"] && pages["two"] {
					got = append(got, s.Line)
				}
			}
			if strings.Contains(c.two, "Nothing") && strings.Contains(s.Line, "Vaultco opened") {
				t.Errorf("%s: it told %q", name, s.Line)
			}
		}
		if want := c.want; want == "" && len(got) > 0 || want != "" && !slices.Contains(got, want) {
			t.Errorf("%s: it joined %q", name, got)
		}
	}
}

// A page is read as one run of words, so its headings stand before sentences they are no part of.
func TestAHeadingIsNoPartOfTheSentenceUnderIt(t *testing.T) {
	t.Parallel()
	var texts []string
	for _, next := range []string{"The court ruled.", "Vaultco paid again.", "Zenbank moved the money.", "Gateway sank by 4%."} {
		texts = append(texts, "Why it matters "+next, "He met Vaultco and "+next)
	}
	known := heads(texts)
	for text, want := range map[string]string{
		"Why it matters Vaultco hired the whole Gateway team.":        "Vaultco hired the whole Gateway team.",
		"Goats Need New Stables The farm wants a fence of 40.":        "The farm wants a fence of 40.",
		"VAULTCO LOSES ALL ITS MONEY Zenbank moved 40 coins.":         "Zenbank moved 40 coins.",
		"Vaultco deficit: A separate shortfall of 40 coins remains.":  "A separate shortfall of 40 coins remains.",
		"Vaultco said: The court was wrong about it.":                 "Vaultco said: The court was wrong about it.",
		"On Monday the US Senate confirmed four of the nominees.":     "On Monday the US Senate confirmed four of the nominees.",
		"Vaultco told The Block that it hired the whole Gateway team": "Vaultco told The Block that it hired the whole Gateway team",
	} {
		if got := headless(text, known); got != want {
			t.Errorf("%q was read as %q", text, got)
		}
	}
}

// A headline writes every word large, and the grammar took one for a long name, so the main news was never told.
func TestAHeadlineIsReadAsASentence(t *testing.T) {
	t.Parallel()
	c := learnCases([]string{"On Monday Vaultco moved the money to a new bridge.", "They say Zenbank loses money on the bridge.", "He said the Gateway team loses money again.", "A gateway to the market opened, and the gateway closed.", "Vaultco Loses Money on the Gateway Team Bridge"})
	for text, want := range map[string]string{
		"Vaultco Loses Money on the Gateway Team Bridge": "Vaultco loses money on the Gateway team bridge",
		"Zenbank's New Bridge Loses ETH Money":           "Zenbank's new bridge loses ETH money",
		"Zenbank moved the money to Vaultco":             "Zenbank moved the money to Vaultco",
	} {
		if got := c.plain(text); got != want {
			t.Errorf("%q was read as %q", text, got)
		}
	}
}

// "The crew" says nothing to who hasn't read the page it stands on.
func TestTheCrewIsCalledWhatItsPageCallsItFirst(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Money", "In Lisbon the Gateway crew met on Monday.", "The crew removed 40 servers from Lisbon.")
	w := See(&k.space, till(day.Add(time.Hour)))
	told := tells(w, w.Grind([]string{"The crew removed 40 servers from Lisbon."}), Weights{behavior: &Behavior{}}, k)
	if !slices.ContainsFunc(told, func(s Said) bool { return strings.HasPrefix(s.Line, "The Gateway crew removed 40 servers") }) {
		t.Errorf("it told %q and more", told[0].Line)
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
	for _, l := range w.speaker(w.Grind([]string{"Vaultco pays Gateway in Lisbon"}), Weights{behavior: &Behavior{}}, &Forms{}, k.written).lines {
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
	said := first(t, k, "Zenbank Gateway licences")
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

// Every question is of a word told before it, the brightest that stood open then, and none is brighter than the one
// that opened it, but for what a line can't do without.
func TestEveryQuestionIsOfAWordToldBefore(t *testing.T) {
	t.Parallel()
	k := market()
	for i, said := range []string{"Vaultco hired the Gateway team of Lisbon in March.", "Vaultco hired the Gateway team in March.", "Vaultco hired the large Gateway team of Lisbon.", "The board met and Vaultco hired the Gateway team of Lisbon."} {
		k.pour(fmt.Sprintf("more%d", i), day, "Money", said)
	}
	said := first(t, k, "Vaultco hired the Gateway team of Lisbon")
	if said.Act != "hired" || len(said.Asked) < 3 {
		t.Fatalf("it told %q by %+v", said.Line, said.Asked)
	}
	told := []string{said.Act}
	for _, a := range said.Asked {
		if !slices.Contains(told, a.Of) {
			t.Errorf("%+v is of a word nobody told", a)
		}
		if a.Light < faint || a.Light > 1 || a.Pages == 0 || a.Open[0].Slot != a.Slot || slices.ContainsFunc(a.Open, func(o Open) bool { return o.Light > a.Light }) {
			t.Errorf("it asked %+v", a)
		}
		told = append(told, a.Answer)
	}
}

// Only what such an act is told with by all lines is said, and a word that means nothing without its number never
// stands alone.
func TestAWordThatNeedsANumberHasOne(t *testing.T) {
	t.Parallel()
	k := market()
	for i := range 6 {
		k.pour(fmt.Sprintf("sum%d", i), day, "Money", fmt.Sprintf("Shop%d lost $%d million.", i, 20+i))
	}
	k.pour("story", day, "Money", "Vaultco lost $77 million.", "Vaultco lost $ million.")
	said := first(t, k, "Vaultco lost money")
	if said.Line != "Vaultco lost $77 million." {
		t.Errorf("it told %q", said.Line)
	}
}

// "According to" is one word in two, and "York-licensed" is none.
func TestWordsThatBelongTogetherStayTogether(t *testing.T) {
	for line, want := range map[string]string{
		"According to Vaultco, the fees fell.":            "According to",
		"New York-licensed issuers won a case.":           "New York-licensed",
		"The plan-of-record changed after the last vote.": "plan-of-record",
	} {
		l := hang(grammar.Hang(line))
		l.knit()
		if !slices.Contains(slices.Collect(maps.Values(l.whole)), want) {
			t.Errorf("%q is read with %v together, want %q", line, l.whole, want)
		}
	}
}

// What only the headline of a page says is told too, and no headline of other news on the way.
func TestWhatOnlyAHeadlineSaysIsTold(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Zenbank refunds 40 customers after a bug", "The bug stood in the chat of Zenbank for a week.", "Customers of Zenbank wrote about the bug on Monday.")
	k.pour("two", day, "Gateway opens 12 offices in Porto", "The bug in Porto delayed the trains of Gateway.")
	w := See(&k.space, till(day.Add(time.Hour)))
	told := tells(w, w.Grind([]string{"Zenbank refunds 40 customers after a bug in its chat"}), Weights{behavior: &Behavior{}}, k)
	if !slices.ContainsFunc(told, func(s Said) bool { return strings.HasPrefix(s.Line, "Zenbank refunds 40 customers") }) {
		t.Errorf("it told %+v", told)
	}
	if slices.ContainsFunc(told, func(s Said) bool { return strings.Contains(s.Line, "offices") }) {
		t.Errorf("it told the other news: %+v", told)
	}
}

// The line stops before nothing it has to say: when, where and for how much stand in it, though such an act is mostly
// told without. And what is only said to be so, or hangs on an if, is never told as so.
func TestALineSaysWhenWhereAndForHowMuch(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]string{
		"Vaultco hired the Gateway team in Lisbon for $5 million.": "Vaultco hired the Gateway team in Lisbon for $5 million.",
		"Vaultco reportedly hired the Gateway team.":               "Vaultco reportedly hired the Gateway team.",
		"Vaultco hired the Gateway team according to Zenbank.":     "Vaultco hired the Gateway team according to Zenbank.",
		"If the vote passed, Vaultco hired the Gateway team.":      "",
		"The bill bans Vaultco from offering trains.":              "",
	} {
		k := market()
		for i := range 12 {
			k.pour(fmt.Sprintf("how%d", i), day, "Money", fmt.Sprintf("Shop%d hired the crew%d.", i, i))
		}
		k.pour("one", day, "Money", line)
		w := See(&k.space, till(day.Add(time.Hour)))
		told := tells(w, w.Grind([]string{line}), Weights{behavior: &Behavior{}}, k)
		got := ""
		for _, s := range told {
			if strings.Contains(s.Line, "Vaultco") {
				got = s.Line
			}
		}
		if got != want {
			t.Errorf("of %q it told %q, want %q", line, got, want)
		}
	}
}

// A line that leaves its own in the middle of something says something else, or nothing.
func TestALineLeftInTheMiddleIsBroken(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		line, told string
		broken     bool
	}{
		{"The new servers give a node everything it needs.", "The new servers give a node", true},
		{"The crew would receive 7.5% of future fees.", "The crew would receive 7.5% of future", true},
		{"Vaultco paid the crew in Lisbon on Monday.", "Vaultco paid the crew", false},
		{"Vaultco paid the crew, Zenbank said.", "Vaultco paid the crew", false},
	} {
		l := hang(grammar.Hang(c.line))
		if got := l.broken(l.places(grammar.Words(c.told))); got != c.broken {
			t.Errorf("%q of %q is broken: %v", c.told, c.line, got)
		}
	}
	cut := hang(grammar.Hang("The pool of Vaultco was attac..."))
	if cut.sound() {
		t.Error("a text cut in the middle of a word is a whole sentence")
	}
}
