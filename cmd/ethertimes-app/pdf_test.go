package main

import (
	"context"
	"strings"
	"testing"
)

// The app reads a PDF in a second process of its own program, which hands
// back why it reads nothing.
func TestAPDFIsReadInASecondProcessOfTheApp(t *testing.T) {
	t.Parallel()
	if _, err := readPDF(context.Background(), []byte("%PDF-1.7")); err == nil || !strings.Contains(err.Error(), "the PDF is broken") {
		t.Errorf("a broken PDF gave %v", err)
	}
}
