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
	for _, want := range []string{"Emergency personnel were notified.", "Four of those were discovered by passengers."} {
		found(t, w, want)
	}
}

func TestMemoryLearnsWhatStandsAsALine(t *testing.T) {
	w := poured()
	for says, whole := range map[string]bool{
		"The panel was founded in 1988 by the United Nations.": true,
		"Four of those were discovered by passengers.":         true,
		"Which operates the Border Agency.":                    false,
		"Germany winning the opening tip-off.":                 false,
	} {
		if got := w.Whole(found(t, w, says)); got >= .5 != whole {
			t.Errorf("%q stands as a line %.2f, want %v", says, got, whole)
		}
	}
}

func TestANumberLightsOnlyWithWhatItCounts(t *testing.T) {
	w := poured()
	flights, _ := w.Find("450 flights")
	number, _ := w.Find("450")
	storm := found(t, w, "450 flights")
	lit := map[Word]bool{}
	for _, things := range w.Haps[storm].At {
		for thing := range things {
			for _, u := range w.Lights(thing) {
				lit[u] = true
			}
		}
	}
	if !lit[flights] || lit[number] {
		t.Errorf("450 flights lights %v and 450 alone %v, want only the first", lit[flights], lit[number])
	}
	lens := w.Lens(Text{"Over 450 flights at Miami International Airport were canceled this weekend"})
	if lens[flights] == 0 || lens[number] != 0 {
		t.Errorf("a story with 450 flights is lit by them %v and by 450 %v, want only the first", lens[flights], lens[number])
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
