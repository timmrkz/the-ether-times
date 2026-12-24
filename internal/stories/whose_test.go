package stories

import (
	"slices"
	"testing"
)

// Who only reported a number is not whose it is: Go reads that by itself,
// since the model read over it in the sentence sent on 23 December 2026.
// The lines are of the briefs sent that month, with what drafts made of
// them.
func TestANumberIsNotWhoseWhoToldIt(t *testing.T) {
	t.Parallel()
	const securitize = `- "Securitize reports that tokenized assets added $16.6 billion in 2026, while trackers place the market between $20 billion and $41 billion."`
	for _, c := range []struct {
		line, text string
		want       bool
	}{
		{securitize, "@Securitize added $16.6 billion in tokenized assets during 2026.", true},
		{securitize, "Securitize's tokenized assets grew by $16.6 billion.", true},
		{securitize, "Securitize says tokenized assets added $16.6 billion in 2026.", false},
		{securitize, "Tokenized assets added $16.6 billion in 2026, Securitize reports.", false},
		{`- "On Monday, Chainalysis said that thieves took $2.2 billion."`, "Chainalysis lost $2.2 billion to thieves.", true},
		// Who speaks of itself is whose the number is.
		{`- "BitMine said on December 21, 2026, that it holds 4.1 million ETH."`, "BitMine holds 4.1 million ETH.", false},
		{`- "Coinbase said its payment volume reached $1.91 billion."`, "Coinbase moved $1.91 billion in payments.", false},
		{`- "Franklin says Franklin's fund holds $900 million."`, "Franklin holds $900 million in its fund.", false},
		{`- "Hylo puts $10 million into the pool."`, "Hylo puts $10 million into the pool.", false},
		{`- "The fund holds $900 million."`, "The fund holds $900 million.", false},
	} {
		if got := onlyTold(c.text, []string{c.line}); got != c.want {
			t.Errorf("%q by %s: doubted %v, want %v", c.text, c.line, got, c.want)
		}
	}
	// What a line says of another number is not said of this one.
	const two = "Hylo said users lost $5 million. Hylo holds $10 million."
	if got := numberLines(two, "Hylo holds $10 million in its pool."); len(got) != 1 || onlyTold("Hylo holds $10 million in its pool.", got) {
		t.Errorf("told by %q", got)
	}
	// The model says it is right, and it is doubted all the same.
	if got := settled("@Securitize added $16.6 billion.", ruling{}, nil, []string{securitize}); !got.doubted() || got.red() {
		t.Errorf("settled as %+v", got)
	}
}

// The numbers of the sentences are asked of by the lines that hold them
// alone, two at most, the ones that say who first, and one that goes on
// from the sentence before it with that one.
func TestTheNumbersAreAskedByTheirOwnLines(t *testing.T) {
	t.Parallel()
	c := factCheck{
		sources: "Facts:\n- \"He has sold 29,850 $ETH.\" (post)\n1. A post: The largest creditor of Genesis keeps selling. He has sold 29,850 $ETH.\nThe wallet sent 29,850 ETH to Coinbase.\nNothing else.\n",
		all:     []sentence{{text: "It goes on."}, {text: "Genesis sold 29,850 ETH."}, {text: "It fell 40 %."}},
	}
	a, at := c.numbersAsk()
	if !slices.Equal(at, []int{1}) {
		t.Fatalf("asked of %v, want the one sentence whose number the sources have", at)
	}
	want := "The sentences:\n1. Genesis sold 29,850 ETH.\n   A post: The largest creditor of Genesis keeps selling. He has sold 29,850 $ETH.\n   The wallet sent 29,850 ETH to Coinbase.\n" + numbersAsked
	if a.User != want {
		t.Errorf("asked\n%s\nwant\n%s", a.User, want)
	}
	got, err := ParseNumbers(`[[0.25,0.75],[1,0]]`, 2)
	if err != nil || !slices.Equal(got, []float64{0.75, 0}) {
		t.Errorf("read %v, %v", got, err)
	}
	if _, err := ParseNumbers(`[[0,0,0,1]]`, 1); err == nil {
		t.Error("four answers read as two")
	}
}

// A number given to something else by its own lines is a doubt, which costs
// a second, and never red: that reading is now and then sure of a right one.
func TestAMixedUpNumberIsADoubtAndNeverRed(t *testing.T) {
	t.Parallel()
	if r := (ruling{mixed: 1}); !r.doubted() || r.red() || r.off() < goneAt {
		t.Errorf("mixed up for sure: %+v", r)
	}
	if r := (ruling{wrong: 1}); !r.red() {
		t.Errorf("wrong for sure: %+v", r)
	}
}

// Whose a number is that somebody tells is asked by the line that tells it,
// of the sentences alone that give it to them.
func TestWhoseAToldNumberIsIsAskedByItsLine(t *testing.T) {
	t.Parallel()
	c := factCheck{
		sources: "Securitize reports that tokenized assets added $16.6 billion.\nHylo holds $10 million.\n",
		all:     []sentence{{text: "Hylo holds $10 million."}, {text: "@Securitize added $16.6 billion."}},
	}
	a, at := c.ownersAsk()
	want := "The lines, each with who tells it and a number:\n1. Securitize, $16.6 billion: Securitize reports that tokenized assets added $16.6 billion.\n" + ownersAsked
	if !slices.Equal(at, []int{1}) || a.User != want {
		t.Errorf("asked of %v\n%s\nwant of the second alone\n%s", at, a.User, want)
	}
	if got, err := ParseOwners(`[[0.35,0.65]]`, 1); err != nil || !slices.Equal(got, []float64{0.65}) {
		t.Errorf("read %v, err %v", got, err)
	}
}
