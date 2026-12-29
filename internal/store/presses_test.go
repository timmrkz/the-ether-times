package store

import (
	"encoding/json"
	"testing"

	"github.com/spf13/afero"
)

// Of one card the last press stands, one taken back does not, and what was pressed
// before it stands again. Two cards never mix.
func TestTheLastPressOfACardStands(t *testing.T) {
	t.Parallel()
	s, err := Open(afero.NewMemMapFs(), "/app", stopped)
	if err != nil {
		t.Fatal(err)
	}
	log := s.Decisions()
	press := func(of string, grade int) int64 {
		t.Helper()
		after, err := json.Marshal(Press{Kind: ChoiceAnswers, About: "s?1", Of: of, Grade: grade})
		if err != nil {
			t.Fatal(err)
		}
		seq, err := log.Append(Decision{Act: ActGuide, After: after})
		if err != nil {
			t.Fatal(err)
		}
		return seq.Seq
	}
	stands := func(want map[string]int) {
		t.Helper()
		got, err := log.Presses()
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Errorf("%+v stand, want %v", got, want)
		}
		for _, p := range got {
			if grade, there := want[p.Of]; !there || grade != p.Grade {
				t.Errorf("%+v stands, want %v", p, want)
			}
		}
	}
	press("a", GradeWrong)
	press("b", GradeCloser)
	again := press("a", GradeRight)
	stands(map[string]int{"a": GradeRight, "b": GradeCloser})
	if _, err := log.Undo(again, ""); err != nil {
		t.Fatal(err)
	}
	stands(map[string]int{"a": GradeWrong, "b": GradeCloser})
}
