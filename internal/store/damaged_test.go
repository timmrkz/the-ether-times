package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
)

// briefFiles is where the brief id is and where it goes once damaged.
func briefFiles(id string) (path, aside string) {
	return "/app/briefs/" + id + "/brief.json", "/app/briefs/" + id + "/brief.damaged.json"
}

// overwrite puts raw where the brief id is, as damage from outside does.
func overwrite(t *testing.T, files afero.Fs, id, raw string) {
	t.Helper()
	path, _ := briefFiles(id)
	if err := afero.WriteFile(files, path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
}

// One brief that is damaged is set aside whole and said once, and
// everything that reads several briefs goes on with the others, also after
// the app was opened again. The brief had gone out, so the email after it
// still counts it and nothing it told comes back as new. Before, each of
// these ended with cannot be read, and with them every Collect and every
// Publish, issue 560.
func TestADamagedBriefIsSetAsideAndTheRestGoesOn(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"cut short": `{"version":1,"items":[{"id"`, "empty": "", "a wrong byte": `{"version"x1}`,
		// JSON still, of which the time and the items cannot be read.
		"a wrong character in a time": `{"version":1,"window":{"to":"2x26-12-09T12:00:00Z"}}`, "a field of another kind": `{"version":1,"items":"none"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, files, c := open(t)
			old := oldBrief(t, s, start, start, true)
			c.at = start.Add(4 * 24 * time.Hour)
			b, err := s.OpenBrief(c.now())
			if err != nil {
				t.Fatal(err)
			}
			overwrite(t, files, old, raw)

			s = reopened(t, files, c)
			var heard []Damage
			s.HearDamage(func(d Damage) { heard = append(heard, d) })
			for range 2 {
				if n, err := s.OutBefore(b.ID); err != nil || n != 1 {
					t.Errorf("the email's number counts %d before it, %v, want the one that went out", n, err)
				}
				if sent, err := s.Sent(); err != nil || len(sent) != 1 {
					t.Errorf("Sent gave %v, %v", sent, err)
				}
				if seen, err := s.ItemIDs(start.AddDate(0, 0, -60)); err != nil || !seen["a"] {
					t.Errorf("what the brief told is new again: %v, %v", seen, err)
				}
				if _, err := s.RanPlaces(b.ID, PlaceRests); err != nil {
					t.Error(err)
				}
				if _, err := s.Forget(start.AddDate(0, 0, -60)); err != nil {
					t.Error(err)
				}
				if ids, err := s.Briefs(); err != nil || !slices.Equal(ids, []string{b.ID}) {
					t.Errorf("the briefs are %v, %v, want %s alone", ids, err, b.ID)
				}
				if days, err := s.BriefDays(); err != nil || len(days) != 1 {
					t.Errorf("the calendar has %v, %v, want the one that opens", days, err)
				}
				if _, err := s.Brief(old); !errors.Is(err, ErrDamaged) {
					t.Errorf("the damaged brief answered %v, want ErrDamaged", err)
				}
				if got, err := s.OpenBrief(c.now()); err != nil || got.ID != b.ID {
					t.Errorf("a Collect works on %q, %v, want %s", got.ID, err, b.ID)
				}
				if len(heard) != 1 || heard[0].Brief != old {
					t.Fatalf("heard %+v, want the brief once", heard)
				}
				// Opened again, it is known and not said again.
				s = reopened(t, files, c)
				s.HearDamage(func(d Damage) { heard = append(heard, d) })
			}
			// What is JSON stays, since another build may read it.
			if _, aside := briefFiles(old); json.Valid([]byte(raw)) {
				if moved, _ := afero.Exists(files, aside); moved {
					t.Error("the brief was moved")
				}
			}
			if got, err := s.BriefBytes(old); err != nil || string(got) != raw {
				t.Errorf("the file kept is %q, %v, want %q", got, err, raw)
			}
			if all, err := s.EveryBrief(); err != nil || !slices.Equal(all, []string{old, b.ID}) {
				t.Errorf("a report carries %v, %v", all, err)
			}
		})
	}
}

// A damaged brief with no index is found by whatever reads it first, and
// only its day is known of it then.
func TestADamagedBriefNobodyCountedCostsNothingElse(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	old := oldBrief(t, s, start, start, true)
	c.at = start.Add(24 * time.Hour)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	overwrite(t, files, old, "{")
	if err := files.Remove("/app/briefs/" + old + "/index.json"); err != nil {
		t.Fatal(err)
	}
	s = reopened(t, files, c)
	if n, err := s.OutBefore(b.ID); err != nil || n != 0 {
		t.Errorf("counted %d before it, %v", n, err)
	}
	if ids, err := s.Briefs(); err != nil || !slices.Equal(ids, []string{b.ID}) {
		t.Errorf("the briefs are %v, %v", ids, err)
	}
}

// The brief the user works on is damaged. The next Collect starts another,
// under an ID of its own, since the decision log and the newsletter service
// know the damaged one by its. What it had collected reached nobody, so it
// is news still, and the brief before it is not written into.
func TestADamagedNewestBriefMakesRoomForAnother(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	before := oldBrief(t, s, start.Add(-24*time.Hour), start.Add(-24*time.Hour), true)
	today, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateBrief(today.ID, func(b *Brief) error { b.Items = []Item{worded("new", start)}; return nil }); err != nil {
		t.Fatal(err)
	}
	overwrite(t, files, today.ID, "{")
	next, opened, err := s.BriefToCollect(c.now())
	if err != nil || !opened || next.ID != today.ID+"-2" {
		t.Fatalf("a Collect works on %q, opened %v, %v, want %s-2", next.ID, opened, err, today.ID)
	}
	if !next.Window.From.Equal(start.Add(-24 * time.Hour)) {
		t.Errorf("the brief starts at %v, want where %s ended", next.Window.From, before)
	}
	seen, err := s.ItemIDs(start.AddDate(0, 0, -60))
	if err != nil || seen["new"] || !seen["a"] {
		t.Errorf("seen before are %v, %v, want a of the brief that went out and not new", seen, err)
	}
	if got, _ := s.BriefBytes(today.ID); string(got) != "{" {
		t.Errorf("the damaged file is %q now", got)
	}
}

// The brief sent yesterday is damaged before the app was opened again. The
// next Collect starts where it ended and drops what it told, and the email
// has the number after it. Before, only an app opened since had written down
// that it went out, so its number and its news went out again.
func TestTheBriefJustSentIsDamaged(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	oldBrief(t, s, start, start, true)
	sent := start.Add(24 * time.Hour)
	last := oldBrief(t, s, sent, sent, true)
	overwrite(t, files, last, "{")
	c.at = sent.Add(24 * time.Hour)
	for range 2 {
		s = reopened(t, files, c)
		b, _, err := s.BriefToCollect(c.now())
		if err != nil {
			t.Fatal(err)
		}
		if !b.Window.From.Equal(sent) {
			t.Errorf("the next brief starts at %v, want %v", b.Window.From, sent)
		}
		if n, err := s.OutBefore(b.ID); err != nil || n != 2 {
			t.Errorf("the email's number counts %d before it, %v, want 2", n, err)
		}
		if seen, err := s.ItemIDs(start); err != nil || !seen["a"] {
			t.Errorf("what it told is new again: %v, %v", seen, err)
		}
	}
}

// A brief before a damaged one that went out is over, though it never went
// out itself.
func TestNoBriefBeforeADamagedOneThatWentOutIsWorkedOn(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	before := oldBrief(t, s, start, start, false)
	last := oldBrief(t, s, start.Add(time.Minute), start.Add(time.Minute), true)
	overwrite(t, files, last, "{")
	c.at = start.Add(time.Hour)
	b, opened, err := reopened(t, files, c).BriefToCollect(c.now())
	if err != nil || !opened || b.ID == before || b.ID == last {
		t.Errorf("a Collect works on %q, opened %v, %v, want a new one", b.ID, opened, err)
	}
}

// A damaged brief that is put right is a brief again.
func TestADamagedBriefPutRightIsABriefAgain(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	old := oldBrief(t, s, start, start, true)
	path, _ := briefFiles(old)
	whole, err := afero.ReadFile(files, path)
	if err != nil {
		t.Fatal(err)
	}
	overwrite(t, files, old, `{"version":1,"items":"none"}`)
	if _, err := s.Brief(old); !errors.Is(err, ErrDamaged) {
		t.Fatalf("answered %v, want ErrDamaged", err)
	}
	overwrite(t, files, old, string(whole))
	s = reopened(t, files, c)
	if _, err := s.Brief(old); err != nil {
		t.Error(err)
	}
	if ids, err := s.Briefs(); err != nil || !slices.Equal(ids, []string{old}) {
		t.Errorf("the briefs are %v, %v", ids, err)
	}
}

// A brief of the build that kept the links of pages where the closest stories
// are now is read, and so is one that holds those stories.
func TestABriefWithLinksForItsClosestStoriesIsRead(t *testing.T) {
	t.Parallel()
	s, files, _ := open(t)
	id := oldBrief(t, s, start, start, true)
	overwrite(t, files, id, `{"version":1,"stories":[{"id":"a","research":{"near":["https://news.example/whale"]}},{"id":"b","research":{"near":[{"story":"c","close":0.7,"named":true}]}}]}`)
	b, err := s.Brief(id)
	if err != nil {
		t.Fatal(err)
	}
	if a := b.Stories[0].Research.Near; len(a) != 1 || a[0] != (Near{}) {
		t.Errorf("a link is read as %+v", a)
	}
	if near := b.Stories[1].Research.Near; len(near) != 1 || near[0].Story != "c" || near[0].Close != 0.7 || !near[0].Named {
		t.Errorf("a story is read as %+v", near)
	}
}

// noReads is a disk that does not give a brief's file.
type noReads struct{ afero.Fs }

func (n noReads) Open(name string) (afero.File, error) {
	if strings.HasSuffix(name, "/brief.json") {
		return nil, fs.ErrPermission
	}
	return n.Fs.Open(name)
}

// Only damage is set aside. A brief of a newer build, whatever is
// in it, and one the disk does not give right now are all whole, so
// they stay where they are for whoever can read them.
func TestABriefThatIsWholeIsNeverSetAside(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		raw   string
		under func(afero.Fs) afero.Fs
	}{
		"of a newer build": {raw: `{"version":99}`},
		"of a newer build, with fields this one cannot read": {raw: `{"version":99,"items":"none"}`},
		"on a disk that does not give it":                    {raw: `{"version":1}`, under: func(f afero.Fs) afero.Fs { return noReads{f} }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, files, c := open(t)
			b, err := s.OpenBrief(start)
			if err != nil {
				t.Fatal(err)
			}
			overwrite(t, files, b.ID, tt.raw)
			on := files
			if tt.under != nil {
				on = tt.under(files)
			}
			s = reopened(t, on, c)
			s.HearDamage(func(d Damage) { t.Errorf("said %+v is damaged", d) })
			if _, err := s.Brief(b.ID); err == nil || errors.Is(err, ErrDamaged) {
				t.Errorf("answered %v, want why it cannot be read", err)
			}
			path, aside := briefFiles(b.ID)
			if got, err := afero.ReadFile(files, path); err != nil || string(got) != tt.raw {
				t.Errorf("the brief is %q, %v, want it left alone", got, err)
			}
			if has, _ := afero.Exists(files, aside); has {
				t.Error("the brief was set aside")
			}
		})
	}
}

// The words of other people in a damaged brief go when they go
// from every other brief, and the brief is still counted after.
func TestForgetEmptiesADamagedBrief(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{"set aside": `{"items":[{"text":"What they wrote"`, "left in its place": `{"version":1,"items":"What they wrote"}`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, files, c := open(t)
			old := oldBrief(t, s, start, start, true)
			c.at = start.Add(24 * time.Hour)
			b, err := s.OpenBrief(c.now())
			if err != nil {
				t.Fatal(err)
			}
			if err := s.AddPages(old, "s1", []ResearchPage{{}}); err != nil {
				t.Fatal(err)
			}
			overwrite(t, files, old, raw)
			if _, err := s.Forget(start.Add(-time.Hour)); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Brief(old); !errors.Is(err, ErrDamaged) {
				t.Fatalf("answered %v, want ErrDamaged", err)
			}
			if got, _ := s.BriefBytes(old); len(got) == 0 {
				t.Fatal("a brief not old yet was emptied")
			}
			if _, err := s.Forget(start.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			if got, err := s.BriefBytes(old); err != nil || len(got) != 0 {
				t.Errorf("the file still holds %q, %v", got, err)
			}
			if has, _ := afero.DirExists(files, "/app/briefs/"+old+"/pages"); has {
				t.Error("the pages research read are still there")
			}
			if n, err := reopened(t, files, c).OutBefore(b.ID); err != nil || n != 1 {
				t.Errorf("counted %d before it, %v, want 1", n, err)
			}
		})
	}
}

// A line of the decision log that is damaged is passed over and said once,
// and every other line is read. Nothing rewrites it, and no line written
// after it takes its number.
func TestADamagedLineOfTheLogIsPassedOver(t *testing.T) {
	t.Parallel()
	const one, two, three = `{"seq":1,"act":"accept","story":"a"}`, `{"seq":2,"act":"accept","story":"b"}`, `{"seq":3,"act":"accept","story":"c"}`
	const bad = `x"seq":0,"act":"accept","story":"z"}`
	for name, tt := range map[string]struct {
		lines []string
		read  []int64
		first int
		next  int64
	}{
		"the first":  {[]string{bad, two, three}, []int64{2, 3}, 1, 4},
		"the middle": {[]string{one, bad, three}, []int64{1, 3}, 2, 4},
		"the last":   {[]string{one, two, bad}, []int64{1, 2}, 3, 4},
		"every one":  {[]string{bad, bad}, nil, 1, 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, files, _ := open(t)
			raw := strings.Join(tt.lines, "\n") + "\n"
			if err := afero.WriteFile(files, "/app/decisions.jsonl", []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			var heard []Damage
			s.HearDamage(func(d Damage) { heard = append(heard, d) })
			all, err := s.Decisions().All()
			if err != nil {
				t.Fatal(err)
			}
			var read []int64
			for _, d := range all {
				read = append(read, d.Seq)
			}
			if !slices.Equal(read, tt.read) {
				t.Errorf("read the lines %v, want %v", read, tt.read)
			}
			d, err := s.Decisions().Append(Decision{Act: ActNote})
			if err != nil || d.Seq != tt.next {
				t.Errorf("the next line is %d, %v, want %d", d.Seq, err, tt.next)
			}
			bads := strings.Count(raw, bad)
			if len(heard) != 1 || heard[0] != (Damage{Lines: bads, First: tt.first}) {
				t.Errorf("heard %+v, want %d lines from line %d once", heard, bads, tt.first)
			}
			if got, _ := s.Decisions().Bytes(); !strings.HasPrefix(string(got), raw) {
				t.Errorf("the log was rewritten: %q", got)
			}
		})
	}
}
