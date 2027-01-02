package tsetlin

// Bits is an input, one bit for each feature, packed 64 to a word.
type Bits []uint64

// NewBits is room for n features, all off.
func NewBits(n int) Bits { return make(Bits, (n+63)/64) }

// Set turns the feature i on.
func (b Bits) Set(i int) { b[i/64] |= 1 << (i % 64) }

// Has says whether the feature i is on.
func (b Bits) Has(i int) bool { return b[i/64]>>(i%64)&1 == 1 }
