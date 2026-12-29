package store

import "encoding/json"

// Press is what the user said on Memory of one of the few things a Choice was
// made among: how near Of comes to About. No press says that a thing is true.
type Press struct {
	Kind  string `json:"kind"`
	About string `json:"about"`
	Of    string `json:"of"`
	// Grade is one of the grades below.
	Grade int `json:"grade"`
	// Was is what the user had said of two stories by hand before a press of
	// ChoiceGoesOn settled them, for the press to give back once it goes.
	Was Said `json:"was,omitempty"`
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

// Pressed is a Press by the line of the log it stands on.
type Pressed struct {
	Press
	Seq int64
}

// On is what was pressed on, whatever was said of it.
func (p Press) On() Press {
	p.Grade, p.Was = 0, SaidNothing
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
