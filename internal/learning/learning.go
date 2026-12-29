// Package learning has the language model of the app learn to write from the
// briefs the user sends, on their Mac.
//
// The model stays the file it came as. Beside it lies a layer of some 30 MB, which
// is what learns, and only the drafts of a story are written with it. Each story
// sent is a lesson: what Write is asked for it, and the words that went out. How
// close the model comes is measured on the brief that went out last, which it has
// not learned from: how far its own words are from the user's as it came, with the
// layer in use and with the one just taught. The closest is the one used, and that
// may be none. So nothing it learns reaches a draft before it has shown itself on
// stories it never saw, and a layer that stops helping goes out of use by itself.
//
// It takes three steps, since a training needs the memory the models of the app are
// in, for ten minutes and more:
//
//  1. Prepare makes the lessons once a brief is out, while the models are there.
//  2. evening.py learns from them in the quiet moments of the app, see training. It
//     writes down what it learned every few lessons and is ended the moment a model
//     is asked for.
//  3. Settle takes in what it came to each time, and says which layer drafts are
//     written with from then on.
//
// Every step starts from what lies in the folder, so one that is cut short is gone
// on with by the next, and a day without the app loses nothing.
package learning

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

const (
	// Letters is the most a lesson's ask holds, under the 4,096 tokens evening.py
	// takes, and Room the memory a lesson that long needs: it took 22.0 GB of the
	// user's Mac on 29 December 2026.
	Letters = 11000
	Room    = 22_000_000_000
	// lessonsMost is how many lessons a brief is followed by, some ten minutes of
	// the user's Mac. A brief sends about eight, so it is those and twice as many
	// from before, lest it forgets them. The stories sent before the app learned
	// come a brief at a time too.
	lessonsMost = 24
	// fewest is how many stories a look needs to say anything.
	fewest = 3
	// looksKept is how many looks are kept to be read back.
	looksKept = 200
)

// The layers a look compares.
const (
	// AsItCame is the model without a layer, InUse the one drafts are written with
	// and JustTaught the best of a training.
	AsItCame   = "none"
	InUse      = "used"
	JustTaught = "now"
)

// Learned is what learned.json holds.
type Learned struct {
	// Model is the file name of the model all this is of. Another starts anew.
	Model string `json:"model"`
	// Layer is the file in the folder that drafts are written with, "" for the
	// model as it came, and Made counts the layers, so no two share a name.
	Layer string `json:"layer,omitempty"`
	Made  int    `json:"made,omitempty"`
	// Times is how often each story was learned from.
	Times map[string]int `json:"times,omitempty"`
	// Of is the last brief it was prepared for, and Done says it is through with
	// that one.
	Of   string `json:"of,omitempty"`
	Done bool   `json:"done,omitempty"`
	// Taught is how many lessons it learned since then.
	Taught int    `json:"taught,omitempty"`
	Looks  []Look `json:"looks,omitempty"`
	// Trial is how the drafts written with a layer did beside those without.
	Trial Trial `json:"trial"`
	// Size is how big the file Layer is, so one cut short is told apart.
	Size int64 `json:"size,omitempty"`
}

// Look is what a training came to on a brief it had not learned from.
type Look struct {
	Brief string    `json:"brief"`
	At    time.Time `json:"at"`
	// Stories is how many it was measured on, and Lessons how many it taught.
	Stories int `json:"stories"`
	Lessons int `json:"lessons"`
	// Off is how far off the model's words were from the user's with each layer,
	// lower is better, On the same after every few lessons, and Uses the layer
	// written with from then on. Again says that what was learned was worse than
	// nothing and is begun anew.
	Off   map[string]float64 `json:"off"`
	On    []float64          `json:"on,omitempty"`
	Uses  string             `json:"uses"`
	Again bool               `json:"again,omitempty"`
	// Seconds is how long a lesson took, and GB the memory at most.
	Seconds float64 `json:"seconds"`
	GB      float64 `json:"gb"`
}

// Folder is where the layers of the language model Model lie, and what a training
// leaves there for the app.
type Folder struct {
	Store *store.Store
	Files afero.Fs
	Dir   string
	// Model is the language model's file.
	Model string
}

