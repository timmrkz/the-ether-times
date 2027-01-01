package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/engine"
	"ethertimes/engine/fileio"
	"ethertimes/engine/runlog"
)

// The models the app runs on the Mac: the speech model, which Dictate
// hears with, the language model, which judges and drafts, and the
// embedding model, which groups items by meaning, and the reading model, which marks what
// answers a question. Settings lists them, says what this machine can hold, and downloads,
// removes and picks them. No model ships with the app, see
// docs/PACKAGING.md.

// SpeechModelView is one installable speech model as Settings sees it.
type SpeechModelView struct {
	engine.SpeechModel
	Installed bool `json:"installed"`
	// InUse marks the one the app hears with: the first one installed,
	// or the first one offered while none is.
	InUse    bool     `json:"inUse"`
	Standing Standing `json:"standing"`
}

// LanguageModelView is the same for a language model, and it says one
// thing more: whether this machine can hold it. A model runs from
// memory, and one that swaps answers in minutes rather than seconds.
type LanguageModelView struct {
	engine.LanguageModel
	Installed bool `json:"installed"`
	// Missing is the bytes still to download: all of it with its helper,
	// the helper alone, or 0. OnDisk is the bytes it takes now.
	Missing int64 `json:"missing"`
	OnDisk  int64 `json:"onDisk"`
	// HelperBytes is what its helper takes of OnDisk, and HelperNeeds the
	// memory it takes beside the model's Needs, or 0 without one, see
	// engine/helper.go.
	HelperBytes int64 `json:"helperBytes"`
	HelperNeeds int64 `json:"helperNeeds"`
	// Fit is "fits", "tight", "too big" or "unknown". See engine.Fit.
	Fit string `json:"fit"`
	// Recommended marks the largest model this machine can hold.
	Recommended bool `json:"recommended"`
	// InUse marks the one the app runs: the file the settings name, or
	// with none named the only one there is.
	InUse    bool     `json:"inUse"`
	Standing Standing `json:"standing"`
}

// SmallModelView is the embedding model or the reading model as Settings sees it. There
// is one of each, so it is in use whenever it is here.
type SmallModelView struct {
	engine.LanguageModel
	Installed bool `json:"installed"`
	// OnDisk is what it takes here, which for the reading model is half of its download.
	OnDisk   int64    `json:"onDisk"`
	InUse    bool     `json:"inUse"`
	Standing Standing `json:"standing"`
}

// Download is a model on its way.
type Download struct {
	// Kind is "speech", "language", "embedding" or "reading", Name the model's.
	Kind string `json:"kind"`
	Name string `json:"name"`
	// State is "running", "failed" or "stopped". A download that
	// finished is no download any more, its model is installed.
	State string `json:"state"`
	// Bytes is how much it fetches in all, as it was when it started: a
	// language model and then its helper are one download.
	Bytes int64 `json:"bytes"`
	// Fraction is how far it has come, from 0 to 1, or -1 when not known.
	Fraction float64 `json:"fraction"`
	// Remaining is the seconds left, or -1 when not known.
	Remaining float64 `json:"remaining"`
	// Said is the engine's line about it, like 1.2 GB of 5.2 GB.
	Said string `json:"said,omitempty"`
	// Error is why it failed.
	Error string `json:"error,omitempty"`
}

// ModelsState is everything Settings shows of the models.
type ModelsState struct {
	Speech   []SpeechModelView   `json:"speech"`
	Language []LanguageModelView `json:"language"`
	// Embedding is the one embedding model, in a list like the others.
	Embedding []SmallModelView `json:"embedding"`
	// Reading is the one reading model, which marks the words that answer a question of
	// research.
	Reading []SmallModelView `json:"reading"`
	// Memory is what this machine has, in bytes, or zero where it would
	// not say, so a model called too big stands next to the number.
	Memory int64 `json:"memory"`
	// HasServer is true when llama-server can be found and run.
	HasServer bool `json:"hasServer"`
	// Downloads are the models on their way, or that stopped on it.
	Downloads []Download `json:"downloads"`
	// ModelsDir is where the models are kept, and Home the person's home
	// folder, so the interface writes every path the one way.
	ModelsDir string `json:"modelsDir"`
	Home      string `json:"home"`
}

