package data

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"ethertimes/internal/store"
)

// A board is a ranked list a dashboard keeps: things with a number each,
// like protocols on Ethereum by the fees they earned, now and a week and
// a month before. Only its leaders are read, see Leaders.
type board struct {
	// Key names the board in a finding's ID, Name in its words, "fees
	// on Ethereum", and Of what its rows are, "protocols".
	Key  string
	Name string
	Of   string
	Page string
	// RowPage is the site's own page of one row, by its Slug, which a
	// finding about that row links to, nil where the site has none, or
	// where that page counts more than the row does: a protocol's page
	// counts every chain it runs on, while a row of a list of one chain
	// is that chain's alone.
	RowPage func(slug string) string
	Unit    string
	// Flow says a row's number is counted over a span, fees over 30
	// days, rather than a level, like a stablecoin's supply.
	Flow bool
	// Week says the board compares with a week before, not a month: a
	// row's Month and MonthBefore are its number now and a week before.
	Week bool
	// To is the last day its numbers are of, where the site says one, zero for
	// the day it is read, or Lag days before that.
	To  time.Time
	Lag int
	// Note says what a row's number is, where the board's name does not.
	Note string
	// Floor is the smallest week a row of a flow over 30 days is compared
	// at, for a board whose numbers are far under the floor of their unit,
	// 0 for that floor, see board.least.
	Floor float64
	// Jump is the least week a row's jump is told at, see RuleJump, 0 on
	// a board that tells none.
	Jump float64
	// Bars is how far a row's share or week must have moved to be told,
	// see sources.Request.Bars.
	Bars store.Bars
	Rows []row
}

// A row is one thing on a board: its number over the last 30 days, or
// its level now, and a month before, and the same over the last 7 days
// and the 7 before them, or now and a week before.
type row struct {
	Name string
	// Group is what the row is a kind of, a protocol's category, empty
	// for none, and Slug what the site names it by in an address.
	Group              string
	Slug               string
	Month, MonthBefore float64
	Week, WeekBefore   float64
	// About is what the row is, in a sentence, for a name that says it to
	// few, empty for none.
	About string
}

// The rules a board's leaders are read by, the names a finding keeps.
const (
	RuleLeader   = "leader"
	RuleNewcomer = "newcomer"
	RuleClimb    = "climb"
	RuleShare    = "share"
	RuleApart    = "apart"
	// RuleJump is a row whose last 7 days are at least jumpTimes its
	// usual week, the 23 days before them, and at least the board's Jump.
	RuleJump = "jump"
)

const (
	// top is how many of a board are read at all, and lead the places a
	// finding is about.
	top  = 20
	lead = 10
	// climbLeast is the fewest places a climb in the lead is.
	climbLeast = 3
	// shareLeast is the least move of a share of the top, in points,
	// where board.Bars asks for no more, and shareOf how many leaders a
	// share is said of.
	shareLeast = 0.05
	shareOf    = 5
	// apartLeast is how far from the others' week a row's week must be,
	// in their spread, and apartMove the least move it must be.
	apartLeast = 4.0
	apartMove  = 0.25
	// smallShare is the least share of the board's last week a row must
	// hold for its week to be told: "RFQ up 194 % in a week in DEX volume
	// on Ethereum" was $1.9 million of $7 billion. The smallest the user
	// took in, bopAMM, held 0.14 % of the prop AMMs.
	smallShare = 0.001
	// jumpTimes is how many times its usual week a row's week is, at
	// least, to be a jump.
	jumpTimes = 5.0
	// maxRows is the most rows a board may have.
	maxRows = 5000
	// nameMost is the most letters of a name on a board.
	nameMost = 60
)

// A found is a finding as an item, and how strongly it stands out, which
// orders what a dashboard gives.
type found struct {
	item store.Item
	// about is the row of a list a finding is about, empty for a chart.
	about  string
	weight float64
	// claim is what a price's finding rests on, which the price of all
	// markets must back before it is told, see prove, nil for any other.
	claim *claim
	// of is the finding in a chart the item is made from, nil for a list's.
	of *Finding
	// untold is why it is not to be told, see tellWhole, empty for one that
	// is.
	untold string
}

// standing is a row's place on a board now and a month before, from 1,
// 0 for a row not on it then.
type standing struct {
	row        row
	now, then  int
	share      float64
	shareThen  float64
	weekChange float64
	weekKnown  bool
	// small says it is under smallShare of the board's week.
	small bool
}

