package gather

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/bubbles"
)

// web pours in texts, each its lines with a bar between them.
func web(texts ...string) *bubbles.Space {
	s := &bubbles.Space{}
	for i, t := range texts {
		in := bubbles.Text{Of: fmt.Sprintf("text %d", i)}
		for l := range strings.SplitSeq(t, "|") {
			in.Lines = append(in.Lines, strings.Fields(l))
		}
		s.Pour(in)
	}
	return s
}

// news is two matters, a bridge robbed and a bank's coin, each told by five texts that come back to its
// words, and ten texts of other things that share nothing but the small words.
func news() []string {
	var out []string
	for i := range 5 {
		out = append(out,
			fmt.Sprintf("the Larkbridge vault was drained on day%d | thieves drained the Larkbridge vault of coins | Larkbridge closed the vault after thieves came to see%d", i, i),
			fmt.Sprintf("the Oldbank token opens in spring%d | savers hold the Oldbank token in accounts | Oldbank pays savers for the token every year%d", i, i))
	}
	for i := range 10 {
		out = append(out, fmt.Sprintf("the apple%d is on the table%d | a pear%d fell to the floor%d in rain%d", i, i, i, i, i))
	}
	return out
}

func find(t *testing.T, s *bubbles.Space, word string) bubbles.Word {
	t.Helper()
	w, ok := s.Find(word)
	if !ok {
		t.Fatalf("%q isn't in the web", word)
	}
	return w
}

// together says whether a and b are tied and lie in one bubble with the sides they turn to each other.
func together(t *testing.T, s *bubbles.Space, g *Gathered, zoom int, a, b string) bool {
	t.Helper()
	x := g.Toward(find(t, s, a), find(t, s, b), zoom)
	return x != None && x == g.Toward(find(t, s, b), find(t, s, a), zoom)
}

func TestWordsOfOneMatterGather(t *testing.T) {
	s := web(news()...)
	g := Gather(s, always, nil, nil)
	far := len(Zooms) - 1
	for _, pair := range [][2]string{{"Larkbridge", "vault"}, {"Larkbridge", "drained"}, {"Oldbank", "token"}, {"Oldbank", "savers"}} {
		if !together(t, s, g, far, pair[0], pair[1]) {
			t.Errorf("%s and %s lie apart", pair[0], pair[1])
		}
	}
	if together(t, s, g, far, "Larkbridge", "Oldbank") {
		t.Error("the robbed bridge and the bank lie in one bubble")
	}
	if b := g.In(find(t, s, "Larkbridge"), far); !slices.Contains(g.Words(far, b), find(t, s, "vault")) {
		t.Error("the vault isn't among the words of the bubble of the bridge")
	}
}

func TestAWordToldInPassingIsLight(t *testing.T) {
	// Every text has small words, some more and some fewer, and each name is in few texts that come back to it.
	var texts []string
	for i := range 24 {
		l := fmt.Sprintf("the cat%d saw Name%d and a dog%d | it was late%d when Name%d left%d", i, i%6, i, i, i%6, i)
		if i%3 == 0 {
			l += fmt.Sprintf(" | the door%d and the roof%d of the house%d", i, i, i)
		}
		texts = append(texts, l)
	}
	s := web(texts...)
	g := Gather(s, always, nil, nil)
	if the, name := g.Weight(find(t, s, "the")), g.Weight(find(t, s, "Name1")); the >= name/2 {
		t.Errorf("\"the\" weighs %.2f and the name its texts come back to %.2f", the, name)
	}
}

func TestBubblesLieInBiggerOnes(t *testing.T) {
	s := web(news()...)
	g := Gather(s, always, nil, nil)
	holds := make([]map[Bubble]Bubble, len(Zooms))
	for z := range holds {
		holds[z] = map[Bubble]Bubble{}
	}
	sides := 0
	for w := range bubbles.Word(s.Size().Words) {
		for i, side := range g.Sides(w) {
			sides++
			if i == 0 && g.In(w, 0) != side.In[0] {
				t.Fatalf("%q lies with another side than its strongest", s.Spelled(w))
			}
			for z, b := range side.In {
				if !slices.Contains(g.Words(z, b), w) {
					t.Fatalf("%q isn't in its own bubble at zoom %d", s.Spelled(w), z)
				}
				if z == 0 {
					continue
				}
				if big, ok := holds[z][side.In[z-1]]; ok && big != b {
					t.Fatalf("a bubble at zoom %d is torn apart at the next", z-1)
				}
				holds[z][side.In[z-1]] = b
			}
		}
	}
	if sides == 0 {
		t.Fatal("no word has a side")
	}
}

