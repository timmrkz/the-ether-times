package main

import (
	"context"
	"fmt"
	"strings"
	"testing"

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