// Leaders is what stands out among the leaders of b, read at day: a new
// leader, a jump on a board that tells them, a newcomer to the lead, a
// climb in it, a leader's share of the top that moved, and one whose
// week is far from the others'. Each row
// gives its strongest at most.
func (b board) Leaders(dashboard string, day time.Time) []found {
	st, now, then, weeks := b.standings()
	if st == nil {
		return nil
	}
	mid, spread := middle(weeks)
	var out []found
	for _, s := range st {
		if o, ok := b.rule(s, then, min(top, len(now)), mid, spread); ok {
			out = append(out, found{item: b.item(dashboard, day, o, s, now, then), about: s.row.Name, weight: o.weight})
		}
	}
	return out
}

// Mover is the leader of b that moved most in its last week, whether it
// stands out or not, which a walk brings when nothing it visited stands
// out, see RuleWeek, nil when none moved at least weekLeast and as far as
// Bars asks. On a board
// that compares with a week before, its week is its whole span.
func (b board) Mover(dashboard string, day time.Time) *mover {
	st, now, then, _ := b.standings()
	best, change := -1, 0.0
	for i, s := range st {
		c, ok := s.weekChange, s.weekKnown
		if b.Week {
			c, ok = s.row.Month/s.row.MonthBefore-1, s.then > 0
		}
		if ok && !s.small && math.Abs(c) >= max(weekLeast, b.Bars[store.MeasureWeek]) && math.Abs(c) > math.Abs(change) {
			best, change = i, c
		}
	}
	if best < 0 {
		return nil
	}
	return &mover{move: math.Abs(change), stands: min(math.Abs(change), 1) / 2, bring: func() found {
		s := st[best]
		way := wayUp
		if change < 0 {
			way = wayDown
		}
		o := standout{rule: RuleWeek, way: way, weight: ruleWeight[RuleWeek], stands: min(math.Abs(change), 1) / 2,
			measure: store.MeasureWeek, moved: math.Abs(change),
			title: fmt.Sprintf("%s %s %s in a week in %s", s.row.Name, way, percent(math.Abs(change)), b.Name)}
		return found{item: b.item(dashboard, day, o, s, now, then), about: s.row.Name, weight: o.weight}
	}}
}

// standings is where each of b's leaders stands, the rows ranked now and
// a month before, and the week changes of the leaders that have one, nil
// for a board with nothing on it now or then.
func (b board) standings() ([]standing, []row, []row, []float64) {
	floor, weekFloor := b.least()
	now := ranked(b.Rows, floor, func(r row) float64 { return r.Month })
	then := ranked(b.Rows, floor, func(r row) float64 { return r.MonthBefore })
	if len(now) == 0 || len(then) == 0 {
		return nil, nil, nil, nil
	}
	place := map[string]int{}
	for i, r := range then {
		place[r.Name] = i + 1
	}
	head := now[:min(top, len(now))]
	sumNow, sumThen := 0.0, 0.0
	for i := range head {
		sumNow += head[i].Month
	}
	for _, r := range then[:min(top, len(then))] {
		sumThen += r.MonthBefore
	}
	week := 0.0
	for _, r := range b.Rows {
		week += b.lately(r)
	}
	var st []standing
	var weeks []float64
	for i, r := range head {
		s := standing{row: r, now: i + 1, then: place[r.Name], share: r.Month / sumNow, small: b.lately(r) < smallShare*week}
		if s.then > 0 && sumThen > 0 {
			s.shareThen = r.MonthBefore / sumThen
		}
		if r.WeekBefore >= weekFloor && r.Week >= weekFloor {
			s.weekChange, s.weekKnown = r.Week/r.WeekBefore-1, true
			weeks = append(weeks, s.weekChange)
		}
		st = append(st, s)
	}
	return st, now, then, weeks
}

// The ways a row goes, as its title says them.
const (
	wayUp      = "up"
	wayDown    = "down"
	wayGrows   = "grows"
	wayShrinks = "shrinks"
)

// standout is what one row of a board stands out by: the rule, the way
// it went, up or down, empty for a rule that has one way, its title, and
// how strongly.
type standout struct {
	rule, way, title string
	weight           float64
	// stands is how strongly it stands out beside a chart's moves, see
	// Finding.stands: a new leader as much as a move seen once in a
	// hundred days, a share of the top that moved by a few points about
	// as much as an ordinary week.
	stands float64
	// measure and moved are what it moved in and how far, for a share and
	// a week, see store.Item.Measure.
	measure string
	moved   float64
}

