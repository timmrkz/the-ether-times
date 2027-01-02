package lens

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/bubbles"
)

// The stories stopped early, with much of them untold, since a line was told only while it was nearly as bright as the
// first. What is connected to a story is told too, and no other news that a word of the story stands in.
func TestAStoryGoesOnWithWhatIsFaintBesideItsFirstLine(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Zenbank refunds 40 customers after a bug", "Zenbank refunds 40 customers after a bug in the chat.",
		"The chat of Zenbank sent 900 paid letters to customers.", "Customers lost 12 coins in the bug.")
	k.pour("two", day, "Gateway moves", "Gateway bought nine trains in Porto.", "The trains delayed customers of Gateway.", "Porto thanked the drivers.")
	w := See(&k.space, till(day.Add(time.Hour)))
	told := tells(w, w.Grind([]string{"Zenbank refunds 40 customers after a bug in the chat", "The chat sent paid letters to customers."}),
		Weights{behavior: &Behavior{}, enough: enough{light: .2, fresh: .5, gives: .1}}, k)
	at := slices.IndexFunc(told, func(s Said) bool { return strings.HasPrefix(s.Line, "Customers lost 12 coins") })
	if at < 1 || !told[at].Again {
		t.Errorf("the faint line of its own page is not told after the lens looked again: %q", lines(told))
	}
	if slices.ContainsFunc(told, func(s Said) bool { return strings.Contains(strings.ToLower(s.Line), "porto") }) {
		t.Errorf("it went on with other news: %q", lines(told))
	}
	beats := w.Beats(Lens{}, told)
	if !slices.ContainsFunc(beats, func(b Beat) bool { return b.Line == at && b.Move == lookAgain }) {
		t.Errorf("no step says that the lens looked again: %+v", beats)
	}
}

// How bright a page of the same story is, is learned from the pages themselves: over what other days have, and not over
// what a page goes on with.
func TestWhatIsOfTheStoryIsLearnedFromThePages(t *testing.T) {
	t.Parallel()
	k := &kept{}
	for i := range 60 {
		a, b, city := fmt.Sprintf("Alpha%d", i), fmt.Sprintf("beta%d", i), fmt.Sprintf("City%d near River%d", i%7, i%7)
		k.pour(a, day.Add(-time.Duration(i%2)*240*time.Hour), a+" opens its "+b+" vault", a+" opened the "+b+" vault in "+city+".", "The "+b+" vault holds coins of "+city+".",
			a+" paid for the "+b+" vault in coins.", city+" likes "+a+" and the "+b+" vault.", "The "+b+" vault of "+a+" has a door in "+city+".")
	}
	w := See(&k.space, till(day.Add(time.Hour)))
	light := w.enough(t.Context(), nil).light
	for _, p := range w.pages[:4] {
		if own, other := w.opened(p); own < light || other >= light || other == 0 {
			t.Errorf("a page of the story has %.2f and the brightest of another day %.2f, and %.2f is enough", own, other, light)
		}
	}
	if got := See(&bubbles.Space{}, till(day)).enough(t.Context(), nil); got != unlearned {
		t.Errorf("an empty memory learned %v", got)
	}
}

func lines(told []Said) []string {
	out := make([]string, 0, len(told))
	for _, s := range told {
		out = append(out, fmt.Sprint(s.Line, s.Again))
	}
	return out
}

// What belongs to a story is what its words are connected to, wherever that was said, and a word in common is no connection.
func TestALineIsConnectedToWhatSaysTheSameElsewhere(t *testing.T) {
	t.Parallel()
	k := market()
	k.pour("one", day, "Zenbank refunds customers", "Zenbank refunds 40 customers after a bug in the chat.", "Customers lost 12 coins.")
	k.pour("two", day, "Coins", "The bug in the chat of Zenbank cost 12 coins.", "The zoo fed a tiger.", "The tiger slept.", "The tiger woke.")
	w := See(&k.space, till(day.Add(time.Hour)))
	line := func(says string) uint32 {
		return uint32(slices.IndexFunc(w.lines, func(l line) bool { return k.written(l.Telling) == says }))
	}
	ties := w.ties(line("Zenbank refunds 40 customers after a bug in the chat."))
	if !slices.Contains(ties, line("The bug in the chat of Zenbank cost 12 coins.")) {
		t.Errorf("what another text says of the same bug is not connected: %v", ties)
	}
	if slices.Contains(ties, line("The tiger slept.")) {
		t.Errorf("what has nothing to do with it is connected: %v", ties)
	}
}

// A theft of another firm shares its words, "exploited" and "bridge", and is no part of the story, and what is told around
// a line of it in the same text is, whatever words it has.
func TestOnlyWhatLiesInTheStorysBubbleBelongsToIt(t *testing.T) {
	t.Parallel()
	k := market()
	for i := range 20 {
		k.pour(fmt.Sprintf("farm%d", i), day, "Goats", fmt.Sprintf("Farmer%d exploited the bridge of a village.", i), "Goats sleep.")
	}
	k.pour("one", day, "Zenbank bridge exploited", "Zenbank lost 40 coins as its bridge was exploited.", "The thief of Zenbank sold 12 coins.", "Withdrawals stopped at noon.")
	k.pour("two", day, "Gateway bridge exploited", "Gateway lost 90 trains as its bridge was exploited.", "Porto thanked the drivers.")
	w := See(&k.space, till(day.Add(time.Hour)))
	belongs := w.belonging(w.Grind([]string{"Zenbank bridge exploited", "Zenbank lost 40 coins as its bridge was exploited."}))
	light := func(says string) float64 {
		return belongs(uint32(slices.IndexFunc(w.lines, func(l line) bool { return k.written(l.Telling) == says })))
	}
	own, other := light("Withdrawals stopped at noon."), light("Gateway lost 90 trains as its bridge was exploited.")
	if own < 2*other || own < .4 {
		t.Errorf("what is told beside the theft has %.2f and another theft %.2f", own, other)
	}
}
