package grammar

import (
	_ "embed"
	"strings"
	"testing"
)

// treebank is the test part of Universal Dependencies English EWT, CC BY-SA 4.0, with
// only the words, their kinds and what they hang on. The page of licences names it.
//
//go:embed testdata/ewt-test.conllu
var treebank string

// English no lesson had: 2,077 sentences of web logs, reviews, newsgroups, email and
// answers, each taken apart by people, the test part of a public treebank. The other
// tests hold the shapes the app needs one by one, this one holds how much of the
// language is read right, so weights taught again for one shape can't lose the rest
// unseen. The floors stand a little under what the weights reached. They are raised
// when better weights come, and never lowered to let a change in.
func TestTheEnglishOfATreebankIsReadAsPeopleReadIt(t *testing.T) {
	t.Parallel()
	trees, err := ReadTrees(strings.NewReader(treebank))
	if err != nil || len(trees) != 2077 {
		t.Fatalf("%d sentences, want 2077, %v", len(trees), err)
	}

	m := weights()
	var words, whole share
	kind, hangs := share{}, share{}
	parts := map[string]*share{}
	for _, l := range []string{"root", "nsubj", "nsubj:pass", "obj", "obl", "obl:agent", "nmod", "neg"} {
		parts[l] = &share{}
	}
	for _, x := range trees {
		got, all := m.parse(x.Words, &taker{}), true
		for i := range x.Words {
			right := got.heads[i] == x.Heads[i] && got.labels[i] == x.Labels[i]
			all = all && (right || x.Tags[i] == "PUNCT")
			kind.count(got.tags[i] == x.Tags[i])
			hangs.count(got.heads[i] == x.Heads[i])
			words.count(right)
			if p := parts[x.Labels[i]]; p != nil {
				p.count(right)
			}
			if l := same(x.Words[i]); l == "not" || l == "n't" || l == "never" {
				parts["neg"].count(right)
			}
		}
		whole.count(all)
	}

	for _, c := range []struct {
		name  string
		got   share
		floor float64
	}{
		{"words of the right kind", kind, 95},
		{"words on the right word", hangs, 83.8},
		{"words on the right word and in the right role", words, 80},
		{"sentences right in every word", whole, 43.4},
		{"main words", *parts["root"], 85},
		{"who or what does it", *parts["nsubj"], 87},
		{"what it is done to, in the passive", *parts["nsubj:pass"], 70},
		{"what it is done to", *parts["obj"], 87},
		{"who it is done by", *parts["obl:agent"], 66},
		{"when, where and with what", *parts["obl"], 68},
		{"of what", *parts["nmod"], 69},
		{"not and never", *parts["neg"], 89},
	} {
		t.Logf("%5.1f of 100 %s, %d counted", c.got.of100(), c.name, c.got.all)
		if c.got.of100() < c.floor {
			t.Errorf("%.1f of 100 %s, want %.1f at least", c.got.of100(), c.name, c.floor)
		}
	}
}

// share is how many of those counted were right.
type share struct{ right, all int }

func (s *share) count(right bool) {
	s.all++
	if right {
		s.right++
	}
}

func (s share) of100() float64 { return 100 * float64(s.right) / float64(s.all) }