// rule is the strongest rule s stands out by, on a board whose top, of
// at most top rows, holds k. On a board of a few rows a new one enters no top,
// and moves everybody's share: OKX Swap was new "in the top 10" of a list of two.
func (b board) rule(s standing, then []row, k int, mid, spread float64) (standout, bool) {
	name := s.row.Name
	switch {
	case s.now == 1 && s.then > 1:
		return standout{rule: RuleLeader, weight: 4, stands: 2,
			title: fmt.Sprintf("%s passes %s to lead %s", name, then[0].Name, b.Name)}, true
	case b.jumps(s.row):
		r := s.row
		return standout{rule: RuleJump, weight: 4, stands: 2,
			title: fmt.Sprintf("%s jumps to %s in a week in %s", name, amount(r.Week, b.Unit), b.Name)}, true
	case s.now <= lead && k > shareOf && s.then == 0:
		return standout{rule: RuleNewcomer, weight: 3, stands: 1.5,
			title: fmt.Sprintf("%s enters the top %d of %s", name, lead, b.Name)}, true
	case s.now <= lead && s.then > lead && s.then-s.now >= climbLeast:
		return standout{rule: RuleNewcomer, weight: 2.5 + float64(min(s.then-lead, 20))/10, stands: 1.3 + float64(min(s.then-lead, 20))/50,
			title: fmt.Sprintf("%s enters the top %d of %s, from %s", name, lead, b.Name, nth(s.then))}, true
	case s.now <= lead && s.then-s.now >= climbLeast:
		return standout{rule: RuleClimb, weight: 2 + float64(s.then-s.now)/5, stands: 1.2 + float64(min(s.then-s.now, 16))/20,
			title: fmt.Sprintf("%s climbs to %s in %s, from %s", name, nth(s.now), b.Name, nth(s.then))}, true
	case s.now <= shareOf && k > shareOf && s.then > 0 && math.Abs(s.share-s.shareThen) >= max(shareLeast, b.Bars[store.MeasureShare]):
		way := wayGrows
		if s.share < s.shareThen {
			way = wayShrinks
		}
		return standout{rule: RuleShare, way: way, weight: 2 + 10*math.Abs(s.share-s.shareThen), stands: 0.5 + 5*math.Abs(s.share-s.shareThen),
			measure: store.MeasureShare, moved: math.Abs(s.share - s.shareThen),
			title: fmt.Sprintf("%s's share of %s%s %s to %s", name, ofTop(k), b.Name, way, percent(s.share))}, true
	case s.weekKnown && !s.small && spread > 0 && math.Abs(s.weekChange) >= apartMove && math.Abs(s.weekChange-mid)/spread >= apartLeast:
		way := wayUp
		if s.weekChange < 0 {
			way = wayDown
		}
		z := math.Abs(s.weekChange-mid) / spread
		return standout{rule: RuleApart, way: way, weight: 1.5 + min(z, 10)/5, stands: min(math.Abs(s.weekChange), 1) + min(z, 10)/20,
			measure: store.MeasureWeek, moved: math.Abs(s.weekChange),
			title: fmt.Sprintf("%s %s %s in a week in %s, far from the rest of the top %d", name, way, percent(math.Abs(s.weekChange)), b.Name, k)}, true
	}
	return standout{}, false
}

// ofTop is what a share of a board whose top holds k rows is a share of:
// the top, or all of it where the board holds fewer rows than top. "The top
// 9" of a list of nine says nothing but to ask who the tenth is.
func ofTop(k int) string {
	if k < top {
		return ""
	}
	return fmt.Sprintf("the top %d in ", k)
}

// lately is what r had over the last week, by whichever span b is ranked by.
func (b board) lately(r row) float64 {
	if b.Week {
		return r.Month
	}
	return r.Week
}

// jumps says r's last 7 days are a jump on b, see RuleJump.
func (b board) jumps(r row) bool {
	return b.Jump > 0 && b.Flow && !b.Week && r.Week >= b.Jump && r.Week >= jumpTimes*usualWeek(r)
}

// usualWeek is r's volume over a week of the 23 days before its last 7,
// which its Month holds with them.
func usualWeek(r row) float64 {
	return max(r.Month-r.Week, 0) * 7 / 23
}

