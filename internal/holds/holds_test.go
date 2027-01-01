package holds

import (
	"strings"
	"testing"
)

type tree struct {
	name string
	// own is not followed, a func leads to what nobody can look into.
	own   func()
	rows  [][]uint32
	again *tree
}

// What a value leads to counts once, however often and by however many ways it is led to.
func TestWhatIsSharedCountsOnce(t *testing.T) {
	numbers := make([]uint32, 100)
	const headers = 2 * 24
	for name, c := range map[string]struct {
		value any
		want  int64
	}{
		"nothing":                     {nil, 0},
		"a number":                    {7, 0},
		"a text":                      {strings.Repeat("a", 30), 30},
		"a list, with its free room":  {make([]uint64, 1, 10), 80},
		"two parts of one list":       {[][]uint32{numbers[:60:60], numbers[40:]}, headers + 400},
		"the same list twice":         {[][]uint32{numbers, numbers}, headers + 400},
		"a map":                       {map[uint32]uint32{1: 2}, 8 * 9},
		"a list of maps, one missing": {[]map[uint32]uint32{nil, {}}, 16},
	} {
		if got := Of(c.value); got != c.want {
			t.Errorf("%s holds %d bytes, want %d", name, got, c.want)
		}
	}
	a := &tree{name: strings.Repeat("a", 10), rows: [][]uint32{numbers}}
	one := Of(a)
	a.again = a
	if got := Of(a, a); got != one || one < 400+10+24 {
		t.Errorf("a value that leads back to itself holds %d bytes, and %d before", got, one)
	}
}
