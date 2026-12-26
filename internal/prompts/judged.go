package prompts

import (
	"fmt"
	"slices"
	"strconv"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// judgedDays is how many of the newest briefs Judged counts, about a week.
const judgedDays = 7

// Judged is how well the judge did on the days themselves, counted from the
// scores in the briefs with no question to the language model: how many
// stories it called good, how many of those the user picked it did, and how
// many of those the app took in for its score went out. It is where a change
// to the judge starts from, and is the same whatever the change. It has no
// word of a story in it, and is "" without a decision log, which alone says
// who took a story in.
func (f *Folder) Judged() string {
	if f.log == nil {
		return ""
	}
	took := map[[2]string]bool{}
	for _, d := range f.log {
		if d.Act == store.ActAutoTakeIn && f.app[d.Story] {
			took[[2]string{d.Brief, d.Story}] = true
		}
	}
	lines := [][]string{{"Brief", "News judged", "Called good", "Picked by the user", "Of those good", "Taken in by the app", "Of those sent"}}
	total := make([]int, len(lines[0])-1)
	line := func(name string, counts []int) {
		cells := []string{name}
		for _, n := range counts {
			cells = append(cells, strconv.Itoa(n))
		}
		lines = append(lines, cells)
	}
	sent := f.sent()
	for _, b := range slices.Backward(sent[:min(len(sent), judgedDays)]) {
		counts := make([]int, len(total))
		items := stories.Items(&b)
		went := map[string]bool{}
		for _, s := range b.Ran() {
			went[s.ID] = true
		}
		for _, s := range b.Stories {
			if took[[2]string{b.ID, s.ID}] {
				counts[4]++
				counts[5] += count(went[s.ID])
			}
			// What the judge is never asked about says nothing of it.
			if s.Judged == "" || s.Own() || s.Aside || stories.DataStory(s, items) || stories.Code(s, items) {
				continue
			}
			good, picked := stories.Proposed(s), went[s.ID] && !f.app[s.ID]
			counts[0]++
			counts[1] += count(good)
			counts[2] += count(picked)
			counts[3] += count(picked && good)
		}
		for i, n := range counts {
			total[i] += n
		}
		line(b.ID, counts)
	}
	if len(lines) == 1 {
		return ""
	}
	line("Together", total)
	return fmt.Sprintf("\nAs the app judged them on the day, whatever this checkout changes\n\n%s", inColumns(lines))
}

// count is 1 for true.
func count(is bool) int {
	if is {
		return 1
	}
	return 0
}
