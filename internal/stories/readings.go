package stories

import (
	"strings"
	"time"

	"ethertimes/internal/store"
)

// Agreement is what two readings of a number say of each other, see Agree.
type Agreement int

const (
	// AgreeUnknown is two that cannot be held against each other.
	AgreeUnknown Agreement = iota
	// AgreeSame is one reading told twice, a rounded one too.
	AgreeSame
	// AgreeNot is two amounts for one thing on the same days, so one of them is
	// wrong or was put right since.
	AgreeNot
)

// Agree is what the numbers a and b say of each other. Only readings of one name,
// one measure and the very same days can agree or disagree. Everything else cannot
// be told: What is the app's own name for a list or a chart, so two sites that
// count one thing call it differently, and a site may end its day at another hour,
// where a day's shift looks like a mistake and is none.
func Agree(a, b store.Number) Agreement {
	if a.Of == "" || a.What == "" || a.To.IsZero() || a.Of != b.Of || a.What != b.What || a.As != b.As || a.Days != b.Days || a.To.Format(time.DateOnly) != b.To.Format(time.DateOnly) {
		return AgreeUnknown
	}
	x, of, ok := amountOf(a.Much)
	y, as, fine := amountOf(b.Much)
	switch {
	case !ok || !fine || of != as || x.percent != y.percent:
		return AgreeUnknown
	case shorterSaid(x.value, y.value) || shorterSaid(y.value, x.value):
		return AgreeSame
	}
	return AgreeNot
}

// amountOf is the one amount much states, a small one too since much is known to be
// an amount, and what it is counted in, "$" or "ETH",
// false where it states none or several.
func amountOf(much string) (amount, string, bool) {
	in := amountsWritten(much, true)
	if len(in) != 1 {
		return amount{}, "", false
	}
	unit := strings.TrimSpace(strings.Replace(much, in[0].text, "", 1))
	if strings.HasPrefix(in[0].text, "$") {
		unit = "$" + unit
	}
	return in[0].amount, unit, true
}
