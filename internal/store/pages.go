package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// PagesDir is the folder in a brief's folder that holds the pages
// research read for its stories, a file for each story, see
// ResearchPage. They are kept so a way of asking can be tried again on
// the pages Tim's research really read, as Tim chose on 20 December
// 2026, see docs/decisions/2026-12-20-research-keeps-the-pages-it-read.md.
// Those of a story in any brief, sent or not, stay as long as the brief, and
// Forget takes the others away with the words of the brief's items, once they
// are among its texts, see TextsFile.
const PagesDir = "pages"

// ResearchPage is one page as research gave it to the model: its link,
// its title, its text and the links it shows, and when it was read.
type ResearchPage struct {
	Link  string `json:"link"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
	// Uncut is all of the page's text, never written here, see TextsFile, and
	// empty where the app did not read the page itself.
	Uncut string    `json:"-"`
	Links []string  `json:"links,omitempty"`
	At    time.Time `json:"at"`
	// Day is when the page was published, as it says itself or the archive has
	// it, zero where neither does, and on a page kept before 28 December 2026.
	Day time.Time `json:"day,omitzero"`
}

// pagesMostBytes is the most a story's file is read to: a run reads 16
// pages at most, each a few thousand letters, so a file far past it went
// wrong, and is started again rather than read.
const pagesMostBytes = 16 << 20

func (s *Store) pagesDir(brief string) (string, error) {
	path, err := s.briefPath(brief)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), PagesDir), nil
}

func (s *Store) pagesPath(brief, story string) (string, error) {
	dir, err := s.pagesDir(brief)
	if err != nil {
		return "", err
	}
	if story == "" || strings.ContainsAny(story, `/\`) || strings.HasPrefix(story, ".") {
		return "", fmt.Errorf("%q is no story", story)
	}
	return fileio.SafeChildIn(s.files, dir, story+".json")
}

// AddPages keeps the pages research read for the story of brief, with
// those it read before: a page read again replaces its older copy where
// it stood. Like points, every page can be read again, so the file is
// written without a flush, and one that cannot be read is no file.
func (s *Store) AddPages(brief, story string, pages []ResearchPage) error {
	if len(pages) == 0 {
		return nil
	}
	path, err := s.pagesPath(brief, story)
	if err != nil {
		return err
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	all := s.readPages(path)
	for _, p := range pages {
		if i := slices.IndexFunc(all, func(q ResearchPage) bool { return q.Link == p.Link }); i >= 0 {
			all[i] = p
			continue
		}
		all = append(all, p)
	}
	body, err := json.Marshal(all)
	if err != nil {
		return err
	}
	if err := s.files.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return fileio.WriteUnflushed(s.files, path, body)
}

// Pages is the pages kept for the story of brief, none when there are none or
// they cannot be read.
func (s *Store) Pages(brief, story string) []ResearchPage {
	path, err := s.pagesPath(brief, story)
	if err != nil {
		return nil
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.readPages(path)
}

// PagesOf is every page kept for the story, in whichever brief its research
// read it, each once, as it was read last: a story carried into the next brief
// leaves the pages of its first days where they were read.
func (s *Store) PagesOf(story string) []ResearchPage {
	briefs, err := s.Briefs()
	if err != nil {
		return nil
	}
	var out []ResearchPage
	had := map[string]bool{}
	for _, brief := range slices.Backward(briefs) {
		for _, p := range s.Pages(brief, story) {
			if !had[p.Link] {
				had[p.Link] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// PagesIn is every page research kept in brief, of a story that is no longer in it too.
func (s *Store) PagesIn(brief string) []ResearchPage {
	dir, err := s.pagesDir(brief)
	if err != nil {
		return nil
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	names, err := afero.ReadDir(s.files, dir)
	if err != nil {
		return nil
	}
	var out []ResearchPage
	for _, info := range names {
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".json") {
			continue
		}
		if path, err := fileio.SafeChildIn(s.files, dir, info.Name()); err == nil {
			out = append(out, s.readPages(path)...)
		}
	}
	return out
}

// readPages is the pages of the file at path, none when there is none
// or it cannot be read, with the briefs lock held.
func (s *Store) readPages(path string) []ResearchPage {
	info, err := s.files.Stat(path)
	if err != nil || info.Size() > pagesMostBytes {
		return nil
	}
	raw, err := afero.ReadFile(s.files, path)
	if err != nil {
		return nil
	}
	var all []ResearchPage
	if json.Unmarshal(raw, &all) != nil {
		return nil
	}
	return all
}

// PagesBytes is the files of pages research kept for the stories of
// brief, by story, as they are on disk, for Report a Problem.
func (s *Store) PagesBytes(brief string) (map[string][]byte, error) {
	dir, err := s.pagesDir(brief)
	if err != nil {
		return nil, err
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	names, err := afero.ReadDir(s.files, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, info := range names {
		story, ok := strings.CutSuffix(info.Name(), ".json")
		if !ok || info.IsDir() || info.Size() > pagesMostBytes {
			continue
		}
		path, err := fileio.SafeChildIn(s.files, dir, info.Name())
		if err != nil {
			continue
		}
		raw, err := afero.ReadFile(s.files, path)
		if err != nil {
			return nil, err
		}
		out[story] = raw
	}
	return out, nil
}

// otherPages is the files of pages of brief whose story is none of briefed, with
// the briefs lock held.
func (s *Store) otherPages(brief string, briefed map[string]bool) []string {
	dir, err := s.pagesDir(brief)
	if err != nil {
		return nil
	}
	names, err := afero.ReadDir(s.files, dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, info := range names {
		if briefed[strings.TrimSuffix(info.Name(), ".json")] {
			continue
		}
		if path, err := fileio.SafeChildIn(s.files, dir, info.Name()); err == nil {
			out = append(out, path)
		}
	}
	return out
}
