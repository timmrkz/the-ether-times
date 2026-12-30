package reader

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// small is a model of two weights, one of each kind.
var small = []weights{
	{"token_embd.weight", "bert.words", []int{3, 2}, true},
	{"token_embd_norm.bias", "bert.norm", []int{2}, false},
}

// published is a file of small as its maker would publish it, header its header with was
// put for with.
func published(t testing.TB, was, with string) []byte {
	header, err := json.Marshal(map[string]any{
		"__metadata__": map[string]string{"format": "pt"},
		// Not in the order they are written, and another weight that is of no use here.
		"qa_outputs.bias": map[string]any{"dtype": "F32", "shape": []int{1}, "data_offsets": []int{0, 4}},
		"bert.norm":       map[string]any{"dtype": "F32", "shape": []int{2}, "data_offsets": []int{4, 12}},
		"bert.words":      map[string]any{"dtype": "F32", "shape": []int{3, 2}, "data_offsets": []int{12, 36}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if was != "" && !strings.Contains(string(header), was) {
		t.Fatalf("%s is not in the header %s", was, header)
	}
	header = []byte(strings.Replace(string(header), was, with, 1))
	out := binary.LittleEndian.AppendUint64(nil, uint64(len(header)))
	out = append(out, header...)
	for _, x := range []float32{9, 0.25, -4, 1, -2, 0.5, 65504, 0, 0.333251953125} {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(x))
	}
	return out
}

// The made file begins as every GGUF file does, says how many weights it has, and ends in
// them, each on its place: the large ones in two bytes a number, the small in four.
func TestTheMakersFileBecomesOneLlamaServerReads(t *testing.T) {
	t.Parallel()
	from := published(t, "", "")
	var made, again bytes.Buffer
	if err := makeOf(small, bytes.NewReader(from), int64(len(from)), &made); err != nil {
		t.Fatal(err)
	}
	if err := makeOf(small, bytes.NewReader(from), int64(len(from)), &again); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(made.Bytes(), again.Bytes()) {
		t.Error("the same file came out another way the second time")
	}
	b := made.Bytes()
	if !bytes.HasPrefix(b, []byte("GGUF\x03\x00\x00\x00\x02\x00\x00\x00\x00\x00\x00\x00")) || len(b)%aligned != 0 {
		t.Fatalf("%d bytes that begin with %q", len(b), b[:16])
	}
	want := make([]byte, 0, 2*aligned)
	for _, h := range []uint16{0x3c00, 0xc000, 0x3800, 0x7bff, 0, 0x3555} {
		want = binary.LittleEndian.AppendUint16(want, h)
	}
	want = append(want, make([]byte, aligned-len(want))...)
	for _, x := range []float32{0.25, -4} {
		want = binary.LittleEndian.AppendUint32(want, math.Float32bits(x))
	}
	want = append(want, make([]byte, 2*aligned-len(want))...)
	if got := b[len(b)-2*aligned:]; !bytes.Equal(got, want) {
		t.Errorf("the weights are\n%x\nwant\n%x", got, want)
	}
}

// A file that isn't the maker's is refused before anything is written.
func TestAFileThatIsNotTheModelIsRefused(t *testing.T) {
	t.Parallel()
	for name, from := range map[string][]byte{
		"empty":           nil,
		"a page":          []byte("<html><body>Not found</body></html>"),
		"no JSON":         published(t, "{", "?"),
		"a weight gone":   published(t, "bert.words", "bert.wards"),
		"other digits":    published(t, "F32", "F16"),
		"another shape":   published(t, "[3,2]", "[2,3]"),
		"past the end":    published(t, "[12,36]", "[16,40]"),
		"before the file": published(t, "[4,12]", "[-4,4]"),
	} {
		var made bytes.Buffer
		if err := makeOf(small, bytes.NewReader(from), int64(len(from)), &made); err == nil || made.Len() > 0 {
			t.Errorf("%s: %d bytes were made, %v", name, made.Len(), err)
		}
	}
}

// halved holds what two bytes hold exactly, and rounds the rest to the nearest.
func TestANumberInTwoBytes(t *testing.T) {
	t.Parallel()
	for x, want := range map[float64]uint16{
		0: 0, 1: 0x3c00, -2: 0xc000, 65504: 0x7bff, 65519: 0x7bff, 65520: 0x7c00, -1e9: 0xfc00,
		1.0 / (1 << 14): 0x0400, 1.0 / (1 << 24): 1, 1.0 / (1 << 26): 0,
		1 + 1.0/2048: 0x3c00, 1 + 3.0/2048: 0x3c02, 2 - 1.0/4096: 0x4000,
	} {
		if got := halved(float32(x)); got != want {
			t.Errorf("%v is %#04x, want %#04x", x, got, want)
		}
	}
	if got := halved(float32(math.NaN())); got&0x7c00 != 0x7c00 || got&0x3ff == 0 {
		t.Errorf("no number is %#04x", got)
	}
}

// The model is made of the weights llama-server looks for, and its list has the pieces
// the model was taught with.
func TestTheModelIsWhole(t *testing.T) {
	t.Parallel()
	list, at := vocab()
	if len(list) != 30522 || len(at) != len(list) || at["[CLS]"] != first || at["[SEP]"] != between || at["[UNK]"] != unknown || at["[MASK]"] != masked {
		t.Errorf("the list has %d pieces, %d of them different", len(list), len(at))
	}
	if n := len(tensors()); n != 5+16*layers {
		t.Errorf("%d weights", n)
	}
	if len(headBytes) != 4*(2*wide+2) {
		t.Errorf("the last layer has %d bytes", len(headBytes))
	}
}

// FuzzMake reads any file as the maker's: it is made or refused, never a panic, and a made
// one is whole.
func FuzzMake(f *testing.F) {
	f.Add(published(f, "", ""))
	f.Add(published(f, "[12,36]", "[9223372036854775804,9223372036854775807]"))
	f.Add([]byte("\xff\xff\xff\xff\xff\xff\xff\xff"))
	f.Fuzz(func(t *testing.T, from []byte) {
		var made bytes.Buffer
		if err := makeOf(small, bytes.NewReader(from), int64(len(from)), &made); err == nil && made.Len()%aligned != 0 {
			t.Errorf("%d bytes were made", made.Len())
		}
	})
}
