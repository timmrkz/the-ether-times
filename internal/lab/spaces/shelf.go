package spaces

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
	"ethertimes/internal/lab/tsetlin"
)

// Shelf keeps what every learner learned so far, a file for each learner and
// order of chance, in Dir, a folder of the Mac's caches beside the texts. A
// trial stopped at any moment goes on from there the next time, and a learner
// that learned all it had to is judged at once. A learner changed in a later
// build has another name on the shelf, so it starts anew.
type Shelf struct {
	Files afero.Fs
	Dir   string
}

// shelfFormat changes whenever the way a learner learns changes, so that what
// an older build learned is not taken for what this one would.
const shelfFormat = 9

// keepEvery is how many windows go by between two times a learner is kept.
const keepEvery = 16

// kept is a learner and where it stands, as the shelf holds it.
type kept struct {
	Lessons, Draws int
	Rand           []byte
	Since          [][]float64
	Still          []float64
	Stopped        bool
	Pace           int
	Losses, Tuned  []float64
	Renewed        int
	Learner        []byte
}

func (s Shelf) path(v Variant, plan Plan, seed uint64) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d|%+v|%+v|%+v|%d", shelfFormat, v, Setting, plan, seed))
	return filepath.Join(s.Dir, fmt.Sprintf("%s-%x.gob", v.Key, sum[:8]))
}

// put keeps t on the shelf.
func (s Shelf) put(t *training, plan Plan, seed uint64) error {
	if s.Files == nil || s.Dir == "" {
		return nil
	}
	learner, err := t.l.keep()
	if err != nil {
		return err
	}
	r, err := t.src.MarshalBinary()
	if err != nil {
		return err
	}
	k := kept{Lessons: t.lessons, Draws: t.draws, Rand: r, Since: t.law.since, Still: t.law.still, Stopped: t.law.stopped, Pace: t.law.pace,
		Losses: t.out.Losses, Tuned: t.out.Tuned, Renewed: t.out.Renewed, Learner: learner}
	var b bytes.Buffer
	if err := gob.NewEncoder(&b).Encode(k); err != nil {
		return err
	}
	if err := s.Files.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	return fileio.WriteAtomic(s.Files, s.path(t.v, plan, seed), b.Bytes())
}

// take sets t to where it stood when it was last kept, and says whether there
// was anything to take.
func (s Shelf) take(t *training, plan Plan, seed uint64) (bool, error) {
	if s.Files == nil || s.Dir == "" {
		return false, nil
	}
	body, err := afero.ReadFile(s.Files, s.path(t.v, plan, seed))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var k kept
	if err := gob.NewDecoder(bytes.NewReader(body)).Decode(&k); err != nil {
		return false, err
	}
	if err := t.l.take(k.Learner); err != nil {
		return false, err
	}
	if err := t.src.UnmarshalBinary(k.Rand); err != nil {
		return false, err
	}
	t.lessons, t.draws = k.Lessons, k.Draws
	t.law = grower{since: k.Since, still: k.Still, stopped: k.Stopped, pace: k.Pace}
	t.out.Losses, t.out.Tuned, t.out.Renewed = k.Losses, k.Tuned, k.Renewed
	return true, nil
}

func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	err := gob.NewEncoder(&b).Encode(v)
	return b.Bytes(), err
}

func decode(body []byte, v any) error { return gob.NewDecoder(bytes.NewReader(body)).Decode(v) }

// countingKept is what counting keeps.
type countingKept struct {
	Of    map[uint32]map[int32]int32
	Words []float64
	Total float64
}

func (c *Counting) keep() ([]byte, error) {
	return encode(countingKept{c.of, c.words, c.total})
}

func (c *Counting) take(body []byte) error {
	var k countingKept
	if err := decode(body, &k); err != nil {
		return err
	}
	c.of, c.words, c.total = k.Of, k.Words, k.Total
	if c.of == nil {
		c.of = map[uint32]map[int32]int32{}
	}
	return nil
}

// networkKept is what the network keeps.
type networkKept struct {
	In     map[uint32][]float32
	Bias   []float32
	Out    [][]float32
	Units  int
	Common []float32
	Rand   []byte
}

func (n *Network) keep() ([]byte, error) {
	r, err := n.src.MarshalBinary()
	if err != nil {
		return nil, err
	}
	return encode(networkKept{n.in, n.bias, n.out, n.units, n.common, r})
}

func (n *Network) take(body []byte) error {
	var k networkKept
	if err := decode(body, &k); err != nil {
		return err
	}
	if err := n.src.UnmarshalBinary(k.Rand); err != nil {
		return err
	}
	n.in, n.bias, n.out, n.units, n.common = k.In, k.Bias, k.Out, k.Units, k.Common
	if n.in == nil {
		n.in = map[uint32][]float32{}
	}
	n.h, n.dh = make([]float32, n.units), make([]float32, n.units)
	return nil
}

// rulesKept is what the machine of rules keeps.
type rulesKept struct {
	Pools  []tsetlin.PoolState
	Levels []levelKept
	Rand   []byte
}

type levelKept struct {
	Clauses  [][]uint32
	Bubbles  [][]int32
	Strength [][]float32
	Of       map[int32][]int32
	Base     uint32
}

func (l *Rules) keep() ([]byte, error) {
	r, err := l.src.MarshalBinary()
	if err != nil {
		return nil, err
	}
	k := rulesKept{Rand: r}
	for _, p := range l.machine.Pools {
		k.Pools = append(k.Pools, p.State())
	}
	for _, lv := range l.space.Levels {
		k.Levels = append(k.Levels, levelKept{lv.clauses, lv.Bubbles, lv.Strength, lv.Of, lv.base})
	}
	return encode(k)
}

func (l *Rules) take(body []byte) error {
	var k rulesKept
	if err := decode(body, &k); err != nil {
		return err
	}
	if len(k.Pools) != len(l.machine.Pools) {
		return fmt.Errorf("kept %d pools where the machine has %d", len(k.Pools), len(l.machine.Pools))
	}
	if err := l.src.UnmarshalBinary(k.Rand); err != nil {
		return err
	}
	for i, st := range k.Pools {
		l.machine.Pools[i] = tsetlin.Restore(st, l.r)
	}
	l.space = &Space{}
	for _, lv := range k.Levels {
		of := lv.Of
		if of == nil {
			of = map[int32][]int32{}
		}
		l.space.Levels = append(l.space.Levels, &Level{clauses: lv.Clauses, Bubbles: lv.Bubbles, Strength: lv.Strength, Of: of, base: lv.Base})
	}
	return nil
}
