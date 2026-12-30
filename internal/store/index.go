package store

import (
	"crypto/sha256"
	_ "embed" // for indexExample
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// IndexFile is the file in a brief's folder that holds the brief's index,
// see briefIndex, so an app that opens reads it in place of the whole
// brief, see docs/decisions/2026-12-22-the-index-kept-with-its-brief.md.
//
// brief.json stays the truth. The file names the size and the time of the
// brief it was made from, so a brief written since, by this build or an
// older one that knows no such file, is read whole again. It can always be
// made again, so it is written without a flush, and one that cannot be
// read is no file.
const IndexFile = "index.json"

// indexExample is what indexed says of the briefs of
// TestTheExampleIsWhatAnIndexSays, which have something of everything an
// index reads. The test fails when a change, to a field or to a rule like
// Story.Weak, makes an index say something else of them, until the file
// says it too.
//
//go:embed index_example.json
var indexExample []byte

// indexWay names the way an index is worked out: the sum of the example.
// A file of a build that works it out another way has another sum, so it
// is not believed, also when both builds are of branches that never met,
// which a number raised by hand in each would not tell apart.
var indexWay = func() string {
	sum := sha256.Sum256(indexExample)
	return hex.EncodeToString(sum[:8])
}()

// indexFile is IndexFile as it is written.
type indexFile struct {
	// Way is the indexWay of the build that wrote it.
	Way string `json:"way"`
	// Size and Written are those of the brief.json it was made from,
	// Written in nanoseconds since 1970.
	Size    int64 `json:"size"`
	Written int64 `json:"written"`
	// Damaged says that brief.json cannot be read, see damaged.go.
	Damaged bool        `json:"damaged,omitempty"`
	Index   *briefIndex `json:"index"`
}

// briefIndex is what the counts and the calendar read of a brief: who gave
// each item and when, the items of each story it sent, and how far
// publishing got, and the headline and the blurb of each. It is a few bytes an
// item, where the brief holds every text, and it holds none of the words Forget
// takes out.
type briefIndex struct {
	// ID is the brief's own, so a brief leaves itself out, see Tagged. The
	// file does not say it, its folder does.
	ID string `json:"-"`
	// Damaged says the brief cannot be read, see damaged.go, and this is
	// what it was when it was last counted. The file says it, not its index.
	Damaged bool `json:"-"`
	// Out says the brief went out, see Brief.Out, Step is how far
	// publishing got, Brief.Step, and To the end of its window.
	Out   bool      `json:"out,omitempty"`
	Step  string    `json:"step,omitempty"`
	To    time.Time `json:"to"`
	Items []itemRef `json:"items,omitempty"`
	// Tagged are the handles it tagged as it went out, by Key, and
	// SendAt when it went out, see Store.Tagged.
	Tagged []string  `json:"tagged,omitempty"`
	SendAt time.Time `json:"send_at,omitzero"`
	// Briefed are the items of each story in the brief, Brief.Order,
	// whether it went out or not.
	Briefed [][]string `json:"briefed,omitempty"`
	// Told are those stories as the brief tells them, see Told.
	Told []Told `json:"told,omitempty"`
	// Judged are the stories the judge scored or grouping set aside, in
	// any brief.
	Judged []judgedRef `json:"judged,omitempty"`
	// Words says an item holds words Forget would take out once the
	// brief is old, see forget.go.
	Words bool `json:"words,omitempty"`
	// Held is the day of the oldest sentence that is no more than held against a
	// question, zero for none, see Research.only.
	Held time.Time `json:"held,omitzero"`
}

// sent are the items of each story in a brief that went out.
func (x *briefIndex) sent() [][]string {
	if !x.Out {
		return nil
	}
	return x.Briefed
}

// judgedRef is a story the judge scored or grouping set aside: its id,
// its items, and whether it is weak, see Story.Weak.
type judgedRef struct {
	ID    string   `json:"id"`
	Items []string `json:"items,omitempty"`
	Weak  bool     `json:"weak,omitempty"`
}

type itemRef struct {
	ID     string    `json:"id"`
	Source int64     `json:"source,omitempty"`
	At     time.Time `json:"at,omitzero"`
	// Place is the place of a finding, see Item.Place.
	Place string `json:"place,omitempty"`
	// Measure and Moved are what a finding moved in and how far, see
	// Bars.
	Measure string  `json:"measure,omitempty"`
	Moved   float64 `json:"moved,omitempty"`
}

// indexed works out what the counts read of b.
func indexed(b *Brief) *briefIndex {
	x := &briefIndex{ID: b.ID, Out: b.Out(), Step: b.Step, To: b.Window.To, Items: make([]itemRef, 0, len(b.Items)), Words: b.unforgotten(), Held: b.oldestHeld()}
	if b.Out() && b.Sent != nil {
		x.Tagged, x.SendAt = slices.Clone(b.Sent.Tags), b.SendAt
	}
	for _, it := range b.Items {
		measure, moved := it.move()
		x.Items = append(x.Items, itemRef{it.ID, it.Source, it.At, it.Place, measure, moved})
	}
	for _, st := range b.Stories {
		if st.Score > 0 || st.Elsewhere || st.Aside {
			x.Judged = append(x.Judged, judgedRef{st.ID, slices.Clone(st.Told()), st.Weak()})
		}
		if slices.Contains(b.Order, st.ID) {
			x.Briefed = append(x.Briefed, slices.Clone(st.Told()))
			x.Told = append(x.Told, ToldAs(b.ID, &st))
		}
	}
	return x
}

// keepIndex keeps b's index in memory, with the briefs lock held.
func (s *Store) keepIndex(b *Brief) { s.holdIndex(indexed(b)) }

// holdIndex keeps x in memory, with the briefs lock held.
func (s *Store) holdIndex(x *briefIndex) {
	if s.index == nil {
		s.index = map[string]*briefIndex{}
	}
	s.index[x.ID] = x
}

// indexOf is the index of the brief id, with the briefs lock held: the one
// in memory, or the one in its folder, or, when neither is there or the
// brief was written since, the one of the brief read whole, which is then
// put in its folder for the next time the app opens. An act on a story
// writes no index, so no key pressed on Today pays for one. A brief that
// gets further on its way out does, see writeBrief.
func (s *Store) indexOf(id string) (*briefIndex, error) {
	if x, ok := s.index[id]; ok {
		return x, nil
	}
	path, err := s.briefPath(id)
	if err != nil {
		return nil, err
	}
	at := filepath.Join(filepath.Dir(path), IndexFile)
	// The size and the time are read before the brief, so a brief written
	// in between is never taken for the one that was read.
	info, err := s.files.Stat(path)
	if err == nil {
		if x := s.readIndex(at, info.Size(), info.ModTime().UnixNano()); x != nil {
			x.ID = id
			s.holdIndex(x)
			return x, nil
		}
	}
	// A brief that is not there is said by readBrief.
	_, err = s.readBrief(id)
	if err != nil && !errors.Is(err, ErrDamaged) {
		return nil, err
	}
	x := s.index[id]
	if info != nil && err == nil {
		s.putIndex(at, info, x)
	}
	return x, nil
}

// putIndex writes x at the path at, as the index of the brief whose file is
// info. One that cannot be written costs the next launch a read of the whole
// brief, and one of a brief damaged by then what changed since, so it fails
// nothing here.
func (s *Store) putIndex(at string, info fs.FileInfo, x *briefIndex) {
	if raw, err := json.Marshal(indexFile{indexWay, info.Size(), info.ModTime().UnixNano(), x.Damaged, x}); err == nil {
		_ = fileio.WriteUnflushed(s.files, at, raw)
	}
}

// readIndex reads the index at path, and nil when there is none, or it is
// not that of the brief of size written at written, or of this build's way.
func (s *Store) readIndex(path string, size, written int64) *briefIndex {
	f, ok := s.indexFileOf(path)
	if !ok || f.Way != indexWay || f.Size != size || f.Written != written {
		return nil
	}
	f.Index.Damaged = f.Damaged
	return f.Index
}

// indexFileOf reads the file of an index at path, whatever brief and way it
// is of, and says whether there is one.
func (s *Store) indexFileOf(path string) (indexFile, bool) {
	raw, err := afero.ReadFile(s.files, path)
	if err != nil {
		return indexFile{}, false
	}
	var f indexFile
	return f, json.Unmarshal(raw, &f) == nil && f.Index != nil
}