// Models reports the models, and has the setup looked at with them, so the
// dot on Settings never says another thing than the rows Settings draws from
// this, also of a model that came or went outside the app.
func (s *EtherTimes) Models() ModelsState {
	s.lookAtSetup()
	return s.modelsNow()
}

// modelsNow is how the models stand. It reads, it never changes anything.
func (s *EtherTimes) modelsNow() ModelsState {
	settings := s.store.Settings()
	dir := engine.ModelsDir()
	state := ModelsState{ModelsDir: dir, Memory: engine.MachineMemory(),
		Speech: []SpeechModelView{}, Language: []LanguageModelView{},
		HasServer: s.store.machine.HasLlamaServer(), Downloads: s.downloads.list()}
	state.Home, _ = os.UserHomeDir()

	for _, m := range engine.SpeechModels() {
		state.Speech = append(state.Speech, SpeechModelView{SpeechModel: m, Installed: m.Installed(dir)})
	}
	inUse := slices.IndexFunc(state.Speech, func(m SpeechModelView) bool { return m.Installed })
	if inUse < 0 && len(state.Speech) > 0 {
		inUse = 0
	}
	opts := settings.options()
	for i := range state.Speech {
		state.Speech[i].InUse = i == inUse
		check := Check{OK: true}
		if i == inUse {
			check = speechCheck(opts)
		}
		state.Speech[i].Standing = speechStanding(check, settings.ASRModel != "", state.Speech[i].Installed)
	}

	best, hasBest := engine.RecommendedFor(state.Memory)
	using := modelInUse(settings)
	language := languageCheck(opts)
	for _, m := range engine.LanguageModels() {
		view := LanguageModelView{LanguageModel: m, Installed: m.Installed(dir),
			Missing: s.store.machine.Missing(m, dir), OnDisk: m.OnDisk(dir), HelperBytes: m.HelperOnDisk(dir),
			HelperNeeds: s.store.machine.HelperNeeds(m, dir),
			Fit:         string(m.FitsIn(state.Memory)),
			Recommended: hasBest && m.Name == best.Name, InUse: using == m.Name}
		view.Standing = hereStanding(view.Installed, view.InUse, language, state.HasServer, view.Missing > 0)
		state.Language = append(state.Language, view)
	}
	small := func(m engine.LanguageModel, dir string) []SmallModelView {
		installed := m.Installed(dir)
		return []SmallModelView{{LanguageModel: m, Installed: installed, OnDisk: m.OnDisk(dir), InUse: true,
			Standing: hereStanding(installed, true, Check{OK: true}, state.HasServer, false)}}
	}
	state.Embedding = small(engine.EmbeddingModel(), engine.EmbeddingDir())
	state.Reading = small(engine.ReadingModel(), engine.ReadingDir())
	return state
}

// modelInUse is the name of the language model the app runs: the file
// the settings name, or with none named the only one in the models
// folder, or none.
func modelInUse(settings Settings) string {
	if settings.LLMModel != "" {
		return filepath.Base(settings.LLMModel)
	}
	if found := engine.LocalModelFiles(engine.ModelsDir()); len(found) == 1 {
		return filepath.Base(found[0])
	}
	return ""
}

// downloads are the models on their way, one of each kind at a time,
// since two would write over each other's part files.
type downloads struct {
	mu    sync.Mutex
	items []Download
	stop  map[string]context.CancelFunc
	// changed is told whenever a download moves on or ends.
	changed func()
}

// list is a copy of the downloads.
func (d *downloads) list() []Download {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]Download{}, d.items...)
}

// note changes the download of kind and tells the window.
func (d *downloads) note(kind string, change func(*Download)) {
	d.mu.Lock()
	for i := range d.items {
		if d.items[i].Kind == kind {
			change(&d.items[i])
		}
	}
	d.mu.Unlock()
	if d.changed != nil {
		d.changed()
	}
}

// forget drops the downloads of kind that ended.
func (d *downloads) forget(kind string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.items = slices.DeleteFunc(d.items, func(dl Download) bool { return dl.Kind == kind && dl.State != "running" })
}

