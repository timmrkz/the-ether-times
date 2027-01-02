package core

import (
	"slices"
	"testing"

	"ethertimes/internal/grammar"
)

func TestReaderSaysWhoDoesWhatInAHeadline(t *testing.T) {
	got, sure := poured().reader.read(grammar.Words("Vanuatu sends lone Paralympian to London"), true)
	if want := []label{whoHead, act, whatPart, whatHead, link, thingHead}; !slices.Equal(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}
	for k, x := range sure {
		if x <= .5 || x > 1.001 {
			t.Errorf("word %d is sure %.2f, want more than half", k, x)
		}
	}
}

func TestReaderLearnsTheSameEveryTime(t *testing.T) {
	line := grammar.Words("Wildfires spread across parts of Oklahoma")
	_, first := poured().reader.read(line, true)
	_, again := Learn(t.Context(), news()).read(line, true)
	if !slices.Equal(first, again) {
		t.Errorf("sure %v, then %v", first, again)
	}
}
