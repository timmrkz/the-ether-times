package reader

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
)

// Nobody publishes the model as the file llama-server reads, so the app makes that one
// of the maker's own. Both hold the same weights, by other names. The large ones keep
// half their digits, as llama.cpp's own converter does it, which marks the same words.

// Source is the maker's file: safetensors, a header in JSON and the weights after it.
const (
	Source       = "https://huggingface.co/deepset/minilm-uncased-squad2/resolve/934656cdda79824eabf503ed56e15c01ddbdbe3f/model.safetensors"
	SourceSHA256 = "240478c7251d5e55be35feb47177054b960259b9328af662ea3cee87ce9755a6"
	SourceBytes  = 133_466_376
)

// layers is how many layers the model has.
const layers = 12

// weights is a tensor of the made file: its name there, its name in the maker's, its size
// and whether it keeps half its digits.
type weights struct {
	name, from string
	shape      []int // as the maker's file says it, the longest step first
	half       bool
}

func (w weights) numbers() int {
	n := 1
	for _, s := range w.shape {
		n *= s
	}
	return n
}

// bytes is how many w takes in the made file.
func (w weights) bytes() int {
	if w.half {
		return 2 * w.numbers()
	}
	return 4 * w.numbers()
}

// tensors are all the model is made of, in the order they are written.
func tensors() []weights {
	const inner = 4 * wide
	list, _ := vocab()
	out := []weights{
		{"token_embd.weight", "bert.embeddings.word_embeddings.weight", []int{len(list), wide}, true},
		{"position_embd.weight", "bert.embeddings.position_embeddings.weight", []int{512, wide}, false},
		{"token_types.weight", "bert.embeddings.token_type_embeddings.weight", []int{2, wide}, false},
		{"token_embd_norm.weight", "bert.embeddings.LayerNorm.weight", []int{wide}, false},
		{"token_embd_norm.bias", "bert.embeddings.LayerNorm.bias", []int{wide}, false},
	}
	for i := range layers {
		for _, p := range []struct {
			name, from string
			out, in    int // in is 0 for a norm
		}{
			{"attn_q", "attention.self.query", wide, wide},
			{"attn_k", "attention.self.key", wide, wide},
			{"attn_v", "attention.self.value", wide, wide},
			{"attn_output", "attention.output.dense", wide, wide},
			{"attn_output_norm", "attention.output.LayerNorm", wide, 0},
			{"ffn_up", "intermediate.dense", inner, wide},
			{"ffn_down", "output.dense", wide, inner},
			{"layer_output_norm", "output.LayerNorm", wide, 0},
		} {
			name, from := fmt.Sprintf("blk.%d.%s", i, p.name), fmt.Sprintf("bert.encoder.layer.%d.%s", i, p.from)
			w := weights{name + ".weight", from + ".weight", []int{p.out}, false}
			if p.in > 0 {
				w.shape, w.half = []int{p.out, p.in}, true
			}
			out = append(out, w, weights{name + ".bias", from + ".bias", []int{p.out}, false})
		}
	}
	return out
}

// mostHeader is the most the header of the maker's file may be.
const mostHeader = 1 << 20

// Make writes the file llama-server reads out of the maker's, size bytes of from. The same
// file always comes out, so it has a hash of its own.
func Make(from io.ReaderAt, size int64, to io.Writer) error {
	return makeOf(tensors(), from, size, to)
}

// makeOf is Make for a model of all.
func makeOf(all []weights, from io.ReaderAt, size int64, to io.Writer) error {
	var n [8]byte
	if _, err := from.ReadAt(n[:], 0); err != nil {
		return fmt.Errorf("the reading model has no header: %w", err)
	}
	long := binary.LittleEndian.Uint64(n[:])
	if long > mostHeader || int64(long)+8 > size {
		return fmt.Errorf("the reading model has a header of %d bytes, which can't be", long)
	}
	raw := make([]byte, long)
	if _, err := from.ReadAt(raw, 8); err != nil {
		return fmt.Errorf("the header of the reading model can't be read: %w", err)
	}
	var said map[string]struct {
		Type string  `json:"dtype"`
		Dims []int   `json:"shape"`
		At   []int64 `json:"data_offsets"`
	}
	if err := json.Unmarshal(raw, &said); err != nil {
		return fmt.Errorf("the header of the reading model can't be read: %w", err)
	}
	starts := make([]int64, len(all))
	for i, w := range all {
		s, ok := said[w.from]
		if !ok || s.Type != "F32" || fmt.Sprint(s.Dims) != fmt.Sprint(w.shape) || len(s.At) != 2 ||
			s.At[0] < 0 || s.At[1]-s.At[0] != int64(4*w.numbers()) || s.At[1] > size-8-int64(long) {
			return fmt.Errorf("the reading model has not the weights %s it should have", w.from)
		}
		starts[i] = 8 + int64(long) + s.At[0]
	}
	out := &writer{to: bufio.NewWriterSize(to, 1<<20)}
	out.header(all)
	for i, w := range all {
		out.weights(io.NewSectionReader(from, starts[i], int64(4*w.numbers())), w)
	}
	if out.err != nil {
		return out.err
	}
	return out.to.Flush()
}

// writer writes a GGUF file, the format of llama.cpp, and keeps the first error.
type writer struct {
	to  *bufio.Writer
	n   int64
	err error
}

func (w *writer) Write(b []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	n, err := w.to.Write(b)
	w.n, w.err = w.n+int64(n), err
	return n, err
}

func (w *writer) number(x any) {
	if w.err == nil {
		w.err = binary.Write(w, binary.LittleEndian, x)
	}
}

