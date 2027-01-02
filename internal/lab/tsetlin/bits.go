package tsetlin

import "math/bits"

// Bits is an input, one bit for each feature, packed 64 to a word.
type Bits []uint64

// NewBits is room for n features, all off.
func NewBits(n int) Bits { return make(Bits, (n+63)/64) }

// Set turns the feature i on.
func (b Bits) Set(i int) { b[i/64] |= 1 << (i % 64) }

// Has says whether the feature i is on.
func (b Bits) Has(i int) bool { return b[i/64]>>(i%64)&1 == 1 }

// count is how many features are on.
func (b Bits) count() int {
	n := 0
	for _, w := range b {
		n += bits.OnesCount64(w)
	}
	return n
}
