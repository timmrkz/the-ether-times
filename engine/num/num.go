// Package num rounds and writes numbers: a float kept to n decimals,
// halves to even, the same on every platform, thousands with commas, and a
// number in the hundreds of thousands in thousands, 334k, see InK, and an
// address cut short. It imports nothing of the engine, see
// docs/ARCHITECTURE.md.
package num

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RoundTo is the nearest value with n decimals, halves to even. It is
// the number written with n decimals and read back, worked out without
// the text where that gives the same.
//
// x times 10^n is rounded to the nearest double, and rounding never takes
// a number past a half, which a double holds exactly below 2^52. So
// unless the product lands on a half, it lies on the same side of every
// half as the true product, and its nearest whole number k is the digits
// the text keeps. k / 10^n is then the double nearest that decimal, which
// is what reading the text gives, since k and 10^n are both exact. On a
// half, and past 2^52, it writes and reads.
func RoundTo(x float64, n int) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return x
	}
	if n >= 0 && n < len(pow10) {
		p := pow10[n]
		// The conversion keeps the product rounded to a float64. Without it
		// arm64 fuses the multiply into the subtraction below, which then
		// sees the exact product and misses a half the rounded one lands on.
		if y := float64(x * p); math.Abs(y) < 1<<52 && math.Abs(y-math.Trunc(y)) != 0.5 {
			return math.Round(y) / p
		}
	}
	v, err := strconv.ParseFloat(strconv.FormatFloat(x, 'f', n, 64), 64)
	if err != nil {
		return x
	}
	return v
}

// pow10 is the powers of ten RoundTo multiplies by, each exact in a
// double.
var pow10 = [...]float64{1, 1e1, 1e2, 1e3, 1e4, 1e5, 1e6, 1e7, 1e8, 1e9, 1e10, 1e11, 1e12, 1e13, 1e14, 1e15}

// Fixed writes x with exactly n decimals.
func Fixed(x float64, n int) string { return strconv.FormatFloat(x, 'f', n, 64) }

// Thousands writes n with a comma between each group of three digits.
func Thousands(n int) string {
	negative := n < 0
	if negative {
		n = -n
	}
	digits := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, ch := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(ch)
	}
	if negative {
		return "-" + b.String()
	}
	return b.String()
}
