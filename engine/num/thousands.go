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

// Words says a whole number in words a reader takes in at once: 129.6
// billion, 1.42 million, a number in the hundreds of thousands as InK
// says it, 335k, and a smaller one with commas, 12,345.
func Words(x float64) string {
	x = math.Round(x)
	for _, s := range []struct {
		at   float64
		name string
	}{{1e12, "trillion"}, {1e9, "billion"}, {1e6, "million"}} {
		// From where three figures round up to it, so 999,600 is 1
		// million and never 1,000k or 999,600.
		if math.Abs(x) >= s.at*0.9995 {
			return Figures(x/s.at) + " " + s.name
		}
	}
	if k, ok := InK(x); ok {
		return k
	}
	return Thousands(int(x))
}

// Figures gives three figures, at most two of them after the point, and
// none that end it in a nought.
func Figures(x float64) string {
	digits := 2
	switch {
	case math.Abs(x) >= 100:
		digits = 0
	case math.Abs(x) >= 10:
		digits = 1
	}
	s := strconv.FormatFloat(x, 'f', digits, 64)
	if digits > 0 {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	return s
}
