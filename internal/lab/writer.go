package lab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// The three tests here ask one question together: does the model that writes get
// better when it is trained on what the user sent? They asked for it on 28 December
// 2026, "Like really get better, because the model is not getting smarter", and for
// the Laboratory to be the place: "Check out a pull request, run the laboratory,
// then we evaluate." A first test had shown that a lesson of up to 4,096 tokens
// fits on their Mac.
//
// The model learns from the stories they sent up to learnBefore, is watched on
// those of that day, and then writes the stories of the days after, which it never
// saw. A training on the same lessons with their answers mixed up says how much of
// what it learned is only how the user sounds.
const learnBefore, unseenFrom, unseenTo = "2026-12-25", "2026-12-26", "2026-12-28"

const (
	// stretch is how many lessons one case of a training is, so it is seen going
	// and a run stopped loses little, and round about how many there are in all,
	// after which the model is measured on the stories it never saw.
	stretch, round = 24, 96
	rounds         = 3
	// lessonLetters is the most a lesson's ask holds, under 4,096 tokens.
	lessonLetters = 11000
)

// learned and mixedUp name the two trainings, as learn.py does.
const learned, mixedUp = "learned", "mixed"

var learning = Test{
	Key: "learning", Tab: "Learning",
	Name:  "Does the model that writes learn from the stories you sent?",
	Does:  "First makes a lesson of each story you sent up to 25 December: what the app read for it, and your words. Then trains the language model on them, three times over, 24 lessons in each row. Your stories stay as they are, and the app goes on writing without what was learned. Please start nothing else in the app while it runs.",
	Costs: "Costs nothing.", Seconds: 660,
	Says: Words{Told: "Learned"}, Head: "How far off",
	Means: "How far the model's own words would have been from yours, lower is better. It is measured on the 8 stories of 25 December, which it does not learn from, and each time round on those of 26 to 28 December too. The part that did best on 25 December is kept.",
	Cases: stretches(rounds*round/stretch, "Lessons"),
	Try:   func(ctx context.Context, l *Lab, a Asked) (Outcome, error) { return l.teach(ctx, a, learned) },
}

var writing = Test{
	Key: "writing", Tab: "Writing",
	Name:  "Does it write better with what it learned?",
	Does:  "Writes the 24 stories you sent on 26 to 28 December again, which it never learned from, once as the app does today and once with what it learned. Both get the same sources, without your notes. The drafts are in the report, for a reader who is not told which is which.",
	Costs: "Costs nothing.", Seconds: 120,
	Says: Words{Told: "Written"}, Head: "Drafts",
	Means: "A number no source states is counted for each way, before the app checks or corrects anything.",
	Cases: []Case{
		{No: 1, Brief: "2026-12-26", Story: "0fc5e71c6b394fa3"},
		{No: 2, Brief: "2026-12-26", Story: "32a79e62c6afe95c"},
		{No: 3, Brief: "2026-12-26", Story: "f6379c8173d06e64"},
		{No: 4, Brief: "2026-12-26", Story: "bb7bf1acbeae750b"},
		{No: 5, Brief: "2026-12-26", Story: "9299d4f14278e6e0"},
		{No: 6, Brief: "2026-12-26", Story: "e6a13666f03558c8"},
		{No: 7, Brief: "2026-12-26", Story: "c84a967467b12eec"},
		{No: 8, Brief: "2026-12-26", Story: "9036405df9587ff7"},
		{No: 9, Brief: "2026-12-27", Story: "de82e1981fcad6c0"},
		{No: 10, Brief: "2026-12-27", Story: "06a72646e0d1e0fe"},
		{No: 11, Brief: "2026-12-27", Story: "8dd668ca8e64c999"},
		{No: 12, Brief: "2026-12-27", Story: "bc56abc3dfa95ad4"},
		{No: 13, Brief: "2026-12-27", Story: "95fd06f1f738bd13"},
		{No: 14, Brief: "2026-12-27", Story: "3d2fe3ba2bbc8d31"},
		{No: 15, Brief: "2026-12-27", Story: "0e8112d86976a3a0"},
		{No: 16, Brief: "2026-12-27", Story: "8ccfb137e4a71842"},
		{No: 17, Brief: "2026-12-28", Story: "d439bc845cf10948"},
		{No: 18, Brief: "2026-12-28", Story: "7c6dd6e402a0adb3"},
		{No: 19, Brief: "2026-12-28", Story: "03a6cf66c47934a7"},
		{No: 20, Brief: "2026-12-28", Story: "f15588034d5eca7b-2"},
		{No: 21, Brief: "2026-12-28", Story: "b945d98db8bf1fba"},
		{No: 22, Brief: "2026-12-28", Story: "c22726ffc92e6d5f"},
		{No: 23, Brief: "2026-12-28", Story: "175946b0228938e5"},
		{No: 24, Brief: "2026-12-28", Story: "cf773af46dc5bc3c"},
	},
	Try: writeBothWays,
}