// Read is what learned.json holds, nothing where there is none, it cannot be read
// or it is of another model.
func (f Folder) Read() (Learned, error) {
	fresh := Learned{Model: filepath.Base(f.Model), Times: map[string]int{}}
	body, err := f.Store.Learned()
	if err != nil || body == nil {
		return fresh, err
	}
	var had Learned
	if json.Unmarshal(body, &had) != nil || had.Model != fresh.Model || filepath.Base(had.Layer) != had.Layer && had.Layer != "" {
		return fresh, nil
	}
	if had.Times == nil {
		had.Times = fresh.Times
	}
	return had, nil
}

// Layer is the file of the layer drafts are written with, "" for the model as it
// came.
func (f Folder) Layer() string {
	had, err := f.Read()
	if err != nil || had.Layer == "" || f.size(had.Layer) != had.Size {
		return ""
	}
	return f.at(had.Layer)
}

// size is how big the file name is, -1 for none.
func (f Folder) size(name string) int64 {
	there, err := f.Files.Stat(f.at(name))
	if err != nil {
		return -1
	}
	return there.Size()
}

// asked is what evening.py reads: the lessons, the stories it is measured on, the
// layer in use.
type asked struct {
	Learn []stories.Lesson `json:"learn"`
	Check []stories.Lesson `json:"check"`
	Used  string           `json:"used"`
}

// result is what evening.py writes after every few lessons. Best is the layer of
// this training that came closest, Looks each one it measured and Off how far off
// the model was without a layer and with the one in use. Whole says it is through.
type result struct {
	Best struct {
		File string    `json:"file"`
		Off  []float64 `json:"off"`
	} `json:"best"`
	Looks []struct {
		Off []float64 `json:"off"`
	} `json:"looks"`
	Off     map[string][]float64 `json:"off"`
	Whole   bool                 `json:"whole"`
	Seconds float64              `json:"seconds"`
	GB      float64              `json:"gb"`
}

// The files between the app and evening.py: what it is asked, the stories it
// learned from for good, what it came to, and how far off the model was on each
// story measured so far. The last two are the layers it made and what it goes on
// from.
const (
	askedFile, doneFile, resultFile, measuredFile = store.LessonsName, "done.json", "result.json", "measured.json"
	taughtFiles, stateFiles                       = "now-*.gguf", "state*"
)

// Waits says whether lessons lie ready for a training of this model.
func (f Folder) Waits() bool {
	had, err := f.Read()
	return err == nil && had.Of != "" && !had.Done && f.has(askedFile)
}

// Settle takes in what a training came to, which has ended: which stories it
// learned from, and which layer drafts are written with from now on. It gives nil
// where nothing was measured since the last time.
func (f Folder) Settle() (*Look, error) {
	var taught []string
	var came result
	hadTaught, err := f.read(doneFile, &taught)
	if err != nil {
		return nil, err
	}
	hadCome, err := f.read(resultFile, &came)
	if err != nil || !hadTaught && !hadCome {
		return nil, err
	}
	had, err := f.Read()
	if err != nil {
		return nil, err
	}
	for _, id := range taught {
		had.Times[id]++
	}
	had.Taught += len(taught)
	var a asked
	if _, err := f.read(askedFile, &a); err != nil {
		return nil, err
	}
	a.Learn = slices.DeleteFunc(a.Learn, func(l stories.Lesson) bool { return slices.Contains(taught, l.Story) })
	was := had.Layer
	var look *Look
	if n := len(came.Best.Off); hadCome && n > 0 && len(came.Off[AsItCame]) == n && len(came.Looks) > 0 {
		if look, err = f.take(&had, came); err != nil {
			return nil, err
		}
		a.Used = had.Layer
	}
	had.Done = had.Done || look != nil && (came.Whole || look.Again)
	if err := f.keep(had); err != nil {
		return nil, err
	}
	if had.Done {
		err = f.remove(askedFile)
	} else if f.has(askedFile) {
		err = f.write(askedFile, a)
	}
	return look, errors.Join(err, f.tidy(had.Layer, was, look != nil && look.Again))
}

