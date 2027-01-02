package spaces

import (
	"bytes"
	"encoding/gob"

	"github.com/spf13/afero"
)

// Shelf keeps what every memory learned so far, a file for each learner and
// order of chance, in Dir, a folder of the Mac's caches beside the texts. A
// trial stopped at any moment goes on from there the next time, and a memory
// poured full is judged at once. A memory changed in a later build has
// another name on the shelf, so it starts anew.
type Shelf struct {
	Files afero.Fs
	Dir   string
}

func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	err := gob.NewEncoder(&b).Encode(v)
	return b.Bytes(), err
}

func decode(body []byte, v any) error { return gob.NewDecoder(bytes.NewReader(body)).Decode(v) }
