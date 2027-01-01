package lab

import (
	"context"
	"errors"
	"testing"

	"ethertimes/internal/stories"
)

// The writer gets the first blurb and the user's own words, and nothing else to go by.
func TestTheWriterGetsTheFirstBlurbAlone(t *testing.T) {
	t.Parallel()
	var asked stories.Ask
	said, err := paragraph(t.Context(), func(_ context.Context, a stories.Ask) (string, error) {
		asked = a
		return `{"paragraph":"The fork is live."}`, nil
	}, "Fork live now.")
	if err != nil || said != "The fork is live." {
		t.Fatalf("it wrote %q, %v", said, err)
	}
	if asked.User != "Fork live now." || asked.System != "Rewrite this so that it's a nice little paragraph. That's all, nothing else." {
		t.Errorf("it was asked %q of %q", asked.System, asked.User)
	}
	if asked.Temperature == nil || *asked.Temperature != 0 {
		t.Error("it may word the same blurb another way by chance")
	}
}

func TestAWriterThatFailsSaysSo(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]stories.Model{
		"no answer":        func(context.Context, stories.Ask) (string, error) { return "", errors.New("the model is gone") },
		"no schema at all": func(context.Context, stories.Ask) (string, error) { return "The fork is live.", nil },
	} {
		if said, err := paragraph(t.Context(), answer, "Fork live now."); err == nil {
			t.Errorf("%s: it wrote %q", name, said)
		}
	}
	if said, err := paragraph(t.Context(), nil, " "); said != "" || err != nil {
		t.Errorf("nothing told was written as %q, %v", said, err)
	}
}
