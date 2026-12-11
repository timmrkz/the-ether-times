package main

import (
	"context"
	"errors"
	"slices"
	"time"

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
// and every browser on this Mac with its profiles to choose from.
type LinksWhere struct {
	App      string            `json:"app"`
	Folder   string            `json:"folder"`
	Known    bool              `json:"known"`
	Browsers []browser.Browser `json:"browsers"`
}

func (s *EtherTimes) found() []browser.Browser {
	if s.browsers == nil {
		return []browser.Browser{}
	}
	return browser.Found(s.browsers.fs, s.browsers.support)
}

// opensIn is where links open: the profile chosen, or else the only
// profile of the only browser on this Mac. Empty when it is neither,
// and a link then opens where the Mac opens links.
func opensIn(chosen istore.Where, found []browser.Browser) istore.Where {
	if chosen.Folder == "" && len(found) == 1 && len(found[0].Profiles) == 1 {
		return istore.Where{App: found[0].App, Folder: found[0].Profiles[0].Folder}
	}
	return chosen
}

func (s *EtherTimes) chosenWhere() istore.Where {
	var w istore.Where
	s.store.data.Read(func(d *istore.Data) { w = d.LinksOpen })
	return w
}

// LinksOpen says where links open, and the profiles there are, read
// anew each time Settings asks.
func (s *EtherTimes) LinksOpen() LinksWhere {
	found := s.found()
	at := opensIn(s.chosenWhere(), found)
	return LinksWhere{App: at.App, Folder: at.Folder, Known: browser.Has(found, at.App, at.Folder), Browsers: found}
}

// SetLinksOpen chooses the browser profile links open in, the folder of
// a profile of app. Only a profile that is there now can be chosen, so
// the choice never names a folder Chrome would quietly make anew.
func (s *EtherTimes) SetLinksOpen(app, folder string) (LinksWhere, error) {
	found := s.found()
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

// openWeb opens link on the web: in the profile links open in, when
// there is one and the link is https, and where the Mac opens links
// otherwise.
func (s *EtherTimes) openWeb(link string) error {
	if s.browsers != nil && browser.CheckLink(link) == nil {
		if at := opensIn(s.chosenWhere(), s.found()); at.Folder != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return browser.Open(ctx, s.browsers.fs, s.browsers.support, at.App, at.Folder, link)
		}
	}
	if s.app == nil {
		return errors.New("there is no app to open it from")
	}
	return s.app.Browser.OpenURL(link)
}
