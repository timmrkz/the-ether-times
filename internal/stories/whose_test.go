package stories

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

// ofNumbers says a is a question about the numbers of sentences.
func ofNumbers(a Ask) bool { return a.System == whoseSystem || a.System == doubtsSystem }

// belongs is the answer to a, a question about the numbers of sentences:
// each is whose they say, but in one with the words of a key of wrong,
// where it is what the value says the lines say, or whose no line says
// when empty. The second look finds a value that ends in a question mark
// right after all.
func belongs(a Ask, wrong map[string]string) string {
	checks := []map[string]any{}
	for line := range strings.Lines(a.User) {
		var n int
		if _, err := fmt.Sscanf(line, "%d. ", &n); err != nil {
			continue
		}
		c := map[string]any{"n": n, "told_by": "none", "lines": "x", "sentence": "x", "verdict": numberSame}
		if a.System == doubtsSystem {
			c = map[string]any{"n": n, "why": "x", "wrong": noDoubt}
		}
		for words, lines := range wrong {
			switch {
			case !strings.Contains(line, words):
			case a.System == doubtsSystem:
				if !strings.HasSuffix(lines, "?") {
					c["wrong"] = "time"
				}
			case lines == "":
				c["verdict"] = numberUnsure
			default:
				c["lines"], c["verdict"] = lines, numberOther
			}
		}
		checks = append(checks, c)
	}
	answer, err := json.Marshal(map[string]any{"checks": checks})
	if err != nil {
		panic(err)
	}
	return string(answer)
}

// Who only reported a number is not whose it is: Go reads that by itself,
// since the model read over it in the sentence sent on 23 December 2026.
// The lines are of the briefs sent that month, with what drafts made of
// them.
func TestANumberIsNotWhoseWhoToldIt(t *testing.T) {
	t.Parallel()
	const securitize = `- "Securitize reports that tokenized assets added $16.6 billion in 2026, while trackers place the market between $20 billion and $41 billion."`
	for _, c := range []struct {
		line, text string
		want       bool
	}{
		{securitize, "@Securitize added $16.6 billion in tokenized assets during 2026.", true},
		{securitize, "Securitize's tokenized assets grew by $16.6 billion.", true},
		{securitize, "Securitize says tokenized assets added $16.6 billion in 2026.", false},
		{securitize, "Tokenized assets added $16.6 billion in 2026, Securitize reports.", false},
		{`- "On Monday, Chainalysis said that thieves took $2.2 billion."`, "Chainalysis lost $2.2 billion to thieves.", true},
		// Who speaks of itself is whose the number is.
		{`- "BitMine said on December 21, 2026, that it holds 4.1 million ETH."`, "BitMine holds 4.1 million ETH.", false},
		{`- "Coinbase said its payment volume reached $1.91 billion."`, "Coinbase moved $1.91 billion in payments.", false},
		{`- "Franklin says Franklin's fund holds $900 million."`, "Franklin holds $900 million in its fund.", false},
		{`- "Hylo puts $10 million into the pool."`, "Hylo puts $10 million into the pool.", false},
		{`- "The fund holds $900 million."`, "The fund holds $900 million.", false},
	} {
		if got := onlyTold(c.text, []string{c.line}); (got != "") != c.want {
			t.Errorf("%q by %s: %q, want it found: %v", c.text, c.line, got, c.want)
		}
	}
	// The model says it agrees, and it differs all the same, with the line.
	got := settled("@Securitize added $16.6 billion.", ruling{verdict: verdictAgrees}, nil, []string{securitize})
	if got.verdict != verdictDiffers || !strings.Contains(got.says, "Securitize reports that tokenized assets") {
		t.Errorf("settled as %+v", got)
	}
}

// Each sentence with a number is asked of under the lines that hold it,
// sentences of the same lines together, and one with no number, one whose
// number no line holds and one that is wrong already are not.
func TestNumbersAreAskedOfUnderTheirLines(t *testing.T) {
	t.Parallel()
	const sources = "- \"The platform manages more than $4 billion across its products.\"\n- \"The market is worth $20 billion.\"\n- \"It rose.\""
	all := []sentence{{text: "BUIDL manages $4 billion."}, {text: "The market is worth $20 billion."}, {text: "It rose."},
		{text: "It lost $77 billion."}, {text: "The platform holds over $4 billion."}, {text: "The market fell to $20 billion."}}
	held := make([][]string, len(all))
	for i, s := range all {
		held[i] = numberLines(sources, s.text)
	}
	ask, asked := numbersCheck{all, held}.numbersAsk(func(i int) bool { return i != 5 })
	if want := []numberAsked{{0, all[0].text}, {4, all[4].text}, {1, all[1].text}}; !slices.Equal(asked, want) {
		t.Fatalf("asked of %v, want %v", asked, want)
	}
	want := "The lines:\n- \"The platform manages more than $4 billion across its products.\"\nThe sentences:\n1. BUIDL manages $4 billion.\n2. The platform holds over $4 billion.\n\n" +
		"The lines:\n- \"The market is worth $20 billion.\"\nThe sentences:\n3. The market is worth $20 billion.\n\n"
	if ask.User != want {
		t.Errorf("asked\n%s\nwant\n%s", ask.User, want)
	}
	doubts, _ := numbersCheck{all, held}.doubtsAsk(func(i int) bool { return i == 1 })
	for _, schema := range []string{ask.Schema, doubts.Schema} {
		if !json.Valid([]byte(schema)) {
			t.Errorf("the schema does not read: %s", schema)
		}
	}
}

