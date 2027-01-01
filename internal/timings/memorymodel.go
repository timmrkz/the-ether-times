package timings

import (
	"slices"

	"ethertimes/engine/trace"
)

// The steps of the memory of words, see internal/memory. The Laboratory has them too, where stories are told
// from the memory as it stood on an evening, made for it anew.
const (
	pouring    = "pour the news into memory"
	weighing   = "weigh the memory"
	gathering  = "gather the words into bubbles"
	learning   = "learn how stories are told"
	shining    = "shine a light"
	trying     = "laboratory"
	drafting   = "write the drafts"
	wordingLit = "the paragraph of a first blurb"
	// asKept is the memory as it is kept, and not as a story is told from it.
	asKept = "kept"
)

// MemoryModel is what the memory of words took over the days the page looks at, and what the language
// model took for the same kind of work, so the two stand beside each other. What was not timed is 0.
// Times are in ms.
type MemoryModel struct {
	// Texts and Words are the posts and pages it held after the last time news was poured in, and the
	// words it knew. Bytes is what it took of the Mac's memory then, and Telling what it took the last time
	// a story was told from it, with all that is made for that.
	Texts   int   `json:"texts"`
	Words   int   `json:"words"`
	Bytes   int64 `json:"bytes"`
	Telling int64 `json:"telling"`
	// Changed is how often news changed it as the app worked, outside of the Laboratory.
	Changed int `json:"changed"`
	// Poured is every word poured in, in Pouring ms.
	Poured  int64 `json:"poured"`
	Pouring int64 `json:"pouring"`
	// Bubbles is how many it has, of every size, and Gathering how long they took the last time.
	Bubbles   int   `json:"bubbles"`
	Gathering int64 `json:"gathering"`
	// Learned is how many sent stories the light learned from the last time.
	Learned int `json:"learned"`
	// Told is how long one story took by its light, the one in the middle, and Wording how long the
	// language model then took to word it.
	Told    int64 `json:"told"`
	Wording int64 `json:"wording"`

	// Read is every token the language model read in Reading ms, and Draft how long one draft took it, the
	// one in the middle.
	Read    int64 `json:"read"`
	Reading int64 `json:"reading"`
	Draft   int64 `json:"draft"`
}

// remembered is what MemoryModel is worked out from.
type remembered struct {
	MemoryModel
	told, wording, drafts []int64
}

// remembers takes in a run of the days looked at.
func (r *Reading) remembers(run Run, steps []line) {
	m := &r.memory
	words := map[string]bool{}
	for _, s := range steps {
		if s.Name == asking && s.Ask == wordingLit {
			words[s.Span] = true
		}
	}
	wording := map[string]int64{}
	for _, s := range steps {
		if s.End != trace.Done {
			continue
		}
		switch s.Name {
		case pouring:
			if run.Name != trying && s.Texts+s.TextsOut > 0 {
				m.Changed++
			}
			// Until 1 January 2027 a line said how many texts went in alone.
			if s.Knows > 0 && s.Words > 0 {
				m.Texts, m.Words = s.OfTexts, s.Knows
				m.Poured, m.Pouring = m.Poured+s.Words, m.Pouring+s.MS
			}
		case weighing:
			if s.As == asKept {
				m.Bytes = s.Bytes
			} else {
				m.Telling = s.Bytes
			}
		case gathering:
			m.Bubbles, m.Gathering = s.Bubbles, s.MS
		case learning:
			if s.Pages > 0 {
				m.Learned = s.Stories
			}
		case shining:
			m.told = append(m.told, s.MS)
		case drafting:
			if s.Wanted > 0 {
				m.drafts = append(m.drafts, s.MS/int64(s.Wanted))
			}
		case readPrompt, writeAnswer:
			if s.Name == readPrompt && s.Tokens > 0 {
				m.Read, m.Reading = m.Read+s.Tokens, m.Reading+s.MS
			}
			if words[s.In] {
				wording[s.In] += s.MS
			}
		}
	}
	for _, ms := range wording {
		m.wording = append(m.wording, ms)
	}
}

// model is what was read of the memory, worked out.
func (m remembered) model() MemoryModel {
	m.Told, m.Wording, m.Draft = median(m.told), median(m.wording), median(m.drafts)
	return m.MemoryModel
}

// median is the one in the middle, 0 of none.
func median(ms []int64) int64 {
	if len(ms) == 0 {
		return 0
	}
	return middle(slices.Sorted(slices.Values(ms)))
}
