package grammar

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// WriteVerbs makes internal/grammar/verbs.bin of the three files WordNet keeps its
// verbs in: data.verb, index.verb and verb.exc. Only which verbs share a meaning, which
// meaning is a kind of which and which are opposites goes in, no explanation.
func WriteVerbs(data, index, odd string) ([]byte, error) {
	type opposite struct {
		from, word int
		to         string
		other      int
	}
	number := map[string]int{}
	var words, wider [][]string
	var opposites []opposite
	plain := func(w string) string { return strings.ReplaceAll(strings.ToLower(w), "_", " ") }
	for l := range strings.Lines(data) {
		if strings.HasPrefix(l, "  ") {
			continue
		}
		l, _, _ = strings.Cut(l, "|")
		p := strings.Fields(l)
		n, err := strconv.ParseInt(p[3], 16, 0)
		if err != nil {
			return nil, fmt.Errorf("a meaning with %q words: %w", p[3], err)
		}
		at := len(words)
		number[p[0]] = at
		var ws, up []string
		for i := range int(n) {
			ws = append(ws, plain(p[4+2*i]))
		}
		links := p[5+2*n:]
		many, err := strconv.Atoi(p[4+2*n])
		if err != nil {
			return nil, fmt.Errorf("a meaning with %q links: %w", p[4+2*n], err)
		}
		for i := range many {
			sign, to, kind, ends := links[4*i], links[4*i+1], links[4*i+2], links[4*i+3]
			if kind != "v" {
				continue
			}
			switch sign {
			case "@", "$": // a kind of, or grouped with
				up = append(up, to)
			case "!":
				a, err := strconv.ParseUint(ends, 16, 16)
				if err != nil {
					return nil, fmt.Errorf("an opposite at %q: %w", ends, err)
				}
				opposites = append(opposites, opposite{at, int(a >> 8), to, int(a & 255)})
			}
		}
		words, wider = append(words, ws), append(wider, up)
	}
	senses := map[string][]int{}
	for l := range strings.Lines(index) {
		if strings.HasPrefix(l, "  ") {
			continue
		}
		p := strings.Fields(l)
		n, err := strconv.Atoi(p[2])
		if err != nil {
			return nil, fmt.Errorf("a verb with %q meanings: %w", p[2], err)
		}
		for _, id := range p[len(p)-n:] {
			senses[plain(p[0])] = append(senses[plain(p[0])], number[id])
		}
	}
	against := map[[2]string]bool{}
	for _, o := range opposites {
		pick := func(ws []string, i int) []string {
			if i == 0 {
				return ws
			}
			return ws[i-1 : i]
		}
		for _, a := range pick(words[o.from], o.word) {
			for _, b := range pick(words[number[o.to]], o.other) {
				against[[2]string{a, b}], against[[2]string{b, a}] = true, true
			}
		}
	}
	var out []byte
	short := func(n int) { out = binary.LittleEndian.AppendUint16(out, uint16(n)) } //nolint:gosec // WordNet has 13,789 meanings of verbs
	text := func(s string) { short(len(s)); out = append(out, s...) }
	short(len(wider))
	for _, up := range wider {
		short(len(up))
		for _, id := range up {
			short(number[id])
		}
	}
	short(len(senses))
	for _, w := range slices.Sorted(maps.Keys(senses)) {
		text(w)
		short(len(senses[w]))
		for _, s := range senses[w] {
			short(s)
		}
	}
	short(len(against))
	for _, p := range slices.SortedFunc(maps.Keys(against), func(a, b [2]string) int { return slices.Compare(a[:], b[:]) }) {
		text(p[0])
		text(p[1])
	}
	forms := map[string]string{}
	for l := range strings.Lines(odd) {
		if p := strings.Fields(l); len(p) > 1 && senses[plain(p[1])] != nil {
			forms[plain(p[0])] = plain(p[1])
		}
	}
	short(len(forms))
	for _, w := range slices.Sorted(maps.Keys(forms)) {
		text(w)
		text(forms[w])
	}
	var b bytes.Buffer
	z, err := gzip.NewWriterLevel(&b, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := z.Write(out); err != nil {
		return nil, err
	}
	err = z.Close()
	return b.Bytes(), err
}
