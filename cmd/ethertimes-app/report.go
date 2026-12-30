package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/engine"
	"ethertimes/engine/fileio"
	istore "ethertimes/internal/store"
)

// A report of a problem: one zip on the Desktop that a customer sends us,
// with what they say happened, the app's log and what we need to read it.
// It holds every brief, whole, in briefs/, and about.json names the one
// Today shows: their stories and items, Tim's notes and every draft with
// what each Write was asked, as he chose on 14 December 2026, since a
// fault in drafting cannot be read from the log, which never holds them.
// Every brief, since his notes were on yesterday's when today's had
// just been opened. pages/ holds the pages research read for the
// stories of the last week's briefs, a file a story, so a way of asking can be tried again
// on them. decisions.jsonl is every act and every undo in the order they
// came, as he chose on 22 December 2026, since a brief shows how a story
// ended and never what was done to it on the way. sources.json holds what Find sources works from and
// what it found: the sources, the searches and how its last run ended,
// since Tim's report of 14 December 2026 could not say where a source
// came from. laboratory.json is what the tests of a build gave, where the user
// ran them, with the questions they asked and the sentences found, and laboratory/ the
// pages they opened, since they are run to be sent, see laboratory.go. memory.json is the
// links between stories it made on 29 December 2026, IDs alone, see
// internal/memory. goroutines.txt and the process in about.json say what
// the app's own process ran and used, since his report of 15 December
// could not say where a running fan and 4 GB came from. Paths under the
// home folder are written as ~, so the Mac's user name does not travel. Bugs in the
// sidebar, bugs.go and docs/LOGGING.md.

// reportPagesBriefs is how many of the newest briefs a report carries
// the pages research read for: a week, about 170 pages a day of 3,000
// letters and the links shown, some 8 MB before the zip squeezes it,
// where all 60 days the app keeps would be about 65 MB.
const reportPagesBriefs = 7

// reportLabFor is how long after a run of the Laboratory a report still carries what
// its tests kept, some 20 MB of pages: it is made to be sent once.
const reportLabFor = 3 * 24 * time.Hour

// pagesOf is the briefs, of all of them oldest first, a report carries
// the pages of, see reportPagesBriefs.
func pagesOf(briefs []string) map[string]bool {
	out := map[string]bool{}
	for _, id := range briefs[max(0, len(briefs)-reportPagesBriefs):] {
		out[id] = true
	}
	return out
}

// What the person may write, a few pages at most.
const reportWordsMax = 20000

// reportFolder is where a report is put: the Desktop, or the home folder
// when there is none.
func reportFolder() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return os.TempDir()
	}
	if desk := filepath.Join(home, "Desktop"); dirExists(desk) {
		return desk
	}
	return home
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// aboutMachine is what a report says about the app and the machine.
type aboutMachine struct {
	Made      string `json:"made"`
	Build     string `json:"build"`
	Run       string `json:"run"`
	OS        string `json:"os"`
	OSVersion string `json:"osVersion,omitempty"`
	Arch      string `json:"arch"`
	Chip      string `json:"chip,omitempty"`
	MemoryGB  int64  `json:"memoryGB,omitempty"`
	// Brief is the brief Today showed, of those in briefs/.
	Brief string `json:"brief,omitempty"`
	// Process is what the app's own process had used by the report.
	Process appUse `json:"process"`
}

func machine() aboutMachine {
	a := aboutMachine{
		Made: time.Now().Format(time.RFC3339), Build: runningVersion(), Run: theLog.run,
		OS: runtime.GOOS, Arch: runtime.GOARCH, MemoryGB: engine.MachineMemory() >> 30,
		Process: appNow(),
	}
	a.OSVersion, a.Chip = systemAbout()
	return a
}

// homeless writes the home folder as ~ wherever it is named.
func homeless(b []byte) []byte {
	home, err := os.UserHomeDir()
	if err != nil || len(home) < 2 {
		return b
	}
	return bytes.ReplaceAll(b, []byte(home), []byte("~"))
}

