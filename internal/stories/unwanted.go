package stories

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ethertimes/internal/store"
)

const unwantedSystem = "You read an editor's note on a news story and say what it wants left out."

// refusing is a word a note says no with, in the two languages the user
// writes. A note without one wants no bridge gone, so nothing is asked of it.
var refusing = regexp.MustCompile(`(?i)\b(?:wrong|false|incorrect|untrue|nonsense|leave|skip|drop|remove|omit|cut|without|only|just|not|no|never|nothing|\w+n['’]t|instead|falsch|nicht|nichts|kein|keine|ohne|nur|weg|lass|raus|streich|streiche|stimmt)\b`)

// unwantedAsk asks which of bridges note calls wrong or wants left out. The
// model first copies the words that say so. Asked for a word a bridge alone,
// it had every note against them, also the one that asked how the customers
// of Eigen Labs belong to its turn to AI. Told of it in the drafting instead,
// four drafts of four told the bridge the note called wrong.
func unwantedAsk(note string, bridges []store.Bridge) Ask {
	var b strings.Builder
	fmt.Fprintf(&b, "The editor's note: %s\n\nSentences:\n", note)
	for i, br := range bridges {
		fmt.Fprintf(&b, "%d. %s\n", i+1, br.Words)
	}
	b.WriteString("\nDoes the note give an order to leave something out, or say that something is wrong? " +
		"order: the words of the note that say so, copied, or empty when no words do. A note that asks for more, or for how things belong together, gives no such order. " +
		"out: the numbers of the sentences that tell just that, none when order is empty.")
	n := len(bridges)
	return Ask{Name: "what the note leaves out", System: unwantedSystem, User: b.String(), MaxTokens: 120, Schema: fmt.Sprintf(
		`{"type":"object","additionalProperties":false,"required":["order","out"],"properties":{"order":{"type":"string","maxLength":200},"out":{"type":"array","maxItems":%d,"items":{"type":"integer","minimum":1,"maximum":%d}}}}`, n, n)}
}

// parseUnwanted reads the answer to unwantedAsk: the places of the bridges
// that go, from 0. None goes where order is no words of the note, or words
// that refuse nothing: the model gave "Shorter please" for one.
func parseUnwanted(answer, note string) ([]int, error) {
	var raw struct {
		Order string `json:"order"`
		Out   []int  `json:"out"`
	}
	if err := decode(answer, &raw); err != nil {
		return nil, err
	}
	order := strings.Join(Words(raw.Order), " ")
	if order == "" || !refusing.MatchString(raw.Order) || !strings.Contains(strings.Join(Words(note), " "), order) {
		return nil, nil
	}
	out := make([]int, len(raw.Out))
	for i, n := range raw.Out {
		out[i] = n - 1
	}
	return out, nil
}

// wanted is s as its drafts are told it: without the bridges note calls
// wrong or does not want, since the note comes before what research found.
// The story keeps them. One read from whole pages, see whole, is told none, so
// paged asks nothing. A model whose answer does not fit takes none away.
func (e *Editor) wanted(ctx context.Context, s store.Story, note string, paged bool, r *Result) (store.Story, error) {
	f := s.Found()
	note = cut(oneLine(note), noteMost)
	if paged || f == nil || len(f.Bridges) == 0 || !refusing.MatchString(note) {
		return s, nil
	}
	out, err := askFor(ctx, e.Model, unwantedAsk(note, f.Bridges), func(answer string) ([]int, error) { return parseUnwanted(answer, note) }, tries)
	if errors.Is(err, ErrNoFit) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	told := *f
	told.Bridges = nil
	for i, b := range f.Bridges {
		if !slices.Contains(out, i) {
			told.Bridges = append(told.Bridges, b)
		}
	}
	r.Unwanted += len(f.Bridges) - len(told.Bridges)
	s.Research = &told
	return s, nil
}
