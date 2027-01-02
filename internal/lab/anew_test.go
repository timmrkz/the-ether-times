package lab

import (
	"context"
	"errors"
	"testing"

	"ethertimes/internal/stories"
)

// The writer gets the first blurb and the user's own words, and nothing else to go by. It answers in plain words, since as
// JSON a quotation mark it wrote ended the paragraph there.
func TestTheWriterGetsTheFirstBlurbAlone(t *testing.T) {
	t.Parallel()
	var asked stories.Ask
	said, err := paragraph(t.Context(), func(_ context.Context, a stories.Ask) (string, error) {
		asked = a
		return "The \"Hi\" fork is live.\n", nil
	}, "Fork live now.")
	if err != nil || said != "The \"Hi\" fork is live." {
		t.Fatalf("it wrote %q, %v", said, err)
	}
	if asked.User != "Fork live now." || asked.System != "Rewrite this so that it's a nice little paragraph. That's all, nothing else." {
		t.Errorf("it was asked %q of %q", asked.System, asked.User)
	}
	if asked.Schema != "" {
		t.Errorf("it was held to %s", asked.Schema)
	}
	if asked.Temperature == nil || *asked.Temperature != 0 {
		t.Error("it may word the same blurb another way by chance")
	}
}

func TestAWriterThatFailsSaysSo(t *testing.T) {
	t.Parallel()
	gone := func(context.Context, stories.Ask) (string, error) { return "", errors.New("the model is gone") }
	if said, err := paragraph(t.Context(), gone, "Fork live now."); err == nil {
		t.Errorf("with no answer it wrote %q", said)
	}
	if said, err := paragraph(t.Context(), nil, " "); said != "" || err != nil {
		t.Errorf("nothing told was written as %q, %v", said, err)
	}
}
