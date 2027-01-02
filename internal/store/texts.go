package store

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// TextsFile is the file in a brief's folder that holds every text the app
// was given while it was the brief worked on, each as its source gave it,
// whole: the posts and articles a Collect read, the pages their links lead
// to and the pages research read. brief.json and PagesDir hold no more of
// each than the language model is shown, since they are read and written
// while a person waits.
//
// It is a line of JSON for each text, packed with zstd, a frame for each
// AddTexts, and only ever appended to, so keeping more costs no more the
// longer the day is. A text read again that says something else is a line of
// its own, and both stay: a page is at times a teaser, and which reading is
// the better one is for who reads them to say.
//
// Nothing takes it away. The user said on 2 January 2027 that the app "needs
// to keep the sources as they are", and was not sure how long, so the session
// that built it chose no end: a memory made of these texts is made again from
// the first of them each time its design changes, and what is gone cannot be
// fetched again. See
// docs/decisions/2027-01-02-the-whole-text-of-a-source-is-kept.md.
const TextsFile = "texts.jsonl.zst"

// Text is one text as its source gave it.
type Text struct {
	// Of is the ID of the item it is, or the link of the page.
	Of string `json:"of"`
	// Kind is the item's kind, TextPage for a page that was read, or TextCard
	// for what a source said of a link beside it.
	Kind  string `json:"kind"`
	Link  string `json:"link,omitempty"`
	Title string `json:"title,omitempty"`
	By    string `json:"by,omitempty"`
	// Text is in the lines its source has. Those of a web page have the marks of
	// Linked.Laid.
	Text string `json:"text,omitempty"`
	// Raw is what its source sent, where Text was made of it and it is no whole web
	// page: the HTML of an article in a feed or of a forum's post, the Markdown of
	// GitHub. Text has no columns of its tables and not where its links stand.
	Raw string `json:"raw,omitempty"`
	// Series is the numbers a finding was found in.
	Series *Series `json:"series,omitempty"`
	// Links are the links in an item, each of which may be a text too.
	Links []string `json:"links,omitempty"`
	// At is when the app read it, zero for an item of before 2 January 2027, and Day
	// when it came out, zero where nothing says.
	At  time.Time `json:"at,omitzero"`
	Day time.Time `json:"day,omitzero"`
}

// The kinds of a Text that is no item.
const (
	TextPage = "page"
	TextCard = "card"
)

// textsMostBytes is the most the texts of one brief are unpacked to, some
// hundred times a day's: a file past it went wrong.
const textsMostBytes = 1 << 30

// frameStart is how every zstd frame begins.
var frameStart = []byte{0x28, 0xb5, 0x2f, 0xfd}

// TextsOf is the item as a text, at the time it was read, and the cards its
// source gave beside its links. Pages the collection read are not among them,
// see TextOfPage.
func TextsOf(it Item, at time.Time) []Text {
	out := []Text{{Of: it.ID, Kind: it.Kind, Link: it.URL, Title: it.Title, By: it.Author, Text: cmp.Or(it.Uncut, it.Text), Raw: it.Raw, Series: it.Series, Links: it.Links, At: at, Day: it.At}}
	for _, l := range it.Linked {
		if !l.Followed && (l.Title != "" || l.Text != "") {
			out = append(out, Text{Of: l.URL, Kind: TextCard, Link: l.URL, Title: l.Title, Text: cmp.Or(l.Uncut, l.Text), At: at})
		}
	}
	return out
}

// TextOfPage is a page that was read, at the time it was.
func TextOfPage(l Linked, at time.Time) Text {
	return Text{Of: l.URL, Kind: TextPage, Link: l.URL, Title: l.Title, Text: cmp.Or(l.Uncut, l.Whole, l.Text), Raw: l.Raw, At: at, Day: l.Published}
}

// TextsOfPages is the pages research read, but for those the app had already, as
// the copy of an item, whose text it has too.
func TextsOfPages(pages []ResearchPage) []Text {
	var out []Text
	for _, p := range pages {
		if p.Uncut != "" {
			out = append(out, Text{Of: p.Link, Kind: TextPage, Link: p.Link, Title: p.Title, Text: p.Uncut, At: p.At, Day: p.Day})
		}
	}
	return out
}

func (s *Store) textsPath(brief string) (string, error) {
	path, err := s.briefPath(brief)
	if err != nil {
		return "", err
	}
	return fileio.SafeChildIn(s.files, filepath.Dir(path), TextsFile)
}

// AddTexts keeps texts with brief, but for those it has word for word. They
// are on the drive once it returns without an error, since a Collect moves on
// past what it kept and a feed does not give it twice.
func (s *Store) AddTexts(brief string, texts []Text) error {
	s.texts.Lock()
	defer s.texts.Unlock()
	return s.addTexts(brief, texts)
}

