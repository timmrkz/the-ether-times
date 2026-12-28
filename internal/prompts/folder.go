package prompts

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"

	"github.com/spf13/afero"
)

// Folder is the app's folder as a test reads it: the settings, the sources
// and the briefs, taken into memory once. Nothing is ever written where they
// came from.
type Folder struct {
	// Bare says a report did not say what Settings says to the language
	// model, so the questions are made of what the app comes with.
	Bare bool
	// Model is the language model picked in Settings, empty for none.
	Model  string
	main   []byte
	briefs []store.Brief
	// pages is the pages research read, by their brief and then the story,
	// which Write is asked with whole.
	pages map[string]map[string][]store.ResearchPage
	// log is the lines of the decision log, nil without one, and app names
	// the stories it says the app took into a brief by itself.
	log []store.Decision
	app map[string]bool
	// reworded is the items Reword gave other words.
	reworded map[string]bool
}

// Reworded is what a source would write of an item now. An empty one stays as
// the item has it.
type Reworded struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// Reword gives items what a source would write of them now, by their IDs, so
// a change to what goes into a prompt is tested as one to the prompt is. Pick
// then takes only stories holding one, since both versions are asked the same
// about any other. It says which IDs no brief holds, since a test of those
// would say nothing.
func (f *Folder) Reword(texts map[string]Reworded) error {
	f.reworded = map[string]bool{}
	for i := range f.briefs {
		items := f.briefs[i].Items
		for j := range items {
			if text, ok := texts[items[j].ID]; ok {
				items[j].Title = cmp.Or(text.Title, items[j].Title)
				items[j].Text = cmp.Or(text.Text, items[j].Text)
				f.reworded[items[j].ID] = true
			}
		}
	}
	for id := range texts {
		if !f.reworded[id] {
			return fmt.Errorf("no brief holds the item %s", id)
		}
	}
	return nil
}

// Read reads the app's folder, or a report of a problem, from files. A
// report by a build from before this test does not say what Settings said to
// the language model, and is read with what the app came with.
func Read(files fs.FS) (*Folder, error) {
	f := &Folder{}
	raw, err := fs.ReadFile(files, store.FileName)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		var picked struct {
			Model string `json:"language_model"`
		}
		if err := json.Unmarshal(raw, &picked); err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", store.FileName, err)
		}
		f.main, f.Model = raw, picked.Model
		if err := f.readPages(files, store.BriefsDir+"/*/pages/*.json", func(name string) string { return path.Base(path.Dir(path.Dir(name))) }); err != nil {
			return nil, err
		}
		return f, f.read(files, store.BriefsDir+"/*/"+store.BriefFile)
	}
	// A report is one folder in a zip.
	if in, _ := fs.Glob(files, "*/settings.json"); len(in) == 1 {
		sub, err := fs.Sub(files, path.Dir(in[0]))
		if err != nil {
			return nil, err
		}
		files = sub
	}
	if raw, err = fs.ReadFile(files, "settings.json"); err != nil {
		return nil, errors.New("there is neither the app's folder nor a report of a problem there")
	}
	var said struct {
		Model    string                     `json:"llmModel"`
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(raw, &said); err != nil {
		return nil, fmt.Errorf("the report's settings cannot be read: %w", err)
	}
	var from struct {
		Sources []*store.Source `json:"sources"`
		Tags    store.Tags      `json:"tags"`
	}
	if raw, err = fs.ReadFile(files, "sources.json"); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &from); err != nil {
		return nil, fmt.Errorf("the report's sources cannot be read: %w", err)
	}
	f.Model, f.Bare = said.Model, said.Settings == nil
	d := store.Data{Version: store.Version, Sources: from.Sources, Tags: from.Tags, Settings: map[string]store.SettingValue{}}
	for key, value := range said.Settings {
		d.Settings[key] = store.SettingValue{Value: value}
	}
	if f.main, err = json.Marshal(d); err != nil {
		return nil, err
	}
	if err := f.readPages(files, "pages/*/*.json", func(name string) string { return path.Base(path.Dir(name)) }); err != nil {
		return nil, err
	}
	return f, f.read(files, "briefs/*.json")
}

// readPages takes in the pages research read from the files that match pattern,
// one for each story, briefOf giving the brief of one by its name. A file that
// cannot be read as pages is left out, as the app leaves it out. A report holds
// those of its last briefs alone.
func (f *Folder) readPages(files fs.FS, pattern string, briefOf func(name string) string) error {
	names, err := fs.Glob(files, pattern)
	if err != nil {
		return err
	}
	f.pages = map[string]map[string][]store.ResearchPage{}
	for _, name := range names {
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		var pages []store.ResearchPage
		if json.Unmarshal(raw, &pages) != nil {
			continue
		}
		brief := briefOf(name)
		if f.pages[brief] == nil {
			f.pages[brief] = map[string][]store.ResearchPage{}
		}
		f.pages[brief][strings.TrimSuffix(path.Base(name), ".json")] = pages
	}
	return nil
}

