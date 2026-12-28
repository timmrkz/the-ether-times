package stories

import (
	"strings"
	"testing"
	"time"

	"ethertimes/internal/store"
)

// isKleros is what research found that Kleros is.
var isKleros = &store.Is{Name: "Kleros", Words: "Kleros is a protocol that settles disputes by jury.", Page: "https://kleros.example", From: store.IsRead}

// One draft says what the thing of its story is, the one of how it works,
// and only where four bridges do not fill the drafts and none answers Tim's
// note, which every draft tells. The others share the bridges, so none is lost.
func TestOneDraftSaysWhatTheThingIs(t *testing.T) {
	t.Parallel()
	bridge := func(words ...string) (out []store.Bridge) {
		for _, w := range words {
			out = append(out, store.Bridge{Words: w})
		}
		return out
	}
	const says = "Its thing"
	for _, c := range []struct {
		name    string
		angles  int
		bridges []store.Bridge
		is      *store.Is
		want    []string
	}{
		{"alone", 4, nil, isKleros, []string{"", says, "", ""}},
		{"one bridge", 4, bridge("B1"), isKleros, []string{"B1", says, "B1", "B1"}},
		{"three bridges", 4, bridge("B1", "B2", "B3"), isKleros, []string{"B1", says, "B2", "B3"}},
		{"four bridges", 4, bridge("B1", "B2", "B3", "B4"), isKleros, []string{"B1", "B2", "B3", "B4"}},
		{"eight drafts", 8, bridge("B1", "B2", "B3"), isKleros, []string{"B1", says, "B2", "B3", "one of 1", "one of 3", "one of 4", "one of 1"}},
		{"answers to his note", 4, bridge("A1"), isKleros, []string{"A1", "A1", "A1", "A1"}},
		{"nothing found", 4, bridge("B1", "B2"), nil, []string{"B1", "B2", "B1", "B2"}},
	} {
		called := aBridge
		if c.name == "answers to his note" {
			called = anAnswer
		}
		var got []string
		for line := range strings.SplitSeq(strings.TrimSpace(anglesList(Angles[:c.angles], c.bridges, called, c.is)), "\n") {
			if !strings.HasPrefix(line, "   ") {
				got = append(got, "")
				continue
			}
			at := &got[len(got)-1]
			_, said, _ := strings.Cut(line, ": ")
			if strings.HasSuffix(line, isKleros.Words) {
				said = says
			}
			*at += strings.TrimPrefix(said, "the ")
		}
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: the drafts are given %q, want %q", c.name, got, c.want)
		}
	}
}

// The drafts and the fact check hold what the thing is as one of their
// sources, or the check would doubt the sentence that says it.
func TestWhatTheThingIsIsASource(t *testing.T) {
	t.Parallel()
	s := store.Story{ID: "s", Items: []string{"n"}, Headline: "Kleros turns to AI", Research: &store.Research{Is: isKleros, Facts: []store.Fact{{ID: 1, Quote: "Half the work goes into AI.", Page: "https://kleros.example/plan", Kind: "maker"}}}}
	items := map[string]store.Item{"n": {ID: "n", Kind: "feed", Title: s.Headline}}
	ask := DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 50, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), items, nil, "", nil)
	drafts := []store.Draft{{Headline: s.Headline, Blurb: "Kleros puts half its work into AI. It is a protocol that settles disputes by jury."}, {Headline: s.Headline, Blurb: "Kleros puts half its work into AI."}}
	check := BackedCheck(s, drafts, items, nil, "", nil)
	for what, user := range map[string]string{"the drafts": ask.User, "the fact check": check.sources} {
		if !strings.Contains(user, `What Kleros is, as its page says it: "`+isKleros.Words+`"`) {
			t.Errorf("%s are not told what Kleros is:\n%s", what, user)
		}
	}
	if n := explained(s, drafts); n != 1 {
		t.Errorf("%d drafts are counted to say what Kleros is, want the first alone", n)
	}
}

// After a merge or a new headline the drafts are not told what the old thing
// is, before research runs again.
func TestWhatAnotherThingIsIsNotTold(t *testing.T) {
	t.Parallel()
	items := map[string]store.Item{"n": {ID: "n", Kind: "feed", Title: "Metis stops its bridge"}}
	fact := []store.Fact{{ID: 1, Quote: "The bridge stopped.", Kind: "maker"}}
	for _, c := range []struct {
		headline string
		facts    []store.Fact
		told     bool
	}{{"Kleros turns to AI", fact, true}, {"Metis stops its bridge", fact, false}, {"Kleros turns to AI", nil, false}} {
		s := store.Story{ID: "s", Items: []string{"n"}, Headline: c.headline, Research: &store.Research{Is: isKleros, Facts: c.facts}}
		ask := DraftAsk(s, "Brief.", "Style.", "", Angles[:4], 50, time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), items, nil, "", nil)
		if got := strings.Contains(ask.User, isKleros.Words); got != c.told {
			t.Errorf("%q with %d facts: the drafts are told of Kleros %t, want %t", c.headline, len(c.facts), got, c.told)
		}
	}
}

// Praise says how good a thing is and not what it is.
func TestPraiseIsHeard(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"the first on-chain, permissionless options protocol": true,
		"a leading decentralized protocol":                    true,
		"Its V3 brings the industry's first-ever order book":  true,
		"democratizing the derivatives market":                true,
		"The #1 AMM on its chain":                             true,
		"a protocol that settles disputes by jury":            false,
		"It moves assets first to a bridge":                   false,
	} {
		if got := Praises(text); got != want {
			t.Errorf("%q praises %t, want %t", text, got, want)
		}
	}
}
