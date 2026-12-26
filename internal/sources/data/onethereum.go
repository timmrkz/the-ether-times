package data

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// A protocol's chart counts every chain it runs on, and every protocol with
// one trade on Ethereum is on DefiLlama's list of Ethereum. So "Weekly volume
// on Ave.ai up 135 % in a week" stood in Queued with 2 % of it on Ethereum
// and 91 % on BSC, and "Weekly fees paid to Aave V3 down" said nothing of
// Aave V4, which they had gone to. The answer to both is one call more for a
// finding about to be told: where the number came from, chain by chain, and
// what the whole project did, whose part the protocol is. See the decision
// record 2026-12-16-numbers-scored-by-their-history.md, Later: a number told
// whole.

const (
	// mostlyLeast is the least share of a protocol's number that must come
	// from Ethereum and the chains on it for a finding to be about them.
	mostlyLeast = 0.5
	// allLeast is the share from which it is all of it, and nothing is said.
	allLeast = 0.995
	// splitDays is the days the share is counted over, so one trade on
	// another chain does not decide it.
	splitDays = 30
	// wholeFell is the least part of a protocol's fall its whole project
	// must have fallen by. Under it, the money went to another part.
	wholeFell = 0.5
)

// splitAddress is the address of a protocol's number of every day by chain.
func splitAddress(kind, subject string) string {
	return strings.TrimSuffix(protocolAddress(kind, subject), "?excludeTotalDataChartBreakdown=true")
}

// split is what DefiLlama says of where a protocol's number comes from: how
// much of it came from Ethereum and the chains on it in the last splitDays
// days, a share, and the slug of the project it is a part of, "" for none.
type split struct {
	share  float64
	parent string
}

// parseSplit reads a split from DefiLlama's summary of a protocol, on being
// Ethereum and the chains on it.
func parseSplit(doc []byte, on []string) (split, error) {
	var v struct {
		Parent string            `json:"parentProtocol"`
		Days   []json.RawMessage `json:"totalDataChartBreakdown"`
	}
	if err := decode(doc, &v); err != nil {
		return split{}, err
	}
	var all, ours float64
	for _, raw := range v.Days[max(len(v.Days)-splitDays, 0):] {
		var row []json.RawMessage
		if err := json.Unmarshal(raw, &row); err != nil {
			return split{}, err
		}
		if len(row) != 2 {
			return split{}, fmt.Errorf("a day has %d parts and not 2", len(row))
		}
		var chains map[string]map[string]float64
		if err := json.Unmarshal(row[1], &chains); err != nil {
			return split{}, err
		}
		for name, parts := range chains {
			for _, x := range parts {
				// A refund counts as none, as in parseLlamaOverview.
				x = min(max(x, 0), maxValue)
				all += x
				if slices.Contains(on, name) {
					ours += x
				}
			}
		}
	}
	if all <= 0 {
		return split{}, errNoSeries
	}
	out := split{share: ours / all}
	if p, ok := strings.CutPrefix(v.Parent, "parent#"); ok && slug.MatchString(p) {
		out.parent = p
	}
	return out, nil
}

// tellWhole says in the text of the finding f, about the protocol p, how
// much of its number is Ethereum's and what the project it is a part of did,
// and gives why f is not to be told when it is not Ethereum's, or a fall that
// is none of the project. A place of a kind with no split is told as it is,
// and one whose split cannot be read is not told, as prove tells no price.
func (st site) tellWhole(fetch func(address string) ([]byte, error), p store.Place, f *found) (untold string) {
	k := st.kinds[p.Kind]
	if k.split == nil || f.of == nil {
		return ""
	}
	index, err := fetch(llamaChains)
	if err != nil {
		return short("the chains on Ethereum could not be read: " + err.Error())
	}
	on, err := sources.ParseChains(index)
	if err != nil {
		return short("the chains on Ethereum could not be read: " + err.Error())
	}
	doc, err := fetch(k.split(p.Subject))
	if err != nil {
		return short("where it comes from could not be read: " + err.Error())
	}
	s, err := parseSplit(doc, on)
	if err != nil {
		return short("where it comes from could not be read: " + err.Error())
	}
	if s.share < mostlyLeast {
		return percent(s.share) + " of it is on Ethereum and the layer 2s on it"
	}
	if s.share < allLeast {
		f.item.Text += fmt.Sprintf(" In the last %d days %s of it was on Ethereum and the layer 2s on it.", splitDays, percent(s.share))
	}
	if s.parent == "" || s.parent == p.Subject {
		return ""
	}
	// The project says more, and a protocol is told without it when it
	// cannot be read: not every project has a chart of its own.
	doc, err = fetch(k.address(s.parent))
	if err != nil {
		return ""
	}
	points, err := k.parse(doc)
	if err != nil {
		return ""
	}
	whole, untold := f.of.whole(st.series(p).series(points), keyName(s.parent, "-"))
	f.item.Text += whole
	return untold
}

// whole is the sentence that says what the series all, of the project name,
// did over the span of f, one of its parts, and why f is not to be told when
// it is a fall the project did not have.
func (f Finding) whole(all store.Series, name string) (says, untold string) {
	i := int(f.Day.Sub(all.First) / (24 * time.Hour))
	if i < 0 || i >= len(all.Values) || all.Values[i] <= f.Series.Values[f.At]/allLeast {
		return "", ""
	}
	now := amount(all.Values[i], all.Unit)
	c, ok := change(all.Values, i, f.Days)
	if f.Days == 0 || !ok {
		return fmt.Sprintf(" %s as a whole, of which it is a part, had %s.", name, now), ""
	}
	if !f.Up && c > wholeFell*f.Change {
		return "", fmt.Sprintf("%s as a whole, of which it is a part, went %s, and not %s", name, signed(c), signed(f.Change))
	}
	return fmt.Sprintf(" %s as a whole, of which it is a part, had %s, %s.", name, now, signed(c)), ""
}
