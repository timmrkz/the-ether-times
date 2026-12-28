package data

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type answers func(*http.Request) int

func (f answers) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: f(r), Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
}

// Everything the app reads asks a node through one client: calls of two
// readings at once are spread, and one that refused four times in a row is
// asked nothing for ten minutes, whoever asks. The user was worried on 27
// December 2026 that a node asked too hard would block them.
func TestANodeThatRefusesIsLeftAlone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		node, says, asked := receiptNodes[1], http.StatusTooManyRequests, 0
		c := Nodes(&http.Client{Transport: answers(func(*http.Request) int { asked++; return says })})
		ask := func(address string) int {
			a, err := c.Post(address, "application/json", strings.NewReader("[]"))
			if err != nil {
				t.Fatal(err)
			}
			_ = a.Body.Close()
			return a.StatusCode
		}
		began := time.Now() //nolint:forbidigo // synctest bubble
		for range nodeRefusals + 2 {
			if got := ask(node); got != http.StatusTooManyRequests {
				t.Errorf("the node refused and the app heard %d", got)
			}
		}
		if spent := time.Since(began); asked != nodeRefusals || spent != (nodeRefusals-1)*nodeGap { //nolint:forbidigo // synctest bubble
			t.Errorf("it was asked %d times over %v, want %d over %v", asked, spent, nodeRefusals, (nodeRefusals-1)*nodeGap)
		}
		says = http.StatusOK
		if ask(receiptNodes[0]) != http.StatusOK || ask(llamaPools) != http.StatusOK {
			t.Error("another host was left alone too")
		}
		time.Sleep(nodeRest) //nolint:forbidigo // synctest bubble
		if ask(node) != http.StatusOK {
			t.Error("it was not asked again after its rest")
		}
	})
}
