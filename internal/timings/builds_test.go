package timings

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// written is a Write, an hour apart from the next, on each build for each of
// its times.
type written struct {
	build string
	ms    []int64
}

// writes are the Writes, the last of them an hour before noon.
func writes(on ...written) *file {
	f := &file{app: "a"}
	at := noon
	for _, w := range on {
		at = at.Add(-time.Duration(len(w.ms)) * time.Hour)
	}
	for _, w := range on {
		f.build = w.build
		for _, ms := range w.ms {
			f.ran(at, step{name: "write", ms: ms})
			at = at.Add(time.Hour)
		}
	}
	return f
}

func part(t *testing.T, p Page, key string) Part {
	t.Helper()
	i := slices.IndexFunc(p.Builds.Parts, func(b Part) bool { return b.Key == key })
	if i < 0 {
		t.Fatalf("%s has no runs by the build", key)
	}
	return p.Builds.Parts[i]
}

// told is a change in the words the tests compare.
func told(c Change) string {
	how := "so far"
	if c.Moved {
		how = "moved"
	}
	return fmt.Sprintf("%s %s from %s to %s: %.0f to %.0f, %d and %d runs", c.Key, how, c.From, c.Build, c.Before, c.After, c.RunsBefore, c.RunsAfter)
}

func TestAMoveNamesTheBuildItCameWith(t *testing.T) {
	slow, quicker := []int64{20_000, 21_000, 19_500, 20_400, 19_800}, []int64{11_000, 11_400, 10_800, 11_900, 11_200}
	one := func(prefix string, ms []int64) (out []written) {
		for i, m := range ms {
			out = append(out, written{fmt.Sprint(prefix, i), []int64{m}})
		}
		return out
	}
	tests := []struct {
		name string
		on   []written
		want []string
	}{
		{"every run of a build of its own, as Collects are", append(one("old", slow), one("new", quicker)...),
			[]string{"write so far from new3 to new4: 11000 to 11200, 4 and 1 runs", "write moved from old4 to new0: 20000 to 11200, 5 and 5 runs"}},
		{"a build that stays", []written{{"old", slow}, {"new", quicker}},
			[]string{"write moved from old to new: 20000 to 11200, 5 and 5 runs"}},
		{"slower", []written{{"old", quicker}, {"new", slow}},
			[]string{"write moved from old to new: 11200 to 20000, 5 and 5 runs"}},
		{"with no other build", []written{{"old", append(slices.Clone(slow), quicker...)}},
			[]string{"write moved from old to old: 20000 to 11200, 5 and 5 runs"}},
		{"there and back", []written{{"old", slow}, {"new", quicker}, {"mended", slow}},
			[]string{"write moved from new to mended: 11200 to 20000, 5 and 5 runs", "write moved from old to new: 20000 to 11200, 5 and 5 runs"}},
		{"a run held up among them", []written{{"old", append([]int64{84_000}, slow...)}, {"new", append([]int64{36_000}, quicker...)}},
			[]string{"write moved from new to new: 20400 to 11200, 7 and 5 runs"}},
		{"too few runs after", []written{{"old", slow}, {"new", quicker[:4]}},
			[]string{"write so far from old to new: 20000 to 11000, 5 and 4 runs"}},
		{"too few runs before", []written{{"old", slow[:2]}, {"new", quicker}}, nil},
		{"by less than a tenth", []written{{"old", []int64{20_000, 20_010, 20_000, 20_020, 20_000}}, {"new", []int64{18_500, 18_510, 18_500, 18_490, 18_500}}},
			[]string{"write so far from old to new: 20000 to 18500, 5 and 5 runs"}},
		{"the build before run once more", []written{{"old", slow}, {"new", []int64{18_000}}, {"old", []int64{20_000}}, {"new", []int64{19_000}}},
			[]string{"write so far from old to new: 20000 to 18000, 5 and 2 runs"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p := page(t, "a", writes(test.on...))
			var got []string
			for _, c := range p.Builds.Changes {
				got = append(got, told(c))
			}
			if !slices.Equal(got, test.want) {
				t.Errorf("the page says\n%q\nwant\n%q", got, test.want)
			}
			if last := test.on[len(test.on)-1].build; p.Builds.Build != last {
				t.Errorf("the build looked at is %q, want %q", p.Builds.Build, last)
			}
		})
	}
}