// What the model says of a sentence has to be about it. Once it answered
// each sentence of a story for the one before it, so an answer that
// speaks of none of a sentence's numbers counts for nothing.
func TestAnAnswerAboutAnotherSentenceCountsForNothing(t *testing.T) {
	t.Parallel()
	answer := func(reads string) string {
		return fmt.Sprintf(`{"checks":[{"n":1,"told_by":"none","lines":"protocols lost $7.88 million","sentence":%q,"verdict":"other"}]}`, reads)
	}
	for _, c := range []struct{ text, reads, want string }{
		{"SEAL lost $7.88 million.", "SEAL lost $7.9M", verdictDiffers},
		{"SEAL lost $7.88 million.", "SEAL lost it", verdictDiffers},
		{"SEAL lost $7.88 million.", "exploits cost $5.82 million", ""},
	} {
		got, err := ParseNumbers(answer(c.reads), []numberAsked{{0, c.text}})
		if (err != nil) != (c.want == "") || err == nil && got[0].verdict != c.want {
			t.Errorf("%q read as %q: %+v, err %v, want %q", c.text, c.reads, got, err, c.want)
		}
	}
	// One it is unsure of is not doubted.
	unsure := strings.Replace(answer("SEAL lost $7.88 million"), numberOther, numberUnsure, 1)
	if got, err := ParseNumbers(unsure, []numberAsked{{0, "SEAL lost $7.88 million."}}); err != nil || got[0].verdict != verdictAgrees {
		t.Errorf("one it is unsure of: %+v, err %v", got, err)
	}
}

// A draft that gives a right number to the wrong thing is written again,
// told what the sources say, though the fact check found it to agree, as
// Tim asked on 24 December 2026. One that still does is kept with the
// sentence marked. An answer about the numbers that does not read leaves
// what the check before it found.
func TestADraftWithANumberOfAnotherThingIsWrittenAgain(t *testing.T) {
	t.Parallel()
	const line = "Unichain took $395,000 in the newest week and $340,000 in the week before."
	items := map[string]store.Item{"f1": {ID: "f1", Title: "Unichain fees", Text: line}}
	s := store.Story{ID: "s", Items: []string{"f1"}}
	for name, c := range map[string]struct {
		wrong  []map[string]string
		broken string
		again  bool
		marked int
	}{
		"right":                  {wrong: []map[string]string{nil}},
		"wrong once":             {wrong: []map[string]string{{"$340": "$340,000 is of the week before"}, nil}, again: true},
		"wrong twice":            {wrong: []map[string]string{{"$340": "$340,000 is of the week before"}}, again: true, marked: 1},
		"right at a second look": {wrong: []map[string]string{{"$340": "$340,000 is of the week before?"}}},
		"an answer not to read":  {wrong: []map[string]string{{"$340": "x"}}, broken: whoseSystem},
		"no second look to read": {wrong: []map[string]string{{"$340": "x"}}, broken: doubtsSystem},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var drafted []Ask
			round := 0
			e := backing(t, func(_ context.Context, a Ask) (string, error) {
				switch a.System {
				case whoseSystem, doubtsSystem:
					if c.broken == a.System {
						return `{"checks":[]}`, nil
					}
					if a.System == whoseSystem {
						round++
					}
					return belongs(a, c.wrong[min(round, len(c.wrong))-1]), nil
				case backedSystem:
					return ruled(a, nil), nil
				}
				drafted = append(drafted, a)
				return `{"drafts":[{"angle":"change","headline":"Unichain fees","blurb":"Unichain took $340,000 in the newest week. ` + told(aBlurb, "fees") + `"}]}`, nil
			})
			r := &Result{}
			drafts, err := e.checked(context.Background(), settings{words: 40}, 1, r, nil, func([]Angle) Ask { return Ask{} }, func(drafts []store.Draft) Ask {
				return BackedAsk(s, drafts, items, nil, "", nil)
			})
			if err != nil || len(drafts) != 1 {
				t.Fatalf("%d drafts, err %v, want one", len(drafts), err)
			}
			if (len(drafted) == 2) != c.again || len(drafted) > 2 {
				t.Errorf("drafted %d times, want it written again: %v", len(drafted), c.again)
			}
			if c.again && len(drafted) == 2 && !strings.Contains(drafted[1].User, "$340,000 is of the week before") {
				t.Errorf("the draft written again is not told whose the number is:\n%s", drafted[1].User)
			}
			if r.Differs != c.marked || strings.Contains(drafts[0].Unstated, "in the newest week") != (c.marked > 0) || (r.FactCheckFails == 1) != (c.broken != "") {
				t.Errorf("%+v, marked %v, want %d marked", r, drafts[0].Unstated, c.marked)
			}
			if r.Numbers == 0 || (r.Misgiven > 0) != c.again {
				t.Errorf("counted %d numbers asked of and %d of another thing", r.Numbers, r.Misgiven)
			}
		})
	}
}

