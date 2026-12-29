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
// It takes three steps, since a training needs the memory the models of the app
// are in, for ten minutes and more, and the user quits the app minutes after a
// brief is out:
//
//  1. Prepare makes the lessons once a brief is out, while the models are there.
//  2. The app starts evening.py as it is quit, see training, which writes down what
//     it learned every few lessons and ends when the app is opened again.
//  3. Settle takes in what it came to as the app opens, a matter of reading a file,
//     and says which layer drafts are written with from then on.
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
	// usually is how many lessons a brief is followed by, some ten minutes of the
	// user's Mac, and most how many while stories are left that it never learned
	// from. A brief sends about eight, so it is those and twice as many from
	// before, lest it forgets them.
	usually, most = 24, 96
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
	Of    string `json:"of,omitempty"`
	Done  bool   `json:"done,omitempty"`
	Looks []Look `json:"looks,omitempty"`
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
	if err != nil || had.Layer == "" || !f.has(had.Layer) {
		return ""
	}
	return f.at(had.Layer)
}

// asked is what evening.py reads: the lessons, the stories it is measured on, the
// layer in use and how far off the model was on those with it and without, where
// that was measured before.
type asked struct {
	Learn []stories.Lesson     `json:"learn"`
	Check []stories.Lesson     `json:"check"`
	Used  string               `json:"used"`
	Off   map[string][]float64 `json:"off"`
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
	Lessons int                  `json:"lessons"`
	Seconds float64              `json:"seconds"`
	GB      float64              `json:"gb"`
}

// The files between the app and evening.py: what it is asked, the stories it
// learned from for good and what it came to. going is there from the app's end to
// its next start, and evening.py ends once it is gone. The last two are the layers
// it made and what it goes on from.
const (
	askedFile, doneFile, resultFile, going = "asked.json", "done.json", "result.json", "going"
	taughtFiles, stateFiles                = "now-*.gguf", "state*"
)

// Waits says whether lessons lie ready for a training of this model.
func (f Folder) Waits() bool {
	had, err := f.Read()
	return err == nil && had.Of != "" && !had.Done && f.has(askedFile)
}

// Begin lets a training go on until Settle.
func (f Folder) Begin() error { return fileio.WriteUnflushed(f.Files, f.at(going), nil) }

// Settle ends a training still going and takes in what it came to: which stories
// it learned from, and which layer drafts are written with from now on. It gives
// nil where nothing was measured since the last time.
func (f Folder) Settle() (*Look, error) {
	if err := f.remove(going); err != nil {
		return nil, err
	}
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
	var a asked
	if _, err := f.read(askedFile, &a); err != nil {
		return nil, err
	}
	a.Learn = slices.DeleteFunc(a.Learn, func(l stories.Lesson) bool { return slices.Contains(taught, l.Story) })
	var look *Look
	if n := len(came.Best.Off); hadCome && n > 0 && len(came.Off[AsItCame]) == n && len(came.Looks) > 0 {
		if look, err = f.take(&had, came); err != nil {
			return nil, err
		}
		a.Used, a.Off = had.Layer, map[string][]float64{AsItCame: came.Off[AsItCame]}
		if used := map[string][]float64{InUse: came.Off[InUse], JustTaught: came.Best.Off}[look.Uses]; used != nil {
			a.Off[InUse] = used
		}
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
	return look, errors.Join(err, f.tidy(had.Layer, look != nil && look.Again))
}

// take puts the layer that comes closest into use, by came, and gives what is to be
// read back of it.
func (f Folder) take(had *Learned, came result) (*Look, error) {
	look := Look{Brief: had.Of, At: f.Store.Now(), Stories: len(came.Best.Off), Lessons: came.Lessons, Seconds: came.Seconds, GB: came.GB,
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
		had.Layer = ""
	case JustTaught:
		had.Made++
		had.Layer = fmt.Sprintf("write-%d.gguf", had.Made)
		if err := f.Files.Rename(f.at(filepath.Base(came.Best.File)), f.at(had.Layer)); err != nil {
			return nil, err
		}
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
	from := p.stories(before, had.Times)
	fresh := 0
	for _, s := range from {
		if had.Times[s.ID] == 0 && stories.Teaches(s.Story) {
			fresh++
		}
	}
	a := asked{Used: had.Layer}
	if a.Check, err = p.lessons(ctx, p.stories([]string{of}, nil), usually); err != nil {
		return 0, err
	}
	if a.Learn, err = p.lessons(ctx, from, min(max(fresh, usually), most)); err != nil {
		return 0, err
	}
	had.Of, had.Done = of, len(a.Check) < fewest || len(a.Learn) == 0
	if had.Done {
		a.Learn, err = nil, p.remove(askedFile)
	} else if err = p.Files.MkdirAll(p.Dir, 0o700); err == nil {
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

// lessons is the lessons of the first of from that give one, most at most.
func (p *Preparer) lessons(ctx context.Context, from []sentStory, most int) ([]stories.Lesson, error) {
	var out []stories.Lesson
	for _, s := range from {
		if len(out) == most {
			break
		}
		if !stories.Teaches(s.Story) {
			continue
		}
		give, err := p.Turn(ctx)
		if err != nil {
			return nil, err
		}
		anew, err := p.Editor.Anew(ctx, s.brief.ID, s.Story)
		give()
		if err != nil {
			return nil, fmt.Errorf("a story of %s: %w", s.brief.ID, err)
		}
		lesson, err := p.Editor.LessonOf(s.brief.ID, s.Story, anew, s.brief.Window.To, Letters)
		if errors.Is(err, stories.ErrNoLesson) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, lesson)
	}
	return out, nil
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

// tidy takes away what a training left and the layers no longer in use, and with
// again what it would go on from.
func (f Folder) tidy(uses string, again bool) error {
	errs := []error{f.remove(doneFile), f.remove(resultFile), f.removeAll(taughtFiles)}
	layers, err := afero.Glob(f.Files, f.at("write-*.gguf"))
	errs = append(errs, err)
	for _, path := range layers {
		if name := filepath.Base(path); name != uses {
			errs = append(errs, f.remove(name))
		}
	}
	if again {
		errs = append(errs, f.removeAll(stateFiles))
	}
	return errors.Join(errs...)
}