func (w *writer) text(s string) {
	w.number(uint64(len(s)))
	_, _ = w.Write([]byte(s))
}

// The kinds of value a header has, by GGUF's numbers for them.
const (
	aUint32  uint32 = 4
	anInt32  uint32 = 5
	aFloat32 uint32 = 6
	aBool    uint32 = 7
	aString  uint32 = 8
	anArray  uint32 = 9
)

// say writes one value of the header.
func (w *writer) say(name string, value any) {
	w.text(name)
	switch v := value.(type) {
	case uint32:
		w.number(aUint32)
		w.number(v)
	case float32:
		w.number(aFloat32)
		w.number(v)
	case bool:
		w.number(aBool)
		w.number(v)
	case string:
		w.number(aString)
		w.text(v)
	case []int32:
		w.number(anArray)
		w.number(anInt32)
		w.number(uint64(len(v)))
		w.number(v)
	case []string:
		w.number(anArray)
		w.number(aString)
		w.number(uint64(len(v)))
		for _, s := range v {
			w.text(s)
		}
	default:
		w.err = fmt.Errorf("%s is of no kind a header has", name)
	}
}

// aligned is where in the file every tensor starts, a multiple of this.
const aligned = 32

func (w *writer) fill() {
	if over := w.n % aligned; over > 0 {
		_, _ = w.Write(make([]byte, aligned-over))
	}
}

// header writes all that comes before the weights: what the model is, its list of pieces
// and where each tensor stands.
func (w *writer) header(all []weights) {
	const none, word, control = 0, int32(1), int32(3)
	list, _ := vocab()
	pieces, kinds := make([]string, len(list)), make([]int32, len(list))
	for i, p := range list {
		kinds[i] = word
		switch rest, inside := strings.CutPrefix(p, "##"); {
		case i == pad || i >= unknown && i <= masked:
			kinds[i], pieces[i] = control, p
		case strings.HasPrefix(p, "[") && strings.HasSuffix(p, "]"):
			pieces[i] = p
		case inside:
			pieces[i] = rest
		default:
			pieces[i] = "\u2581" + p
		}
	}
	says := []struct {
		name  string
		value any
	}{
		{"general.architecture", "bert"},
		{"general.name", "minilm-uncased-squad2"},
		{"general.file_type", uint32(1)},
		{"bert.block_count", uint32(layers)},
		{"bert.context_length", uint32(512)},
		{"bert.embedding_length", uint32(wide)},
		{"bert.feed_forward_length", uint32(4 * wide)},
		{"bert.attention.head_count", uint32(12)},
		{"bert.attention.layer_norm_epsilon", float32(1e-12)},
		{"bert.attention.causal", false},
		{"tokenizer.ggml.model", "bert"},
		{"tokenizer.ggml.pre", "jina-v2-en"},
		{"tokenizer.ggml.token_type_count", uint32(2)},
		{"tokenizer.ggml.tokens", pieces},
		{"tokenizer.ggml.token_type", kinds},
		{"tokenizer.ggml.bos_token_id", uint32(first)},
		{"tokenizer.ggml.eos_token_id", uint32(between)},
		{"tokenizer.ggml.unknown_token_id", uint32(unknown)},
		{"tokenizer.ggml.seperator_token_id", uint32(between)}, // spelled so by llama.cpp
		{"tokenizer.ggml.padding_token_id", uint32(pad)},
		{"tokenizer.ggml.mask_token_id", uint32(masked)},
	}
	_, _ = w.Write([]byte("GGUF"))
	w.number(uint32(3))
	w.number(uint64(len(all)))
	w.number(uint64(len(says)))
	for _, s := range says {
		w.say(s.name, s.value)
	}
	at := uint64(none)
	for _, t := range all {
		w.text(t.name)
		w.number(uint32(len(t.shape)))
		for i := len(t.shape) - 1; i >= 0; i-- {
			w.number(uint64(t.shape[i]))
		}
		kind := uint32(0) // four bytes a number
		if t.half {
			kind = 1 // two
		}
		w.number(kind)
		w.number(at)
		at += uint64((t.bytes() + aligned - 1) / aligned * aligned)
	}
	w.fill()
}

// weights copies the numbers of t from from.
func (w *writer) weights(from io.Reader, t weights) {
	buf, half := make([]byte, 4*4096), make([]byte, 2*4096)
	for left := 4 * t.numbers(); left > 0 && w.err == nil; {
		b := buf[:min(left, len(buf))]
		if _, err := io.ReadFull(from, b); err != nil {
			w.err = fmt.Errorf("the weights %s can't be read: %w", t.from, err)
			return
		}
		left -= len(b)
		if t.half {
			for i := range len(b) / 4 {
				binary.LittleEndian.PutUint16(half[2*i:], halved(math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))))
			}
			b = half[:len(b)/2]
		}
		_, _ = w.Write(b)
	}
	w.fill()
}

// halved is x in two bytes, rounded to the nearest number they hold, of two as near the
// one that ends even.
func halved(x float32) uint16 {
	bits := math.Float32bits(x)
	sign := uint16(bits >> 16 & 0x8000)
	switch a := math.Abs(float64(x)); {
	case math.IsNaN(a):
		return sign | 0x7e00
	case a >= 65520:
		return sign | 0x7c00
	case a < 1.0/(1<<14): // too small for a whole first digit
		return sign | uint16(math.RoundToEven(a*(1<<24)))
	default:
		part, power := math.Frexp(a) // a is part times 2 to the power, part from a half to 1
		n := math.RoundToEven((2*part - 1) * 1024)
		return sign | uint16(int(power+14)<<10+int(n))
	}
}
