package store

import (
	"crypto/sha256"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/spf13/afero"
)

func pointsOf(texts ...string) Points {
	p := Points{Model: "qwen3", Of: map[[32]byte][]float32{}}
	for i, t := range texts {
		p.Of[sha256.Sum256([]byte(t))] = []float32{float32(i), 0.5, -1}
	}
	return p
}

// The points written for the open brief are read back as they were,
// after the app opens again, and the next brief takes them over as it
// starts, since the brief that went out is never grouped again and the
// next is held against its news.
func TestPointsStayWithTheOpenBriefUntilItGoesOut(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	want := pointsOf("a", "b")
	if err := s.WritePoints(b.ID, want); err != nil {
		t.Fatal(err)
	}
	again, err := Open(files, "/app", c.now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := again.Points(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Model != want.Model || len(got.Of) != len(want.Of) {
		t.Fatalf("read %+v, want %+v", got, want)
	}
	for k, v := range want.Of {
		if !slices.Equal(got.Of[k], v) {
			t.Errorf("point %x is %v, want %v", k[:4], got.Of[k], v)
		}
	}
	if err := again.UpdateBrief(b.ID, func(b *Brief) error { b.Step = StepSent; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := again.WritePoints(b.ID, want); !errors.Is(err, ErrOut) {
		t.Errorf("points written for a brief that went out: %v, want ErrOut", err)
	}
	next, err := again.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := afero.Exists(files, "/app/briefs/"+b.ID+"/"+PointsFile); ok {
		t.Errorf("the points of %s are still there once %s started", b.ID, next.ID)
	}
	if got, err := again.Points(next.ID); err != nil || got.Model != want.Model || len(got.Of) != len(want.Of) {
		t.Errorf("the next brief starts with the points %+v, %v, want those of the one before", got, err)
	}
}

// Only the newest brief takes points, as only it is grouped: an earlier
// one is refused even before it went out.
func TestPointsOfAnEarlierBriefAreRefused(t *testing.T) {
	t.Parallel()
	s, _, c := open(t)
	first, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow)); err != nil {
		t.Fatal(err)
	}
	if err := s.WritePoints(first.ID, pointsOf("a")); !errors.Is(err, ErrEarlier) {
		t.Errorf("points written for an earlier brief: %v, want ErrEarlier", err)
	}
}

// Points an older build left with a brief that is not the one before
// go too, once a brief starts.
func TestANewBriefTakesAwayThePointsOfEveryBriefBefore(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	var ids []string
	for range 3 {
		b, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}
	body, err := encodePoints(pointsOf("a"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if err := afero.WriteFile(files, "/app/briefs/"+id+"/"+PointsFile, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.NewBrief(c.now(), c.now().Add(-FirstWindow)); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if ok, _ := afero.Exists(files, "/app/briefs/"+id+"/"+PointsFile); ok {
			t.Errorf("the points of %s are still there", id)
		}
	}
}

// A file larger than any points could be is not read at all.
func TestAFileTooLargeForPointsIsNotRead(t *testing.T) {
	t.Parallel()
	s, files, c := open(t)
	b, err := s.OpenBrief(c.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := afero.WriteFile(files, "/app/briefs/"+b.ID+"/"+PointsFile, make([]byte, pointsMostBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if p, err := s.Points(b.ID); err != nil || p.Of != nil {
		t.Errorf("read %d points, %v, want none", len(p.Of), err)
	}
}

// A file of points that does not add up is no file: grouping asks the
// model again rather than read numbers that are not there.
func TestPointsThatCannotBeReadAreNone(t *testing.T) {
	t.Parallel()
	good, err := encodePoints(pointsOf("a", "b", "c"))
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := decodePoints(good); !ok || len(p.Of) != 3 {
		t.Fatalf("the file as written reads as %d points, %t", len(p.Of), ok)
	}
	nan := pointsOf("a")
	for k := range nan.Of {
		nan.Of[k][1] = float32(math.NaN())
	}
	withNaN, err := encodePoints(nan)
	if err != nil {
		t.Fatal(err)
	}
	other := slices.Clone(good)
	other[3] = 2
	for name, raw := range map[string][]byte{
		"empty":           nil,
		"cut short":       good[:len(good)-1],
		"one byte more":   append(slices.Clone(good), 0),
		"another layout":  other,
		"a number is not": withNaN,
		"only the head":   good[:12],
	} {
		if p, ok := decodePoints(raw); ok {
			t.Errorf("%s: read as %d points", name, len(p.Of))
		}
	}
}

// Points of two lengths cannot share a file, since they come from two
// models and no cosine between them means anything.
func TestPointsOfTwoLengthsAreRefused(t *testing.T) {
	t.Parallel()
	p := pointsOf("a")
	p.Of[sha256.Sum256([]byte("b"))] = []float32{1}
	if _, err := encodePoints(p); err == nil {
		t.Error("points of 3 and 1 numbers were laid out in one file")
	}
}

// A busy brief's points, about 700 texts of the embedding model's 1024
// numbers, written and read back: what a Collect after a restart pays in
// place of asking the model about every item.
func BenchmarkPointsOfABusyBrief(b *testing.B) {
	p := Points{Model: "qwen3", Of: map[[32]byte][]float32{}}
	for i := range 700 {
		v := make([]float32, 1024)
		for j := range v {
			v[j] = float32(i*j%97) / 97
		}
		p.Of[sha256.Sum256([]byte{byte(i), byte(i >> 8)})] = v
	}
	for b.Loop() {
		raw, err := encodePoints(p)
		if err != nil {
			b.Fatal(err)
		}
		if _, ok := decodePoints(raw); !ok {
			b.Fatal("the points written could not be read")
		}
	}
}
