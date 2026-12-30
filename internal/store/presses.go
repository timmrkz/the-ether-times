package store

import (
	"encoding/json"
	"unicode/utf8"
)

// Press is what the user said on Memory of one of the few things a Choice was
// made among: how near Of comes to About. No press says that a thing is true.
type Press struct {
	Kind  string `json:"kind"`
	About string `json:"about"`
	Of    string `json:"of"`
	// Grade is one of the grades below.
	Grade int `json:"grade"`
	// Acted is the line of the act on Today a press of ChoiceGoesOn is, Connect or
	// Take this story out, 0 for none. Once Z takes that back the press is gone too.
	Acted int64 `json:"acted,omitempty"`
	// Marked is where the answer stands in the sentence Of, as the user marked it by
	// hand, and nothing where they did not. It comes only with a grade over the
	// middle: a sentence that answers nothing holds no answer.
	Marked Letters `json:"marked,omitzero"`
	// Shown is what the app had marked there by itself as the user pressed.
	Shown Letters `json:"shown,omitzero"`
}

// Letters is where words stand in a text, From the first letter up to To, counted in
// letters, since the window and Go count the bytes of a text otherwise.
type Letters struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// LettersOf is where the bytes from up to to of text stand.
func LettersOf(text string, from, to int) Letters {
	first := utf8.RuneCountInString(text[:from])
	return Letters{From: first, To: first + utf8.RuneCountInString(text[from:to])}
}

// In is the bytes of text l stands at, false where it has fewer letters.
func (l Letters) In(text string) (from, to int, ok bool) {
	r := []rune(text)
	if l.From < 0 || l.To <= l.From || l.To > len(r) {
		return 0, 0, false
	}
	from = len(string(r[:l.From]))
	return from, from + len(string(r[l.From:l.To])), true
}

// The grades of a Press. The two ends settle the pair until the press is taken
// back, the two beside the middle only move it, and the middle moves nothing.
const (
	GradeWrong   = -2
	GradeFarther = -1
	GradeLeft    = 0
	GradeCloser  = 1
	GradeRight   = 2
)

// CloserBy is how much surer one press beside the middle makes what the app
// chose, or less sure.
const CloserBy = 0.25

// Says is what p says of its two stories, nothing between the two ends.
func (p Press) Says() Said {
	switch p.Grade {
	case GradeRight:
		return SaidOne
	case GradeWrong:
		return SaidApart
	}
	return SaidNothing
}

// Answer is where the user says the answer stands: as they marked it, or as the app
// did where they said Right and left it so. Closer says only that it is in there.
func (p Press) Answer() Letters {
	if p.Marked == (Letters{}) && p.Grade == GradeRight {
		return p.Shown
	}
	return p.Marked
}

// Pressed is a Press by the line of the log it stands on.
type Pressed struct {
	Press
	Seq int64
}

// On is what was pressed on, whatever was said of it.
func (p Press) On() Press {
	p.Grade, p.Acted, p.Marked, p.Shown = 0, 0, Letters{}, Letters{}
	return p
}

// Presses is every press on Memory that stands, the oldest first, the last one
// alone where a thing was pressed on again.
func (l *Log) Presses() ([]Pressed, error) {
	all, err := l.All()
	if err != nil {
		return nil, err
	}
	undone := map[int64]bool{}
	for _, d := range all {
		if d.Act == ActUndo || d.Act == ActRedo {
			undone[d.Undoes] = d.Act == ActUndo
		}
	}
	last := map[Press]int64{}
	var out []Pressed
	for _, d := range all {
		if d.Act != ActGuide || undone[d.Seq] {
			continue
		}
		p := Pressed{Seq: d.Seq}
		if json.Unmarshal(d.After, &p.Press) != nil {
			continue // A line nobody can read teaches nothing.
		}
		if p.Acted != 0 && undone[p.Acted] {
			continue
		}
		last[p.On()] = d.Seq
		out = append(out, p)
	}
	standing := out[:0]
	for _, p := range out {
		if last[p.On()] == p.Seq {
			standing = append(standing, p)
		}
	}
	return standing, nil
}
