package rules

import (
	"bytes"
	"encoding/gob"
	"math/rand/v2"

	"ethertimes/internal/lab/tsetlin"
)

func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	err := gob.NewEncoder(&b).Encode(v)
	return b.Bytes(), err
}

func decode(b []byte, v any) error { return gob.NewDecoder(bytes.NewReader(b)).Decode(v) }

type countingKept struct{ Yes, All map[[shared]int]float64 }

// GobEncode keeps what was counted.
func (c *Counting) GobEncode() ([]byte, error) { return encode(countingKept{c.yes, c.all}) }

// GobDecode takes up what was counted.
func (c *Counting) GobDecode(b []byte) error {
	var k countingKept
	if err := decode(b, &k); err != nil {
		return err
	}
	c.yes, c.all = k.Yes, k.All
	return nil
}

type networkKept struct {
	In  [hidden][shared + 1]float64
	Out [hidden + 1]float64
}

// GobEncode keeps the network's weights.
func (n *Network) GobEncode() ([]byte, error) { return encode(networkKept{n.in, n.out}) }

// GobDecode takes up the network's weights.
func (n *Network) GobDecode(b []byte) error {
	var k networkKept
	if err := decode(b, &k); err != nil {
		return err
	}
	n.in, n.out = k.In, k.Out
	return nil
}

type tsetlinKept struct {
	Pool   tsetlin.PoolState
	T      int
	Chance []byte
}

// GobEncode keeps the machine's clauses and where its chance stands.
func (t *Tsetlin) GobEncode() ([]byte, error) {
	chance, err := t.src.MarshalBinary()
	if err != nil {
		return nil, err
	}
	return encode(tsetlinKept{t.m.Pools[0].State(), t.m.T, chance})
}

// GobDecode takes up the machine as it was kept.
func (t *Tsetlin) GobDecode(b []byte) error {
	var k tsetlinKept
	if err := decode(b, &k); err != nil {
		return err
	}
	t.src = &rand.PCG{}
	if err := t.src.UnmarshalBinary(k.Chance); err != nil {
		return err
	}
	t.m = &tsetlin.Coalesced{Pools: []*tsetlin.Pool{tsetlin.Restore(k.Pool, rand.New(t.src))}, T: k.T}
	return nil
}
