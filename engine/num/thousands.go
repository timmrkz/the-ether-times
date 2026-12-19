package num

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// InK says x in the hundreds of thousands rounded to the nearest
// thousand, with a k, 334,536 as 335k and 234,499 as 234k, as Tim asked
// for every number on 19 December 2026, issue 316, and asked rounded on
// PR 329. ok is false for any other number, and for one that rounds to
// a thousand thousands, 999,500, which is a million.
func InK(x float64) (k string, ok bool) {
	thousands := math.Round(x / 1000)
	if math.Abs(math.Round(x)) < 100_000 || math.Abs(thousands) >= 1000 {
		return "", false
	}
	return strconv.FormatFloat(thousands, 'f', 0, 64) + "k", true
}

// sixFigures is a number in the hundreds of thousands written with a
// comma, 334,536 or $157,000.50, which TextInK looks at further.
var sixFigures = regexp.MustCompile(`[1-9]\d\d,\d{3}(?:\.\d+)?`)

// sizeWord is a word of size after a number, " million", which makes
// 234,923 something else than a number in the hundreds of thousands.
var sizeWord = regexp.MustCompile(`^\s+(?i:thousand|million|billion|trillion)\b`)

// namesOne are the words before a number that make it a name rather than
// an amount, epoch 364,032 or block 123,456, which keeps all its digits.
var namesOne = map[string]bool{
	"epoch": true, "slot": true, "block": true, "height": true, "index": true, "id": true,
	"chain": true, "number": true, "no": true, "no.": true, "issue": true, "pr": true, "eip": true,
}

// TextInK is text with every number in the hundreds of thousands
// written with a comma said as InK says it. Part of a larger
// number, 1,234,567 or 1234,567, one with a word of size after it, 234,923
// million, and one that names something, epoch 364,032, #123,456 or
// v100,000, stay as they are.
func TextInK(s string) string {
	var out strings.Builder
	at := 0
	for _, m := range sixFigures.FindAllStringIndex(s, -1) {
		start, end := m[0], m[1]
		if start > 0 && !before(s[:start]) ||
			end < len(s) && (isDigit(s[end]) || s[end] == ',' && end+1 < len(s) && isDigit(s[end+1])) ||
			sizeWord.MatchString(s[end:]) {
			continue
		}
		x, err := strconv.ParseFloat(strings.ReplaceAll(s[start:end], ",", ""), 64)
		k, ok := InK(x)
		if err != nil || !ok {
			continue
		}
		out.WriteString(s[at:start] + k)
		at = end
	}
	if at == 0 {
		return s
	}
	out.WriteString(s[at:])
	return out.String()
}

// before says what stands before a number lets it be an amount: no digit,
// point, comma, letter or hash right before it, and no word that makes it
// a name, see namesOne.
func before(s string) bool {
	last := s[len(s)-1]
	if isDigit(last) || strings.IndexByte(".,#_", last) >= 0 || 'a' <= last|0x20 && last|0x20 <= 'z' {
		return false
	}
	words := strings.Fields(strings.TrimRight(s, " \t\n([\"'"))
	return len(words) == 0 || !namesOne[strings.ToLower(strings.TrimLeft(words[len(words)-1], "([\"'"))]
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }
