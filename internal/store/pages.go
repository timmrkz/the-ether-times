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
// 2026, see docs/decisions/2026-12-20-research-keeps-the-pages-it-read.md,
// and so the story's next run finds there what a new note asks.
// They are other people's words, so Forget takes the folder away with
// the words of the brief's items.
const PagesDir = "pages"

// ResearchPage is one page as research gave it to the model: its link,
// its title, its text and the links it shows, and when it was read.
type ResearchPage struct {
	Link  string    `json:"link"`
	Title string    `json:"title,omitempty"`
	Text  string    `json:"text,omitempty"`
	Links []string  `json:"links,omitempty"`
	At    time.Time `json:"at"`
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
	return s.writePages(path, all)
}

// Pages is the pages research read for the story of brief, none when none are
// kept, for the story's next run.
func (s *Store) Pages(brief, story string) ([]ResearchPage, error) {
	path, err := s.pagesPath(brief, story)
	if err != nil {
		return nil, err
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	return s.readPages(path), nil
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

// carryPages gives the brief to the pages research read for story in the brief
// from, which keeps its own, with the briefs lock held. A story whose pages
// cannot be read or written is carried without them, since its brief stands
// already and every page can be read again.
func (s *Store) carryPages(from, to, story string) {
	was, err := s.pagesPath(from, story)
	if err != nil {
		return
	}
	path, err := s.pagesPath(to, story)
	if err != nil {
		return
	}
	if all := s.readPages(was); len(all) > 0 {
		_ = s.writePages(path, all)
	}
}

// writePages keeps all in the file at path, with the briefs lock held.
func (s *Store) writePages(path string, all []ResearchPage) error {
	body, err := json.Marshal(all)
	if err != nil {
		return err
	}
	if err := s.files.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return fileio.WriteUnflushed(s.files, path, body)
}

// removePages takes the pages of brief away, with the briefs lock held.
func (s *Store) removePages(brief string) error {
	dir, err := s.pagesDir(brief)
	if err != nil {
		return err
	}
	return s.files.RemoveAll(dir)
}
