package store

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path/filepath"
	"slices"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// PointsFile is the file in a brief's folder that holds what the
// embedding model said of the brief's texts, see Points. Only the newest
// brief has one: a brief that went out is never grouped again, so the
// next brief takes its points over as it starts, see newBrief, and the
// first grouping of that brief lets go of those it does not ask for,
// long before Forget would.
const PointsFile = "points.bin"

// Points is what the embedding model said of the texts of one brief, so
// a Collect after a restart asks it only of the items new since, as Tim
// asked on 15 December 2026, see
// docs/decisions/2026-12-16-points-kept-with-their-brief.md. Of holds
// the point of each text by the SHA-256 of the text as the model was
// asked it, instruction and all, so a text changed, or asked for another
// task, is another key. Model names the model that said them: points of
// another model are no points. Only internal/stories writes them.
//
// Every point can be made again by asking the model, so a file that
// cannot be read is no file, and it is written without a flush, see
// fileio.WriteUnflushed.
type Points struct {
	Model string
	Of    map[[32]byte][]float32
}

// pointsMagic starts the file, with the version of its layout in its
// last byte. A layout this build does not know is no file.
var pointsMagic = [4]byte{'E', 'T', 'P', 1}

// The most the file may hold: points of up to 8192 numbers, the
// embedding model's are 1024, up to 16384 of them, a few times the
// texts of a busy brief, and at most pointsMostBytes in all, about 20
// times a busy brief's 2.9 MB. A larger file is not read at all, so one
// that went wrong cannot make the app read gigabytes.
const (
	pointsMostLength = 1 << 13
	pointsMostCount  = 1 << 14
	pointsMostModel  = 1 << 10
	pointsMostBytes  = 64 << 20
)

// pointsHead is the fixed start of the file after the model's name:
// the length of every point and how many there are.
type pointsHead struct {
	Length, Count uint32
}

func (s *Store) pointsPath(id string) (string, error) {
	path, err := s.briefPath(id)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), PointsFile), nil
}

// Points reads the points of the brief id, none when it has no file, or
// one this build cannot read.
func (s *Store) Points(id string) (Points, error) {
	path, err := s.pointsPath(id)
	if err != nil {
		return Points{}, err
	}
	info, err := s.files.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Points{}, nil
	}
	if err != nil {
		return Points{}, err
	}
	if info.Size() > pointsMostBytes {
		return Points{}, nil
	}
	raw, err := afero.ReadFile(s.files, path)
	if errors.Is(err, fs.ErrNotExist) {
		return Points{}, nil
	}
	if err != nil {
		return Points{}, err
	}
	p, ok := decodePoints(raw)
	if !ok {
		return Points{}, nil
	}
	return p, nil
}

// WritePoints writes the points of the brief id whole, refused like
// UpdateOpen once the brief went out or is not the newest, so no brief
// but the open one ever keeps points. Every point must be of one length.
func (s *Store) WritePoints(id string, p Points) error {
	path, err := s.pointsPath(id)
	if err != nil {
		return err
	}
	body, err := encodePoints(p)
	if err != nil {
		return err
	}
	s.briefs.Lock()
	defer s.briefs.Unlock()
	if err := s.newest(id); err != nil {
		return err
	}
	x, ok := s.index[id]
	if !ok {
		if _, err := s.readBrief(id); err != nil {
			return err
		}
		x = s.index[id]
	}
	if x.out {
		return ErrOut
	}
	return fileio.WriteUnflushed(s.files, path, body)
}

