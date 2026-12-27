package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/hangdump"
	"ethertimes/internal/keys"
	"ethertimes/internal/review"
	"ethertimes/internal/sources/page"
	istore "ethertimes/internal/store"
)

// testNow is the time a test's store goes by: ten in the morning in
// Berlin, in the middle of a week and of a month, hours from midnight and
// from the send time in Settings, so no rule of the day is near and a test
// passes at every hour it runs at.
var testNow = time.Date(2026, 12, 16, 10, 0, 0, 0, istore.Berlin)

// testClock is the clock a test hands its store, stopped at testNow.
func testClock() time.Time { return testNow }

// memoryStore is a store in memory, for a test that reads and writes the
// app's folder and is not about the disk. It goes by testClock.
func memoryStore() *store {
	st, err := openStoreIn(afero.NewMemMapFs(), "/app", testClock)
	if err != nil {
		panic(err)
	}
	return st
}

// The models the settings name are kept in ethertimes.json, and a key the
// settings do not have is refused rather than dropped.
func TestTheModelsTheSettingsNameAreKept(t *testing.T) {
	st := memoryStore()
	changed := 0
	st.changed = func() { changed++ }
	s := &EtherTimes{store: st}
	if err := s.SaveSettings(map[string]json.RawMessage{"llmModel": json.RawMessage(`"/m/a.gguf"`)}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSettings(map[string]json.RawMessage{"asrModel": json.RawMessage(`"/m/speech"`)}); err != nil {
		t.Fatal(err)
	}
	if got := s.GetSettings(); got != (Settings{LLMModel: "/m/a.gguf", ASRModel: "/m/speech"}) {
		t.Fatalf("the settings are %+v", got)
	}
	if changed != 2 {
		t.Fatalf("the models to keep were asked for %d times, want 2", changed)
	}
	if err := s.SaveSettings(map[string]json.RawMessage{"planner": json.RawMessage(`"api"`)}); err == nil {
		t.Fatal("a setting the app does not have was saved")
	}
	again, err := openStoreIn(st.files, "/app", testClock)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Settings(); got.LLMModel != "/m/a.gguf" || got.ASRModel != "/m/speech" {
		t.Fatalf("read back, the settings are %+v", got)
	}
}

// Settings shows the keys and whether each is saved, never a key
// itself, and saves and removes them.
func TestSettingsSavesAndRemovesTheKeys(t *testing.T) {
	for _, a := range keys.All {
		t.Setenv(a.Env, "")
	}
	s := &EtherTimes{store: memoryStore()}
	if got := s.Keys(); len(got) != len(keys.All) {
		t.Fatalf("Settings shows %d keys, want %d", len(got), len(keys.All))
	}
	if err := s.SaveKey("exa", "exa-secret"); err != nil {
		t.Fatal(err)
	}
	for _, k := range s.Keys() {
		if k.Saved != (k.Kind == keys.Exa) {
			t.Errorf("%s says saved %v", k.Kind, k.Saved)
		}
	}
	raw, err := json.Marshal(s.Keys())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "exa-secret") {
		t.Fatal("what Settings is told holds the key")
	}
	if err := s.SaveKey("nobody", "x"); err == nil {
		t.Fatal("a key the app does not have was saved")
	}
	if err := s.RemoveKey("exa"); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveKey("exa"); err != nil {
		t.Fatalf("removing a key that is gone: %v", err)
	}
	for _, k := range s.Keys() {
		if k.Saved {
			t.Errorf("%s is still saved", k.Kind)
		}
	}
}

// The settings of the brief and the budgets are checked and saved, and
// several changes at once all land.
func TestEditorSettingsAndBudgetsFromSeveralGoroutines(t *testing.T) {
	s := &EtherTimes{store: memoryStore()}
	s.review = &review.Review{Store: s.store.data}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_ = s.SetEditorSetting(istore.SendTime, "07:30")
			_ = s.EditorSettings()
			_ = s.Budgets()
		})
	}
	wg.Wait()
	var found bool
	for _, set := range s.EditorSettings() {
		if set.Key == istore.SendTime {
			found = string(set.Value) == `"07:30"`
		}
	}
	if !found {
		t.Fatal("the send time did not land")
	}
	if err := s.SetEditorSetting(istore.SendTime, "25:00"); err == nil {
		t.Fatal("a time that is no time was saved")
	}
	if err := s.SetEditorSetting(istore.XBudget, " "); err == nil {
		t.Fatal("an empty budget was saved")
	}
	if len(s.Budgets()) != 2 {
		t.Fatalf("there are %d budgets, want X and Exa", len(s.Budgets()))
	}
}

// The app's folder is called after the app, where the spec puts it.
func TestTheAppsFolderIsCalledAfterTheApp(t *testing.T) {
	if got := filepath.Base(appFolder()); got != "The Ether Times" {
		t.Fatalf("the app's folder is %q", got)
	}
	if _, err := os.UserConfigDir(); err != nil {
		t.Skip("this machine has no folder for settings")
	}
}

