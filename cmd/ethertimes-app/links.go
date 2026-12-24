package main

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/rs/zerolog"

	"ethertimes/internal/browser"
	istore "ethertimes/internal/store"
)

// Every link the app opens on the web, a source, an item, a link in the
// email, a brief that went out, opens through openWeb, in the browser
// profile whose path is in Settings, so it lands in the same Chrome
// window, logged in where the user is. Ported from
// Speaker Trail, where LinkedIn opens the same way, see internal/browser.

// openWeb opens link on the web, always over https, and nothing else:
// in the profile chosen in Settings, and with none chosen where the Mac
// opens links. The app's log says which way each link went by its site
// alone, so a link that missed the profile can be told apart.
func (s *EtherTimes) openWeb(link string) error {
	link = secure(link)
	if err := browser.CheckLink(link); err != nil {
		theLog.line(zerolog.WarnLevel, "links").Str("site", siteOfLink(link)).Msg("a link that is not https was not opened")
		return err
	}
	var at istore.Where
	s.store.data.Read(func(d *istore.Data) { at = d.LinksOpen })
	if at.Folder != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err := browser.Open(ctx, at.App, at.Folder, link)
		level, said := zerolog.InfoLevel, "a link opened in the profile chosen"
		if err != nil {
			level, said = zerolog.WarnLevel, "a link did not open in the profile chosen"
		}
		theLog.line(level, "links").Str("site", siteOfLink(link)).Str("app", at.App).Str("profile", at.Folder).Err(err).Msg(said)
		return err
	}
	theLog.line(zerolog.InfoLevel, "links").Str("site", siteOfLink(link)).Str("why", "no profile chosen in Settings").Msg("a link opened where the Mac opens links")
	if s.app == nil {
		return errors.New("there is no app to open it from")
	}
	return s.app.Browser.OpenURL(link)
}

// secure is link over https: a link on http is asked for on https, and
// the site takes it from there. Nothing the app opens goes over http.
func secure(link string) string {
	if rest, ok := strings.CutPrefix(link, "http://"); ok {
		return "https://" + rest
	}
	if u, err := url.Parse(link); err == nil && strings.EqualFold(u.Scheme, "http") {
		u.Scheme = "https"
		return u.String()
	}
	return link
}

// siteOfLink is the host of link, all the log keeps of it.
func siteOfLink(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	return u.Host
}
