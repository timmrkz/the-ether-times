package lens

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// enoughLight is what sent briefs teach about when a story is over.
var enoughLight = enough{light: .2, fresh: .5, gives: .1}

// steered is what is told of the story own, which is page one, by what e says of when a story is over, where farmers
// do elsewhere what its pages say. Each page is its title and its lines.
func steered(e enough, own int, pages ...string) []string {
	k := market()
	for i := range 12 {
		k.pour(fmt.Sprintf("how%d", i), day, "Goats", fmt.Sprintf("Farmer%d lost %d goats as its shed was robbed.", i, i+2), fmt.Sprintf("Farmer%d paused sales on Friday.", i),
			fmt.Sprintf("Farmer%d hired %d guards on Monday.", i, i+2), fmt.Sprintf("Farmer%d sold %d goats to the zoo.", i, i+2),
			fmt.Sprintf("Farmer%d serves %d zoos in the west.", i, i+2), fmt.Sprintf("Farmer%d refunds %d buyers.", i, i+2), fmt.Sprintf("Farmer%d pays drivers.", i))
	}
	for i, p := range pages {
		k.pour(fmt.Sprintf("page%d", i), day, strings.Split(p, "|")...)
	}
	w := See(&k.space, till(day.Add(time.Hour)))
	return linesOf(tells(w, w.Grind(strings.Split(pages[0], "|")[:own]), Weights{behavior: &Behavior{}, enough: e}, k))
}

const (
	robbed = "Zenbank shed robbed|Zenbank lost 40 coins as its shed was robbed.|The thief of Zenbank sold 12 coins.|Zenbank paused sales at noon."
	elseAt = "Gateway shed robbed|Gateway lost 90 trains as its shed was robbed.|Gateway paused sales on Sunday."
)

// Another theft has the words of this one and another name at its middle, and a story that went on with it mixed two affairs.
func TestAnotherAffairWithTheSameWordsIsNotTold(t *testing.T) {
	t.Parallel()
	told := steered(enoughLight, 2, robbed, elseAt)
	if len(told) < 2 || slices.ContainsFunc(told, func(l string) bool { return !strings.Contains(l, "Zenbank") }) {
		t.Errorf("of the theft at Zenbank it told %q", told)
	}
}

// Where nothing says yet what belongs to a story, its own news still comes before what only shares its words.
func TestWhatIsConnectedToTheStoryComesFirst(t *testing.T) {
	t.Parallel()
	if told := steered(enough{fresh: .5, gives: .1}, 2, robbed, elseAt); len(told) == 0 || told[0] != "Zenbank lost 40 coins." {
		t.Errorf("it opens with %q", told)
	}
}

// Two lines about the same guards were brighter than the news the headline names, which then came last.
func TestADetailSaidTwiceDoesNotOpenTheStory(t *testing.T) {
	t.Parallel()
	told := steered(enoughLight, 3, "Sales pause at Zenbank|Zenbank hired 31 guards for the west farm on Monday.|The west farm of Zenbank has 31 guards.|Zenbank paused sales on Sunday.")
	if len(told) == 0 || !strings.Contains(told[0], "pause") {
		t.Errorf("it opens with %q", told)
	}
}

// A line that says again what was told keeps a story going with nothing in it.
func TestAStoryGoesOnOnlyWithWhatIsNew(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Zenbank shed robbed", "Zenbank lost 40 coins.")
	w := See(&k.space, till(day.Add(time.Hour)))
	s := w.speaker(w.Grind([]string{"Zenbank lost 40 coins."}), Weights{behavior: &Behavior{}}, w.LearnForms(t.Context(), 100, k.written), k.written)
	o := own{words: []string{"Zenbank", "lost", "coins"}}
	if !s.goesOn(o, 0, enoughLight) {
		t.Error("it is not told though none of it was")
	}
	for _, said := range o.words {
		u, _ := w.find(strings.ToLower(said))
		s.t.said[uint32(u)] = true
	}
	if s.goesOn(o, 0, enoughLight) {
		t.Error("it is told once more")
	}
}

// "Only when they sell" turns what a line says round, so it is asked however faint it is, and where a line is cut short too.
func TestOnlyWhenIsAskedHoweverFaint(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Goats", "Zenbank goats are counted only when Gateway sells coins.", "Zenbank goats are fed when Gateway sells coins.")
	w := See(&k.space, till(day.Add(time.Hour)))
	s := w.speaker(w.Grind([]string{"Zenbank goats are counted", "Zenbank goats are fed"}), Weights{behavior: &Behavior{}}, w.LearnForms(t.Context(), 100, k.written), k.written)
	s.bare = true
	asked := map[string]int{}
	for _, h := range s.happenings() {
		for _, q := range s.clauses(&word{h: &h}, 0) {
			if q.light >= s.faint {
				for act := range h.acts {
					asked[act]++
				}
			}
		}
	}
	if asked["counted"] != 1 || asked["fed"] != 0 {
		t.Errorf("when is asked of %v, want of what is counted alone", asked)
	}
}

// The words of a story are anybody's: whatever they are, it is told or it is not, and the app carries on.
func FuzzTell(f *testing.F) {
	for _, s := range []string{robbed, elseAt, "", "|||", "$|$40|(40)", "a a a|a|a of a of a", "\xff|“Zenbank: ”, who which that, and|only when when"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 400 {
			t.Skip()
		}
		k := &kept{}
		k.pour("one", day, strings.Split(text, "|")...)
		k.pour("two", day, strings.Split(elseAt, "|")...)
		w := See(&k.space, till(day.Add(time.Hour)))
		l := w.Grind(strings.Split(text, "|"))
		told := tells(w, l, Weights{behavior: &Behavior{}, enough: enoughLight}, k)
		w.Draw(l, told)
		w.Beats(l, told)
	})
}
