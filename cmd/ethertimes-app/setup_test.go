package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/collect"
	"ethertimes/internal/keys"
	"ethertimes/internal/review"
	istore "ethertimes/internal/store"
)

// setUp gives s every model and Exa's key, as the walks have them, and what
// changes how the models stand.
func setUp(t *testing.T, s *EtherTimes) *ModelsState {
	t.Helper()
	m := walkModels()
	s.setup.models = func() ModelsState { return m }
	s.collecting.held = s.held
	if err := s.SaveKey(string(keys.Exa), "exa-key"); err != nil {
		t.Fatal(err)
	}
	return &m
}

// needOf is the need of the row id, or none.
func needOf(all []Need, id string) Need {
	if i := slices.IndexFunc(all, func(n Need) bool { return n.ID == id }); i >= 0 {
		return all[i]
	}
	return Need{}
}

// Whatever the row of a model warns about is a need of the same severity, so
// the sidebar shows it too, for every way a model can stand. On 30 December
// 2026 Settings said that the reading model was missing, and the sidebar
// nothing.
func TestWhatAModelsRowWarnsAboutIsANeedAsBad(t *testing.T) {
	problem := Check{Detail: "/models/gone.gguf"}
	stands := []Standing{
		hereStanding(false, true, Check{}, true, false),
		hereStanding(true, true, problem, true, false),
		hereStanding(true, true, Check{OK: true}, true, true),
		hereStanding(true, true, Check{OK: true}, true, false),
		speechStanding(problem, false, true),
		speechStanding(Check{OK: true}, false, false),
	}
	rows := map[string]func(*ModelsState, Standing){
		kindLanguage:  func(m *ModelsState, st Standing) { m.Language[0].Standing = st },
		kindEmbedding: func(m *ModelsState, st Standing) { m.Embedding[0].Standing = st },
		kindReading:   func(m *ModelsState, st Standing) { m.Reading[0].Standing = st },
		kindSpeech:    func(m *ModelsState, st Standing) { m.Speech[0].Standing = st },
	}
	for kind, set := range rows {
		for _, st := range stands {
			m := walkModels()
			set(&m, st)
			want := st.State
			if want == standingOK {
				want = ""
			}
			if got := needOf(modelNeeds(m), kind); got.State != want || (want != "") != (got.Why != "") {
				t.Errorf("the row of the %s model stands %+v and the need is %+v", kind, st, got)
			}
		}
	}
}

// What no row of a model shows on its own: llama-server missing is said once,
// no model chosen is as bad as none here, a download on its way is said, and
// one that failed for a model that works is only a warning.
func TestTheNeedsOfTheModels(t *testing.T) {
	m := walkModels()
	if got := modelNeeds(m); len(got) != 0 {
		t.Fatalf("with every model here it needs %+v", got)
	}
	m.HasServer = false
	m.Language[0].Standing = hereStanding(true, true, Check{OK: true}, false, false)
	if got := modelNeeds(m); len(got) != 1 || got[0].ID != serverID || got[0].State != standingErr {
		t.Errorf("without llama-server it needs %+v", got)
	}
	m = walkModels()
	m.Language[0].InUse = false
	if got := needOf(modelNeeds(m), kindLanguage); got.State != standingErr || got.Why != "None is chosen." {
		t.Errorf("with no model chosen it needs %+v", got)
	}
	m = walkModels()
	m.Reading[0].Standing = hereStanding(false, true, Check{}, true, false)
	m.Downloads = []Download{{Kind: kindReading, Name: m.Reading[0].Name, State: "running"}}
	if got := needOf(modelNeeds(m), kindReading); got.State != standingErr || !got.Fetching || got.Why != "Downloading." {
		t.Errorf("while the reading model downloads it needs %+v", got)
	}
	m = walkModels()
	m.Downloads = []Download{{Kind: kindLanguage, Name: m.Language[0].Name, State: "failed"}}
	if got := needOf(modelNeeds(m), kindLanguage); got.State != standingWarn {
		t.Errorf("once the download of its helper failed it needs %+v", got)
	}
}