// item is what s stands out by, o, as an item: the numbers of the one
// span its rule reads, and the top five over that span, the row's own
// page as its link, or the board's where the row has none.
// Its ID is the dashboard, the board, the rule, the row, its place and
// the way it went, so the same news is one item while it holds.
//
// One span, so every draft of it tells the same way: a list ranked by
// 30 days told a week beside them, and on 18 December 2026 Lending's
// fees up 58 % in 30 days and down 64 % in a week gave one draft that
// fell and another that grew. A rule of the last week, a week apart or
// the move a walk brings, tells the week, a jump its week and the 30
// days that hold it, and every other rule the span the list is ranked
// by. It states no number the app worked out from the site's numbers,
// like the median of the others' weeks or a usual week, since the page
// it links shows none of them. Its share of the top is the one it
// keeps, says it is the app's, and is told only by the finding that is about
// it: beside any other, 6 of 8 drafts told it as a share of the protocols and not
// of their number, report of 28 December 2026.
func (b board) item(dashboard string, day time.Time, o standout, s standing, now, then []row) store.Item {
	sum := sha256.Sum256([]byte(strings.Join([]string{dashboard, b.Key, o.rule, s.row.Name, fmt.Sprint(s.now), o.way}, "\n")))
	t := telling{b: b, to: day.AddDate(0, 0, -b.Lag)}
	if !b.To.IsZero() {
		t.to = b.To
	}
	r := s.row
	switch {
	case o.rule == RuleJump:
		week, month := t.of(r.Name, r.Week, 7, 0), t.of(r.Name, r.Month, 30, 0)
		fmt.Fprintf(&t.text, "%s: %s %s, %s %s.", r.Name, week.Much, week.When(), month.Much, month.When())
		t.weekTop(r)
	case !b.Week && (o.rule == RuleApart || o.rule == RuleWeek):
		week, before := t.of(r.Name, r.Week, 7, 0), t.of(r.Name, r.WeekBefore, 7, 1)
		fmt.Fprintf(&t.text, "%s: %s %s, %s %s, %s.", r.Name, week.Much, week.When(), before.Much, t.before(7), signed(s.weekChange))
		t.weekTop(r)
	default:
		t.span(s, now, then)
		if o.rule == RuleShare {
			of := fmt.Sprintf("all %d", len(now))
			if len(now) >= top {
				of = fmt.Sprintf("the top %d", top)
			}
			fmt.Fprintf(&t.text, " Its %s is %s of what %s have together, worked out by the app.", amount(r.Month, b.Unit), percent(s.share), of)
		}
	}
	page := b.Page
	if b.RowPage != nil && r.Slug != "" {
		page = b.RowPage(r.Slug)
	}
	return store.Item{
		ID:     "data:" + hex.EncodeToString(sum[:12]),
		Author: upper(b.Name),
		At:     day,
		URL:    page,
		Title:  o.title,
		Text:   t.text.String(),
		Kind:   "finding",
		Stands: o.stands,
		Quiet:  o.way == wayDown || o.way == wayShrinks,

		Measure: o.measure,
		Moved:   o.moved,
		Numbers: t.numbers,
	}
}

// telling writes what a finding says of the board b, and keeps every number it
// writes apart beside the words, see store.Number. Both are made at once from
// what the site gave, so the two never say a different thing. to is the last day
// b is of. Every sentence names whose its numbers are and of which days: a page
// is read a sentence at a time, and "In the 30 days before: $1.28 million, 11th"
// was told of another fund, and 30 days' fees as those of 28 December, report of
// 29 December 2026.
type telling struct {
	b       board
	to      time.Time
	text    strings.Builder
	numbers []store.Number
}

// of keeps apart the number x of name, over days days, or as it stood where b
// counts no flow, back such spans ago.
func (t *telling) of(name string, x float64, days, back int) store.Number {
	n := store.Number{Of: name, What: t.b.Name, Much: amount(x, t.b.Unit), To: t.to.AddDate(0, 0, -back*days)}
	if t.b.Flow {
		n.Days = days
	}
	t.numbers = append(t.numbers, n)
	return n
}

// before is the span of days before the one a finding is about, in words.
func (t *telling) before(days int) string {
	switch {
	case t.b.Flow:
		return fmt.Sprintf("in the %d days before", days)
	case days == 7:
		return "a week before"
	}
	return "a month before"
}

// span says s over the span b is ranked by, and the span before it: its number
// and place in each, and the top five of each.
func (t *telling) span(s standing, now, then []row) {
	r, days := s.row, 30
	if t.b.Week {
		days = 7
	}
	n := t.of(r.Name, r.Month, days, 0)
	fmt.Fprintf(&t.text, "%s: %s %s, %s of %d %s on the board.", r.Name, n.Much, n.When(), nth(s.now), len(now), t.b.Of)
	if s.then > 0 {
		fmt.Fprintf(&t.text, " %s %s: %s, %s.", r.Name, t.before(days), t.of(r.Name, r.MonthBefore, days, 1).Much, nth(s.then))
	} else {
		fmt.Fprintf(&t.text, " %s was not on the board %s.", r.Name, t.before(days))
	}
	t.note(r)
	fmt.Fprintf(&t.text, " The top 5 %s: %s.", n.When(), t.leaders(now, days, 0, func(r row) float64 { return r.Month }))
	fmt.Fprintf(&t.text, " The top 5 %s: %s.", t.before(days), t.leaders(then, days, 1, func(r row) float64 { return r.MonthBefore }))
}