// read takes in the briefs whose files match pattern, the oldest first, and
// the decision log. A brief or a line that cannot be read is left out, as the
// app leaves it out.
func (f *Folder) read(files fs.FS, pattern string) error {
	names, err := fs.Glob(files, pattern)
	if err != nil {
		return err
	}
	for _, name := range names {
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		var b store.Brief
		if json.Unmarshal(raw, &b) == nil && b.ID != "" {
			f.briefs = append(f.briefs, b)
		}
	}
	slices.SortStableFunc(f.briefs, func(a, b store.Brief) int { return a.Window.To.Compare(b.Window.To) })
	raw, err := fs.ReadFile(files, store.DecisionsName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	f.log = []store.Decision{}
	for line := range bytes.Lines(raw) {
		var d store.Decision
		if json.Unmarshal(line, &d) == nil {
			f.log = append(f.log, d)
		}
	}
	f.app = stories.AppsPicks(f.briefs, f.log)
	return nil
}

// Before is the app's folder as it stood before the user did anything with
// the brief id: no later brief, and in its own nothing decided, drafted or
// typed on any story, so no answer is read off what they did. Their notes
// stay, since a note is what Write is asked with. It is a store of its own
// in memory, on the day of the brief, and what is written into it is gone
// with it.
func (f *Folder) Before(id string) (*store.Store, error) {
	files, now := afero.NewMemMapFs(), time.Time{}
	if err := afero.WriteFile(files, path.Join(dir, store.FileName), f.main, 0o600); err != nil {
		return nil, err
	}
	at := slices.IndexFunc(f.briefs, func(b store.Brief) bool { return b.ID == id })
	if at < 0 {
		return nil, fmt.Errorf("%s: there is no such brief", id)
	}
	in := map[string]bool{}
	for _, s := range f.briefs[at].Stories {
		in[s.ID] = true
	}
	for i, b := range f.briefs[:at+1] {
		if i == at {
			now = b.Window.To
			b.Order, b.Hand, b.Note, b.Title = []string{}, nil, "", ""
			b.Post, b.Step, b.Link, b.Substack, b.Stopped = "", "", "", "", false
			b.SendAt, b.Sent, b.Copied, b.Threads, b.Checks = time.Time{}, nil, nil, nil, nil
		}
		// A story queued in an earlier brief may hold the very words it went
		// out with in this one.
		b.Stories = slices.Clone(b.Stories)
		for j, s := range b.Stories {
			if in[s.ID] && !(i < at && b.Out() && slices.Contains(b.Order, s.ID)) {
				b.Stories[j] = undecided(s)
			}
		}
		raw, err := json.Marshal(b)
		if err != nil {
			return nil, err
		}
		if err := afero.WriteFile(files, path.Join(dir, store.BriefsDir, b.ID, store.BriefFile), raw, 0o600); err != nil {
			return nil, err
		}
	}
	if err := afero.WriteFile(files, path.Join(dir, store.DecisionsName), f.logBefore(at), 0o600); err != nil {
		return nil, err
	}
	st, err := store.Open(files, dir, func() time.Time { return now })
	if err != nil {
		return nil, err
	}
	for _, b := range f.briefs[:at+1] {
		for story, pages := range f.pages[b.ID] {
			if err := st.AddPages(b.ID, story, pages); err != nil {
				return nil, err
			}
		}
	}
	return st, nil
}

// logBefore is the lines of the decision log about the briefs before the one
// at at, whose own say what the user did.
func (f *Folder) logBefore(at int) []byte {
	earlier := map[string]bool{}
	for _, b := range f.briefs[:at] {
		earlier[b.ID] = true
	}
	var out bytes.Buffer
	for _, d := range f.log {
		if earlier[d.Brief] {
			line, err := json.Marshal(d)
			if err != nil {
				continue
			}
			out.Write(append(line, '\n'))
		}
	}
	return out.Bytes()
}

// dir is where the app's folder is in memory.
const dir = "/app"

// undecided is s before anything was done with it.
func undecided(s store.Story) store.Story {
	s.State, s.Done, s.QueuedOn, s.Default = "", false, "", ""
	s.Drafts, s.HandEdit, s.EditOf, s.Edits = nil, nil, nil, nil
	s.Round, s.Picked, s.Mine = 0, 0, false
	return s
}

// sent is the briefs that went out, the newest first.
func (f *Folder) sent() []store.Brief {
	var out []store.Brief
	for _, b := range slices.Backward(f.briefs) {
		if b.Out() {
			out = append(out, b)
		}
	}
	return out
}

// Says is what the folder holds, in a few words.
func (f *Folder) Says() string {
	sent := f.sent()
	if len(sent) == 0 {
		return fmt.Sprintf("%d briefs, none of them sent", len(f.briefs))
	}
	return fmt.Sprintf("%d briefs, %d of them sent, %s to %s", len(f.briefs), len(sent), sent[len(sent)-1].ID, sent[0].ID)
}
