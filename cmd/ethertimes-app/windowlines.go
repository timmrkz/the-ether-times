package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// windowLines says which file and line of our own an error in the window
// comes from. The window runs one script made of all of them, in long
// lines nobody wrote, so what its error says, index-CFDP0S2D.js:12:3456,
// names nothing a person could open. The build keeps for each script
// where each of its places came from, gzipped in dist/lines, see lines in
// frontend/vite.config.ts, and this reads it when an error comes, not
// before. A place it does not know stays as it was said.
type windowLines struct {
	files fs.FS
	mu    sync.Mutex
	// read is what was read of each script, nil for one that has none.
	read map[string]*scriptLines
}

var theLines = &windowLines{files: dist}

// scriptLines is where the places of one script came from, by its lines:
// each piece begins at a column and came from a line of a source, in the
// order of their columns.
type scriptLines struct {
	sources []string
	lines   [][]piece
}

type piece struct{ column, source, line int }

// scriptPlace is a place in a built script as an error names it, the
// address of the script with its line and column, both counted from 1.
var scriptPlace = regexp.MustCompile(`[a-z][a-z0-9+.-]*://[^\s()@]*/assets/([\w.-]+\.js):(\d{1,9}):(\d{1,9})`)

// in is text with every place in a built script written as the file and
// the line it came from, src/components/Story.svelte:350.
func (w *windowLines) in(text string) string {
	if !strings.Contains(text, "/assets/") {
		return text
	}
	return scriptPlace.ReplaceAllStringFunc(text, func(place string) string {
		m := scriptPlace.FindStringSubmatch(place)
		line, _ := strconv.Atoi(m[2])
		column, _ := strconv.Atoi(m[3])
		if from := w.of(m[1]).from(line-1, column-1); from != "" {
			return from
		}
		return place
	})
}

// of is what the build kept for a script, read once.
func (w *windowLines) of(script string) *scriptLines {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, ok := w.read[script]
	if !ok {
		s = readScriptLines(w.files, "dist/lines/"+script+".map.gz")
		if w.read == nil {
			w.read = map[string]*scriptLines{}
		}
		w.read[script] = s
	}
	return s
}

func readScriptLines(files fs.FS, name string) *scriptLines {
	raw, err := fs.ReadFile(files, name)
	if err != nil {
		return nil
	}
	z, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	var kept struct {
		Sources  []string `json:"sources"`
		Mappings string   `json:"mappings"`
	}
	if json.NewDecoder(z).Decode(&kept) != nil {
		return nil
	}
	return &scriptLines{sources: kept.Sources, lines: pieces(kept.Mappings)}
}

// pieces reads the mappings of a source map, ECMA-426: a line of the
// script ends with a semicolon and a piece with a comma, and a piece is
// its column, its source, its line there and more that is not needed,
// each the difference to the piece before, the column's within its line.
func pieces(mappings string) [][]piece {
	var out [][]piece
	var source, line int
	for text := range strings.SplitSeq(mappings, ";") {
		var here []piece
		column := 0
		for one := range strings.SplitSeq(text, ",") {
			n := numbers(one)
			if len(n) == 0 {
				continue
			}
			column += n[0]
			if len(n) >= 4 {
				source += n[1]
				line += n[2]
				here = append(here, piece{column, source, line})
			}
		}
		out = append(out, here)
	}
	return out
}

const base64Digits = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// numbers reads the numbers of one piece, each in base 64 digits of five
// bits, the lowest first, the sixth saying that more follow, and the
// lowest bit of the number its sign.
func numbers(text string) []int {
	var out []int
	value, shift := 0, 0
	for i := range len(text) {
		digit := strings.IndexByte(base64Digits, text[i])
		if digit < 0 || shift > 30 {
			return nil
		}
		value |= (digit & 31) << shift
		if digit&32 != 0 {
			shift += 5
			continue
		}
		if value&1 != 0 {
			out = append(out, -(value >> 1))
		} else {
			out = append(out, value>>1)
		}
		value, shift = 0, 0
	}
	return out
}

// from is the file and the line a place of the script came from, both of
// the place counted from 0, or "" when the build kept none. Code the
// compiler wrote itself has no line of ours, so it is told by the piece
// before it, which is of the same component or right beside it.
func (s *scriptLines) from(line, column int) string {
	if s == nil || line < 0 || line >= len(s.lines) {
		return ""
	}
	here := s.lines[line]
	at := -1
	for i, p := range here {
		if p.column > column {
			break
		}
		at = i
	}
	if at < 0 || here[at].source < 0 || here[at].source >= len(s.sources) {
		return ""
	}
	return s.sources[here[at].source] + ":" + strconv.Itoa(here[at].line+1)
}
