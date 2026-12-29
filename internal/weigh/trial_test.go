package weigh

import "testing"

// What was learned is used only once it leads by more than chance gives: as many
// cases as the two came out otherwise on might have gone either way.
func TestATrialIsWonByMoreThanChance(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                 string
		both, better, worse  int
		counts               float64
		won                  bool
		tried, right, starts float64
	}{
		{"nothing tried", 0, 0, 0, 1, false, 0, 0, 0},
		{"one more of many", 90, 6, 5, 1, false, 101, 96, 95},
		{"three more, none lost", 90, 3, 0, 1, false, 93, 93, 90},
		{"four more, none lost", 90, 4, 0, 1, true, 94, 94, 90},
		{"four more, five each way beside", 90, 9, 5, 1, false, 104, 99, 95},
		{"worse", 90, 0, 9, 1, false, 99, 90, 99},
		{"one that counts for five is one case", 0, 1, 0, 5, false, 5, 5, 0},
	} {
		var tr Trial
		for n, k := range map[[2]bool]int{{true, true}: c.both, {true, false}: c.better, {false, true}: c.worse} {
			for range k {
				tr.Add(n[0], n[1], c.counts)
			}
		}
		if tr.Won() != c.won || tr.Tried != c.tried || tr.Right != c.right || tr.Start != c.starts {
			t.Errorf("%s: won %v with %v right and %v before of %v, want %v with %v and %v of %v", c.name, tr.Won(), tr.Right, tr.Start, tr.Tried, c.won, c.right, c.starts, c.tried)
		}
	}
}