// addMissingTexts is AddTexts but for a text that is part of one kept of the same
// thing already, as the start of an article is of all of it.
func (s *Store) addMissingTexts(brief string, texts []Text) error {
	path, err := s.textsPath(brief)
	if err != nil {
		return err
	}
	s.texts.Lock()
	defer s.texts.Unlock()
	kept, err := s.readTexts(path)
	if err != nil {
		return err
	}
	of := map[string][]Text{}
	for _, t := range kept {
		of[t.Of] = append(of[t.Of], t)
	}
	return s.addTexts(brief, slices.DeleteFunc(texts, func(t Text) bool {
		return slices.ContainsFunc(of[t.Of], func(k Text) bool { return strings.Contains(k.Text, strings.TrimSuffix(t.Text, "…")) })
	}))
}

// addTexts is AddTexts with its lock held.
func (s *Store) addTexts(brief string, texts []Text) error {
	if len(texts) == 0 {
		return nil
	}
	path, err := s.textsPath(brief)
	if err != nil {
		return err
	}
	had, err := s.hadTexts(brief, path)
	if err != nil {
		return err
	}
	var lines bytes.Buffer
	w := json.NewEncoder(&lines)
	w.SetEscapeHTML(false)
	fresh := map[string][]uint64{}
	for _, t := range texts {
		sum := sumOf(t)
		if slices.Contains(had[t.Of], sum) || slices.Contains(fresh[t.Of], sum) {
			continue
		}
		if err := w.Encode(t); err != nil {
			return err
		}
		fresh[t.Of] = append(fresh[t.Of], sum)
	}
	if lines.Len() == 0 {
		return nil
	}
	packer, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithLowerEncoderMem(true))
	if err != nil {
		return err
	}
	if err := s.appendTexts(path, packer.EncodeAll(lines.Bytes(), nil)); err != nil {
		return err
	}
	for of, sums := range fresh {
		had[of] = append(had[of], sums...)
	}
	return nil
}

// appendTexts puts a frame at the end of the file at path. One that could
// not be written whole is taken away again.
func (s *Store) appendTexts(path string, frame []byte) error {
	f, err := s.files.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return errors.Join(err, f.Close())
	}
	size := info.Size()
	if _, err = f.Write(frame); err == nil {
		err = f.Sync()
	}
	if err != nil {
		err = errors.Join(err, f.Truncate(size))
	}
	return errors.Join(err, f.Close())
}

// hadTexts is a sum of each text brief has, by what it is of, read once
// while the app runs.
func (s *Store) hadTexts(brief, path string) (map[string][]uint64, error) {
	if had, ok := s.had[brief]; ok {
		return had, nil
	}
	had := map[string][]uint64{}
	all, err := s.readTexts(path)
	if err != nil {
		return nil, err
	}
	for _, t := range all {
		had[t.Of] = append(had[t.Of], sumOf(t))
	}
	if s.had == nil {
		s.had = map[string]map[string][]uint64{}
	}
	s.had[brief] = had
	return had, nil
}

var textSeed = maphash.MakeSeed()

// sumOf tells two readings of one thing apart: when each was read does not.
func sumOf(t Text) uint64 {
	return maphash.Comparable(textSeed, [3]string{t.Kind, t.Title, t.Text})
}

// Texts is every text kept with brief, in the order they were read, none
// when it has none.
func (s *Store) Texts(brief string) ([]Text, error) {
	path, err := s.textsPath(brief)
	if err != nil {
		return nil, err
	}
	s.texts.Lock()
	defer s.texts.Unlock()
	return s.readTexts(path)
}

func (s *Store) readTexts(path string) ([]Text, error) {
	raw, err := afero.ReadFile(s.files, path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return unpackTexts(raw)
}

// unpackTexts reads the bytes of a TextsFile. A frame the Mac lost power
// in is passed over, and so is a line that is no text, and the rest is given.
func unpackTexts(raw []byte) ([]Text, error) {
	d, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(textsMostBytes))
	if err != nil {
		return nil, err
	}
	defer d.Close()
	lines, err := d.DecodeAll(raw, nil)
	if errors.Is(err, zstd.ErrDecoderSizeExceeded) {
		return nil, fmt.Errorf("the texts of a brief are more than %d bytes", textsMostBytes)
	}
	if err != nil {
		lines = nil
		for _, frame := range bytes.SplitAfter(raw, frameStart) {
			// Each piece ends with the start of the next, and lacks its own.
			frame = append(bytes.Clone(frameStart), bytes.TrimSuffix(frame, frameStart)...)
			if got, err := d.DecodeAll(frame, nil); err == nil && len(lines)+len(got) <= textsMostBytes {
				lines = append(lines, got...)
			}
		}
	}
	var out []Text
	for line := range bytes.Lines(lines) {
		var t Text
		if json.Unmarshal(line, &t) == nil && t.Of != "" {
			out = append(out, t)
		}
	}
	return out, nil
}
