package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/asr"
	"ethertimes/engine"
	"ethertimes/engine/fileio"
	"ethertimes/internal/keys"
	istore "ethertimes/internal/store"
)

// Settings are the models the app runs, as the settings screen edits
// them. Empty paths mean the models in the models folder. What the brief
// and the editor take, the budgets and the keys are kept apart, see
// EditorSettings, Budgets and Keys.
type Settings struct {
	// LLMModel is the language model's file, ASRModel the speech model's
	// folder.
	LLMModel string `json:"llmModel"`
	ASRModel string `json:"asrModel"`
}

// options turns the settings into what the engine takes.
func (s Settings) options() engine.Options {
	return engine.Options{LLMModel: s.LLMModel, ASRModel: s.ASRModel}
}

// store is the app's folder as the app uses it: ethertimes.json, the
// briefs and the decision log through internal/store, the keys
// through internal/keys, and the small files of updating beside them.
// Plain files, no database.
type store struct {
	dir string
	// files is where everything is read and written, the real disk in the
	// app and memory in a test. See engine/files.go.
	files afero.Fs
	data  *istore.Store
	keys  *keys.Keys
	// machine is what every engine the app makes shares for as long as
	// the app runs, see engine.Machine.
	machine *engine.Machine
	// mu keeps one writer at a time on the small files, see save.
	mu sync.Mutex
	// changed is told when the models in the settings change, so the
	// ones they name are kept loaded, see keep.go.
	changed func()
	// standIns, when a test sets it, readies every engine the app makes
	// on this store with a stand-in speech model, see listen.go.
	standIns func(*engine.Engine, *engine.Options)
}

// appStore is the store the app runs on, in the app's folder on the
// real disk, on a machine that reaches the network.
func appStore() (*store, error) {
	st, err := openStoreIn(afero.NewOsFs(), appFolder(), time.Now)
	if err != nil {
		return nil, err
	}
	st.machine.UseSystem()
	return st, nil
}

// openStoreIn is the store whose files are in dir, with everything read
// and written through files, its days told by now.
func openStoreIn(files afero.Fs, dir string, now func() time.Time) (*store, error) {
	data, err := istore.Open(files, dir, now)
	if err != nil {
		return nil, err
	}
	machine := engine.NewMachine(files)
	machine.Said = theLog.said
	data.Decisions().Tell(theLog.kept)
	st := &store{dir: dir, files: files, data: data, machine: machine,
		keys: keys.New(files, dir, theLog.slog("keys", zerolog.InfoLevel))}
	machine.Learned = func(model string) string { return st.layers(model).Layer() }
	return st, nil
}

// load reads one of the small files of the app's folder into into, and
// leaves it as it is when the file is not there or cannot be read.
func (s *store) load(name string, into any) {
	data, err := afero.ReadFile(s.files, filepath.Join(s.dir, name))
	if err == nil {
		_ = json.Unmarshal(data, into)
	}
}

// save writes one of the small files whole and flushed, so a crash never
// leaves it half written.
func (s *store) save(name string, value any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.files.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	body, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return fileio.WriteAtomic(s.files, filepath.Join(s.dir, name), body)
}

// Settings are the models the settings name.
func (s *store) Settings() Settings {
	var v Settings
	s.data.Read(func(d *istore.Data) {
		v = Settings{LLMModel: d.LanguageModel, ASRModel: d.SpeechModel}
	})
	return v
}

// UpdateSettings changes the models in one step, read, change and write,
// under the store's lock, so two changes at once never undo each other.
func (s *store) UpdateSettings(change func(*Settings)) error {
	err := s.data.Update(func(d *istore.Data) error {
		v := Settings{LLMModel: d.LanguageModel, ASRModel: d.SpeechModel}
		change(&v)
		d.LanguageModel, d.SpeechModel = v.LLMModel, v.ASRModel
		return nil
	})
	if err == nil && s.changed != nil {
		s.changed()
	}
	return err
}

// GetSettings returns the models the settings name.
func (s *EtherTimes) GetSettings() Settings { return s.store.Settings() }

// SaveSettings takes what the interface changed in the models, and only
// that, as JSON keys and their values, and lays it over what is saved. A
// key the settings do not have is refused, so a misspelt one is not
// quietly dropped.
func (s *EtherTimes) SaveSettings(changed map[string]json.RawMessage) error {
	var bad error
	err := s.store.UpdateSettings(func(set *Settings) {
		next := *set
		for key, raw := range changed {
			var into *string
			switch key {
			case "llmModel":
				into = &next.LLMModel
			case "asrModel":
				into = &next.ASRModel
			default:
				bad = fmt.Errorf("there is no setting %q", key)
				return
			}
			if bad = json.Unmarshal(raw, into); bad != nil {
				return
			}
		}
		*set = next
	})
	if bad != nil {
		return fmt.Errorf("the settings were not saved: %w", bad)
	}
	return err
}

