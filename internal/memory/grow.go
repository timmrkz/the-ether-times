package memory

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// Reading is what the language model made of a story: of the earlier ones it
// was shown, Of, the one the story goes on from, On, "" for none. It is a link
// as good as one of a page, and none of them is a no to each, which the app
// goes by where Today's rule would join them.
type Reading struct {
	Story string   `json:"story"`
	Of    []string `json:"of"`
	On    string   `json:"on,omitempty"`
}

// take has the space go by what the model read.
func (s *space) take(read []Reading) {
	s.took, s.apart = nil, map[[2]int]bool{}
	for _, r := range read {
		later, ok := s.at[r.Story]
		if !ok {
			continue
		}
		for _, id := range r.Of {
			earlier, ok := s.at[id]
			switch {
			case !ok || s.told[earlier].Brief >= s.told[later].Brief:
			case id == r.On:
				s.took = append(s.took, [2]int{later, earlier})
			case r.On == "":
				s.apart[[2]int{later, earlier}] = true
			}
		}
	}
}

// beside is the earlier stories the model picks from for the story i: the
// closest of the briefs before its own.
func (s *space) beside(i int) []int {
	if s.close == nil {
		return nil
	}
	var out []int
	for j := i + 1; j < len(s.told); j++ {
		if s.told[j].Brief < s.told[i].Brief && s.close[i][j] >= farthest {
			out = append(out, j)
		}
	}
	slices.SortStableFunc(out, func(a, b int) int { return cmp.Compare(s.close[i][b], s.close[i][a]) })
	return out[:min(stories.ChaptersMost, len(out))]
}

// left is the stories the model has not read yet, the newest first, and all is
// how many there are to read.
func (s *space) left(read []Reading) (left []int, all int) {
	done := map[string]bool{}
	for _, r := range read {
		done[r.Story] = true
	}
	for i, t := range s.told {
		if len(s.beside(i)) == 0 {
			continue
		}
		all++
		if !done[t.Story] {
			left = append(left, i)
		}
	}
	return left, all
}

// Grow has the language model read every story it has not read yet beside the
// earlier ones closest to it, the newest first, and links it to the one it goes
// on from. turn waits for the turn of one story and gives it back, and grown
// says one more is kept, so what is read stays when it is stopped. A story is
// read once. One whose answer does not fit is passed over and left for the next
// time, so it stops none of the others.
func (m *Memory) Grow(ctx context.Context, model stories.Model, turn func(context.Context) (func(), error), grown func()) error {
	passed := map[string]bool{}
	for {
		id, of, later, earlier, err := m.unread(passed)
		if err != nil || id == "" {
			return err
		}
		at, err := inTurn(ctx, turn, func() (int, error) {
			at, _, err := stories.GoesOnFrom(ctx, model, later, earlier)
			return at, err
		})
		if errors.Is(err, stories.ErrNoFit) {
			passed[id] = true
			continue
		}
		if err != nil {
			return err
		}
		r := Reading{Story: id, Of: of}
		if at >= 0 {
			r.On = of[at]
		}
		if err := m.keepReading(r); err != nil {
			return err
		}
		grown()
	}
}

func inTurn(ctx context.Context, turn func(context.Context) (func(), error), ask func() (int, error)) (int, error) {
	done, err := turn(ctx)
	if err != nil {
		return -1, err
	}
	defer done()
	return ask()
}

// unread is the next story to read but those passed over, "" for none, and those
// it is shown beside.
func (m *Memory) unread(passed map[string]bool) (id string, of []string, later stories.Chapter, earlier []stories.Chapter, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, err := m.read()
	if err != nil || m.space == nil {
		return "", nil, later, nil, err
	}
	left, _ := m.space.left(h.Read)
	at := slices.IndexFunc(left, func(i int) bool { return !passed[m.space.told[i].Story] })
	if at < 0 {
		return "", nil, later, nil, nil
	}
	for _, j := range m.space.beside(left[at]) {
		of, earlier = append(of, m.space.told[j].Story), append(earlier, chapterOf(m.space.told[j]))
	}
	t := m.space.told[left[at]]
	return t.Story, of, chapterOf(t), earlier, nil
}

func chapterOf(t store.Told) stories.Chapter {
	// A brief is named by its day, and the second of a day by that and a number.
	day, _ := time.Parse(time.DateOnly, t.Brief[:min(len(time.DateOnly), len(t.Brief))]) //nolint:errcheck // one with no day says 1 January.
	return stories.Chapter{Day: day, Headline: t.Headline, Blurb: t.Blurb}
}

func (m *Memory) keepReading(r Reading) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	h, err := m.read()
	if err != nil {
		return err
	}
	h.Read = append(h.Read, r)
	if err := m.keep(h); err != nil {
		return err
	}
	m.space.take(h.Read)
	return nil
}

// keep writes the memory. Under mu.
func (m *Memory) keep(h held) error {
	body, err := json.MarshalIndent(h, "", " ")
	if err != nil {
		return err
	}
	if err := m.Store.KeepMemory(body); err != nil {
		return fmt.Errorf("what the app learned could not be kept: %w", err)
	}
	return nil
}
