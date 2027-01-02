package spaces

import (
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
	"ethertimes/internal/lab/graph"
)

// memoryFormat changes whenever the way a memory is poured full or learns
// changes, so that what an older build learned is not taken for what this one
// would.
const memoryFormat = 9

// keepTexts is how many texts are poured in between two times a memory is
// kept.
const keepTexts = 4096

// memoryKept is a memory and how far it was poured full, as the shelf holds
// it.
type memoryKept struct {
	Poured                     int
	Chance                     []byte
	Space, Behavior, Causation *graph.Graph
	Rule, Asks, Acts           []byte
}

func (s Shelf) memoryPath(r *taught, plan MemoryPlan) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d|%s|%+v|%d", memoryFormat, r.shaper.Key, plan, r.seed))
	return filepath.Join(s.Dir, fmt.Sprintf("memory-%s-%x.gob", r.shaper.Key, sum[:8]))
}

// putMemory keeps r on the shelf, poured full as far as poured.
func (s Shelf) putMemory(r *taught, plan MemoryPlan, poured int) error {
	if s.Files == nil || s.Dir == "" {
		return nil
	}
	chance, err := r.chance.MarshalBinary()
	if err != nil {
		return err
	}
	k := memoryKept{Poured: poured, Chance: chance, Space: r.memory.Space, Behavior: r.memory.Behavior, Causation: r.memory.Causation}
	for _, l := range []struct {
		rule graph.Rule
		kept *[]byte
	}{{r.memory.Rule, &k.Rule}, {r.memory.Asks, &k.Asks}, {r.memory.Acts, &k.Acts}} {
		if e, ok := l.rule.(gob.GobEncoder); ok {
			if *l.kept, err = e.GobEncode(); err != nil {
				return err
			}
		}
	}
	body, err := encode(k)
	if err != nil {
		return err
	}
	if err := s.Files.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	return fileio.WriteAtomic(s.Files, s.memoryPath(r, plan), body)
}

// takeMemory sets r to where it stood when it was last kept, and says how far
// it was poured full, 0 where nothing was kept.
func (s Shelf) takeMemory(r *taught, plan MemoryPlan) (int, error) {
	if s.Files == nil || s.Dir == "" {
		return 0, nil
	}
	body, err := afero.ReadFile(s.Files, s.memoryPath(r, plan))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var k memoryKept
	if err := decode(body, &k); err != nil {
		return 0, err
	}
	chance := &rand.PCG{}
	if err := chance.UnmarshalBinary(k.Chance); err != nil {
		return 0, err
	}
	rule, asks, acts := r.shaper.New(r.seed), r.shaper.New(r.seed+asksSeed), r.shaper.New(r.seed+actsSeed)
	for _, l := range []struct {
		rule graph.Rule
		kept []byte
	}{{rule, k.Rule}, {asks, k.Asks}, {acts, k.Acts}} {
		if d, ok := l.rule.(gob.GobDecoder); ok && l.kept != nil {
			if err := d.GobDecode(l.kept); err != nil {
				return 0, err
			}
		}
	}
	r.chance = chance
	r.memory = &Memory{Space: k.Space, Behavior: k.Behavior, Causation: k.Causation, Rule: rule, Asks: asks, Acts: acts, reach: memoryReach}
	return k.Poured, nil
}
