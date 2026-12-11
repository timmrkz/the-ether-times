package browser

import (
	"context"
	"strings"
	"testing"
)

// A profile Chrome no longer has is refused before open runs, because
// Chrome would make a new, logged out profile of that name.
func TestOpenRefusesAProfileThatIsGone(t *testing.T) {
	err := Open(context.Background(), support(t, localState), "/support", "Google Chrome", "Profile 9", "https://x.com/example")
	if err == nil || !strings.Contains(err.Error(), "no profile") {
		t.Fatalf("got %v, want the profile named gone", err)
	}
}