func TestOneWordLiesInManyBubbles(t *testing.T) {
	// Bigmart was robbed, and Bigmart gives coins away. Neither news tells a word of the other.
	texts := news()
	for i := range 6 {
		texts = append(texts,
			fmt.Sprintf("robbers broke Bigmart locks%d | police seek Bigmart robbers | locks at Bigmart let robbers and police in%d", i, i),
			fmt.Sprintf("claim Bigmart points today%d | Bigmart points open an airdrop | claim the airdrop with Bigmart points%d", i, i))
	}
	s := web(texts...)
	g := Gather(s, always, nil, nil)
	mart, far := find(t, s, "Bigmart"), len(Zooms)-1
	theft, gift := g.Toward(mart, find(t, s, "robbers"), far), g.Toward(mart, find(t, s, "points"), far)
	if theft == None || gift == None || theft == gift {
		t.Fatalf("the robbery lies in bubble %d and the points in %d, they should lie apart", theft, gift)
	}
	if theft != g.Toward(mart, find(t, s, "police"), far) || gift != g.Toward(mart, find(t, s, "airdrop"), far) {
		t.Error("the words of one matter stand on different sides")
	}
	if g.Toward(mart, find(t, s, "savers"), far) != None {
		t.Error("Bigmart has a side toward a word it was never told with")
	}
}

func TestTheSameWebGathersTheSameWay(t *testing.T) {
	s := web(news()...)
	a := Gather(s, always, nil, nil)
	for range 5 {
		if b := Gather(s, always, nil, nil); !reflect.DeepEqual(a.in, b.in) || !reflect.DeepEqual(a.words, b.words) || !reflect.DeepEqual(a.weight, b.weight) || !reflect.DeepEqual(a.side, b.side) {
			t.Fatal("the same web gathered in another way")
		}
	}
}

func TestANewEveningStartsFromTheOneBefore(t *testing.T) {
	before := Gather(web(news()...), always, nil, nil)
	// The web is made again with other numbers for its words, and the bank has news of its own.
	after := append([]string{"something else stands first now"}, news()...)
	for i := range 6 {
		after = append(after, fmt.Sprintf("Oldbank sues Millgate%d | Oldbank sues Millgate over coins | Millgate fights Oldbank in court%d", i, i))
	}
	s := web(after...)
	g := Gather(s, always, nil, before)
	far := len(Zooms) - 1
	if !together(t, s, g, far, "Larkbridge", "vault") {
		t.Error("what nobody wrote of came apart")
	}
	if !together(t, s, g, far, "Oldbank", "Millgate") {
		t.Error("the new word didn't come to the bank")
	}
}

func TestWordsAreNearAlongTheTree(t *testing.T) {
	// "alpha" stands ten words from "omega", and hangs on it.
	texts := make([]string, 0, 12)
	for i := range 6 {
		l := fmt.Sprintf("alpha a%d b%d c%d d%d e%d f%d g%d h%d omega", i, i, i, i, i, i, i, i)
		texts = append(texts, l+" x | "+l+" y", fmt.Sprintf("plain%d words stand%d here alone%d", i, i, i))
	}
	s := web(append(texts, news()...)...)
	tree := func(l bubbles.Telling) []int {
		if len(l.Places) != 11 {
			return nil
		}
		on := make([]int, 11)
		on[9] = -1
		for i := 1; i < 9; i++ {
			on[i] = i - 1
		}
		on[0], on[10] = 9, 9
		return on
	}
	if far := len(Zooms) - 1; together(t, s, Gather(s, always, nil, nil), far, "alpha", "omega") || !together(t, s, Gather(s, always, tree, nil), far, "alpha", "omega") {
		t.Error("alpha and omega should be near along the tree alone")
	}
}

func TestAnEmptyWeb(t *testing.T) {
	g := Gather(&bubbles.Space{}, always, nil, nil)
	if g.In(1, 0) != None || g.Weight(1) != 0 || g.Words(0, 0) != nil {
		t.Error("an empty web has bubbles")
	}
	Gather(web(news()...), always, nil, g)
}

// A lot of 2,000 texts of made-up words, most of them seldom, as words in news are.
func BenchmarkGather(b *testing.B) {
	var texts []string
	for i := range 2000 {
		var t strings.Builder
		for l := range 15 {
			for k := range 20 {
				n := (i*7919 + l*104729 + k*k*31) % 9973
				fmt.Fprintf(&t, "w%d ", n*n/9973)
			}
			t.WriteString("| ")
		}
		texts = append(texts, t.String())
	}
	s := web(texts...)
	for b.Loop() {
		Gather(s, always, nil, nil)
	}
}

// always is later than any text of these tests.
var always = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)

// What came out after the day asked for is no part of its bubbles.
func TestWhatCameLaterIsInNoBubble(t *testing.T) {
	s := web(news()...)
	if g := Gather(s, time.Time{}.Add(-time.Hour), nil, nil); g.Weight(find(t, s, "vault")) != 0 {
		t.Error("a word of a later day weighs something")
	}
}
