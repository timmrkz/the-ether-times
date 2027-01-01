package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"ethertimes/internal/memory"
	istore "ethertimes/internal/store"
)

// Whatever a Collect brings and research reads goes into the one memory of all stories, whether
// its story is in the brief or not, and the log says so with counts alone.
func TestWhatIsCollectedAndReadIsPouredIntoMemory(t *testing.T) {
	s, idle, _ := todayWith(t)
	_, log := testLog(t)
	s.memory = &memory.Memory{Store: s.store.data}
	s.collecting.pour = s.pour
	s.Collect()
	if end := ended(t, s, idle); end.Last == nil || end.Last.Error != "" {
		t.Fatalf("ended %+v", end.Last)
	}
	knows := func(word string) bool { _, ok := s.memory.Information.Find(word); return ok }
	for _, word := range []string{"Devnet", "Rollup"} {
		if !knows(word) {
			t.Errorf("memory does not know %s, which a Collect brought", word)
		}
	}
	s.pages = func(_ context.Context, link string) (istore.Linked, error) {
		return istore.Linked{URL: link, Title: "Devnet goes live", Text: "Devnet goes live on Monday with every client on it. Nethermind joins the devnet later."}, nil
	}
	if knows("Nethermind") {
		t.Fatal("memory knows Nethermind before research read of it")
	}
	td := mustToday(t, s)
	for _, r := range td.LeftOut {
		if strings.HasPrefix(r.Headline, "Devnet") {
			if _, err := s.Research(r.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	s.researchRuns.Wait()
	if !knows("Nethermind") {
		t.Error("memory does not know Nethermind, which research read of")
	}
	text := fmt.Sprint(log())
	if !strings.Contains(text, "the news was poured into memory") || strings.Contains(text, "Nethermind joins") {
		t.Error("the log has to say the news was poured, and no word of it")
	}
}

// Work never goes on unseen, so a Collect and a research run until memory took in what they
// brought.
func TestARunLastsUntilItsNewsIsInMemory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, idle, _ := todayWith(t)
		release := make(chan struct{})
		s.collecting.pour = func(context.Context) { <-release }
		s.Collect()
		synctest.Wait()
		if !s.Collection().Running {
			t.Error("the Collect ended before its news was in memory")
		}
		close(release)
		ended(t, s, idle)

		release = make(chan struct{})
		over := make(chan struct{})
		go func() {
			defer close(over)
			if _, err := s.Research(mustToday(t, s).LeftOut[0].ID); err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		select {
		case <-over:
			t.Error("the research ended before what it read was in memory")
		default:
		}
		close(release)
		<-over
	})
}

// A run is the same without memory, whatever goes wrong in it.
func TestAPourThatGoesWrongCostsTheRunNothing(t *testing.T) {
	_, log := testLog(t)
	said := func() string {
		var out []string
		for _, l := range log() {
			out = append(out, fmt.Sprint(l["level"], " ", l["msg"]))
		}
		return strings.Join(out, "\n")
	}
	s, _, _ := todayWith(t)
	s.memory = &memory.Memory{Store: s.store.data}
	stopped, stop := context.WithCancel(t.Context())
	stop()
	s.pour(stopped)
	(&EtherTimes{}).pour(t.Context())
	if got := said(); got != "info the news was poured into memory" {
		t.Errorf("for a run stopped and one without a memory the log says %q, want no warning and nothing", got)
	}
	(&EtherTimes{memory: s.memory, store: &store{}}).pour(t.Context())
	if got := said(); !strings.Contains(got, "error pouring the news into memory stopped unexpectedly") {
		t.Errorf("the log says %q, want why the pour stopped", got)
	}
}