// removePoints takes the points of the brief id away, with the briefs
// lock held.
func (s *Store) removePoints(id string) error {
	path, err := s.pointsPath(id)
	if err != nil {
		return err
	}
	if err := s.files.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// movePoints hands the points of the brief from to the brief to, with
// the briefs lock held. Points that cannot be moved are taken away, since
// every point can be made again.
func (s *Store) movePoints(from, to string) error {
	was, err := s.pointsPath(from)
	if err != nil {
		return err
	}
	path, err := s.pointsPath(to)
	if err != nil {
		return err
	}
	if err := s.files.Rename(was, path); err != nil {
		return s.removePoints(from)
	}
	return nil
}

// encodePoints lays p out: the magic, the model's name with its length
// before it, the head, then each point's key and its numbers, little
// endian, in the order of the keys so the same points are the same file.
func encodePoints(p Points) ([]byte, error) {
	if len(p.Model) > pointsMostModel {
		return nil, fmt.Errorf("the embedding model's name is %d bytes long, more than %d", len(p.Model), pointsMostModel)
	}
	if len(p.Of) > pointsMostCount {
		return nil, fmt.Errorf("%d points are more than %d", len(p.Of), pointsMostCount)
	}
	keys := make([][32]byte, 0, len(p.Of))
	length := -1
	for k, v := range p.Of {
		if length < 0 {
			length = len(v)
		}
		if len(v) != length {
			return nil, fmt.Errorf("points of %d and %d numbers cannot share a file", length, len(v))
		}
		keys = append(keys, k)
	}
	if length > pointsMostLength {
		return nil, fmt.Errorf("a point of %d numbers is longer than %d", length, pointsMostLength)
	}
	length = max(length, 0)
	if size := len(pointsMagic) + 2 + len(p.Model) + 8 + len(keys)*(32+4*length); size > pointsMostBytes {
		return nil, fmt.Errorf("the points would take %d bytes, more than %d", size, pointsMostBytes)
	}
	slices.SortFunc(keys, func(a, b [32]byte) int { return bytes.Compare(a[:], b[:]) })
	var w bytes.Buffer
	w.Grow(len(pointsMagic) + 2 + len(p.Model) + 8 + len(keys)*(32+4*length))
	w.Write(pointsMagic[:])
	_ = binary.Write(&w, binary.LittleEndian, uint16(len(p.Model)))
	w.WriteString(p.Model)
	_ = binary.Write(&w, binary.LittleEndian, pointsHead{Length: uint32(length), Count: uint32(len(keys))})
	number := make([]byte, 4)
	for _, k := range keys {
		w.Write(k[:])
		for _, f := range p.Of[k] {
			binary.LittleEndian.PutUint32(number, math.Float32bits(f))
			w.Write(number)
		}
	}
	return w.Bytes(), nil
}

// decodePoints reads what encodePoints laid out, and false for anything
// else: another layout, a length that does not add up, or a number that
// is not one.
func decodePoints(raw []byte) (Points, bool) {
	r := bytes.NewReader(raw)
	var magic [4]byte
	var named uint16
	if binary.Read(r, binary.LittleEndian, &magic) != nil || magic != pointsMagic ||
		binary.Read(r, binary.LittleEndian, &named) != nil || int(named) > pointsMostModel || int(named) > r.Len() {
		return Points{}, false
	}
	model := make([]byte, named)
	_, _ = r.Read(model)
	var h pointsHead
	if binary.Read(r, binary.LittleEndian, &h) != nil || h.Length > pointsMostLength || h.Count > pointsMostCount ||
		uint64(r.Len()) != uint64(h.Count)*(32+4*uint64(h.Length)) {
		return Points{}, false
	}
	rest := raw[len(raw)-r.Len():]
	of := make(map[[32]byte][]float32, h.Count)
	size := 32 + 4*int(h.Length)
	for i := range int(h.Count) {
		at := rest[i*size : (i+1)*size]
		k := [32]byte(at[:32])
		if _, twice := of[k]; twice {
			return Points{}, false
		}
		v := make([]float32, h.Length)
		for j := range v {
			f := math.Float32frombits(binary.LittleEndian.Uint32(at[32+4*j:]))
			if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
				return Points{}, false
			}
			v[j] = f
		}
		of[k] = v
	}
	return Points{Model: string(model), Of: of}, true
}
