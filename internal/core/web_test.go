package core

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/grammar"
)

// found is what the web says with these words in it.
func found(t *testing.T, w *Web, says string) Hap {
	t.Helper()
	for i := range w.Haps {
		if strings.Contains(w.Say(Hap(i), slices.Sorted(maps.Keys(w.Haps[i].At))), says) {
			return Hap(i)
		}
	}
	t.Fatalf("the web tells nothing with %q", says)
	return 0
}

// only is a web of these lines alone, each a text, read by the reader of the news.
func only(texts ...Text) *Web {
	w := New(poured().reader)
	w.Pour(texts...)
	return w
}

func TestTwoTellingsAreOneHappeningAndSurer(t *testing.T) {
	line := "On February 28, 18 countries signed an additional protocol to the UN Convention on the Rights of the Child."
	once, twice := only(Text{line}), only(Text{line}, Text{line})
	if len(twice.Haps) != len(once.Haps) || twice.Haps[0].N != 2 {
		t.Fatalf("told twice it is %d happenings and told %v times, want %d and 2", len(twice.Haps), twice.Haps[0].N, len(once.Haps))
	}
	_, one := surest(once.Haps[0].Act, earlier)
	if _, two := surest(twice.Haps[0].Act, earlier); two < one || two != either(one, one) {
		t.Errorf("sure %v, and told twice %v", one, two)
	}
}

func TestSayReadsTheWebAlone(t *testing.T) {
	w := only(Text{"Vanuatu sends lone Paralympian to London"})
	w.reader = nil
	if got, want := w.Say(0, []Place{What, Who, w.Place("to")}), "Vanuatu sends lone Paralympian to London."; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
	if got, want := w.Say(0, []Place{Who, What}), "Vanuatu sends lone Paralympian."; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}

func TestWhoeverItWasDoneToOpensTheLine(t *testing.T) {
	w := poured()
	for _, want := range []string{"Emergency personnel were notified.", "Twelve police officers were killed as the result of an ambush by gunmen in Guerrero."} {
		found(t, w, want)
	}
}

func TestMemoryLearnsWhatStandsAsALine(t *testing.T) {
	w := poured()
	for says, whole := range map[string]bool{
		"The Panel was founded by the United Nations in 1988.": true,
		"Twelve police officers were killed":                   true,
		"Which operates the Border Agency.":                    false,
		"Germany winning the opening tip-off.":                 false,
	} {
		if got := w.Whole(found(t, w, says)); got >= .5 != whole {
			t.Errorf("%q stands as a line %.2f, want %v", says, got, whole)
		}
	}
}

func TestWhatIsToldNextHangsTogether(t *testing.T) {
	w := only(Text{"The panel was founded in 1988 by the United Nations.", "Vanuatu sends lone Paralympian to London"}, Text{"Wildfires spread across parts of Oklahoma"})
	if want := (Tie{From: 0, To: 1, By: next, Sure: onward}); len(w.Ties) != 1 || w.Ties[0] != want {
		t.Errorf("tied %v, want only %v, for the third is of another text", w.Ties, want)
	}
}

func TestWhatSomebodyExpectsIsSaidWithIt(t *testing.T) {
	said := "According to the UN, the convention intends to grant the workers several rights."
	w := only(Text{said})
	if got := w.Say(found(t, w, "intends"), []Place{Who}); !strings.Contains(got, "intends to grant") {
		t.Errorf("said %q of %q", got, said)
	}
}

func TestTwoWordsAreWrittenTogetherAsTheyMostlyWere(t *testing.T) {
	w := poured()
	for line, want := range map[string]string{"10 - metre": "10-metre.", "cholera which": "Cholera which."} {
		var words []Word
		for word := range strings.FieldsSeq(line) {
			words = append(words, w.At(word))
		}
		if got := w.write(words); got != want {
			t.Errorf("written %q, want %q", got, want)
		}
	}
}

func TestAQuestionIsNotToldAsNews(t *testing.T) {
	asked := `"Does anyone really believe that David Cameron came into politics to create more responsible capitalism?"`
	for i, h := range only(Text{strings.Trim(asked, `"`)}).Haps {
		if h.Alone > 0 {
			t.Errorf("happening %d of a question counts as a line about it", i)
		}
	}
}

func TestAStopWithinANameDoesNotEndIt(t *testing.T) {
	w := poured()
	var at []Word
	for _, word := range grammar.Words("John C. Stennis") {
		at = append(at, w.At(word))
	}
	if labels := []label{whatPart, whatPart, mark, whatHead}; !w.runsOn(at, labels, 2) || !w.runsOn(at, labels, 3) {
		t.Error("the stop behind C ends the name of John C. Stennis")
	}
}

// One more of what a line named is told of the same act, and with what was said of it alone.
func TestWhatStandsBehindAnAndIsOneMoreOfWhatItIsLike(t *testing.T) {
	for line, want := range map[string][]string{
		"Genieve Blackwell has become the third woman Anglican bishop in Australia and the 31st in the world.": {
			"become who:genieve blackwell beside:third woman anglican bishop in:australia", "become who:genieve blackwell beside:31st in:world",
		},
		"Rooms have been structured as a gym, an auditorium, and science laboratories.": {
			"structured who:rooms as:gym , an auditorium and science laboratories",
		},
		// What "of" leads to is the thing's before it, and nobody who does something by itself.
		"Organisers of the protest said about 100,000 people turned up in German cities such as Berlin, Cologne, Hamburg, and Hanover.": {
			"said who:organisers of the protest", "turned who:100,000 people what:up in:cities such as:berlin , cologne , hamburg and hanover",
		},
		// The one who stands nearest to what happens does it.
		"London, England— Yesterday, following a three–nil loss to the United States, Wikinews interviewed Tyan Taylor of Australia's national goalball team.": {
			"interviewed who:wikinews what:tyan taylor of australia 's national goalball team following:three – nil loss to:united states",
		},
	} {
		w := only(Text{line})
		var got []string
		for _, h := range w.Haps {
			u, _ := surest(h.Act, earlier)
			told := w.Words[u]
			for _, p := range slices.Sorted(maps.Keys(h.At)) {
				x, _ := surest(h.At[p], earlier)
				told += " " + w.Places[p] + ":"
				for i, u := range w.Things[x] {
					if i > 0 {
						told += " "
					}
					told += w.Words[u]
				}
			}
			got = append(got, strings.ToLower(told))
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s\n is told as %q\n want %q", line, got, want)
		}
	}
}
