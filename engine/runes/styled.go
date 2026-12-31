package runes

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Styled says that s has letters or digits Unicode made for formulas, bold,
// italic and more. X has no bold, so people write posts and names with them,
// "𝟲𝟴", and no rule, search or model reads those as 68. The two bytes each
// starts with are looked for first, which is far quicker.
func Styled(s string) bool {
	return strings.Contains(s, "\xf0\x9d") && strings.ContainsFunc(s, forFormulas)
}

func forFormulas(r rune) bool { return r >= 0x1D400 && r <= 0x1D7FF }

// lettersBefore are the letters of those alphabets that Unicode had
// already and left where they were, the h of "𝑤ℎ𝑦". Alone each is a sign
// of its own, so they are read as letters only in a text that is Styled.
const lettersBefore = "ℎℬℰℱℋℐℒℳℛℯℊℴℭℌℑℜℨℂℍℕℙℚℝℤ"

// Unstyle is r of a text that is Styled as the plain letter it shows.
func Unstyle(r rune) rune {
	if !forFormulas(r) && !strings.ContainsRune(lettersBefore, r) {
		return r
	}
	plain, _ := utf8.DecodeRuneInString(norm.NFKC.String(string(r)))
	return plain
}

// Unstyled is s with the plain letters its styled ones show.
func Unstyled(s string) string {
	if !Styled(s) {
		return s
	}
	return strings.Map(Unstyle, s)
}
