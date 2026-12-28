package main

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"testing"
	"time"

	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// aMemory gives s stories of three days, of which one of today and one of
// yesterday tell of the same bridge and two of the same fork, and an embedding
// model that gives their points.
func aMemory(t *testing.T, s *EtherTimes, embed stories.Embed) (yesterday, today string) {
	t.Helper()
	st := s.store.data
	tell := func(at time.Time, told ...[2]string) string {
		b, err := st.NewBrief(at, at.Add(-24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateBrief(b.ID, func(b *istore.Brief) error {
			for _, s := range told {
				b.Items = append(b.Items, istore.Item{ID: "i" + s[0], URL: "https://news.example/" + s[0], Text: s[1] + ", as its team wrote."})
				b.Stories = append(b.Stories, istore.Story{ID: s[0], Items: []string{"i" + s[0]}, Drafts: []istore.Draft{{Headline: s[1]}}})
				b.Order = append(b.Order, s[0])
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	var others [][2]string
	for i := range 20 {
		others = append(others, [2]string{fmt.Sprintf("other%d", i), fmt.Sprintf("Wallet%d opens%d", i, i)})
	}
	tell(testNow.Add(-48*time.Hour), others...)
	yesterday = tell(testNow.Add(-24*time.Hour), [2]string{"vote", "The lender votes on its bridge"}, [2]string{"fork", "Clients test the next fork"})
	today = tell(testNow, [2]string{"end", "The lender closes its bridge"}, [2]string{"date", "Clients test a date for the next fork"})
	s.remembering.memory = &memory.Memory{Store: st}
	s.remembering.embedder = func() (stories.Embed, error) { return embed, nil }
	s.remembering.refresh()
	return yesterday, today
}

// theirPoints puts texts as close as the words they share.
func theirPoints(_ context.Context, texts []string) ([][]float32, error) {
	points := make([][]float32, len(texts))
	for i, text := range texts {
		words := strings.Fields(strings.TrimPrefix(text, stories.SameEvent("")))
		points[i] = make([]float32, 4096)
		for _, w := range words {
			f := fnv.New32a()
			f.Write([]byte(strings.ToLower(w))) //nolint:errcheck // a hash takes every write.
			points[i][f.Sum32()%4096] += float32(1 / math.Sqrt(float64(len(words))))
		}
	}
	return points, nil
}

// picksTheClosest is a language model that has every story go on from the
// closest earlier one.
func picksTheClosest(_ context.Context, a stories.Ask) (string, error) {
	return "[[0,1" + strings.Repeat(",0", len(a.Choices)-2) + "]]", nil
}

// Its page opened has the app read the briefs, what is said of two stories
// there shows on Today, and it is all there after a restart.
func TestTheLaboratoryAsksAndLearns(t *testing.T) {
	s, _, _ := todayWith(t)
	yesterday, today := aMemory(t, s, theirPoints)
	if m := s.Memory(); m.Running || m.Next != nil {
		t.Fatalf("before its page was opened it is %+v", m)
	}
	if m := s.OpenMemory(); !m.Running {
		t.Fatalf("its page opened it is %+v", m)
	}
	s.remembering.runs.Wait()
	m := s.Memory()
	if m.Running || m.Error != "" || m.Next == nil || m.Next.Key != "fork/date" {
		t.Fatalf("the briefs read it is %+v", m)
	}
	m, err := s.AnswerMemory("vote/end", memory.Yes)
	if err != nil || m.Last == nil || m.Last.You != memory.Yes || m.Yours != 1 {
		t.Fatalf("answered it is %+v, %v", m, err)
	}
	if story, err := s.review.Story(today, "end"); err != nil || len(story.Earlier) != 1 || story.Earlier[0].Story != "vote" || story.Earlier[0].Brief != yesterday {
		t.Errorf("Today shows the story after %+v, %v", story.Earlier, err)
	}
	again := &EtherTimes{store: s.store}
	again.remembering.memory = &memory.Memory{Store: s.store.data}
	if m := again.Memory(); m.Score.Said != 1 {
		t.Errorf("after a restart it is %+v", m)
	}
	if m, err = s.AnswerMemory("vote/end", 0); err != nil || m.Last != nil {
		t.Errorf("taken back it is %+v, %v", m, err)
	}
	if story, err := s.review.Story(today, "end"); err != nil || len(story.Earlier) != 0 {
		t.Errorf("taken back Today shows the story after %+v, %v", story.Earlier, err)
	}
}

// Grow has the language model link the stories, once the briefs were read, and
// says why it can't.
func TestTheMemoryGrows(t *testing.T) {
	s, _, _ := todayWith(t)
	aMemory(t, s, theirPoints)
	turns, asks := make(chan struct{}), 0
	s.remembering.turn = func(ctx context.Context) (func(), error) {
		select {
		case turns <- struct{}{}:
			return func() {}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	s.remembering.model = func() (stories.Model, error) { return nil, errors.New("no language model") }
	if m := s.GrowMemory(); m.Growing {
		t.Fatalf("before the briefs are read it grows: %+v", m)
	}
	s.OpenMemory()
	s.remembering.runs.Wait()
	if m := s.GrowMemory(); m.Running || m.Error != "no language model" || m.Left != 2 || m.Seconds != 2*growSeconds {
		t.Fatalf("with no model it is %+v", m)
	}
	s.remembering.model = func() (stories.Model, error) {
		return func(ctx context.Context, a stories.Ask) (string, error) {
			asks++
			return picksTheClosest(ctx, a)
		}, nil
	}
	if m := s.GrowMemory(); !m.Growing || !m.Running || m.Error != "" {
		t.Fatalf("pressed it is %+v", m)
	}
	// The second turn is asked for once the first story is read and kept.
	<-turns
	<-turns
	s.remembering.runs.Wait()
	if m := s.Memory(); m.Growing || m.Waiting || m.Left != 0 || m.Own != 2 || asks != 2 {
		t.Errorf("grown, with %d asks, it is %+v", asks, m)
	}
}

// Stop ends it while it waits its turn, and what it read stays.
func TestTheMemoryStopsWhileItWaits(t *testing.T) {
	s, _, _ := todayWith(t)
	aMemory(t, s, theirPoints)
	waits := make(chan struct{})
	s.remembering.turn = func(ctx context.Context) (func(), error) {
		close(waits)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	s.remembering.model = func() (stories.Model, error) {
		return func(context.Context, stories.Ask) (string, error) { return "", errors.New("not its turn") }, nil
	}
	s.OpenMemory()
	s.remembering.runs.Wait()
	s.GrowMemory()
	<-waits
	if m := s.Memory(); !m.Waiting || !m.Growing {
		t.Errorf("behind research it is %+v", m)
	}
	if m := s.StopMemory(); !m.Stopping {
		t.Errorf("stopped it is %+v", m)
	}
	s.remembering.runs.Wait()
	if m := s.Memory(); m.Running || m.Growing || m.Stopping || m.Error != "" || m.Left != 2 {
		t.Errorf("once stopped it is %+v", m)
	}
}

// Its page opened while the briefs are read starts no second reading, and
// quitting ends the one going on.
func TestOneReadingOfTheBriefsWhichQuittingEnds(t *testing.T) {
	s, _, _ := todayWith(t)
	reading, began := make(chan struct{}, 2), 0
	aMemory(t, s, func(ctx context.Context, _ []string) ([][]float32, error) {
		began++
		reading <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	})
	s.OpenMemory()
	<-reading
	if m := s.OpenMemory(); !m.Running {
		t.Errorf("opened again while it reads it is %+v", m)
	}
	s.remembering.close()
	s.remembering.runs.Wait()
	if m := s.Memory(); began != 1 || m.Running || m.Error != "" {
		t.Errorf("%d readings began, and after quitting it is %+v", began, m)
	}
}

// What goes wrong is said on the page, and nothing starts on the way out.
func TestTheMemoryThatCannotReadTheBriefs(t *testing.T) {
	s, _, _ := todayWith(t)
	aMemory(t, s, func(context.Context, []string) ([][]float32, error) { return nil, errors.New("the server is gone") })
	s.OpenMemory()
	s.remembering.runs.Wait()
	if m := s.Memory(); m.Running || !strings.Contains(m.Error, "the server is gone") {
		t.Errorf("with no server it is %+v", m)
	}
	s.remembering.embedder = func() (stories.Embed, error) {
		return func(context.Context, []string) ([][]float32, error) { panic("a point too many") }, nil
	}
	s.OpenMemory()
	s.remembering.runs.Wait()
	if m := s.Memory(); m.Running || !strings.Contains(m.Error, "a point too many") {
		t.Errorf("after a panic it is %+v", m)
	}
	s.remembering.embedder = func() (stories.Embed, error) { return nil, errors.New("no embedding model") }
	if m := s.OpenMemory(); m.Running || m.Error != "no embedding model" {
		t.Errorf("with no model it is %+v", m)
	}
	s.remembering.close()
	s.remembering.embedder = func() (stories.Embed, error) { return theirPoints, nil }
	if m := s.OpenMemory(); m.Running {
		t.Errorf("on the way out it is %+v", m)
	}
}