// start begins the download of a model of kind, unless one of that kind
// is running, of bytes bytes in all, and runs fetch on a goroutine of its own. A panic in it
// fails the download and nothing else.
func (d *downloads) start(kind, name string, bytes int64, fetch func(ctx context.Context, log *runlog.Log) error, done func()) error {
	d.mu.Lock()
	for _, dl := range d.items {
		if dl.Kind == kind && dl.State == "running" {
			d.mu.Unlock()
			return fmt.Errorf("a %s model is being downloaded. Try again once that is done", kind)
		}
	}
	d.items = slices.DeleteFunc(d.items, func(dl Download) bool { return dl.Kind == kind })
	d.items = append(d.items, Download{Kind: kind, Name: name, State: "running", Bytes: bytes, Fraction: runlog.Unknown, Remaining: runlog.Unknown})
	ctx, cancel := context.WithCancel(context.Background())
	if d.stop == nil {
		d.stop = map[string]context.CancelFunc{}
	}
	d.stop[kind] = cancel
	d.mu.Unlock()
	if d.changed != nil {
		d.changed()
	}

	log := engineLog("models")
	log.SetSink(func(ev runlog.Event) {
		if ev.Kind != runlog.EventProgress {
			return
		}
		d.note(kind, func(dl *Download) { dl.Fraction, dl.Remaining, dl.Said = ev.Fraction, ev.Remaining, ev.Text })
	})
	go func() {
		var err error
		defer func() {
			if v := recover(); v != nil {
				theLog.line(zerolog.ErrorLevel, "models").Interface("panic", v).Msg("a download stopped unexpectedly")
				err = fmt.Errorf("the download stopped unexpectedly: %v", v)
			}
			cancel()
			d.end(kind, err)
			if done != nil {
				done()
			}
		}()
		err = fetch(ctx, log)
	}()
	return nil
}

// end is a download over: gone once its model is here, kept as stopped
// or failed otherwise, so Settings says so where the download was.
func (d *downloads) end(kind string, err error) {
	var failed Download
	d.mu.Lock()
	delete(d.stop, kind)
	d.items = slices.DeleteFunc(d.items, func(dl Download) bool {
		return dl.Kind == kind && err == nil
	})
	for i := range d.items {
		if d.items[i].Kind != kind {
			continue
		}
		switch {
		case errors.Is(err, engine.ErrCancelled):
			d.items[i].State = "stopped"
		default:
			d.items[i].State, d.items[i].Error = "failed", err.Error()
			failed = d.items[i]
		}
	}
	d.mu.Unlock()
	// Settings says why where the download was, and the log keeps it too,
	// so a report of a problem holds it. The download's own log goes to
	// its row alone, see start.
	if failed.State == "failed" {
		theLog.line(zerolog.WarnLevel, "models").Str("model", failed.Name).
			Str("error", failed.Error).Msg("a download failed")
	}
	if d.changed != nil {
		d.changed()
	}
}

