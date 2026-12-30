package reader

import (
	_ "embed"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// The model reads pieces of words out of a list of 30,522, the one BERT came with. A
// text is cut the way it was when the model was taught, or it reads another text: all
// small, without accents, every mark alone, and a word that isn't in the list in the
// longest pieces that are.

//go:embed vocab.txt
var vocabText string

// vocab is the list and the place of each piece in it, which is its number.
var vocab = sync.OnceValues(func() ([]string, map[string]int) {
	list := strings.Split(strings.TrimSuffix(vocabText, "\n"), "\n")
	at := make(map[string]int, len(list))
	for i, p := range list {
		at[p] = i
	}
	return list, at
})

// Pieces of the list that stand for no word.
const (
	pad     = 0
	unknown = 100
	first   = 101
	between = 102
	masked  = 103
)

// longestWord is the most letters of a word the list is tried on.
const longestWord = 100

// piece is a piece of a text by its number, and the bytes of the text it stands for.
type piece struct{ id, from, to int }

// letter is a letter as the model reads it, and the bytes of the text it came from.
type letter struct {
	r        rune
	from, to int
}

// cut cuts text into pieces.
func cut(text string) []piece {
	var out []piece
	var word []letter
	end := func() {
		out = append(out, pieces(word)...)
		word = word[:0]
	}
	for i, r := range text {
		size := utf8.RuneLen(r)
		if r == utf8.RuneError {
			_, size = utf8.DecodeRuneInString(text[i:])
		}
		switch {
		case r == '\t' || r == '\n' || r == '\r' || unicode.IsSpace(r) || unicode.Is(unicode.Zs, r):
			end()
			continue
		case r == 0 || r == utf8.RuneError || unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co):
			continue
		}
		for _, d := range norm.NFD.String(string(r)) {
			if unicode.Is(unicode.Mn, d) {
				continue
			}
			for _, l := range strings.ToLower(string(d)) {
				if unicode.Is(unicode.Mn, l) {
					continue
				}
				if alone(l) {
					end()
					word = append(word, letter{l, i, i + size})
					end()
					continue
				}
				word = append(word, letter{l, i, i + size})
			}
		}
	}
	end()
	return out
}

// alone says that a letter is a word by itself: a mark, or one of the signs of Chinese.
func alone(r rune) bool {
	if r < 128 {
		return r > ' ' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}
	return unicode.IsPunct(r) || unicode.Is(han, r)
}

// han is what the model's makers take for a sign of Chinese.
var han = &unicode.RangeTable{
	R16: []unicode.Range16{{Lo: 0x3400, Hi: 0x4DBF, Stride: 1}, {Lo: 0x4E00, Hi: 0x9FFF, Stride: 1}, {Lo: 0xF900, Hi: 0xFAFF, Stride: 1}},
	R32: []unicode.Range32{{Lo: 0x20000, Hi: 0x2A6DF, Stride: 1}, {Lo: 0x2A700, Hi: 0x2B73F, Stride: 1}, {Lo: 0x2B740, Hi: 0x2B81F, Stride: 1}, {Lo: 0x2B920, Hi: 0x2CEAF, Stride: 1}, {Lo: 0x2F800, Hi: 0x2FA1F, Stride: 1}},
}

// pieces cuts a word into the longest pieces of the list, from its start on. One that
// can't be cut whole is one unknown piece.
func pieces(word []letter) []piece {
	if len(word) == 0 {
		return nil
	}
	whole := piece{unknown, word[0].from, word[len(word)-1].to}
	if len(word) > longestWord {
		return []piece{whole}
	}
	_, at := vocab()
	var out []piece
	for from := 0; from < len(word); {
		to, id, found := len(word), 0, false
		for ; to > from; to-- {
			var p strings.Builder
			if from > 0 {
				p.WriteString("##")
			}
			for _, l := range word[from:to] {
				p.WriteRune(l.r)
			}
			if id, found = at[p.String()]; found {
				break
			}
		}
		if !found {
			return []piece{whole}
		}
		out = append(out, piece{id, word[from].from, word[to-1].to})
		from = to
	}
	return out
}
