package ghost

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// siteMost is the most bytes read of what a site says of itself.
const siteMost = 1 << 20

// onGhost is the host Ghost gives a site of its own, name.ghost.io.
var onGhost = regexp.MustCompile(`^[a-z0-9-]+\.ghost\.io$`)

// Address is the host the Admin API of the Ghost site at host answers at:
// host itself, or the name.ghost.io behind the site's own domain, which
// sends every call on to it. The one call it makes, to what a site says of
// itself, is open to everybody and carries no token, so it may be sent on.
// An address that answers anywhere else is refused, since every call with
// the token would fail there, or reach a site the user did not type.
func Address(ctx context.Context, client *http.Client, host string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+api+"/site/", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", fmt.Errorf("%s could not be reached, so it was not saved: %w", host, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, siteMost))
	if err != nil {
		return "", fmt.Errorf("%s could not be read, so it was not saved: %w", host, err)
	}
	var said struct {
		Site struct {
			URL string `json:"url"`
		} `json:"site"`
	}
	at := strings.ToLower(resp.Request.URL.Host)
	if parse(resp.StatusCode, raw, &said) != nil || said.Site.URL == "" || at != host && !onGhost.MatchString(at) {
		return "", fmt.Errorf("no Ghost Admin answers at %s. Type the address yours opens at, like theethertimes.ghost.io", host)
	}
	return at, nil
}
