package memory

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/research"
	"ethertimes/internal/store"
)

// BenchmarkWhatWasChosen is what the memory costs with 20, 60 and 365 briefs
// behind it, each with as many choices as the user's of 29 December 2026 and 20
// presses among 140 acts: started, the first reading of the links after the app
// starts, research, what one story's research reads of it, and collect, what
// settling a Collect's posts does.
func BenchmarkWhatWasChosen(b *testing.B) {
	for _, days := range []int{20, 60, 365} {
		m, open, files := chosenFor(b, days)
		b.Run(fmt.Sprintf("started/%d", days), func(b *testing.B) {
			for b.Loop() {
				fresh, err := store.Open(files, "/app", func() time.Time { return noon })
				if err != nil {
					b.Fatal(err)
				}
				if _, err := (&Memory{Store: fresh}).readings(); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("research/%d", days), func(b *testing.B) {
			for b.Loop() {
				if _, err := m.readings(); err != nil {
					b.Fatal(err)
				}
				for kind := range trustSpread {
					if _, err := m.Trust(kind); err != nil {
						b.Fatal(err)
					}
				}
				over, err := m.Settled()
				if err != nil {
					b.Fatal(err)
				}
				if _, err := research.AsksFrom(over); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("collect/%d", days), func(b *testing.B) {
			for b.Loop() {
				over, err := m.Settled()
				if err != nil {
					b.Fatal(err)
				}
				if _, err := over.Choices(open); err != nil {
					b.Fatal(err)
				}
				if _, err := m.events(over); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// chosenFor is a memory with days briefs, the ID of the newest, and its files.
func chosenFor(b *testing.B, days int) (m *Memory, open string, files afero.Fs) {
	b.Helper()
	files = afero.NewMemMapFs()
	at := noon
	st, err := store.Open(files, "/app", func() time.Time { return at })
	if err != nil {
		b.Fatal(err)
	}
	var log []byte
	seq := 0
	line := func(d store.Decision) {
		seq++
		d.Seq, d.At = int64(seq), at
		body, err := json.Marshal(d)
		if err != nil {
			b.Fatal(err)
		}
		log = append(append(log, body...), '\n')
	}
	for day := range days {
		at = noon.Add(time.Duration(day) * 24 * time.Hour)
		brief, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			b.Fatal(err)
		}
		open = brief.ID
		var chosen []store.Choice
		for _, k := range []struct {
			kind         string
			n, of, hints int
		}{{store.ChoiceEvent, 159, 1, 4}, {store.ChoiceAnswers, 85, 3, 3}, {store.ChoiceAsks, 8, 3, 2}, {store.ChoiceGoesOn, 7, 4, 3}, {store.ChoiceKnown, 3, 4, 1}} {
			for i := range k.n {
				c := store.Choice{Kind: k.kind, About: fmt.Sprintf("x:%s:%04d%04d", k.kind[:4], day, i), Way: 1, Best: i % (k.of + 1), Sure: 0.6 + float64(i%4)/10, By: store.ChosenByModel, At: at}
				for o := range k.of {
					c.Of = append(c.Of, fmt.Sprintf("feed:%s:%04d%04d%d", k.kind[:4], day, i, o))
					hints := make([]float64, k.hints)
					for h := range hints {
						hints[h] = 0.7 + float64((i*7+o*3+h)%31)/100
					}
					c.Hints = append(c.Hints, hints)
				}
				chosen = append(chosen, c)
			}
		}
		if err := st.AddChoices(open, chosen); err != nil {
			b.Fatal(err)
		}
		for i := range 20 {
			c := chosen[(i*97)%len(chosen)]
			after, err := json.Marshal(store.Press{Kind: c.Kind, About: c.About, Of: c.Of[0], Grade: []int{store.GradeRight, store.GradeWrong}[i%2]})
			if err != nil {
				b.Fatal(err)
			}
			line(store.Decision{Act: store.ActGuide, After: after})
		}
		for range 120 {
			line(store.Decision{Act: store.ActTakeIn, Brief: open, Story: "s"})
		}
	}
	if err := afero.WriteFile(files, "/app/"+store.DecisionsName, log, 0o600); err != nil {
		b.Fatal(err)
	}
	return &Memory{Store: st}, open, files
}
