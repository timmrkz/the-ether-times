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

// LinksWhere is where links open, whether that profile is still there,
// and every browser on this Mac with its profiles to choose from. With
// Refused the Mac kept the app from reading the profiles of the browser
// chosen, or with none chosen of any, see browser.ErrRefused, so one not
// Known may still be there.
type LinksWhere struct {
	App      string            `json:"app"`
	Folder   string            `json:"folder"`
	Known    bool              `json:"known"`
	Refused  bool              `json:"refused"`
	Browsers []browser.Browser `json:"browsers"`
}

func (s *EtherTimes) found() (found []browser.Browser, refused []string) {
	if s.browsers == nil {
		return []browser.Browser{}, nil
	}
	return browser.Found(s.browsers.fs, s.browsers.support)
}

// opensIn is where links open, see browser.Where. With a browser's
// profiles refused, the only profile found may not be the only one there
// is, so none is taken unchosen.
func opensIn(chosen istore.Where, found []browser.Browser, refused []string) istore.Where {
	if len(refused) > 0 {
		return chosen
	}
	app, folder := browser.Where(chosen.App, chosen.Folder, found)
	return istore.Where{App: app, Folder: folder}
}

// isRefused says whether the Mac refused the profiles of the browser
// links open in, at, or with none chosen those of any.
func isRefused(at istore.Where, refused []string) bool {
	if at.App == "" {
		return len(refused) > 0
	}
	return slices.Contains(refused, at.App)
}

func (s *EtherTimes) chosenWhere() istore.Where {
	var w istore.Where
	s.store.data.Read(func(d *istore.Data) { w = d.LinksOpen })
	return w
}

// LinksOpen says where links open, and the profiles there are, read
// anew each time Settings asks.
func (s *EtherTimes) LinksOpen() LinksWhere {
	found, refused := s.found()
	at := opensIn(s.chosenWhere(), found, refused)
	return LinksWhere{App: at.App, Folder: at.Folder, Known: browser.Has(found, at.App, at.Folder), Refused: isRefused(at, refused), Browsers: found}
}

// SetLinksOpen chooses the browser profile links open in, the folder of
// a profile of app. Only a profile that is there now can be chosen, so
// the choice never names a folder Chrome would quietly make anew.
func (s *EtherTimes) SetLinksOpen(app, folder string) (LinksWhere, error) {
	found, _ := s.found()
	if !slices.ContainsFunc(found, func(b browser.Browser) bool { return b.App == app }) || !browser.Has(found, app, folder) {
		return LinksWhere{}, errors.New("there is no such profile in " + app)
	}
	if err := s.store.data.Update(func(d *istore.Data) error {
		d.LinksOpen = istore.Where{App: app, Folder: folder}
		return nil
	}); err != nil {
		return LinksWhere{}, err
	}
	return s.LinksOpen(), nil
}

// openWeb opens link on the web, always over https, and nothing else:
// in the profile links open in, when there is one, and where the Mac
// opens links otherwise. The app's log says which way each link went, and why, by
// its site alone, so a link that missed the profile can be told apart.
func (s *EtherTimes) openWeb(link string) error {
	link = secure(link)
	if err := browser.CheckLink(link); err != nil {
		theLog.line(zerolog.WarnLevel, "links").Str("site", siteOfLink(link)).Msg("a link that is not https was not opened")
		return err
	}
	why := "no browser with profiles on this Mac"
	if s.browsers != nil {
		found, refused := s.found()
		at := opensIn(s.chosenWhere(), found, refused)
		switch {
		case at.Folder == "" && len(refused) > 0:
			why = "no profile chosen in Settings, and macOS refused the browsers' profiles"
		case at.Folder == "":
			why = "no profile chosen in Settings"
		default:
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			err := browser.Open(ctx, s.browsers.fs, s.browsers.support, at.App, at.Folder, link)
			level, said := zerolog.InfoLevel, "a link opened in the profile chosen"
			if err != nil {
				level, said = zerolog.WarnLevel, "a link did not open in the profile chosen"
			}
			theLog.line(level, "links").Str("site", siteOfLink(link)).Str("app", at.App).Str("profile", at.Folder).Bool("refused", isRefused(at, refused)).Err(err).Msg(said)
			return err
		}
	}
	theLog.line(zerolog.InfoLevel, "links").Str("site", siteOfLink(link)).Str("why", why).Msg("a link opened where the Mac opens links")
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
