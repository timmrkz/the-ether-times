package brief

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"ethertimes/internal/sources"
)

// LinkWorks is the Get of the app: it asks for one link of the brief and
// says whether a page answered, after its redirects, as a reader's
// browser would. Only the start of the page is read. It reaches only the
// internet: a link is written by whoever posted the item, and never
// leads the app into this Mac or its network, see sources.PublicClient.
func LinkWorks(ctx context.Context, link string) error { return linkWorks(ctx, linkClient, link) }

var linkClient = sources.PublicClient(20 * time.Second)

// browser is the User-Agent a reader's browser on a Mac sends, so a page
// answers the check as it answers the reader.
const browser = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15"

func linkWorks(ctx context.Context, client *http.Client, link string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", browser)
	resp, err := client.Do(req)
	if errors.Is(err, sources.ErrNotPublic) {
		return sources.ErrNotPublic
	}
	if err != nil {
		return errors.New("no answer")
	}
	resp.Body.Close()
	// A site behind Cloudflare may ask whoever comes to prove they are a
	// person before it shows a page, and says so in this header, see
	// developers.cloudflare.com/cloudflare-challenges. A reader's browser
	// passes it by itself and the app cannot, so it says nothing of the
	// link.
	if resp.Header.Get("Cf-Mitigated") == "challenge" {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("it answers %s", resp.Status)
	}
	return nil
}