// cancel stops the download of kind, if one runs.
func (d *downloads) cancel(kind string) {
	d.mu.Lock()
	stop := d.stop[kind]
	d.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// running says whether a model of kind is on its way.
func (d *downloads) running(kind string) bool {
	return slices.ContainsFunc(d.list(), func(dl Download) bool { return dl.Kind == kind && dl.State == "running" })
}

// The kinds of model.
const (
	kindSpeech    = "speech"
	kindLanguage  = "language"
	kindEmbedding = "embedding"
	kindReading   = "reading"
)

// InstallSpeechModel downloads a speech model's files and checks each,
// in the background. Settings follows it on the models event.
func (s *EtherTimes) InstallSpeechModel(name string) error {
	model, ok := engine.SpeechModelByName(name)
	if !ok {
		return fmt.Errorf("there is no speech model called %s", name)
	}
	if model.Installed(engine.ModelsDir()) {
		return fmt.Errorf("%s is already installed", model.Title)
	}
	install := s.installSpeech
	if install == nil {
		install = (*engine.Machine).InstallSpeechModel
	}
	return s.downloads.start(kindSpeech, model.Name, model.Download, func(ctx context.Context, log *runlog.Log) error {
		return install(s.store.machine, ctx, log, model, engine.ModelsDir())
	}, s.keeping.ask)
}

// InstallLanguageModel downloads what is missing of a language model in the
// background: the model and its helper, or the helper alone. A
// model the machine cannot hold is still installable: Settings says what
// it thinks before the download rather than refusing after it.
func (s *EtherTimes) InstallLanguageModel(name string) error {
	model, ok := engine.LanguageModelByName(name)
	if !ok {
		return fmt.Errorf("there is no language model called %s", name)
	}
	here := model.Installed(engine.ModelsDir())
	missing := s.store.machine.Missing(model, engine.ModelsDir())
	if missing == 0 {
		return fmt.Errorf("%s is already installed", model.Title)
	}
	// The model in use before this one arrives stays in use, so a second
	// model never leaves the app with two and no choice between them.
	before := modelInUse(s.store.Settings())
	install := s.installLanguage
	if install == nil {
		install = (*engine.Machine).InstallLanguageModel
	}
	return s.downloads.start(kindLanguage, model.Name, missing, func(ctx context.Context, log *runlog.Log) error {
		err := install(s.store.machine, ctx, log, model, engine.ModelsDir())
		if here {
			return err
		}
		// A model whose helper did not come is here all the same.
		if !model.Installed(engine.ModelsDir()) {
			return err
		}
		return errors.Join(err, s.keepInUse(before))
	}, s.keeping.ask)
}

// RemoveHelper takes the helper of a language model off the machine and
// leaves the model, which answers as well without it, only slower.
func (s *EtherTimes) RemoveHelper(name string) error {
	model, ok := engine.LanguageModelByName(name)
	if !ok || model.Helper == nil {
		return fmt.Errorf("there is no helper of a language model called %s", name)
	}
	if s.downloads.running(kindLanguage) {
		return fmt.Errorf("a model is being downloaded. Remove the helper once that is done")
	}
	// The model is loaded again without it, and kept as before.
	defer s.keeping.ask()
	defer s.tellModels()
	return s.store.machine.RemoveHelper(model, engine.ModelsDir())
}

// InstallEmbeddingModel downloads the embedding model in the
// background, into a folder of its own, see engine.EmbeddingDir. The next
// collection groups by meaning with it.
func (s *EtherTimes) InstallEmbeddingModel(name string) error {
	return s.installSmall(kindEmbedding, name, engine.EmbeddingModel(), engine.EmbeddingDir())
}

// RemoveEmbeddingModel takes the embedding model off the machine. Nothing is
// collected until one is back, see setup.go.
func (s *EtherTimes) RemoveEmbeddingModel(name string) error {
	return s.removeSmall(kindEmbedding, name, engine.EmbeddingModel(), engine.EmbeddingDir())
}

// InstallReadingModel downloads the reading model in the background, into a folder of its
// own, see engine.ReadingDir. The next research reads with it.
func (s *EtherTimes) InstallReadingModel(name string) error {
	return s.installSmall(kindReading, name, engine.ReadingModel(), engine.ReadingDir())
}

// RemoveReadingModel takes the reading model off the machine. Nothing is researched until
// it is back, see setup.go.
func (s *EtherTimes) RemoveReadingModel(name string) error {
	return s.removeSmall(kindReading, name, engine.ReadingModel(), engine.ReadingDir())
}

// installSmall downloads model, the one of its kind, into dir in the background.
func (s *EtherTimes) installSmall(kind, name string, model engine.LanguageModel, dir string) error {
	if name != model.Name {
		return fmt.Errorf("there is no %s model called %s", kind, name)
	}
	if model.Installed(dir) {
		return fmt.Errorf("%s is already installed", model.Title)
	}
	install := s.installLanguage
	if install == nil {
		install = (*engine.Machine).InstallLanguageModel
	}
	return s.downloads.start(kind, model.Name, model.Download, func(ctx context.Context, log *runlog.Log) error {
		return install(s.store.machine, ctx, log, model, dir)
	}, s.tellModels)
}

// removeSmall takes model, the one of its kind, out of dir.
func (s *EtherTimes) removeSmall(kind, name string, model engine.LanguageModel, dir string) error {
	if name != model.Name {
		return fmt.Errorf("there is no %s model called %s", kind, name)
	}
	if s.downloads.running(kind) {
		return fmt.Errorf("the %s model is being downloaded. Remove it once that is done", kind)
	}
	defer s.tellModels()
	return engine.RemoveLanguageModel(model, dir)
}

// CancelDownload stops the download of a model of kind, speech,
// language, embedding or reading. What arrived stays, and the next download carries on from it.
func (s *EtherTimes) CancelDownload(kind string) { s.downloads.cancel(kind) }

// keepInUse names the model that was in use before an install, when the
// settings name none.
func (s *EtherTimes) keepInUse(before string) error {
	if before == "" {
		return nil
	}
	return s.store.UpdateSettings(func(set *Settings) {
		if set.LLMModel == "" {
			set.LLMModel = filepath.Join(engine.ModelsDir(), before)
		}
	})
}

// UseLanguageModel makes an installed model, or one still to download,
// the one the app runs, and gives back the file the settings now name.
func (s *EtherTimes) UseLanguageModel(name string) (string, error) {
	model, ok := engine.LanguageModelByName(name)
	if !ok {
		return "", fmt.Errorf("there is no language model called %s", name)
	}
	path := filepath.Join(engine.ModelsDir(), model.Name)
	err := s.store.UpdateSettings(func(set *Settings) { set.LLMModel = path })
	// The download of a helper that failed is over with the pick, as in the
	// window.
	s.downloads.forget(kindLanguage)
	s.lookAtSetup()
	s.laboratory.picked()
	return path, err
}

// RemoveLanguageModel takes a model off the machine, to give its room
// back. If it was the one named in the settings, they no longer name it.
func (s *EtherTimes) RemoveLanguageModel(name string) error {
	model, ok := engine.LanguageModelByName(name)
	if !ok {
		return fmt.Errorf("there is no language model called %s", name)
	}
	if s.downloads.running(kindLanguage) {
		return fmt.Errorf("a model is being downloaded. Remove %s once that is done", model.Title)
	}
	// The model kept loaded maps its file. It is given up first, and the
	// settings changed below have the model that is left kept again.
	s.store.machine.KeepNone()
	if err := engine.RemoveLanguageModel(model, engine.ModelsDir()); err != nil {
		s.keeping.ask()
		return err
	}
	defer s.tellModels()
	return s.store.UpdateSettings(func(set *Settings) {
		if set.LLMModel != "" && filepath.Base(set.LLMModel) == model.Name {
			set.LLMModel = ""
		}
	})
}

// RemoveSpeechModel takes a speech model off the machine.
func (s *EtherTimes) RemoveSpeechModel(name string) error {
	model, ok := engine.SpeechModelByName(name)
	if !ok {
		return fmt.Errorf("there is no speech model called %s", name)
	}
	if s.downloads.running(kindSpeech) {
		return fmt.Errorf("a model is being downloaded. Remove %s once that is done", model.Title)
	}
	s.store.machine.KeepNoSpeech()
	defer s.keeping.ask()
	defer s.tellModels()
	return engine.RemoveSpeechModel(model, engine.ModelsDir())
}

// tellModels sends the models to the window after a change it did not
// make by a download.
func (s *EtherTimes) tellModels() {
	if s.downloads.changed != nil {
		s.downloads.changed()
	}
}

// Check is one line of what Settings says about a model.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// speechCheck says whether the speech model is where the settings say
// it is, or in the models folder when they name none.
func speechCheck(opts engine.Options) Check {
	dir := opts.ASRModel
	if dir == "" {
		dir = engine.DefaultModelDir()
	}
	speech := Check{Name: "Speech model", Detail: dir}
	speech.OK = engine.SpeechModelReady(dir)
	if !speech.OK {
		speech.Detail = "not found in " + dir
	}
	return speech
}

// languageCheck says whether the language model is ready, from the
// settings and the models folder alone.
func languageCheck(opts engine.Options) Check {
	lm := Check{Name: "Language model"}
	model := opts.LLMModel
	if model == "" {
		switch found := engine.LocalModelFiles(engine.ModelsDir()); len(found) {
		case 0:
			lm.Detail = "None is installed. Download one under Language model."
		case 1:
			model = found[0]
		default:
			lm.Detail = fmt.Sprintf("%d are installed and none is in use. Choose one under Language model.", len(found))
		}
	}
	if model != "" {
		lm.OK = fileio.IsFile(afero.NewOsFs(), model)
		lm.Detail = model
		if known, ok := engine.LanguageModelByName(filepath.Base(model)); !lm.OK && ok {
			lm.Detail = known.Title + " is not downloaded yet."
		}
	}
	return lm
}