func TestAChangeSaysHowMuchItsRunsVary(t *testing.T) {
	p := page(t, "a", writes(written{"old", []int64{20_000, 16_000, 21_000, 19_000, 60_000}}, written{"new", []int64{10_000}}))
	// They lie 0, 1, 1, 4 and 40 s from the 20 s in their middle.
	if c := p.Builds.Changes[0]; c.Spread != 5 {
		t.Errorf("the runs before vary by %v percent, want 5", c.Spread)
	}
}

func TestARunIsFarFromTheOnesOfItsLevel(t *testing.T) {
	p := part(t, page(t, "a", writes(written{"old", []int64{10_000, 10_500, 10_200, 30_000, 10_100, 10_300}}, written{"new", []int64{30_000, 31_000, 30_500, 30_200, 30_400, 90_000}})), "write")
	var far []int
	for i, x := range p.Points {
		if x.Far {
			far = append(far, i)
		}
	}
	if !slices.Equal(far, []int{3, 11}) {
		t.Errorf("runs %v are far, want the fourth alone and the last", far)
	}
	if want := []Level{{0, 10_200}, {6, 30_400}}; !slices.Equal(p.Levels, want) {
		t.Errorf("the levels are %v, want %v", p.Levels, want)
	}
}

// What moved before the days shown is no news, but the runs from then on
// still say what is usual.
func TestOlderMovesAreNotTold(t *testing.T) {
	f := &file{app: "a", build: "old"}
	ran := func(days int, ms int64) { f.ran(noon.AddDate(0, 0, -days), step{name: "write", ms: ms}) }
	for d := 20; d > 14; d-- {
		ran(d, 20_000+int64(d))
	}
	f.build = "new"
	for d := 14; d > 1; d-- {
		ran(d, 11_000+int64(d))
	}
	p := page(t, "a", f)
	if len(p.Builds.Changes) != 0 {
		t.Errorf("the page tells of %q", told(p.Builds.Changes[0]))
	}
	got := part(t, p, "write")
	if want := []Level{{0, 11_008}}; len(got.Points) != 6 || !slices.Equal(got.Levels, want) {
		t.Errorf("%d runs on the levels %v, want the 6 of the week on %v", len(got.Points), got.Levels, want)
	}
}

// Times that only vary are no news either, however often the build changed.
// The lists are the same at every run of the test. One time in ten is far
// longer, as a Collect held up by a site is.
func TestTimesThatOnlyVaryDoNotMove(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	const lists = 300
	for _, by := range []float64{0.15, 0.35} {
		for _, n := range []int{10, 20, 40, 80} {
			moved := 0
			for range lists {
				times := make([]float64, n)
				for i := range times {
					times[i] = random.NormFloat64() * by
					if random.IntN(10) == 0 {
						times[i] += math.Log(1.5 + 2.5*random.Float64())
					}
				}
				if len(moves(times)) > 0 {
					moved++
				}
			}
			if moved > lists*2/100 {
				t.Errorf("%d of %d lists of %d runs that vary by %v moved", moved, lists, n, by)
			}
		}
	}
}

func TestNoRunsAreNoBuilds(t *testing.T) {
	p := page(t, "a")
	if p.Builds.Build != "" || p.Builds.Parts == nil || p.Builds.Changes == nil || len(p.Builds.Parts)+len(p.Builds.Changes) > 0 {
		t.Errorf("a log with nothing in it gives %+v", p.Builds)
	}
}
