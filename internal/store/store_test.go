package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// A clock that says one moment until a test moves it.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }

func open(t *testing.T) (*Store, afero.Fs, *clock) {
	t.Helper()
	files := afero.NewMemMapFs()
	c := &clock{at: time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC)}
	s, err := Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	return s, files, c
}

func TestANewFolderHasEveryFileItNeeds(t *testing.T) {
	s, files, _ := open(t)
	if err := s.Update(func(*Data) error { return nil }); err != nil {
		t.Fatal(err)
	}
	raw, err := afero.ReadFile(files, "/app/ethertimes.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"settings": {}`, `"sources": []`, `"spent": {}`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("ethertimes.json lacks %s:\n%s", want, raw)
		}
	}
	if ok, _ := afero.DirExists(files, "/app/briefs"); !ok {
		t.Error("the briefs folder is not there")
	}
}

func TestTheFileIsReadAgainAsItWasWritten(t *testing.T) {
	s, files, c := open(t)
	err := s.Update(func(d *Data) error {
		d.Sources = append(d.Sources, &Source{ID: d.NewID(), Kind: KindFeed, Address: "https://blog.example.org/feed", State: Active})
		return d.SetSetting(SendTime, json.RawMessage(`"7:30"`), c.now())
	})
	if err != nil {
		t.Fatal(err)
	}
	again, err := Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(d *Data) {
		if len(d.Sources) != 1 || d.Sources[0].Address != "https://blog.example.org/feed" {
			t.Errorf("sources read back as %+v", d.Sources)
		}
		if got := d.Text(SendTime); got != "07:30" {
			t.Errorf("the send time read back as %q, want 07:30", got)
		}
	})
}