var mixing = Test{
	Key: "mixing", Tab: "Mixed up",
	Name:  "Are your stories what it learns from, or only how you sound?",
	Does:  "Trains the untaught model once on the same lessons, each with the words you sent for another story. If it then comes as close to your words as after the first round of the real lessons, it learned only how you sound.",
	Costs: "Costs nothing.", Seconds: 660,
	Says: Words{Told: "Learned"}, Head: "How far off", Means: learning.Means,
	Cases: stretches(round/stretch, "Mixed-up lessons"),
	Try:   func(ctx context.Context, l *Lab, a Asked) (Outcome, error) { return l.teach(ctx, a, mixedUp) },
}

// stretches is n cases of a training, by the lessons each ends with.
func stretches(n int, name string) []Case {
	out := make([]Case, n)
	for i := range out {
		out[i] = Case{No: i + 1, Name: fmt.Sprintf("%s %d to %d", name, i*stretch+1, (i+1)*stretch), Size: (i + 1) * stretch}
	}
	return out
}

// course is what learn.py learns from: the lessons, those the training is watched
// on, and those it is never shown.
type course struct {
	// Made is lessonsMade once whole.
	Made   int              `json:"made"`
	Learn  []stories.Lesson `json:"learn"`
	Check  []stories.Lesson `json:"check"`
	Unseen []stories.Lesson `json:"unseen"`
}

// lessonsMade tells lessons made another way apart, which are made again.
const lessonsMade = 2

func (l *Lab) lessonsPath() string { return filepath.Join(l.Course, "lessons.json") }

// lessons makes the lessons, unless they are there.
func (l *Lab) lessons(ctx context.Context) error {
	if body, err := afero.ReadFile(l.Files, l.lessonsPath()); err == nil {
		var had course
		if json.Unmarshal(body, &had) == nil && had.Made == lessonsMade {
			return nil
		}
	}
	briefs, err := l.Store.Briefs()
	if err != nil {
		return err
	}
	c := course{Made: lessonsMade}
	for _, id := range briefs {
		into := &c.Learn
		// An ID is its day, and a number after it for a second one.
		switch day := id[:min(len(id), len(learnBefore))]; {
		case day > unseenTo:
			continue
		case day >= unseenFrom:
			into = &c.Unseen
		case day == learnBefore:
			into = &c.Check
		}
		more, err := l.lessonsOf(ctx, id)
		if err != nil {
			return err
		}
		*into = append(*into, more...)
	}
	if len(c.Learn) == 0 || len(c.Check) == 0 || len(c.Unseen) == 0 {
		return fmt.Errorf("there are %d stories to learn from, %d to watch and %d never shown, and each needs some", len(c.Learn), len(c.Check), len(c.Unseen))
	}
	body, err := json.Marshal(c)
	if err != nil {
		return err
	}
	// What was learned from other lessons goes with them.
	if err := l.Files.RemoveAll(l.Course); err != nil {
		return err
	}
	if err := l.Files.MkdirAll(l.Course, 0o700); err != nil {
		return err
	}
	return fileio.WriteAtomic(l.Files, l.lessonsPath(), body)
}

// lessonsOf is the lessons of the brief id, none of one that never went out.
func (l *Lab) lessonsOf(ctx context.Context, id string) ([]stories.Lesson, error) {
	b, err := l.Store.Brief(id)
	if errors.Is(err, store.ErrDamaged) || err == nil && !b.Out() {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	sent := map[string]bool{}
	for _, s := range b.Order {
		sent[s] = true
	}
	var out []stories.Lesson
	for _, s := range b.Stories {
		if !sent[s.ID] {
			continue
		}
		anew, err := l.Editor.Anew(ctx, id, s)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, fmt.Errorf("a story of %s: %w", id, err)
		}
		lesson, err := l.Editor.LessonOf(ctx, id, s, anew, b.Window.To, lessonLetters)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			// One story less teaches less, and none stops the rest.
			continue
		}
		out = append(out, lesson)
	}
	return out, nil
}