// ReportProblem writes a report of a problem to the Desktop, shows it in
// Finder and closes the report window, with what the person says
// happened and the pictures they attached. It gives the report's path,
// and lets go of the draft it was made from.
func (f *EtherTimes) ReportProblem(what string) (string, error) {
	what = cut(what, reportWordsMax)
	sent, pictures := f.report.reportPictures()
	theLog.line(zerolog.InfoLevel, "report").Int("characters", len(what)).Int("pictures", len(pictures)).Msg("a report of a problem is being made")
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	add := func(name string, data []byte) error {
		w, err := z.Create("The Ether Times report/" + name)
		if err != nil {
			return err
		}
		_, err = w.Write(homeless(data))
		return err
	}
	if strings.TrimSpace(what) != "" {
		if err := add("what-happened.txt", []byte(strings.TrimSpace(what)+"\n")); err != nil {
			return "", err
		}
	}
	m := machine()
	var briefs []string
	if f.store != nil {
		m.Brief = f.shown()
		var err error
		if briefs, err = f.store.data.EveryBrief(); err != nil {
			theLog.line(zerolog.WarnLevel, "report").Err(err).Msg("the report goes without the briefs, which could not be listed")
		}
	}
	about, _ := json.MarshalIndent(m, "", "  ")
	if err := add("about.json", about); err != nil {
		return "", err
	}
	// Every goroutine the app runs, grouped by where it stands, so a loop
	// or a leak in a report can be read back to its code. A stack names
	// functions and files, never the text an item, a note or a draft holds.
	var stacks bytes.Buffer
	if err := pprof.Lookup("goroutine").WriteTo(&stacks, 1); err == nil {
		if err := add("goroutines.txt", stacks.Bytes()); err != nil {
			return "", err
		}
	}
	if f.store != nil {
		if err := add("settings.json", reportSettings(f.store)); err != nil {
			return "", err
		}
		if err := add("sources.json", reportSources(f.store.data)); err != nil {
			return "", err
		}
		decisions, err := f.store.data.Decisions().Bytes()
		if err != nil {
			theLog.line(zerolog.WarnLevel, "report").Err(err).Msg("the report goes without the decision log, which could not be read")
		}
		if len(decisions) > 0 {
			if err := add(istore.DecisionsName, decisions); err != nil {
				return "", err
			}
		}
		for _, of := range []struct {
			name string
			read func() ([]byte, error)
		}{{istore.LabName, f.store.data.Lab}, {istore.MemoryName, f.store.data.Memory}} {
			tried, err := of.read()
			if err != nil {
				theLog.line(zerolog.WarnLevel, "report").Err(err).Str("file", of.name).Msg("the report goes without what the Laboratory gave, which could not be read")
			}
			if len(tried) > 0 {
				if err := add(of.name, tried); err != nil {
					return "", err
				}
			}
		}
		// What those tests kept beside it, the pages they opened.
		kept, err := f.store.data.LabFiles(f.store.data.Now().Add(-reportLabFor))
		if err != nil {
			theLog.line(zerolog.WarnLevel, "report").Err(err).Msg("the report goes without the pages the Laboratory opened")
		}
		for _, name := range kept {
			body, err := f.store.data.LabFile(name)
			if err != nil {
				theLog.line(zerolog.WarnLevel, "report").Err(err).Str("file", name).Msg("the report goes without a page the Laboratory opened")
				continue
			}
			if err := add(istore.LabFilesName+"/"+name+".json", body); err != nil {
				return "", err
			}
		}
		withPages := pagesOf(briefs)
		for _, id := range briefs {
			data, err := f.store.data.BriefBytes(id)
			if err != nil {
				theLog.line(zerolog.WarnLevel, "report").Err(err).Str("brief", id).Msg("the report goes without a brief, which could not be read")
				continue
			}
			if err := add("briefs/"+id+".json", data); err != nil {
				return "", err
			}
			// What the app chose for the brief, so a way of learning from it can be
			// tried again on all there is. IDs and numbers alone.
			chosen, err := f.store.data.Choices(id)
			if err != nil {
				theLog.line(zerolog.WarnLevel, "report").Err(err).Str("brief", id).Msg("the report goes without what the app chose for a brief")
			}
			if len(chosen) > 0 {
				body, _ := json.Marshal(chosen)
				if err := add("choices/"+id+".json", body); err != nil {
					return "", err
				}
			}
			// The pages research read for the stories of the last
			// reportPagesBriefs briefs, so a way of asking can be tried
			// again on what the runs really read.
			if !withPages[id] {
				continue
			}
			pages, err := f.store.data.PagesBytes(id)
			if err != nil {
				theLog.line(zerolog.WarnLevel, "report").Err(err).Str("brief", id).Msg("the report goes without the pages research read for a brief")
			}
			for _, story := range slices.Sorted(maps.Keys(pages)) {
				if err := add("pages/"+id+"/"+story+".json", pages[story]); err != nil {
					return "", err
				}
			}
		}
	}
	for _, path := range theLog.files() {
		data, err := readLog(path)
		if err != nil {
			continue
		}
		if err := add("logs/"+logName(path), data); err != nil {
			return "", err
		}
	}
	// The pictures and recordings go as they are, since home is not in a
	// picture's pixels and replacing it in them would spoil the file. A
	// recording is stored, not squeezed, since it is squeezed already.
	shots, films := 0, 0
	for _, f := range pictures {
		h := &zip.FileHeader{Method: zip.Deflate}
		if f.ending == "png" {
			shots++
			h.Name = fmt.Sprintf("The Ether Times report/pictures/%d.png", shots)
		} else {
			films++
			h.Name = fmt.Sprintf("The Ether Times report/recordings/%d.%s", films, f.ending)
			h.Method = zip.Store
		}
		w, err := z.CreateHeader(h)
		if err == nil {
			_, err = w.Write(f.data)
		}
		if err != nil {
			return "", err
		}
	}
	// The trace lines of the last while, kept in memory and in no file,
	// see appLog.
	if recent := theLog.recent.all(); len(recent) > 0 {
		if err := add("logs/recent-frames.log", recent); err != nil {
			return "", err
		}
	}
	if err := z.Close(); err != nil {
		return "", err
	}
	folder, show := f.reportFolder, f.showReport
	if folder == nil {
		folder = reportFolder
	}
	if show == nil {
		show = showInFolder
	}
	path := freeName(folder(), "The Ether Times report "+time.Now().Format("2006-01-02 15.04"), ".zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		return "", fmt.Errorf("the report could not be saved: %w", err)
	}
	theLog.line(zerolog.InfoLevel, "report").Int("bytes", buf.Len()).Int("pictures", len(pictures)).Msg("a report of a problem was made")
	f.report.clear(sent)
	_ = show(path)
	// Finder has what was made, and the window it was made in has done
	// its work, as Tim asked.
	f.report.closeWindow("report")
	return path, nil
}

