package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// start is when a test's clock begins.
var start = time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC)

// stopped is a clock at start, for a test the time is nothing to.
func stopped() time.Time { return start }

// A clock that says one moment until a test moves it.
type clock struct {
	mu sync.Mutex
	at time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }

func open(t testing.TB) (*Store, afero.Fs, *clock) {
	t.Helper()
	files := afero.NewMemMapFs()
	c := &clock{at: start}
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
	if _, err := Open(files, "/app", stopped); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("got %v, want a refusal of the newer file", err)
	}
}

// Everything the window can do to the store at once: settings, sources,
// budgets, briefs, the embedding model's points and decisions, from
// several goroutines, while it is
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
					return d.Paid(PaidX, 5000, 0, c.now())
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
			for i := range each {
				p := Points{Model: "qwen3", Of: map[[32]byte][]float32{{byte(g), byte(i)}: {1, 0}, {9}: {0, 1}}}
				if err := s.WritePoints(b.ID, p); err != nil {
					t.Error(err)
				}
				if got, err := s.Points(b.ID); err != nil || len(got.Of) != 2 {
					t.Errorf("read %d points, %v, want the 2 of a write, whole", len(got.Of), err)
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

// A report of a problem carries the log as it is on the disk, a line this
// build cannot read too, since that line may be the fault.
func TestTheLogGoesIntoAReportAsItIs(t *testing.T) {
	s, files, _ := open(t)
	if raw, err := s.Decisions().Bytes(); err != nil || len(raw) != 0 {
		t.Errorf("before the first act the log gave %q, err %v, want nothing", raw, err)
	}
	const broken = `{"seq":1,"act":"reject"}` + "\nnot a line\n" + `{"seq":2,"act":"accept"}` + "\n"
	if err := afero.WriteFile(files, "/app/decisions.jsonl", []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	if raw, err := s.Decisions().Bytes(); err != nil || string(raw) != broken {
		t.Errorf("the log gave %q, err %v, want the file as it is", raw, err)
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

// Only the newest brief takes work: an earlier one is only read, and
// every change to it through UpdateOpen is refused, as Newest refuses it.
func TestOnlyTheNewestBriefTakesWork(t *testing.T) {
	s, _, c := open(t)
	if err := s.UpdateOpen("2026-12-09", func(*Brief) error { return nil }); !errors.Is(err, ErrNoBrief) {
		t.Errorf("a brief that is not there answered %v", err)
	}
	first, err := s.NewBrief(c.now(), c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateOpen(first.ID, func(b *Brief) error { b.Title = "First"; return nil }); err != nil {
		t.Fatalf("the newest brief took no work: %v", err)
	}
	second, err := s.NewBrief(c.now(), c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateOpen(first.ID, func(b *Brief) error { b.Title = "Changed"; return nil }); !errors.Is(err, ErrEarlier) {
		t.Errorf("a change to the earlier brief answered %v", err)
	}
	if err := s.Newest(first.ID); !errors.Is(err, ErrEarlier) {
		t.Errorf("Newest of the earlier brief answered %v", err)
	}
	if b, _ := s.Brief(first.ID); b.Title != "First" {
		t.Errorf("the earlier brief's title is %q", b.Title)
	}
	if err := s.Newest(second.ID); err != nil {
		t.Errorf("Newest of the newest brief answered %v", err)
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
		if _, err := s.BriefBytes(id); !errors.Is(err, ErrNoBrief) {
			t.Errorf("BriefBytes(%q) gave %v, want ErrNoBrief", id, err)
		}
	}
}

// A report of a problem carries a brief this build cannot read, since
// that may be the fault being reported.
func TestABriefThatCannotBeReadIsStillGivenAsItIs(t *testing.T) {
	s, files, c := open(t)
	b, err := s.NewBrief(c.now(), c.now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	broken := []byte(`{"version": 999, "stories": [`)
	if err := afero.WriteFile(files, filepath.Join("/app", BriefsDir, b.ID, BriefFile), broken, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Brief(b.ID); err == nil {
		t.Fatal("a broken brief was read")
	}
	if got, err := s.BriefBytes(b.ID); err != nil || string(got) != string(broken) {
		t.Errorf("BriefBytes gave %q, err %v, want the file as it is", got, err)
	}
}

// Money paid is counted whatever the budget says: a budget lowered
// under what the month spent, then a call paid, shows every dollar,
// issue 218. A new month starts from nothing.
func TestMoneyPaidIsCountedPastTheBudget(t *testing.T) {
	s, _, c := open(t)
	err := s.Update(func(d *Data) error {
		if err := d.Paid(PaidX, 30*Micros, 0, c.now()); err != nil {
			return err
		}
		if err := d.SetSetting(XBudget, json.RawMessage(`20`), c.now()); err != nil {
			return err
		}
		if err := d.Paid(PaidX, 5*Micros, 0, c.now()); err != nil {
			t.Errorf("money paid past the budget was refused: %v", err)
		}
		if got := d.SpentIn(PaidX, c.now()); got != 35*Micros {
			t.Errorf("the month spent %d, want 35000000, every dollar paid", got)
		}
		next := c.now().AddDate(0, 1, 0)
		if err := d.Paid(PaidX, 20_000, 0, next); err != nil {
			return err
		}
		if got := d.SpentIn(PaidX, next); got != 20_000 {
			t.Errorf("the next month spent %d, want 20000", got)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// What is paid once is counted in the month's spend and apart from it,
// and a new month starts both from nothing.
func TestWhatIsPaidOnceIsCountedApart(t *testing.T) {
	s, _, c := open(t)
	err := s.Update(func(d *Data) error {
		if err := d.Paid(PaidX, 10_000, 10_000, c.now()); err != nil {
			return err
		}
		if err := d.Paid(PaidX, 5_000, 0, c.now()); err != nil {
			return err
		}
		if spent, once := d.SpentIn(PaidX, c.now()), d.OnceIn(PaidX, c.now()); spent != 15_000 || once != 10_000 {
			t.Errorf("spent %d, %d once, want 15000 and 10000", spent, once)
		}
		next := c.now().AddDate(0, 1, 0)
		if err := d.Paid(PaidX, 5_000, 0, next); err != nil {
			return err
		}
		if once := d.OnceIn(PaidX, next); once != 0 {
			t.Errorf("the next month starts with %d paid once", once)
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
	at := start
	for _, bad := range []struct{ key, value string }{
		{"simulations", "8"},
		{SendTime, `"25:00"`},
		{XBudget, `-1`},
		{XBudget, `1.5`},
		{EditorialBrief, `"  "`},
		{"no_such_setting", `1`},
		{PublishSubstack, `"yes"`},
		{SubstackAddress, `"http://theethertimes.substack.com"`},
		{SubstackAddress, `"theethertimes.substack.com/p/one"`},
		{SubstackAddress, `"localhost"`},
		{GhostAddress, `"http://theethertimes.ghost.io"`},
		{GhostAddress, `"theethertimes.ghost.io/p/one"`},
		{GhostAddress, `"theethertimes.ghost.io@example.org"`},
	} {
		if err := d.SetSetting(bad.key, json.RawMessage(bad.value), at); err == nil {
			t.Errorf("%s took %s", bad.key, bad.value)
		}
	}
	if err := d.SetSetting("draft_variants", json.RawMessage(`4`), at); err != nil {
		t.Fatal(err)
	}
	if _, kept := d.Settings["draft_variants"]; kept {
		t.Error("a value equal to the default was kept as a change")
	}
}

// A Substack address is kept as its host, however it was typed, so the
// app builds every page and the feed from one form.
func TestASubstackAddressIsKeptAsItsHost(t *testing.T) {
	var d Data
	d.fill()
	for typed, want := range map[string]string{
		"theethertimes.substack.com":            "theethertimes.substack.com",
		" https://TheEtherTimes.substack.com/ ": "theethertimes.substack.com",
		"the-ether-times.com":                   "the-ether-times.com",
		"":                                      "",
	} {
		if err := d.SetSetting(SubstackAddress, json.RawMessage(mustJSON(typed)), start); err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
		if got := d.Text(SubstackAddress); got != want {
			t.Errorf("%q was kept as %q, want %q", typed, got, want)
		}
	}
}

// The address of a Ghost site is kept as its host, typed or pasted from
// any page of its admin, whose own address may begin with ghost.
func TestAGhostAddressIsKeptAsItsHost(t *testing.T) {
	var d Data
	d.fill()
	for typed, want := range map[string]string{
		"TheEtherTimes.ghost.io":                               "theethertimes.ghost.io",
		" https://theethertimes.ghost.io/ghost/#/settings/me ": "theethertimes.ghost.io",
		"https://theethertimes.ghost.io/ghost":                 "theethertimes.ghost.io",
		"https://ghost.example.org/ghost/":                     "ghost.example.org",
		"":                                                     "",
	} {
		if err := d.SetSetting(GhostAddress, json.RawMessage(mustJSON(typed)), start); err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
		if got := d.Text(GhostAddress); got != want {
			t.Errorf("%q was kept as %q, want %q", typed, got, want)
		}
	}
}

// A test email goes to one address, typed alone, or to none for the one
// on the profile in Ghost.
func TestATestGoesToOneAddress(t *testing.T) {
	var d Data
	d.fill()
	for typed, want := range map[string]string{
		" editor+test@example.org ": "editor+test@example.org",
		"":                          "",
	} {
		if err := d.SetSetting(GhostTestTo, json.RawMessage(mustJSON(typed)), start); err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
		if got := d.Text(GhostTestTo); got != want {
			t.Errorf("%q was kept as %q, want %q", typed, got, want)
		}
	}
	for _, bad := range []string{"reader", "reader@example", "Editor <editor@example.org>", "a@example.org, b@example.org"} {
		if err := d.SetSetting(GhostTestTo, json.RawMessage(mustJSON(bad)), start); err == nil || strings.Contains(err.Error(), bad) {
			t.Errorf("%q was answered with %v", bad, err)
		}
	}
}

// The profile links open in is pasted as its path and kept as its browser
// and folder, where builds before the field kept the one picked from a
// list, so that one shows in the field.
func TestTheProfileLinksOpenInIsKeptFromItsPath(t *testing.T) {
	var d Data
	d.fill()
	kept := func(app, folder, path, says string) {
		t.Helper()
		if s, _ := d.Setting(LinksProfile); d.LinksOpen.App != app || d.LinksOpen.Folder != folder || d.Text(LinksProfile) != path || s.Says != says {
			t.Errorf("links open in %+v, shown as %s, %q", d.LinksOpen, s.Value, s.Says)
		}
	}
	set := func(text string) error {
		return d.SetSetting(LinksProfile, json.RawMessage(mustJSON(text)), start)
	}
	kept("", "", "", "Links open where the Mac opens them")
	d.LinksOpen = Where{App: "Google Chrome", Folder: "Default"}
	kept("Google Chrome", "Default", "~/Library/Application Support/Google/Chrome/Default", "Google Chrome · Default")
	if err := set("/Users/tim/Library/Application Support/Google/Chrome/Profile 1"); err != nil {
		t.Fatal(err)
	}
	kept("Google Chrome", "Profile 1", "~/Library/Application Support/Google/Chrome/Profile 1", "Google Chrome · Profile 1")
	if err := set("Profile 1"); err == nil {
		t.Error("a name alone was taken as a path")
	}
	kept("Google Chrome", "Profile 1", "~/Library/Application Support/Google/Chrome/Profile 1", "Google Chrome · Profile 1")
	if err := set(""); err != nil {
		t.Fatal(err)
	}
	kept("", "", "", "Links open where the Mac opens them")
}

// A Farcaster channel is kept as its name, with or without its slash,
// and one that is no channel's name, a link too, is refused at the
// field. Farcaster is off
// until Tim switches it on, its channel /ethereum.
func TestAFarcasterChannelIsKeptAsItsID(t *testing.T) {
	var d Data
	d.fill()
	if d.On(PublishFarcaster) || d.Text(FarcasterChannel) != "ethereum" {
		t.Fatalf("Farcaster on %v, channel %q at first", d.On(PublishFarcaster), d.Text(FarcasterChannel))
	}
	for typed, want := range map[string]string{
		"/Base":      "base",
		" ethereum ": "ethereum",
		"defi-2":     "defi-2",
		"":           "",
	} {
		if err := d.SetSetting(FarcasterChannel, json.RawMessage(mustJSON(typed)), start); err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
		if got := d.Text(FarcasterChannel); got != want {
			t.Errorf("%q was kept as %q, want %q", typed, got, want)
		}
	}
	for _, bad := range []string{"eth news", "/-x", "ethereum?x=1", "https://farcaster.xyz/~/channel/ethereum", strings.Repeat("a", 33)} {
		if err := d.SetSetting(FarcasterChannel, json.RawMessage(mustJSON(bad)), start); err == nil {
			t.Errorf("%q was kept as a channel", bad)
		}
	}
}

// A place to publish to is a switch: typed on or off in Settings, it is
// kept as true or false, and no place that emails is on until Tim says.
func TestAPlaceToPublishToIsSwitchedOnAndOff(t *testing.T) {
	var d Data
	d.fill()
	if d.On(PublishGhost) || d.On(PublishSubstack) {
		t.Fatalf("Ghost on %v, Substack on %v at first, want neither", d.On(PublishGhost), d.On(PublishSubstack))
	}
	for key, typed := range map[string]string{PublishSubstack: "false", PublishGhost: "true"} {
		v, err := SettingText(key, typed)
		if err != nil {
			t.Fatal(err)
		}
		if err := d.SetSetting(key, v, start); err != nil {
			t.Fatal(err)
		}
	}
	if !d.On(PublishGhost) || d.On(PublishSubstack) {
		t.Errorf("switched: Ghost on %v, Substack on %v, want Ghost alone", d.On(PublishGhost), d.On(PublishSubstack))
	}
	if s, _ := d.Setting(PublishGhost); s.Kind != "switch" || s.Group != GroupPublish {
		t.Errorf("Ghost's switch is a %q in %q", s.Kind, s.Group)
	}
	if _, err := SettingText(PublishGhost, "maybe"); err == nil {
		t.Error("a switch took maybe")
	}
}

// A collection adds to the brief that has not gone out, and once it has,
// starts the next where it ended.
func TestTheOpenBriefIsTheOneNotSentYet(t *testing.T) {
	s, _, c := open(t)
	first, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if !first.Window.From.Equal(c.now().Add(-FirstWindow)) {
		t.Errorf("the first brief's window starts %v", first.Window.From)
	}
	again, _ := s.OpenBrief(c.now().Add(time.Hour))
	if again.ID != first.ID {
		t.Errorf("a second collection opened %s, want %s again", again.ID, first.ID)
	}
	end := c.now().Add(2 * time.Hour)
	_ = s.UpdateBrief(first.ID, func(b *Brief) error { b.Window.To = end; b.Link = "https://paragraph.com/@x/1"; return nil })
	next, err := s.OpenBrief(c.now().Add(20 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == first.ID || !next.Window.From.Equal(end) {
		t.Errorf("after it went out: %s from %v, want a new brief from %v", next.ID, next.Window.From, end)
	}
}

// A brief folder left without its file, the app quit between making the
// folder and writing into it, is no brief: Collect still opens the day's
// brief, that day and days later, issue 232.
func TestAFolderWithoutItsBriefIsNoBrief(t *testing.T) {
	s, files, c := open(t)
	// 17:00 UTC is 18:00 in Berlin, 9 December.
	first, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := files.MkdirAll("/app/briefs/2026-12-10", 0o700); err != nil {
		t.Fatal(err)
	}
	ids, err := s.Briefs()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, []string{first.ID}) {
		t.Fatalf("the briefs are %v, want only %s, not the empty folder", ids, first.ID)
	}
	for _, at := range []struct {
		now  time.Time
		want string
	}{
		// The day of the empty folder, then two days later.
		{time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC), "2026-12-10"},
		{time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC), "2026-12-12"},
	} {
		next, opened, err := s.BriefToCollect(at.now)
		if err != nil {
			t.Fatalf("Collect on %s failed: %v", at.want, err)
		}
		if !opened || next.ID != at.want {
			t.Fatalf("Collect on %s gave %s, opened %v: want a new brief %s", at.want, next.ID, opened, at.want)
		}
		if _, err := s.Brief(next.ID); err != nil {
			t.Fatalf("the brief %s Collect opened cannot be read: %v", next.ID, err)
		}
		// The next day's Collect starts a new brief from this one.
		if err := s.UpdateBrief(next.ID, func(b *Brief) error { b.Link = "https://example.com/" + b.ID; return nil }); err != nil {
			t.Fatal(err)
		}
	}
}

// A brief that never went out, because Ghost refused the send or Tim did
// not press Publish, stays on its day: a Collect up to midnight in
// Berlin still adds to it, and the first after starts the next brief
// from where it ended, instead of moving it to the new day, report of
// 18 December 2026. Only the stories it queued come along: the ones it
// took in stay on its day, as Tim chose on 19 December 2026, and the
// brief left behind keeps everything it had.
func TestABriefNotSentStaysOnItsDay(t *testing.T) {
	s, _, c := open(t)
	// 17:00 UTC is 18:00 in Berlin, 9 December.
	first, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	at := c.now()
	if err := s.UpdateBrief(first.ID, func(b *Brief) error {
		b.Items = []Item{{ID: "a", At: at}, {ID: "b", At: at}, {ID: "c", At: at}, {ID: "d", At: at}}
		b.Stories = []Story{
			{ID: "in", Items: []string{"a"}, State: StateBrief, Note: "Lead with the date", Drafts: []Draft{{Headline: "The fork has a date"}}},
			{ID: "done", Items: []string{"b"}, State: StateAccept},
			{ID: "waits", Items: []string{"c"}, State: StateQueued},
			{ID: "no", Items: []string{"d"}, State: StateReject},
		}
		b.Order = []string{"done", "in"}
		b.Hand = map[string][]string{StateQueued: {"waits"}}
		b.Step = StepCreating
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	lastMinute := time.Date(2026, 12, 9, 22, 59, 0, 0, time.UTC)
	same, err := s.OpenBrief(lastMinute)
	if err != nil {
		t.Fatal(err)
	}
	if same.ID != first.ID {
		t.Fatalf("a Collect at 23:59 in Berlin opened %s, want %s, still its day", same.ID, first.ID)
	}
	if err := s.UpdateBrief(first.ID, func(b *Brief) error { b.Window.To = lastMinute; return nil }); err != nil {
		t.Fatal(err)
	}
	was, err := s.BriefBytes(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	midnight := time.Date(2026, 12, 9, 23, 0, 0, 0, time.UTC)
	next, opened, err := s.BriefToCollect(midnight)
	if err != nil {
		t.Fatal(err)
	}
	if !opened || next.ID != "2026-12-10" || !next.Window.From.Equal(lastMinute) {
		t.Fatalf("a Collect at midnight in Berlin gave %s, opened %v, from %v: want a new brief 2026-12-10 from %v", next.ID, opened, next.Window.From, lastMinute)
	}
	read, err := s.Brief(next.ID)
	if err != nil {
		t.Fatal(err)
	}
	ids, items := []string{}, []string{}
	for _, st := range read.Stories {
		ids = append(ids, st.ID)
	}
	for _, it := range read.Items {
		items = append(items, it.ID)
	}
	// What the brief took in stays on its day: only what was queued
	// comes, as Tim chose on 19 December 2026.
	if !slices.Equal(ids, []string{"waits"}) || !slices.Equal(items, []string{"c"}) || len(read.Order) != 0 {
		t.Fatalf("the next brief has stories %v, items %v, order %v: want only what the last queued", ids, items, read.Order)
	}
	if read.Stories[0].State != StateQueued || !slices.Equal(read.Hand[StateQueued], []string{"waits"}) {
		t.Errorf("the queued story came as %q, Queued's order %v", read.Stories[0].State, read.Hand[StateQueued])
	}
	now, err := s.BriefBytes(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(was, now) {
		t.Error("the brief left behind changed")
	}
	if old, _ := s.Brief(first.ID); old.Day().Format(time.DateOnly) != "2026-12-09" {
		t.Errorf("the brief left behind is on %v, want 2026-12-09", old.Day())
	}
}

// A brief whose email was copied for Substack may have gone out there
// before the app heard, so when its day is over the next brief starts
// without the stories it took in, only those queued: nothing is sent
// twice, report of 18 December 2026.
func TestABriefCopiedForSubstackKeepsItsStoriesWhenLeftBehind(t *testing.T) {
	s, _, c := open(t)
	first, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	at := c.now()
	if err := s.UpdateBrief(first.ID, func(b *Brief) error {
		b.Items = []Item{{ID: "a", At: at}, {ID: "c", At: at}}
		b.Stories = []Story{{ID: "in", Items: []string{"a"}, State: StateBrief}, {ID: "waits", Items: []string{"c"}, State: StateQueued}}
		b.Order = []string{"in"}
		b.Hand = map[string][]string{StateQueued: {"waits"}}
		b.Step = StepEmailCopied
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	next, opened, err := s.BriefToCollect(time.Date(2026, 12, 9, 23, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, st := range next.Stories {
		ids = append(ids, st.ID)
	}
	if !opened || !slices.Equal(ids, []string{"waits"}) || !slices.Equal(next.Hand[StateQueued], []string{"waits"}) {
		t.Errorf("the next brief opened %v with stories %v, Queued %v: want only the queued one", opened, ids, next.Hand[StateQueued])
	}
}

// A story Tim queued is in the next brief whole, still queued, with its
// items, note, drafts and Queued's order. The rest of the brief that went out stays
// there.
func TestTheNextBriefStartsWithTheQueuedStories(t *testing.T) {
	s, _, c := open(t)
	first, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	at := c.now()
	if err := s.UpdateBrief(first.ID, func(b *Brief) error {
		b.Items = []Item{{ID: "a", Title: "Fork date set", At: at}, {ID: "b", Title: "Fork date set, the call", At: at}, {ID: "c", At: at}, {ID: "d", At: at}}
		b.Stories = []Story{
			{ID: "q1", Items: []string{"a", "b"}, Beside: []string{"b"}, Parted: []string{"far"}, Headline: "Fork date set", State: StateQueued, Note: "Wait for the client's advisory", Score: 4,
				Drafts: []Draft{{Headline: "The fork has a date"}}, Picked: 1},
			{ID: "q2", Items: []string{"c"}, State: StateQueued},
			{ID: "ran", Items: []string{"d"}, State: StateAccept},
			{ID: "no", State: StateReject},
		}
		b.Order = []string{"ran"}
		b.Hand = map[string][]string{StateQueued: {"q2", "q1"}}
		b.Window.To = at
		b.Link = "https://paragraph.com/@x/1"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	next, err := s.OpenBrief(c.now().Add(20 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == first.ID {
		t.Fatal("no new brief")
	}
	read, err := s.Brief(next.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []Brief{next, read} {
		ids := []string{}
		for _, st := range b.Stories {
			ids = append(ids, st.ID)
		}
		items := []string{}
		for _, it := range b.Items {
			items = append(items, it.ID)
		}
		if !slices.Equal(ids, []string{"q1", "q2"}) || !slices.Equal(items, []string{"a", "b", "c"}) || len(b.Order) != 0 {
			t.Fatalf("the next brief has stories %v, items %v, order %v: want the queued ones alone, with their items", ids, items, b.Order)
		}
		q := b.Stories[0]
		if q.State != StateQueued || q.Note != "Wait for the client's advisory" || len(q.Drafts) != 1 || q.Picked != 1 || q.Score != 4 || q.Headline != "Fork date set" || !slices.Equal(q.Told(), []string{"a"}) || !slices.Equal(q.Parted, []string{"far"}) {
			t.Errorf("the queued story came as %+v, want it whole and still queued", q)
		}
		if !slices.Equal(b.Hand[StateQueued], []string{"q2", "q1"}) {
			t.Errorf("Queued's order %v", b.Hand)
		}
	}
	gone, _ := s.Brief(first.ID)
	if len(gone.Stories) != 4 || gone.Stories[0].State != StateQueued {
		t.Errorf("the brief that went out changed: %+v", gone.Stories)
	}
}

// A story keeps the day it went into Queued as Queued carries it into
// the next brief, so the app can tell how long it waited, see
// review.AutoQueue. A story taken in from a brief that did not go out
// went in on the next brief's day, and one that left Queued has no day.
func TestAQueuedStoryKeepsTheDayItWentIn(t *testing.T) {
	s, _, c := open(t)
	first, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrief(first.ID, func(b *Brief) error {
		b.Stories = []Story{{ID: "q", State: StateQueued}, {ID: "in", State: StateBrief}, {ID: "out", State: StateReject, QueuedOn: "2026-12-01"}}
		b.Order = []string{"in"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	day := first.Day().Format(time.DateOnly)
	next, err := s.OpenBrief(c.now().Add(24 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == first.ID {
		t.Fatal("no new brief")
	}
	read, err := s.Brief(next.ID)
	if err != nil {
		t.Fatal(err)
	}
	nextDay := next.Day().Format(time.DateOnly)
	want := map[string]string{"q": day, "in": nextDay}
	for _, st := range read.Stories {
		if st.QueuedOn != want[st.ID] {
			t.Errorf("%s went into Queued on %q, want %q", st.ID, st.QueuedOn, want[st.ID])
		}
	}
	gone, err := s.Brief(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out := gone.Stories[2]; out.QueuedOn != "" {
		t.Errorf("a rejected story keeps the day %q", out.QueuedOn)
	}
	if err := s.UpdateBrief(next.ID, func(b *Brief) error { b.Stories[0].State = StateReject; return nil }); err != nil {
		t.Fatal(err)
	}
	if read, err = s.Brief(next.ID); err != nil || read.Stories[0].QueuedOn != "" {
		t.Errorf("rejected, q keeps the day %q, %v", read.Stories[0].QueuedOn, err)
	}
}

// A story put in Undecided by hand, by a build from before Queued, is
// queued, and so is its order.
func TestUndecidedByHandIsQueued(t *testing.T) {
	s, _, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrief(b.ID, func(b *Brief) error {
		b.Stories = []Story{{ID: "u", State: stateUndecided}, {ID: "r", State: StateReject}}
		b.Hand = map[string][]string{stateUndecided: {"u"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	read, err := s.Brief(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if read.Stories[0].State != StateQueued || read.Stories[1].State != StateReject || !slices.Equal(read.Hand[StateQueued], []string{"u"}) || read.Hand[stateUndecided] != nil {
		t.Errorf("read back %+v, hand %v", read.Stories, read.Hand)
	}
}

// A story put in Undecided by hand in a brief that went out before the
// update stays behind: Tim never queued it, so the next brief does not
// start with it.
func TestUndecidedInABriefThatWentOutIsNotCarried(t *testing.T) {
	s, _, c := open(t)
	first, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrief(first.ID, func(b *Brief) error {
		b.Stories = []Story{{ID: "u", State: stateUndecided}}
		b.Window.To = c.now()
		b.Link = "https://paragraph.com/@x/1"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	next, err := s.OpenBrief(c.now().Add(20 * time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if next.ID == first.ID || len(next.Stories) != 0 {
		t.Errorf("the next brief %s starts with %+v, want a new one with no story", next.ID, next.Stories)
	}
	sent, err := s.Brief(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if sent.Stories[0].State != stateUndecided {
		t.Errorf("the brief that went out reads its story as %q, want it as it went out", sent.Stories[0].State)
	}
}

// A story the votes of a build before the simulations were removed
// picked, and Tim left as it was, is read as in the brief, in a brief
// that went out too, so a past brief keeps what it ran. What the votes
// left out stays out, and what Tim decided stands.
func TestAStoryTheOldVotesPickedStaysInTheBrief(t *testing.T) {
	for _, out := range []bool{false, true} {
		s, _, c := open(t)
		b, err := s.OpenBrief(c.now())
		if err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateBrief(b.ID, func(b *Brief) error {
			b.Stories = []Story{{ID: "p", Default: defaultPicked}, {ID: "o", Default: "open"}, {ID: "r", Default: defaultPicked, State: StateReject}}
			if out {
				b.Link = "https://paragraph.com/@x/1"
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		read, err := s.Brief(b.ID)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{read.Stories[0].State, read.Stories[1].State, read.Stories[2].State}
		if want := []string{StateBrief, "", StateReject}; !slices.Equal(got, want) {
			t.Errorf("went out %v: states %q, want %q", out, got, want)
		}
		for _, st := range read.Stories {
			if st.Default != "" {
				t.Errorf("went out %v: %s keeps the default %q", out, st.ID, st.Default)
			}
		}
	}
}

// What Sources counts: the items of each source in the stretch, and the
// stories of briefs that went out, once a story for each source.
func TestSourceCounts(t *testing.T) {
	s, _, c := open(t)
	b, _ := s.OpenBrief(c.now())
	at := c.now()
	_ = s.UpdateBrief(b.ID, func(b *Brief) error {
		b.Items = []Item{{ID: "a", Source: 1, At: at}, {ID: "b", Source: 1, At: at}, {ID: "c", Source: 2, At: at}, {ID: "d", Source: 3, At: at}, {ID: "e", Source: 4, At: at}}
		b.Stories = []Story{{ID: "s1", Items: []string{"a", "b", "c"}, Score: 3}, {ID: "s2", Items: []string{"d"}, Elsewhere: true}, {ID: "s3", Items: []string{"e"}, Aside: true}}
		b.Order = []string{"s1"}
		return nil
	})
	counts, err := s.SourceCounts(at.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(counts[1], SourceCount{Items: 2}) || !reflect.DeepEqual(counts[3], SourceCount{Items: 1}) {
		t.Errorf("before it went out %+v: want items and no stories in briefs", counts)
	}
	// Every story the judge scored counts once for each source, by the
	// end of its brief's window, before the brief goes out too, and a
	// story set aside as not about crypto counts as weak.
	to := b.Window.To
	good, weak := []Judged{{At: to}}, []Judged{{At: to, Weak: true}}
	judged, err := s.Judged(at.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if want := map[int64][]Judged{1: good, 2: good, 3: weak, 4: weak}; !reflect.DeepEqual(judged, want) {
		t.Errorf("judged %+v, want %+v", judged, want)
	}
	_ = s.UpdateBrief(b.ID, func(b *Brief) error { b.Link = "https://paragraph.com/@x/1"; return nil })
	counts, _ = s.SourceCounts(at.Add(-time.Hour))
	if !reflect.DeepEqual(counts[1], SourceCount{Items: 2, InBriefs: 1, Last: at}) || !reflect.DeepEqual(counts[2], SourceCount{Items: 1, InBriefs: 1, Last: at}) ||
		!reflect.DeepEqual(counts[3], SourceCount{Items: 1}) {
		t.Errorf("after %+v: want one story for 1 and 2, when it was posted, none for 3, which was left out", counts)
	}
	ids, _ := s.ItemIDs(at.Add(-time.Hour))
	if len(ids) != 5 || !ids["d"] {
		t.Errorf("item IDs %v", ids)
	}
}

func TestASourcesHealth(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	src := Source{Added: now.Add(-30 * 24 * time.Hour)}
	if state, words, why := src.HealthAt(now); state != HealthNew || words != "New" || why != "Not collected yet" {
		t.Errorf("never collected: %s, %q, %q", state, words, why)
	}
	for i := range 12 {
		c := Collection{At: now.Add(time.Duration(i-12) * time.Hour), Found: 1}
		if i >= 9 {
			c.Error, c.Found = "500", 0
		}
		src.Collected(c)
	}
	if len(src.Health) != KeptCollections {
		t.Errorf("%d collections kept, want %d", len(src.Health), KeptCollections)
	}
	if state, words, why := src.HealthAt(now); state != HealthFailed || words != "Failed" || why != "Failed 3 of the last 10 collections: 500" {
		t.Errorf("%s, %q, %q", state, words, why)
	}
	src.Collected(Collection{At: now})
	// One failure says so at once, with what it said.
	src.Collected(Collection{At: now, Error: "402 Payment Required"})
	if state, words, why := src.HealthAt(now); state != HealthFailed || words != "Failed" || why != "Failed 4 of the last 10 collections: 402 Payment Required" {
		t.Errorf("after one failure: %s, %q, %q", state, words, why)
	}
	// Waiting for a key is no failure of its own.
	src.Collected(Collection{At: now, Skipped: "No key in Settings"})
	if state, words, why := src.HealthAt(now); state != HealthWaiting || words != "Skipped" || why != "No key in Settings" {
		t.Errorf("without its key: %s, %q, %q", state, words, why)
	}
	src.Collected(Collection{At: now})
	if state, words, _ := src.HealthAt(now); state != HealthGood || words != "OK" {
		t.Errorf("after a good one: %s, %q", state, words)
	}
	// A site read but for some of its places says how many failed, and
	// which, and the next good read is OK again.
	src.Collected(Collection{At: now, Found: 1, Visited: 4, Missed: 2, Misses: "Fees of Base: 503. Fees of Ink: 404"})
	if state, words, why := src.HealthAt(now); state != HealthSome || words != "2 failed" || why != "2 of 4 places failed. Fees of Base: 503. Fees of Ink: 404" || src.Errors != 0 {
		t.Errorf("some places failed: %s, %q, %q, %d errors", state, words, why, src.Errors)
	}
	// A walk that could read none failed.
	src.Collected(Collection{At: now, Error: "503", Visited: 2, Missed: 2, Misses: "Fees of Base: 503. Fees of Ink: 503"})
	if state, words, _ := src.HealthAt(now); state != HealthFailed || words != "Failed" {
		t.Errorf("every place failed: %s, %q", state, words)
	}
	src.Collected(Collection{At: now, Visited: 4})
	if state, words, _ := src.HealthAt(now); state != HealthGood || words != "OK" {
		t.Errorf("after every place was read: %s, %q", state, words)
	}
	// One with nothing new for weeks is OK, and says for how long.
	if state, words, why := src.HealthAt(now.Add(15 * 24 * time.Hour)); state != HealthGood || words != "OK" || why != "Nothing new for 15 days" {
		t.Errorf("quiet: %s, %q, %q", state, words, why)
	}
	src.Collected(Collection{At: now, Cost: 5000})
	src.Collected(Collection{At: now, Cost: 5000})
	if src.SpentIn(now) != 10000 || src.SpentIn(now.AddDate(0, 1, 0)) != 0 {
		t.Errorf("spent %+v", src.Spent)
	}
}

// What was spent so far this month comes to, by its end, what the days
// gone in Berlin say: half the month gone is twice as much. What was
// paid once, an account looked up, is counted once and not as a rate.
// In its first hour the month is on course for only what it spent.
func TestTheMonthIsOnCourseForItsRate(t *testing.T) {
	berlinAt := func(day, hour int) time.Time { return time.Date(2026, 12, day, hour, 0, 0, 0, Berlin) }
	cases := []struct {
		at                time.Time
		spent, once, want int64
	}{
		{berlinAt(15, 0), 14 * Micros, 0, 31 * Micros},
		{berlinAt(15, 0), 15 * Micros, 1 * Micros, 32 * Micros},
		{berlinAt(15, 0), 10_000, 10_000, 10_000},
		{berlinAt(1, 0).Add(30 * time.Minute), 3 * Micros, 0, 3 * Micros},
		{berlinAt(15, 0), 0, 0, 0},
	}
	for _, c := range cases {
		if got := OnCourse(c.spent, c.once, c.at); got != c.want {
			t.Errorf("%d spent by %s is on course for %d, want %d", c.spent, c.at, got, c.want)
		}
	}
}

// What Sources asks of the briefs each time it is read, over 30 briefs of
// 500 items in 100 scored stories each, in memory: the counts of the
// last 30 days.
func BenchmarkSourceCounts(b *testing.B) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s, err := Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		b.Fatal(err)
	}
	for day := range 30 {
		at := now.AddDate(0, 0, -day)
		br, err := s.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			b.Fatal(err)
		}
		err = s.UpdateBrief(br.ID, func(br *Brief) error {
			for i := range 500 {
				br.Items = append(br.Items, Item{ID: fmt.Sprintf("%d-%d", day, i), Source: int64(i % 80), At: at, Title: "A title of a post", Text: strings.Repeat("words ", 200)})
			}
			// The items in stories of five, each scored by the judge.
			for i := range 100 {
				st := Story{ID: fmt.Sprintf("s%d-%d", day, i), Score: i%5 + 1}
				for j := range 5 {
					st.Items = append(st.Items, fmt.Sprintf("%d-%d", day, 5*i+j))
				}
				br.Stories = append(br.Stories, st)
			}
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
	for b.Loop() {
		if _, err := s.SourceCounts(now.AddDate(0, 0, -30)); err != nil {
			b.Fatal(err)
		}
	}
}

// A removed source is neither listed nor read, and put back it is where
// it was, in the state it had. What needs a look is counted once, by
// the one rule Sources and Today share.
func TestRemovedSourcesAndTheTally(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	d := &Data{Sources: []*Source{
		{ID: 1, State: Active, Added: now},
		{ID: 2, State: Probation, Added: now},
		{ID: 3, State: Suggested, Added: now},
		{ID: 4, State: Active, Added: now, Errors: 1, Health: []Collection{{At: now, Error: "500"}}},
		{ID: 5, State: Active, Added: now, Health: []Collection{{At: now, Skipped: "No key in Settings"}}},
		{ID: 6, State: Active, Added: now.Add(-20 * 24 * time.Hour), Health: []Collection{{At: now}}},
		{ID: 7, State: Active, Added: now, Health: []Collection{{At: now, Found: 1, Visited: 4, Missed: 1, Misses: "Fees of Base: 503"}}},
	}}
	d.Sources[0].Collected(Collection{At: now, Found: 1})
	if _, err := d.RemoveSource(2); err != nil {
		t.Fatal(err)
	}
	if src := d.Source(2); src.State != Removed || src.Due() || src.NeedsLook(now) || len(d.Listed()) != 6 {
		t.Fatalf("removed: %+v, listed %d", src, len(d.Listed()))
	}
	// The quiet one, 6, is healthy and needs no look.
	want := Tally{Listed: 6, Read: 5, Healthy: 2, Failing: 2, Waiting: 1, Look: 3, Suggested: 1}
	if got := d.Tally(now); got != want {
		t.Fatalf("tally %+v, want %+v", got, want)
	}
	if src, err := d.PutBackSource(2); err != nil || src.State != Probation || d.Sources[1].ID != 2 {
		t.Fatalf("put back: %+v, %v", src, err)
	}
	if _, err := d.PutBackSource(2); err == nil {
		t.Fatal("a source was put back twice")
	}
}

// A brief's day is the day of its latest collection in Berlin, not the
// day it was scheduled for: Tim saw 14 December over the brief he worked
// on on the 12th, 12 December 2026.
func TestABriefsDayIsItsLatestCollection(t *testing.T) {
	for _, c := range []struct {
		name string
		to   time.Time
		want string
	}{
		{"a Saturday afternoon", time.Date(2026, 12, 12, 14, 46, 0, 0, Berlin), "2026-12-12"},
		{"late at night in UTC, the next day in Berlin", time.Date(2026, 12, 11, 23, 30, 0, 0, time.UTC), "2026-12-12"},
		{"after the send time on a Friday", time.Date(2026, 12, 11, 19, 48, 0, 0, Berlin), "2026-12-11"},
	} {
		b := Brief{Window: Window{To: c.to}, SendAt: time.Date(2026, 12, 14, 13, 0, 0, 0, Berlin), Step: StepScheduled}
		if got := b.Day().Format("2006-01-02"); got != c.want {
			t.Errorf("%s: day %s, want %s", c.name, got, c.want)
		}
	}
}

// Named is every story of one brief a line of the log names, whatever
// the act, and nothing of another brief or of an act on a source.
func TestTheLogNamesTheStoriesActedOn(t *testing.T) {
	s, _, _ := open(t)
	log := s.Decisions()
	for _, d := range []Decision{
		{Act: ActVariant, Brief: "2026-12-13", Story: "picked"},
		{Act: ActMove, Brief: "2026-12-13", Story: "moved"},
		{Act: ActAccept, Brief: "2026-12-12", Story: "yesterday"},
		{Act: ActSource, Source: 4},
	} {
		if _, err := log.Append(d); err != nil {
			t.Fatal(err)
		}
	}
	named, err := log.Named("2026-12-13")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]bool{"picked": true, "moved": true}; !maps.Equal(named, want) {
		t.Errorf("named %v, want %v", named, want)
	}
}

// Judged counts a story carried into a second brief once, and leaves
// out an item from before since, so a source is not judged on stories
// it gave before its time in its state.
func TestJudgedCountsAStoryOnceAndOnlyItemsSince(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	s, err := Open(afero.NewMemMapFs(), "/app", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	since := now.AddDate(0, 0, -3)
	for day := range 2 {
		at := now.AddDate(0, 0, -day)
		b, err := s.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateBrief(b.ID, func(b *Brief) error {
			b.Items = []Item{{ID: "a", Source: 1, At: at}, {ID: "old", Source: 2, At: since.Add(-time.Hour)}}
			b.Stories = []Story{{ID: "carried", Items: []string{"a", "old"}, Elsewhere: true}}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	judged, err := s.Judged(since)
	if err != nil {
		t.Fatal(err)
	}
	if len(judged[1]) != 1 || !judged[1][0].Weak || len(judged[2]) != 0 {
		t.Errorf("judged %+v, want the carried story once for source 1 and nothing for source 2's old item", judged)
	}
}

// A done story in the brief is written as accepted, the word a build
// before Done reads as done, and one a build before Done wrote as
// accepted is read as done. Out of the brief only Done says it.
func TestADoneStoryIsWrittenAsEveryBuildReadsIt(t *testing.T) {
	t.Parallel()
	s, _, c := open(t)
	b, err := s.NewBrief(c.now(), c.now().Add(-24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	err = s.UpdateBrief(b.ID, func(b *Brief) error {
		b.Stories = []Story{
			{ID: "in", State: StateBrief, Done: true},
			{ID: "queued", State: StateQueued, Done: true},
			{ID: "old", State: StateAccept},
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := s.BriefBytes(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Stories []Story }
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	got, err := s.Brief(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ file, read string }{{StateAccept, StateAccept}, {StateQueued, StateQueued}, {StateAccept, StateAccept}}
	for i, w := range want {
		if f, r := file.Stories[i], got.Stories[i]; f.State != w.file || r.State != w.read || !r.Done {
			t.Errorf("%s is written %q and read %q, done %v, want %q, %q and done", r.ID, f.State, r.State, r.Done, w.file, w.read)
		}
	}
}

// A collection's share of a day is what the month has left but for what
// the collections spent that day, over the days left with it, less what
// they spent, and the day starts at midnight in Berlin. A month of $31
// whose collections spent $10 on 19 December has $21 for the 12 days
// from 20 December, $1.75 a day. Find spending $1 on 20 December
// takes it off the days to come, $20 over 12, and the collections'
// $0.50 that day, in two calls, off the day: $1.17 left of it. On 21
// December, $19.50 over 11 days.
func TestADaysShareSpreadsTheMonthLeft(t *testing.T) {
	s, _, c := open(t)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, Berlin) }
	collect := func(d *Data, micros int64, when time.Time) error {
		if err := d.Paid(PaidX, micros, 0, when); err != nil {
			return err
		}
		d.Collecting(PaidX, micros, when)
		return nil
	}
	err := s.Update(func(d *Data) error {
		if err := d.SetSetting(XBudget, json.RawMessage(`31`), c.now()); err != nil {
			return err
		}
		if err := collect(d, 10*Micros, at(19, 10, 0)); err != nil {
			return err
		}
		if got := d.Share(PaidX, at(20, 0, 5)); got != 1_750_000 {
			t.Errorf("the share of 20 December is %d, want 1750000", got)
		}
		if err := d.Paid(PaidX, Micros, 0, at(20, 9, 0)); err != nil {
			return err
		}
		for _, minute := range []int{20, 30} {
			if err := collect(d, Micros/4, at(20, 23, minute)); err != nil {
				return err
			}
		}
		if got := d.Share(PaidX, at(20, 23, 45)); got != 1_166_666 {
			t.Errorf("the share left of 20 December is %d, want 1166666", got)
		}
		if got := d.Share(PaidX, at(21, 0, 15)); got != 1_772_727 {
			t.Errorf("the share of 21 December is %d, want 1772727", got)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A story with no items, like one Tim adds by hand, is written with an
// empty list, never null, so the brief file reads the same for every
// story, issue 244.
func TestAStoryWithNoItemsIsWrittenWithAnEmptyList(t *testing.T) {
	s, files, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrief(b.ID, func(b *Brief) error {
		b.Stories = append(b.Stories, Story{ID: "own-1", State: StateBrief})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	raw, err := afero.ReadFile(files, filepath.Join("/app", BriefsDir, b.ID, BriefFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"items": null`) {
		t.Errorf("a story with no items was written with null:\n%s", raw)
	}
}

// A story is aged when an item of it is FreshDays days before the
// brief, by dates in Berlin: a brief at 00:30 on the 20th in Berlin,
// still the 19th in UTC, is three days after a post of the 17th. A
// finding and an event grow old DatedBehind days later, since a site lists
// them days after the day they give, and an item of a story of Tim's own
// counts too: nothing stays, as Tim asked on 21 December 2026, issue 368,
// and for three days on the 27th. An item with no time says nothing, and nor
// does the old post a new reply answers.
func TestAStoryIsAgedThreeDaysAfterItsNewsBegan(t *testing.T) {
	t.Parallel()
	// 20 December, 00:30 in Berlin.
	to := time.Date(2026, 12, 19, 23, 30, 0, 0, time.UTC)
	item := func(id, kind string, at time.Time) Item { return Item{ID: id, Kind: kind, At: at} }
	b := Brief{
		Window: Window{To: to},
		Items: []Item{
			item("late", "post", time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)),
			item("night", "post", time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)),
			item("now", "post", to),
			item("finding", "finding", time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)),
			item("event", "event", time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)),
			item("listed late", "finding", time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)),
			item("hacked late", "event", time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)),
			item("timeless", "post", time.Time{}),
			{ID: "answered", Kind: "post", Answered: true, At: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)},
		},
		Stories: []Story{
			{ID: "a reply", Items: []string{"answered", "now"}},
			{ID: "an old reply", Items: []string{"answered", "night"}},
			{ID: "answered alone", Items: []string{"answered"}},
			{ID: "two", Items: []string{"now", "late"}},
			{ID: "three", Items: []string{"now", "night"}},
			{ID: "numbers", Items: []string{"finding", "now"}},
			{ID: "hack", Items: []string{"event"}},
			{ID: "listed late", Items: []string{"listed late", "hacked late"}},
			{ID: "timeless", Items: []string{"timeless", "now"}},
			{ID: OwnPrefix + "mine", Items: []string{"night"}},
			{ID: OwnPrefix + "note"},
			// Told as new, and research found the day it happened.
			{ID: "told late", Items: []string{"now"}, Research: &Research{Happened: &Happened{On: time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC)}}},
			{ID: "set aside", Items: []string{"now"}, Research: &Research{Aside: true, Happened: &Happened{On: time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC)}}},
		},
	}
	got := b.Aged()
	if want := map[string]bool{"an old reply": true, "answered alone": true, "three": true, "numbers": true, "hack": true, OwnPrefix + "mine": true, "told late": true}; !maps.Equal(got, want) {
		t.Errorf("aged %v, want %v", got, want)
	}
	if got := (&Brief{Items: b.Items, Stories: b.Stories}).Aged(); len(got) != 0 {
		t.Errorf("with no collection yet aged %v, want none", got)
	}
}