// look is how far off the model was after so many lessons: on the stories it is
// watched on, and once a round on those it never saw.
type look struct {
	Steps   int      `json:"steps"`
	Check   float64  `json:"check"`
	Unseen  *float64 `json:"unseen"`
	Seconds float64  `json:"seconds"`
}

// taught is what learn.py prints. Memory is in GB.
type taught struct {
	Lessons int     `json:"lessons"`
	Told    []look  `json:"told"`
	Best    look    `json:"best"`
	GB      float64 `json:"gb"`
	Room    float64 `json:"room"`
	Longest int     `json:"longest"`
}

// teach goes on with the training which until the lesson a ends with.
func (l *Lab) teach(ctx context.Context, a Asked, which string) (Outcome, error) {
	if err := l.lessons(ctx); err != nil {
		return Outcome{}, err
	}
	args := []string{l.Course, "--until", strconv.Itoa(a.Case.Size), "--unseen", strconv.Itoa(round)}
	if which == mixedUp {
		args = append(args, "--mixed")
	}
	printed, err := l.Train(ctx, "learn.py", args...)
	if err != nil {
		return Outcome{}, err
	}
	var t taught
	if err := json.Unmarshal(printed, &t); err != nil {
		return Outcome{}, fmt.Errorf("the training said nothing the test can read: %w", err)
	}
	var now *look
	for i := range t.Told {
		if t.Told[i].Steps <= a.Case.Size {
			now = &t.Told[i]
		}
	}
	if now == nil || now.Steps == 0 {
		return Outcome{}, errors.New("the training did not say how far off the model was")
	}
	said := []string{fmt.Sprintf("%.3f at first, now %.3f, best %.3f after %d", t.Told[0].Check, now.Check, t.Best.Check, t.Best.Steps)}
	if first := t.Told[0].Unseen; first != nil && now.Unseen != nil {
		said = append(said, fmt.Sprintf("never shown: %.3f at first, now %.3f", *first, *now.Unseen))
	}
	return Outcome{Came: Told, Said: strings.Join(append(said,
		fmt.Sprintf("%.1f seconds a lesson, %.1f of %.1f GB, %d lessons, the longest %d tokens", now.Seconds, t.GB, t.Room, t.Lessons, t.Longest)), ". ")}, nil
}

// The two ways a story is written.
const (
	asToday     = "As today"
	withLessons = "With what it learned"
)

func writeBothWays(ctx context.Context, l *Lab, a Asked) (Outcome, error) {
	path := filepath.Join(l.Course, learned+".gguf")
	if there, err := afero.Exists(l.Files, path); err != nil || !there {
		return Outcome{}, errors.New("the model learned nothing to write with")
	}
	brief := l.Store.Home(a.Case.Brief, a.Case.Story)
	anew, err := l.Editor.Anew(ctx, brief, a.Story)
	if err != nil {
		return Outcome{}, err
	}
	with := *l.Editor
	with.Model, with.Learns = l.Taught(path), func(string) bool { return true }
	o := Outcome{Came: Told}
	var said []string
	for _, w := range []struct {
		name string
		by   *stories.Editor
	}{{asToday, l.Editor}, {withLessons, &with}} {
		drafts, err := w.by.WriteAnew(ctx, brief, anew, a.Day)
		if err != nil {
			return o, fmt.Errorf("%s: %w", w.name, err)
		}
		way, wrong := Way{Name: w.name}, 0
		for _, d := range drafts {
			way.Drafts = append(way.Drafts, Written{Headline: d.Headline, Blurb: d.Blurb, Unstated: d.Unstated})
			if d.Unstated != "" {
				wrong++
			}
		}
		o.Ways = append(o.Ways, way)
		said = append(said, fmt.Sprintf("%s: %d drafts, %d with a number no source states", w.name, len(drafts), wrong))
	}
	o.Said = strings.Join(said, ". ")
	return o, nil
}