// reportSettings is settings.json: the models the settings name, and what
// the user changed in Settings of the editor and the brief. The prompts are
// made of those words, the editorial brief above all, so without them no
// question the app asked can be asked again from a report, see
// internal/prompts. One left as the app came with is not in it, or a change to
// what the app comes with could not be told from the user's own word.
func reportSettings(st *store) []byte {
	said := struct {
		Settings
		Said map[string]json.RawMessage `json:"settings"`
	}{Settings: st.Settings(), Said: map[string]json.RawMessage{}}
	st.data.Read(func(d *istore.Data) {
		for _, s := range d.AllSettings() {
			_, changed := d.Settings[s.Key]
			if changed && (s.Group == istore.GroupEditor || s.Group == istore.GroupBrief) {
				said.Said[s.Key] = s.Value
			}
		}
	})
	b, _ := json.MarshalIndent(said, "", "  ")
	return b
}

// foundInReport is what a report says of Find sources, and the tags, which
// Write names the people and projects of a story by.
type foundInReport struct {
	Sources  []*istore.Source  `json:"sources"`
	Searches []*istore.Search  `json:"searches"`
	Excluded istore.Exclusions `json:"excluded,omitzero"`
	Found    *istore.FindEnd   `json:"found,omitempty"`
	Tags     istore.Tags       `json:"tags,omitempty"`
}

// reportSources is sources.json: the sources and searches as they are,
// and how the last run of Find sources ended. The cursor of the user's
// bookmarks on X is left out: X shows a person's bookmarks to nobody
// else, and it names them.
func reportSources(st *istore.Store) []byte {
	var b []byte
	st.Read(func(d *istore.Data) {
		srcs := slices.Clone(d.Sources)
		for i, src := range srcs {
			if src.Kind == istore.KindBookmarks {
				bare := *src
				bare.Cursor = ""
				srcs[i] = &bare
			}
		}
		b, _ = json.MarshalIndent(foundInReport{
			Sources: srcs, Searches: d.Searches, Excluded: d.Excluded,
			Found: d.Found, Tags: d.Tags,
		}, "", "  ")
	})
	return b
}

// readLog reads one of the log's files, the older ones unpacked.
func readLog(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil || !strings.HasSuffix(path, ".gz") {
		return data, err
	}
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, 64<<20))
}

// freeName is a path in dir that nothing has yet: the name, or the name
// with a number after it.
func freeName(dir, name, ext string) string {
	path := filepath.Join(dir, name+ext)
	for i := 2; fileio.IsFile(afero.NewOsFs(), path); i++ {
		path = filepath.Join(dir, fmt.Sprintf("%s %d%s", name, i, ext))
	}
	return path
}

// logName is the name a file of the log has in a report, written like
// every other name there, in small letters with hyphens:
// app-2026-10-09T10-00-00.000.log.gz, as lumberjack keeps an older file,
// is app-2026-10-09-10-00-00.000.log.
func logName(path string) string {
	return strings.ToLower(strings.Replace(strings.TrimSuffix(filepath.Base(path), ".gz"), "T", "-", 1))
}