func TestAFailedUpdateLeavesMemoryAndFileAsTheyWere(t *testing.T) {
	s, files, _ := open(t)
	if err := s.Update(func(d *Data) error { d.LanguageModel = "gemma"; return nil }); err != nil {
		t.Fatal(err)
	}
	before, _ := afero.ReadFile(files, "/app/ethertimes.json")
	boom := errors.New("boom")
	err := s.Update(func(d *Data) error { d.LanguageModel = "other"; return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want boom", err)
	}
	s.Read(func(d *Data) {
		if d.LanguageModel != "gemma" {
			t.Errorf("memory kept the failed change: %q", d.LanguageModel)
		}
	})
	after, _ := afero.ReadFile(files, "/app/ethertimes.json")
	if string(before) != string(after) {
		t.Error("the file changed on a failed update")
	}
}

func TestANewerFileIsNotOpened(t *testing.T) {
	files := afero.NewMemMapFs()
	if err := afero.WriteFile(files, "/app/ethertimes.json", []byte(`{"version": 99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(files, "/app", nil); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("got %v, want a refusal of the newer file", err)
	}
}

// Everything the window can do to the store at once: settings, sources,
// budgets, briefs and decisions, from several goroutines, while it is
// read. Under the race detector.
func TestTheFilesAreWrittenAndReadFromSeveralGoroutines(t *testing.T) {
	s, files, c := open(t)
	b, err := s.NewBrief(c.now(), c.now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	const each = 20
	var wg sync.WaitGroup
	for g := range 4 {
		wg.Go(func() {
			for i := range each {
				if err := s.Update(func(d *Data) error {
					d.Sources = append(d.Sources, &Source{ID: d.NewID(), Kind: KindX, Address: fmt.Sprintf("@a%d_%d", g, i)})
					return d.Spend(PaidX, 5000, c.now())
				}); err != nil {
					t.Error(err)
				}
			}
		})
		wg.Go(func() {
			for i := range each {
				if err := s.UpdateBrief(b.ID, func(b *Brief) error {
					b.Items = append(b.Items, Item{ID: fmt.Sprintf("%d-%d", g, i), URL: "https://example.org"})
					return nil
				}); err != nil {
					t.Error(err)
				}
			}
		})
		wg.Go(func() {
			for i := range each {
				if _, err := s.Decisions().Append(Decision{Act: ActAccept, Brief: b.ID, Story: fmt.Sprintf("s%d-%d", g, i)}); err != nil {
					t.Error(err)
				}
			}
		})
		wg.Go(func() {
			for range each {
				s.Read(func(d *Data) { _ = d.Budgets(c.now()) })
				if _, err := s.Brief(b.ID); err != nil {
					t.Error(err)
				}
				if _, err := s.Briefs(); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()

	again, err := Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(d *Data) {
		if len(d.Sources) != 4*each {
			t.Errorf("%d sources were kept, want %d", len(d.Sources), 4*each)
		}
		if got := d.SpentIn(PaidX, c.now()); got != 4*each*5000 {
			t.Errorf("X spent %d, want %d", got, 4*each*5000)
		}
	})
	got, err := again.Brief(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 4*each {
		t.Errorf("the brief kept %d items, want %d", len(got.Items), 4*each)
	}
	all, err := again.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 4*each {
		t.Fatalf("the log holds %d lines, want %d", len(all), 4*each)
	}
	for i, d := range all {
		if d.Seq != int64(i+1) {
			t.Fatalf("line %d is numbered %d", i+1, d.Seq)
		}
	}
}

func TestAnUndoAppendsALineAndChangesNone(t *testing.T) {
	s, files, _ := open(t)
	log := s.Decisions()
	first, err := log.Append(Decision{Act: ActReject, Story: "abc", Note: "old news"})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := afero.ReadFile(files, "/app/decisions.jsonl")
	undo, err := log.Undo(first.Seq, "")
	if err != nil {
		t.Fatal(err)
	}
	after, _ := afero.ReadFile(files, "/app/decisions.jsonl")
	if !strings.HasPrefix(string(after), string(before)) {
		t.Fatalf("the undo changed what was there:\n%s\nthen\n%s", before, after)
	}
	if n := strings.Count(string(after), "\n"); n != 2 {
		t.Fatalf("the log holds %d lines, want 2", n)
	}
	if undo.Act != ActUndo || undo.Undoes != first.Seq || undo.Seq != 2 {
		t.Errorf("the undo line is %+v", undo)
	}
	if _, err := log.Undo(7, ""); err == nil {
		t.Error("an undo of a line that is not there was taken")
	}
}

func TestTheLogCarriesOnWhereItStopped(t *testing.T) {
	s, files, c := open(t)
	if _, err := s.Decisions().Append(Decision{Act: ActNote, Note: "first"}); err != nil {
		t.Fatal(err)
	}
	again, err := Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	d, err := again.Decisions().Append(Decision{Act: ActNote, Note: "second"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Seq != 2 {
		t.Errorf("the second line is numbered %d", d.Seq)
	}
}

func TestALineCutShortByACrashIsLeftOut(t *testing.T) {
	s, files, _ := open(t)
	if _, err := s.Decisions().Append(Decision{Act: ActNote}); err != nil {
		t.Fatal(err)
	}
	f, err := files.OpenFile("/app/decisions.jsonl", os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(`{"seq":2,"act":"acc`)); err != nil {
		t.Fatal(err)
	}
	f.Close()
	all, err := s.Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 {
		t.Errorf("read %d lines, want the 1 that was whole", len(all))
	}
}

// The next line after a crash starts on a line of its own, so the log
// stays readable and carries on.
func TestTheLogCarriesOnAfterALineCutShort(t *testing.T) {
	s, files, c := open(t)
	if _, err := s.Decisions().Append(Decision{Act: ActNote}); err != nil {
		t.Fatal(err)
	}
	f, err := files.OpenFile("/app/decisions.jsonl", os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(`{"seq":2,"act":"acc`)); err != nil {
		t.Fatal(err)
	}
	f.Close()
	for _, log := range []*Log{s.Decisions(), reopened(t, files, c).Decisions()} {
		if _, err := log.Append(Decision{Act: ActAccept}); err != nil {
			t.Fatal(err)
		}
	}
	all, err := reopened(t, files, c).Decisions().All()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[1].Seq != 2 || all[2].Seq != 3 || all[2].Act != ActAccept {
		t.Errorf("read %+v, want the first line and the two after the crash", all)
	}
}

func reopened(t *testing.T, files afero.Fs, c *clock) *Store {
	t.Helper()
	s, err := Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTheLogIsReadableByItsOwnerOnly(t *testing.T) {
	s, files, _ := open(t)
	if _, err := s.Decisions().Append(Decision{Act: ActNote}); err != nil {
		t.Fatal(err)
	}
	info, err := files.Stat("/app/decisions.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("the log has mode %o", info.Mode().Perm())
	}
}

func TestASecondBriefOfADayIsNumbered(t *testing.T) {
	s, _, c := open(t)
	for _, want := range []string{"2026-12-09", "2026-12-09-2", "2026-12-09-3"} {
		b, err := s.NewBrief(c.now(), c.now())
		if err != nil {
			t.Fatal(err)
		}
		if b.ID != want {
			t.Errorf("brief %s, want %s", b.ID, want)
		}
	}
	ids, err := s.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(ids, " ") != "2026-12-09 2026-12-09-2 2026-12-09-3" {
		t.Errorf("briefs listed as %v", ids)
	}
}

func TestABriefIDNeverLeadsOutOfItsFolder(t *testing.T) {
	s, _, _ := open(t)
	for _, id := range []string{"../ethertimes", "2026-12-09/../../x", "", "today", filepath.Join("2026-12-09", "x")} {
		if _, err := s.Brief(id); !errors.Is(err, ErrNoBrief) {
			t.Errorf("Brief(%q) gave %v, want ErrNoBrief", id, err)
		}
		if err := s.UpdateBrief(id, func(*Brief) error { return nil }); !errors.Is(err, ErrNoBrief) {
			t.Errorf("UpdateBrief(%q) gave %v, want ErrNoBrief", id, err)
		}
	}
}

func TestTheBudgetStopsWhatDoesNotFit(t *testing.T) {
	s, _, c := open(t)
	err := s.Update(func(d *Data) error {
		if err := d.SetSetting(XBudget, json.RawMessage(`1`), c.now()); err != nil {
			return err
		}
		if err := d.Spend(PaidX, 990_000, c.now()); err != nil {
			return err
		}
		if err := d.Spend(PaidX, 20_000, c.now()); !errors.Is(err, ErrOverBudget) {
			t.Errorf("a call past the budget gave %v", err)
		}
		if got := d.SpentIn(PaidX, c.now()); got != 990_000 {
			t.Errorf("a refused call was counted: %d", got)
		}
		// A new month starts from nothing.
		next := c.now().AddDate(0, 1, 0)
		if err := d.Spend(PaidX, 20_000, next); err != nil {
			t.Errorf("the next month refused a call: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestASettingIsCheckedBeforeItIsKept(t *testing.T) {
	var d Data
	d.fill()
	at := time.Now()
	for _, bad := range []struct{ key, value string }{
		{"simulations", "0"},
		{"simulations", "33"},
		{SendTime, `"25:00"`},
		{XBudget, `-1`},
		{XBudget, `1.5`},
		{EditorialBrief, `"  "`},
		{"no_such_setting", `1`},
	} {
		if err := d.SetSetting(bad.key, json.RawMessage(bad.value), at); err == nil {
			t.Errorf("%s took %s", bad.key, bad.value)
		}
	}
	if err := d.SetSetting("simulations", json.RawMessage(`8`), at); err != nil {
		t.Fatal(err)
	}
	if _, kept := d.Settings["simulations"]; kept {
		t.Error("a value equal to the default was kept as a change")
	}
}
