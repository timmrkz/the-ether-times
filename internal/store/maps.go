package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"time"

	"github.com/spf13/afero"
)

// MapsDir is the folder of the maps of the sites the app reads numbers
// from, one file a source, maps/<source id>.json.
const MapsDir = "maps"

// Map is the places of a site, what one source of a kind that walks
// knows of it: every chart and list it can visit, when it was last
// visited, and what the reader could not read. See the decision record
// 2026-12-12-stories-told-by-numbers.md. Briefs counts the briefs that
// went out, so every wait is counted in briefs, never in days.
type Map struct {
	// Mapped is the briefs that had gone out when the site's index was
	// last read, -1 before the first time.
	//
	// Kept, Series and Ranges stand last, since they are nearly all of
	// the file and MapPlaces reads it only as far as the first of them.
	Mapped int `json:"mapped"`
	// Version is the version of the reader's kinds of place of the site
	// the map was made with, 0 before a site first had one. A map of an
	// older version is read again at the next walk, so a kind of place
	// an update brings is walked from then on, not only remap briefs
	// later.
	Version int     `json:"version,omitempty"`
	Places  []Place `json:"places"`
	// Unread are the parts of the site its index names that no kind of
	// place reads, for the user to see.
	Unread []string `json:"unread,omitempty"`
	// Unmapped is why the site's index could not be read the last time
	// it was asked, empty when it could. The map is then the one before.
	Unmapped string `json:"unmapped,omitempty"`
	// Kept is the answers of the site the reader asks for only about
	// once a day, by their address, cut to what it reads of them.
	Kept map[string]Kept `json:"kept,omitempty"`
	// Series is what a site of prices keeps of each place, by its key:
	// an asset's daily closes since it was listed, grown by the days it
	// lacks at each collection, and by "hours:" and its key its hourly
	// closes of the last year, where the exchange gives them. The gaps
	// between exchanges keep by "hours:", the product and the exchange's
	// address each exchange's hourly closes of 30 days. See the decision
	// record 2026-12-18-prices-read-from-exchanges.md. Chainlink's site
	// keeps of each token of staked ETH, by its key, what one ETH staked
	// traded at on each day of the last 380. A dashboard keeps
	// the values a day of each place of its core, see Place.Core, where
	// one answer holds the last days of all of them.
	Series map[string]Series `json:"series,omitempty"`
	// Ranges is, for a site of prices that keeps only an exchange's
	// recent hours, the lowest and highest each place traded at since
	// its hours kept end, as the exchange's ticker said at each
	// collection, by the place's key. See the decision record
	// 2026-12-18-prices-read-from-exchanges.md, Later: Kraken's hours.
	Ranges map[string]Range `json:"ranges,omitempty"`
}

// Range is the lowest and highest price of a place from one moment to
// another.
type Range struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	Low  float64   `json:"low"`
	High float64   `json:"high"`
}

// Kept is one answer kept on a map: when it was read, what the reader
// keeps of it, a JSON document, and the version of the site's kinds of
// place that cut it, so a build that reads more of the answer than the
// build that cut it asks for it again.
type Kept struct {
	At      time.Time       `json:"at"`
	Body    json.RawMessage `json:"body"`
	Version int             `json:"version,omitempty"`
}

// Place is one chart or list of a site. Kind is the kind of place, which
// says how it is read, Subject what it is about, a protocol's slug, and
// Name how a finding names it.
type Place struct {
	Kind    string `json:"kind"`
	Subject string `json:"subject,omitempty"`
	Name    string `json:"name"`
	// Page is the page a finding of the place links to, where Subject
	// does not say it: ETHBEAT names World Chain worldchain in its API
	// and world on its site, and an exchange's asset has its page on
	// CoinGecko. Empty for a place whose kind makes it from Subject.
	Page string `json:"page,omitempty"`
	// Seen is the briefs that had gone out when it was last visited,
	// and Visited says it was visited at all.
	Seen    int  `json:"seen,omitempty"`
	Visited bool `json:"visited,omitempty"`
	// Failed is why its last visit could not read it, empty when it
	// could.
	Failed string `json:"failed,omitempty"`
	// Core says the place is read at every collection, beside the ones a
	// walk draws, see the decision record
	// 2026-12-22-a-core-read-at-every-collect.md.
	Core bool `json:"core,omitempty"`
	// Sites is, for a place read from several sites, the addresses of
	// those it is read from, as a gap between exchanges is read from the
	// exchanges that list its asset.
	Sites []string `json:"sites,omitempty"`
}

// Key is the place's one name on its map.
func (p Place) Key() string { return p.Kind + "/" + p.Subject }

func (s *Store) mapPath(source int64) string {
	return filepath.Join(s.dir, MapsDir, strconv.FormatInt(source, 10)+".json")
}

// Map reads the map of the source, an empty one, Mapped -1, when it has
// none yet or one that cannot be read.
func (s *Store) Map(source int64) (Map, error) {
	s.maps.Lock()
	defer s.maps.Unlock()
	raw, err := afero.ReadFile(s.files, s.mapPath(source))
	if errors.Is(err, fs.ErrNotExist) {
		return Map{Mapped: -1}, nil
	}
	if err != nil {
		return Map{}, err
	}
	// A map that cannot be read is no map: the walk reads the site's
	// index again and starts over, rather than fail the source for good.
	var m Map
	if err := json.Unmarshal(raw, &m); err != nil {
		return Map{Mapped: -1}, nil
	}
	return m, nil
}

// MapPlaces is the map of the source as Map reads it, but for what it
// keeps of the site's answers and prices, Kept, Series and Ranges.
// Sources shows only the places, and asks for every site's at once, so
// the file is read only up to those, which are most of it.
func (s *Store) MapPlaces(source int64) (Map, error) {
	s.maps.Lock()
	defer s.maps.Unlock()
	f, err := s.files.Open(s.mapPath(source))
	if errors.Is(err, fs.ErrNotExist) {
		return Map{Mapped: -1}, nil
	}
	if err != nil {
		return Map{}, err
	}
	defer func() { _ = f.Close() }()
	m, err := decodePlaces(json.NewDecoder(f))
	if err != nil {
		return Map{Mapped: -1}, nil
	}
	return m, nil
}

// decodePlaces is the map dec reads, up to what it keeps, see MapPlaces.
func decodePlaces(dec *json.Decoder) (Map, error) {
	var m Map
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return Map{}, errors.Join(errNoMap, err)
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return Map{}, err
		}
		var into any
		switch key {
		case "mapped":
			into = &m.Mapped
		case "version":
			into = &m.Version
		case "places":
			into = &m.Places
		case "unread":
			into = &m.Unread
		case "unmapped":
			into = &m.Unmapped
		case "kept", "series", "ranges":
			return m, nil
		default:
			// What another build wrote that this one does not know.
			into = new(json.RawMessage)
		}
		if err := dec.Decode(into); err != nil {
			return Map{}, err
		}
	}
	// A file that ends before the map does is no map.
	_, err := dec.Token()
	return m, err
}

// errNoMap says a file holds something else than a map.
var errNoMap = errors.New("no map")

// WriteMap writes the map of the source whole.
func (s *Store) WriteMap(source int64, m Map) error {
	s.maps.Lock()
	defer s.maps.Unlock()
	if err := s.files.MkdirAll(filepath.Join(s.dir, MapsDir), 0o700); err != nil {
		return err
	}
	return write(s.files, s.mapPath(source), m)
}