// note says what the row r is and b's note.
func (t *telling) note(r row) {
	for _, s := range []string{r.About, t.b.Note} {
		if s != "" {
			t.text.WriteString(" " + s)
		}
	}
}

// weekTop says b's note and its top five over the last week, which a
// finding about a week tells in place of the span b is ranked by.
func (t *telling) weekTop(r row) {
	t.note(r)
	_, weekFloor := t.b.least()
	week := ranked(t.b.Rows, weekFloor, func(r row) float64 { return r.Week })
	fmt.Fprintf(&t.text, " The top 5 %s: %s.", t.numbers[0].When(), t.leaders(week, 7, 0, func(r row) float64 { return r.Week }))
}

// leaders names the first five of rows with their numbers over days days, back
// such spans ago.
func (t *telling) leaders(rows []row, days, back int, by func(row) float64) string {
	var out []string
	for _, r := range rows[:min(5, len(rows))] {
		out = append(out, r.Name+" "+t.of(r.Name, by(r), days, back).Much)
	}
	return strings.Join(out, ", ")
}

// least is the smallest number a row of b is read at, and the smallest a
// week of it is compared at: what a finding in a chart must be about, see
// the function least, over 30 days for a flow, or over a week where the
// board compares weeks. A protocol that earned
// $40 is no leader, and a week from $10 to $40,000 is no move.
func (b board) least() (float64, float64) {
	if b.Flow && b.Week {
		week := least(b.Unit, Sum)
		return week, week
	}
	if b.Flow {
		week := cmp.Or(b.Floor, least(b.Unit, Sum))
		return 4 * week, week
	}
	return least(b.Unit, ""), least(b.Unit, "")
}

// ranked is the rows with a value by by of at least floor, the largest
// first, ties by name.
func ranked(rows []row, floor float64, by func(row) float64) []row {
	var out []row
	for _, r := range rows {
		if by(r) >= max(floor, math.SmallestNonzeroFloat64) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b row) int {
		return cmp.Or(cmp.Compare(by(b), by(a)), cmp.Compare(a.Name, b.Name))
	})
	return out
}

// middle is the median of xs and their spread, the median distance from
// it scaled to a standard deviation, 0 for fewer than five.
func middle(xs []float64) (float64, float64) {
	if len(xs) < 5 {
		return 0, 0
	}
	s := slices.Sorted(slices.Values(xs))
	mid := median(s)
	dev := make([]float64, len(s))
	for i, x := range s {
		dev[i] = math.Abs(x - mid)
	}
	slices.Sort(dev)
	return mid, 1.4826 * median(dev)
}

func median(sorted []float64) float64 {
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// nth is a place in words: 1st, 2nd, 3rd, 11th.
func nth(n int) string {
	suffix := "th"
	switch {
	case n%100 >= 11 && n%100 <= 13:
	case n%10 == 1:
		suffix = "st"
	case n%10 == 2:
		suffix = "nd"
	case n%10 == 3:
		suffix = "rd"
	}
	return fmt.Sprintf("%d%s", n, suffix)
}

// upper is s with its first letter upper case.
func upper(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// cleanName is a name an API gave, as a board keeps it: one line of
// printable letters, at most nameMost of them, "" for none. A name is
// untrusted text that reaches a title and the model.
func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > nameMost {
		s = string(r[:nameMost])
	}
	return s
}

// checkedRows is rows held to what a board may be: named, at most
// maxRows, every number a number from 0 to maxValue. A row of no name is
// left out.
func checkedRows(rows []row) ([]row, error) {
	if len(rows) == 0 {
		return nil, errNoSeries
	}
	if len(rows) > maxRows {
		return nil, fmt.Errorf("it lists %d, more than %d", len(rows), maxRows)
	}
	out := rows[:0]
	for _, r := range rows {
		for _, v := range []float64{r.Month, r.MonthBefore, r.Week, r.WeekBefore} {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > maxValue {
				return nil, fmt.Errorf("%q has a value of %v", cleanName(r.Name), v)
			}
		}
		r.Group = cleanName(r.Group)
		if r.Name = cleanName(r.Name); r.Name != "" {
			out = append(out, r)
		}
	}
	return out, nil
}