// updaterHelper is what Wails' updater sets in the copy of the app's own
// program it starts on a restart, see updating.Restart.
const updaterHelper = "WAILS_UPDATER_HELPER"

// holdFolder names a folder the test binary holds as another copy of the
// app would, and holdAs says as what, see otherCopy. runsMain has it be the
// app itself, and foundLock is where its stand-in for macOS's open writes
// what the lock said, see TestTheProgramUndoesItsBuild.
const (
	holdFolder = "ETHERTIMES_TEST_HOLD_FOLDER"
	holdAs     = "ETHERTIMES_TEST_HOLD_AS"
	runsMain   = "ETHERTIMES_TEST_RUNS_MAIN"
	foundLock  = "found-lock.txt"
)

// drawsVeiled has the test binary be an app that draws a window out of
// sight, which drawVeiled does on a Mac alone.
const drawsVeiled = "ETHERTIMES_TEST_DRAWS_VEILED"

var drawVeiled = func() {}

// On the real disk: the stand-in for open is another process, and a file
// is how the test hears of it.
func TestMain(m *testing.M) {
	if os.Getenv(runsMain) == "1" {
		if filepath.Base(os.Args[0]) != "open" {
			main()
			os.Exit(0)
		}
		found := "free"
		if _, free := aloneIn(appFolder()); !free {
			as, _ := whoHolds(appFolder())
			found = string(as)
		}
		if err := os.WriteFile(filepath.Join(appFolder(), foundLock), []byte(found), 0o600); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	// A restart hands over to a copy of the app's own program started as
	// the updater's helper. The app answers that in application.New, but
	// in a test the program is the test binary, which ran every test
	// again and could start copies of its own. A copy started as the
	// helper leaves at once, before any test.
	if os.Getenv(updaterHelper) == "1" {
		os.Exit(0)
	}
	// Started to read a PDF, as main is, it reads it and ends.
	if os.Getenv(envReadPDF) == "1" {
		os.Exit(page.ServePDF(os.Stdin, os.Stdout))
	}
	// Started to be another copy of the app, it takes the folder, says so
	// and stays until its input is closed or it is killed. It says once more
	// when it is called.
	if dir := os.Getenv(holdFolder); dir != "" {
		calls := called()
		lock, err := lockFolder(dir, holder(os.Getenv(holdAs)))
		if err != nil {
			os.Exit(1)
		}
		fmt.Println("held")
		go func() {
			for range calls {
				fmt.Println("called")
			}
		}()
		_, _ = io.Copy(io.Discard, os.Stdin)
		// A lock nobody names any more is closed as Go cleans up, and the
		// folder was free while this copy still said that it held it.
		runtime.KeepAlive(lock)
		os.Exit(0)
	}
	// Started to be an app with a window out of sight on a Mac, see
	// opening_darwin_test.go.
	if os.Getenv(drawsVeiled) == "1" {
		drawVeiled()
		os.Exit(1)
	}
	// A test that hangs leaves what every goroutine was doing in the log.
	flag.Parse()
	stop := hangdump.BeforeTimeout()
	code := m.Run()
	stop()
	os.Exit(code)
}

// The address typed on Ghost's tile is kept as the one the site answers
// at, one no Ghost answers at is refused and the address before it stays,
// and an address that is none, or taken out, asks nobody, issue 590.
func TestTheGhostAddressTypedIsTheOneThatAnswers(t *testing.T) {
	s := &EtherTimes{store: memoryStore()}
	s.review = &review.Review{Store: s.store.data}
	var asked []string
	s.ghostAt = func(_ context.Context, host string) (string, error) {
		asked = append(asked, host)
		if host == "times.example" {
			return "theethertimes.ghost.io", nil
		}
		return "", errors.New("no Ghost Admin answers there")
	}
	kept := func() (at string) {
		s.store.data.Read(func(d *istore.Data) { at = d.Text(istore.GhostAddress) })
		return at
	}
	for _, c := range []struct {
		typed, want string
		refused     bool
	}{
		{"https://Times.example/ghost/#/settings", "theethertimes.ghost.io", false},
		{"blog.example", "theethertimes.ghost.io", true},
		{"http://times.example", "theethertimes.ghost.io", true},
		{"", "", false},
	} {
		if err := s.SetEditorSetting(istore.GhostAddress, c.typed); (err != nil) != c.refused {
			t.Errorf("%q: %v, want it refused %v", c.typed, err, c.refused)
		}
		if got := kept(); got != c.want {
			t.Errorf("after %q the address is %q, want %q", c.typed, got, c.want)
		}
	}
	if want := []string{"times.example", "blog.example"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
}
