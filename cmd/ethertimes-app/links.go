package main

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/spf13/afero"

	"ethertimes/internal/browser"
	istore "ethertimes/internal/store"
)

// Every link the app opens on the web, a source, an item, a link in the
// email, a brief that went out, opens through openWeb, in the browser
// profile chosen in Settings, so it lands in the same Chrome window,
// logged in where the user is. Ported from
// Speaker Trail, where LinkedIn opens the same way, see internal/browser.

// browserFiles is where the browsers keep their Local State: the disk
// and ~/Library/Application Support in the app, memory in a test.
type browserFiles struct {
	fs      afero.Fs
	support string
}

// LinksChoices is what the list in Settings offers when it opens: every
// browser on this Mac with its profiles. Refused are the browsers whose
// profiles the Mac kept the app from reading, see browser.ErrRefused.
// Where is the profile links open in, by the name it has now, and Gone
// says that its browser was read and holds it no more.
type LinksChoices struct {
	Where    istore.Where      `json:"where"`
	Gone     bool              `json:"gone"`
	Refused  []string          `json:"refused"`
	Browsers []browser.Browser `json:"browsers"`
}

// LinksOpen is the profile links open in, as it was chosen. It reads
// nothing of the browsers', and neither does opening a link: their files
// are another app's, so they are read only as the choice is changed.
func (s *EtherTimes) LinksOpen() istore.Where {
	var w istore.Where
	s.store.data.Read(func(d *istore.Data) { w = d.LinksOpen })
	return w
}

// LinksChoices reads the profiles to choose from, asked for as the list
// in Settings opens. A profile renamed in its browser since it was chosen
// is kept by its new name.
func (s *EtherTimes) LinksChoices() (LinksChoices, error) {
	c := LinksChoices{Where: s.LinksOpen(), Refused: []string{}, Browsers: []browser.Browser{}}
	if s.browsers == nil {
		return c, nil
	}
	c.Browsers, c.Refused = browser.Found(s.browsers.fs, s.browsers.support)
	if len(c.Refused) > 0 {
		theLog.line(zerolog.WarnLevel, "links").Strs("refused", c.Refused).Msg("macOS kept the app from reading the profiles of a browser")
	}
	if c.Where.Folder == "" {
		return c, nil
	}
	p, there := browser.Named(c.Browsers, c.Where.App, c.Where.Folder)
	c.Gone = !there && !slices.Contains(c.Refused, c.Where.App)
	if !there || p.Name == c.Where.Name {
		return c, nil
	}
	was := c.Where
	c.Where.Name = p.Name
	return c, s.store.data.Update(func(d *istore.Data) error {
		if d.LinksOpen == was {
			d.LinksOpen = c.Where
		}
		return nil
	})
}

// AllowBrowsers opens System Settings where macOS lets the app read the
// browsers it refused, picked in the list that says so.
func (s *EtherTimes) AllowBrowsers() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return browser.Allow(ctx)
}

// SetLinksOpen chooses the browser profile links open in, the folder of
// a profile of app. Only a profile that is there now can be chosen. One
// removed in its browser later is noticed as the list next opens.
func (s *EtherTimes) SetLinksOpen(app, folder string) (istore.Where, error) {
	gone := errors.New("there is no such profile in " + app)
	if s.browsers == nil {
		return istore.Where{}, gone
	}
	profiles, err := browser.Profiles(s.browsers.fs, s.browsers.support, app)
	if err != nil {
		return istore.Where{}, err
	}
	p, there := browser.Named([]browser.Browser{{App: app, Profiles: profiles}}, app, folder)
	if !there {
		return istore.Where{}, gone
	}
	w := istore.Where{App: app, Folder: p.Folder, Name: p.Name}
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.LinksOpen = w
		return nil
	}); err != nil {
		return istore.Where{}, err
	}
	return w, nil
}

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
	if at := s.LinksOpen(); at.Folder != "" {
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