// take puts the layer that comes closest into use, by came, and gives what is to be
// read back of it.
func (f Folder) take(had *Learned, came result) (*Look, error) {
	look := Look{Brief: had.Of, At: f.Store.Now(), Stories: len(came.Best.Off), Lessons: had.Taught, Seconds: came.Seconds, GB: came.GB,
		Off: map[string]float64{JustTaught: mean(came.Best.Off)}}
	for which, off := range came.Off {
		look.Off[which] = mean(off)
	}
	for _, l := range came.Looks {
		look.On = append(look.On, mean(l.Off))
	}
	look.Uses = closest(came.Off[AsItCame], came.Off[InUse], came.Best.Off)
	look.Again = closer(came.Off[AsItCame], came.Looks[len(came.Looks)-1].Off)
	switch look.Uses {
	case AsItCame:
		had.Layer, had.Size = "", 0
	case JustTaught:
		had.Made++
		had.Layer = fmt.Sprintf("write-%d.gguf", had.Made)
		if err := f.Files.Rename(f.at(filepath.Base(came.Best.File)), f.at(had.Layer)); err != nil {
			return nil, err
		}
		had.Size = f.size(had.Layer)
	}
	if look.Again {
		had.Times = map[string]int{}
	}
	had.Looks = append(had.Looks, look)
	had.Looks = had.Looks[max(0, len(had.Looks)-looksKept):]
	return &look, nil
}

// closest says which layer drafts are written with, by how far off the model was
// with each on the same stories, used being nil where none is in use. That one stays
// unless another is closer.
func closest(none, used, now []float64) string {
	uses, off := InUse, used
	if len(used) == 0 || closer(none, used) {
		uses, off = AsItCame, none
	}
	if closer(now, off) {
		uses = JustTaught
	}
	return uses
}

// closer says whether a is less far off than b on the whole and on most of the
// stories, so one odd story changes nothing.
func closer(a, b []float64) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	most := 0
	for i := range a {
		if a[i] < b[i] {
			most++
		}
	}
	return mean(a) < mean(b) && 2*most > len(a)
}

func mean(v []float64) float64 {
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum / float64(max(len(v), 1))
}

// Preparer makes the lessons.
type Preparer struct {
	Folder
	// Editor makes a lesson, and may ask the models for that, once Turn gives it
	// the turn of one.
	Editor *stories.Editor
	Turn   func(context.Context) (func(), error)
}

// Left says whether a brief went out that nothing is prepared for yet.
func (f Folder) Left() (bool, error) {
	of, _, err := f.sent()
	if err != nil || of == "" {
		return false, err
	}
	had, err := f.Read()
	return err == nil && (had.Of != of || !had.Done && !f.has(askedFile)), err
}

// sent is the brief that went out last, and those before it, the newest first.
func (f Folder) sent() (last string, before []string, err error) {
	days, err := f.Store.BriefDays()
	if err != nil {
		return "", nil, err
	}
	for _, d := range slices.Backward(days) {
		switch {
		case !d.Out:
		case last == "":
			last = d.ID
		default:
			before = append(before, d.ID)
		}
	}
	return last, before, nil
}

// Prepare makes the lessons of the brief that went out last and those before it,
// and gives how many the model is to learn from. They lie in the folder until it
// has, and hold the words of pages, so the next brief's take their place.
func (p *Preparer) Prepare(ctx context.Context) (int, error) {
	of, before, err := p.sent()
	if err != nil || of == "" {
		return 0, err
	}
	had, err := p.Read()
	if err != nil {
		return 0, err
	}
	if len(had.Times) == 0 {
		// Nothing was learned, so whatever there is to go on from is of another
		// model.
		if err := p.removeAll(stateFiles); err != nil {
			return 0, err
		}
	}
	a := asked{Used: had.Layer}
	if a.Check, err = p.lessons(ctx, p.stories([]string{of}, nil)); err != nil {
		return 0, err
	}
	if a.Learn, err = p.lessons(ctx, p.stories(before, had.Times)); err != nil {
		return 0, err
	}
	had.Of, had.Done, had.Taught, had.Trial = of, len(a.Check) < fewest || len(a.Learn) == 0, 0, p.trial(append([]string{of}, before...))
	if had.Done {
		a.Learn, err = nil, p.remove(askedFile)
	} else if err = errors.Join(p.Files.MkdirAll(p.Dir, 0o700), p.remove(measuredFile), p.remove(doneFile), p.remove(resultFile)); err == nil {
		err = p.write(askedFile, a)
	}
	return len(a.Learn), errors.Join(err, p.keep(had))
}