// A key is needed while a source a Collect reads needs it, Exa's always.
func TestTheKeyOfASourceIsNeededWhileItIsRead(t *testing.T) {
	s := &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
	setUp(t, s)
	add := func(kind istore.SourceKind, state istore.SourceState) *istore.Source {
		src := &istore.Source{Kind: kind, State: state}
		if err := s.store.data.Update(func(d *istore.Data) error {
			src.ID = d.NewID()
			d.Sources = append(d.Sources, src)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return src
	}
	add(istore.KindX, istore.Paused)
	add(istore.KindFeed, istore.Active)
	if got := s.Setup().blocks(); len(got) != 0 {
		t.Fatalf("with X paused it does no work without %v", got)
	}
	add(istore.KindFarcaster, istore.Active)
	if got := s.Setup().blocks(); !slices.Equal(got, []string{"Neynar API key"}) {
		t.Errorf("reading Farcaster it does no work without %v", got)
	}
	if err := s.RemoveKey(string(keys.Exa)); err != nil {
		t.Fatal(err)
	}
	if got := s.Setup().blocks(); !slices.Equal(got, []string{"Exa API key", "Neynar API key"}) {
		t.Errorf("without Exa's key too it does no work without %v", got)
	}
	if got := needOf(s.Setup().Needs, string(keys.GitHub)); got.State != standingWarn {
		t.Errorf("without a GitHub token it needs %+v, want a warning", got)
	}
}

// A place Publish sends to is a warning while it is switched on and not
// ready, and never keeps the app from collecting.
func TestAPlaceSwitchedOnAndNotReadyIsAWarning(t *testing.T) {
	s := &EtherTimes{store: memoryStore()}
	setUp(t, s)
	for _, p := range s.Setup().Places {
		if err := s.SetEditorSetting(p.ID, "true"); err != nil {
			t.Fatal(err)
		}
		if n := needOf(s.Setup().Needs, p.ID); p.Ready || n.State != standingWarn || n.Why != p.Needs+"." {
			t.Errorf("%s switched on stands %+v and the need is %+v", p.ID, p, n)
		}
		if err := s.SetEditorSetting(p.ID, "false"); err != nil {
			t.Fatal(err)
		}
		if n := needOf(s.Setup().Needs, p.ID); n.State != "" {
			t.Errorf("%s switched off still needs %+v", p.ID, n)
		}
	}
	if err := s.missing(); err != nil {
		t.Error(err)
	}
}

// With something missing no work starts, whoever asks for it, and the window
// hears what is missing. Once nothing is, the stories taken into the brief
// meanwhile are researched by themselves, as they would have been, once.
func TestNoWorkStartsWhileSomethingIsMissing(t *testing.T) {
	s, idle, _ := todayWith(t)
	m := setUp(t, s)
	s.Collect()
	ended(t, s, idle)
	now, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	devnet := now.LeftOut[0].ID

	var told []Setup
	s.tell = emitterFunc(func(_ string, data ...any) bool {
		if st, ok := firstOf[Setup](data); ok {
			told = append(told, st)
		}
		return true
	})
	reads := m.Reading[0].Standing
	m.Reading[0].Standing = hereStanding(false, true, Check{}, true, false)
	if got := s.Collect(); got.Running {
		t.Error("Collect ran without the reading model")
	}
	if len(told) != 1 || !slices.Equal(told[0].blocks(), []string{"Reading model"}) {
		t.Errorf("the window was told %+v", told)
	}
	for name, press := range map[string]func() error{
		"Research": func() error { _, err := s.Research(devnet); return err },
		"Write":    func() error { _, err := s.Redraft(devnet, ""); return err },
		"Polish":   func() error { _, err := s.Polish(devnet); return err },
	} {
		if err := press(); err == nil || !strings.Contains(err.Error(), "Reading model") {
			t.Errorf("%s answered %v without the reading model", name, err)
		}
	}
	if got := s.FindSources(); got.Running {
		t.Error("Find ran without the reading model")
	}
	if _, err := s.TakeIn(devnet); err != nil {
		t.Fatal(err)
	}
	s.collecting.redo()
	s.researchRuns.Wait()
	if s.redrafts.any() || s.Collection().Running {
		t.Error("an act started work without the reading model")
	}

	m.Reading[0].Standing = reads
	s.Setup()
	ended(t, s, idle)
	s.researchRuns.Wait()
	now, err = s.Today()
	if err != nil {
		t.Fatal(err)
	}
	if len(now.InBrief) != 1 || now.InBrief[0].ToDraft {
		t.Errorf("once the reading model came the brief is %+v, want its story researched and drafted", now.InBrief)
	}
}

// A story taken in while something is missing is still researched when the app
// was started again before it came, as installing it again for llama-server
// does. One taken out of the brief meanwhile is not.
func TestWhatWaitedForTheSetupOutlivesARestart(t *testing.T) {
	for _, out := range []bool{false, true} {
		s, idle, _ := todayWith(t)
		m := setUp(t, s)
		s.Collect()
		ended(t, s, idle)
		now, err := s.Today()
		if err != nil {
			t.Fatal(err)
		}
		id := now.LeftOut[0].ID
		m.HasServer = false
		if _, err := s.TakeIn(id); err != nil {
			t.Fatal(err)
		}
		if out {
			if _, err := s.UndoAct(); err != nil {
				t.Fatal(err)
			}
		}
		// The app as it starts again knows only what is in its files.
		s.researchAsked, s.appPicks, s.stands = once{}, once{}, once{}
		s.collecting.later = false
		s.researchAtStart()
		s.resuming.run()
		m.HasServer = true
		s.Setup()
		s.researchRuns.Wait()
		b, err := s.store.data.Brief(now.Brief)
		if err != nil {
			t.Fatal(err)
		}
		for _, st := range b.Stories {
			if st.ID == id && (len(st.Drafts) == 0) != out {
				t.Errorf("taken out again: %v, and after the restart it has %d drafts", out, len(st.Drafts))
			}
		}
	}
}

// Settings draws the rows of the models from Models, so what it answers and
// what the sidebar was told are the same, also of a model that went outside
// the app.
func TestModelsHasTheSetupLookedAt(t *testing.T) {
	s := &EtherTimes{store: memoryStore()}
	m := setUp(t, s)
	s.Setup()
	var told []Setup
	s.tell = emitterFunc(func(_ string, data ...any) bool {
		if st, ok := firstOf[Setup](data); ok {
			told = append(told, st)
		}
		return true
	})
	m.Reading[0].Standing = hereStanding(false, true, Check{}, true, false)
	s.Models()
	if len(told) != 1 || !slices.Equal(told[0].blocks(), []string{"Reading model"}) {
		t.Errorf("the window was told %+v", told)
	}
}

// A story that moved on while something is missing is caught up once it came,
// not counted as asked for with nothing started.
func TestAStoryThatMovedOnWaitsForTheSetup(t *testing.T) {
	s, idle, _ := todayWith(t)
	m := setUp(t, s)
	s.Collect()
	ended(t, s, idle)
	now, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	m.HasServer = false
	row := now.LeftOut[0]
	row.Outgrown = true
	s.catchUp(now, []review.Row{row})
	if s.researchAsked.has(outgrown(now.Brief, row.ID)) {
		t.Error("it counts as researched again, and nothing ran")
	}
}

// The research a Relaunch ended waits too, and starts once nothing is
// missing, with no second start of the app.
func TestResearchOfARelaunchWaitsForTheSetup(t *testing.T) {
	s, idle, _ := todayWith(t)
	m := setUp(t, s)
	s.Collect()
	ended(t, s, idle)
	now, err := s.Today()
	if err != nil {
		t.Fatal(err)
	}
	id := now.LeftOut[0].ID
	if err := s.store.data.MarkResume(now.Brief, map[string]istore.Resume{id: {}}); err != nil {
		t.Fatal(err)
	}
	reads := m.Reading[0].Standing
	m.Reading[0].Standing = hereStanding(false, true, Check{}, true, false)
	s.researchAtStart()
	s.resuming.run()
	if s.redrafts.any() {
		t.Fatal("the research started without the reading model")
	}
	m.Reading[0].Standing = reads
	s.Setup()
	s.researchRuns.Wait()
	b, err := s.store.data.Brief(now.Brief)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range b.Stories {
		if st.ID == id && len(st.Drafts) == 0 {
			t.Error("the research a Relaunch ended never started")
		}
	}
}