// EditorSettings are the settings of the brief, the editor
// and the budgets, each with its value and its default, see
// internal/store/settings.go.
func (s *EtherTimes) EditorSettings() []istore.Setting {
	var all []istore.Setting
	s.store.data.Read(func(d *istore.Data) { all = d.AllSettings() })
	return all
}

// SetEditorSetting changes one of them to text as it was typed, read by
// the kind of its default and checked against its range. It saves at
// once. A number field left empty is refused, never read as 0. Today
// and the preview of the email show what the brief reads from Settings,
// the reading time cap, the subject and the footer, so the window is
// told Today again once a change is saved, and it shows the change
// without waiting for the next act on a story.
func (s *EtherTimes) SetEditorSetting(key, text string) error {
	if key == istore.GhostAddress {
		at, err := s.ghostSite(text)
		if err != nil {
			return err
		}
		text = at
	}
	value, err := istore.SettingText(key, text)
	if err != nil {
		return err
	}
	err = s.store.data.Update(func(d *istore.Data) error {
		return d.SetSetting(key, value, s.store.data.Now())
	})
	if err != nil {
		return err
	}
	s.storiesChanged()
	return nil
}

// ghostTime is how long the address of a Ghost site has to answer before
// it is refused, since the field waits on it.
const ghostTime = 10 * time.Second

// ghostSite is the address of the Ghost site typed as text, the one its
// Admin API answers at, see ghost.Address, or "" for none.
func (s *EtherTimes) ghostSite(text string) (string, error) {
	host, err := istore.GhostHost(text)
	if err != nil || host == "" || s.ghostAt == nil {
		return host, err
	}
	ctx, done := context.WithTimeout(context.Background(), ghostTime)
	defer done()
	return s.ghostAt(ctx, host)
}

// Budgets are what each paid API spent this month and may spend.
func (s *EtherTimes) Budgets() []istore.Budget {
	var all []istore.Budget
	s.store.data.Read(func(d *istore.Data) { all = d.Budgets(s.store.data.Now()) })
	return all
}

// KeyState is one key as Settings shows it, never with the key itself.
type KeyState struct {
	keys.About
	// Saved is true when a key is there, in its file or the environment.
	Saved bool `json:"saved"`
	// Account is the account a sign-in posts as, for a key made by
	// connecting.
	Account string `json:"account,omitempty"`
	// Again says the sign-in is from before the app read the account's
	// bookmarks, so Connect is to be pressed once more, with no Client
	// ID to paste.
	Again bool `json:"again,omitempty"`
	// Connecting is true while a sign-in waits for X, and Failed says
	// why the last one failed, for a key made by connecting.
	Connecting bool   `json:"connecting,omitempty"`
	Failed     string `json:"failed,omitempty"`
}

// Keys says which of the keys are there.
func (s *EtherTimes) Keys() []KeyState {
	out := make([]KeyState, 0, len(keys.All))
	for _, a := range keys.All {
		k := KeyState{About: a, Saved: s.store.keys.Has(a.Kind)}
		if a.Kind == keys.XPosting {
			k.Connecting, k.Failed = s.xSign.waiting()
			if k.Saved {
				saved, err := s.xSaved()
				k.Account, k.Again = saved.Account, err == nil && !saved.ReadsBookmarks()
			}
		}
		out = append(out, k)
	}
	return out
}

// SaveKey saves a key in its own file of mode 0600 beside ethertimes.json.
func (s *EtherTimes) SaveKey(kind, key string) error {
	return s.store.keys.Set(keys.Kind(kind), key)
}

// RemoveKey removes a saved key. A key in the environment stays. The
// sign-in to X is taken back at X too, see removeX.
func (s *EtherTimes) RemoveKey(kind string) error {
	var err error
	if keys.Kind(kind) == keys.XPosting {
		err = s.removeX()
	} else {
		err = s.store.keys.Remove(keys.Kind(kind))
	}
	if errors.Is(err, keys.ErrNoKey) {
		return nil
	}
	return err
}

// setUp readies an engine the app makes: the speech model the app
// carries, unless a test handed the store stand-ins, see standIns.
func (s *store) setUp(e *engine.Engine, o *engine.Options) {
	if s != nil && s.standIns != nil {
		s.standIns(e, o)
		return
	}
	e.OpenRecognizer = asr.Open
}