// sentStory is a story and the brief it went out with.
type sentStory struct {
	store.Story
	brief store.Brief
}

// stories is the stories the briefs ids sent, those learned from least often
// first and then in the order of ids. A brief that cannot be read has none.
func (p *Preparer) stories(ids []string, times map[string]int) []sentStory {
	var out []sentStory
	for _, id := range ids {
		b, err := p.Store.Brief(id)
		if err != nil {
			continue
		}
		for _, s := range b.Ran() {
			out = append(out, sentStory{s, b})
		}
	}
	slices.SortStableFunc(out, func(a, b sentStory) int { return cmp.Compare(times[a.ID], times[b.ID]) })
	return out
}

// lessons is the lessons of the first of from that give one. A story whose asks fail
// is passed over, and only where none gave one that is a fault.
func (p *Preparer) lessons(ctx context.Context, from []sentStory) ([]stories.Lesson, error) {
	var out []stories.Lesson
	var wrong error
	for _, s := range from {
		if len(out) == lessonsMost {
			break
		}
		if !stories.Teaches(s.Story) {
			continue
		}
		give, err := p.Turn(ctx)
		if err != nil {
			return nil, err
		}
		lesson, err := p.lesson(ctx, s)
		give()
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case err == nil:
			out = append(out, lesson)
		case !errors.Is(err, stories.ErrNoLesson):
			wrong = fmt.Errorf("a story of %s: %w", s.brief.ID, err)
		}
	}
	if len(out) == 0 {
		return nil, wrong
	}
	return out, nil
}

func (p *Preparer) lesson(ctx context.Context, s sentStory) (stories.Lesson, error) {
	anew, err := p.Editor.Anew(ctx, s.brief.ID, s.Story)
	if err != nil {
		return stories.Lesson{}, err
	}
	return p.Editor.LessonOf(ctx, s.brief.ID, s.Story, anew, s.brief.Window.To, Letters)
}

func (f Folder) at(name string) string { return filepath.Join(f.Dir, name) }

func (f Folder) has(name string) bool {
	there, err := afero.Exists(f.Files, f.at(name))
	return err == nil && there
}

// read reads the file name into v, and says whether it was there. One that cannot
// be read is taken away, since evening.py writes it whole or not at all.
func (f Folder) read(name string, v any) (bool, error) {
	body, err := afero.ReadFile(f.Files, f.at(name))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return false, errors.Join(fmt.Errorf("%s: %w", name, err), f.remove(name))
	}
	return true, nil
}

func (f Folder) write(name string, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return fileio.WriteUnflushed(f.Files, f.at(name), body)
}

func (f Folder) keep(had Learned) error {
	body, err := json.Marshal(had)
	if err != nil {
		return err
	}
	return f.Store.KeepLearned(body)
}

func (f Folder) remove(name string) error {
	if err := f.Files.Remove(f.at(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (f Folder) removeAll(like string) error {
	paths, err := afero.Glob(f.Files, f.at(like))
	if err != nil {
		return err
	}
	var errs []error
	for _, path := range paths {
		errs = append(errs, f.remove(filepath.Base(path)))
	}
	return errors.Join(errs...)
}

// tidy takes away what a training left and the layers neither in use nor in use
// before, which a Write that began earlier may still ask for, and with again what a
// training would go on from.
func (f Folder) tidy(uses, was string, again bool) error {
	errs := []error{f.remove(doneFile), f.remove(resultFile), f.removeAll(taughtFiles)}
	layers, err := afero.Glob(f.Files, f.at("write-*.gguf"))
	errs = append(errs, err)
	for _, path := range layers {
		if name := filepath.Base(path); name != uses && name != was {
			errs = append(errs, f.remove(name))
		}
	}
	if again {
		errs = append(errs, f.removeAll(stateFiles))
	}
	return errors.Join(errs...)
}