// The user's own words are held to the same: a number they give to the
// wrong thing is found, and one that no line gives to anything is not.
// Nor is a sentence that points back at another, which does not say
// itself whose its number is.
func TestYourOwnNumbersAreCheckedForWhoseTheyAre(t *testing.T) {
	t.Parallel()
	e, st, id, story := polishing(t)
	mine := store.Draft{Headline: "Rattle checks 570k signatures", Blurb: "The makers lost 37,045 blocks. I would bet 570k on it. This cost it 37,045 blocks."}
	if err := st.UpdateBrief(id, func(b *store.Brief) error {
		b.Stories[0].HandEdit, b.Stories[0].Note = &mine, "The Rattle tool synced a devnet of 37,045 blocks and checked 570k signatures."
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.Model = func(_ context.Context, a Ask) (string, error) {
		if ofNumbers(a) {
			return belongs(a, map[string]string{"The makers lost": "37,045 blocks the devnet synced", "I would bet": "", "This cost": "37,045 blocks the devnet synced"}), nil
		}
		return ruled(a, map[string]ruling{"I would bet": {verdict: verdictVoice}}), nil
	}
	w, ok, err := e.Words(id, story)
	if err != nil || !ok {
		t.Fatalf("no check to make, err %v", err)
	}
	found, _, err := e.CheckWords(context.Background(), w)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Checked{{"The makers lost 37,045 blocks.", true}, {"I would bet 570k on it.", false}, {"This cost it 37,045 blocks.", false}}; !slices.Equal(found, want) {
		t.Errorf("found %+v, want %+v", found, want)
	}
}

// FuzzParseNumbers reads what the model answers, which is untrusted: it
// never panics, and what it reads has a verdict for each sentence, with
// what the lines say on one line.
func FuzzParseNumbers(f *testing.F) {
	f.Add(`{"checks":[{"n":1,"told_by":"none","lines":"a","sentence":"b","verdict":"other"}]}`, 1)
	f.Add(`{"checks":[]}`, 0)
	f.Add(`{"checks":[{"n":2,"told_by":"","lines":"","sentence":"","verdict":"same"}]}`, 1)
	f.Add(`{"checks":[{"n":1,"told_by":"none","lines":"a","sentence":"$5 million","verdict":"other"}]}`, 1)
	f.Fuzz(func(t *testing.T, answer string, n int) {
		if n < 0 || n > 100 {
			return
		}
		got, err := ParseNumbers(answer, slices.Repeat([]numberAsked{{0, "It took $4 million."}}, n))
		if err != nil {
			return
		}
		if len(got) != n {
			t.Errorf("%d rulings of %d sentences", len(got), n)
		}
		for _, c := range got {
			if c.says != oneLine(c.says) || !slices.Contains([]string{verdictAgrees, verdictDiffers, verdictMissing}, c.verdict) {
				t.Errorf("read %+v", c)
			}
		}
	})
}

// FuzzParseDoubts reads what the model answers, which is untrusted: it
// never panics, and what it reads is of every sentence.
func FuzzParseDoubts(f *testing.F) {
	f.Add(`{"checks":[{"n":1,"why":"a","wrong":"whose"}]}`, 1)
	f.Add(`{"checks":[]}`, 0)
	f.Add(`{"checks":[{"n":2,"why":"","wrong":"none"}]}`, 1)
	f.Fuzz(func(t *testing.T, answer string, n int) {
		if n < 0 || n > 100 {
			return
		}
		if got, err := ParseDoubts(answer, n); err == nil && len(got) != n {
			t.Errorf("%d of %d sentences", len(got), n)
		}
	})
}
