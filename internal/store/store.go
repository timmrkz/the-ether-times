// Package store keeps everything the app knows in plain files in the
// app's folder, ~/Library/Application Support/The Ether Times on a Mac.
// There is no database.
//
//   - ethertimes.json holds the settings, the shortcuts, the sources,
//     what each paid API spent this month, the searches Find sources
//     asked in the last month and the user's changes to the sites they
//     leave out, see searches.go. It is small and written whole on every
//     change.
//   - briefs/<id>/brief.json holds one brief with its items and stories,
//     see briefs.go. A few hundred posts a day would make
//     every save of one file slow, so each brief has a file of its own.
//   - briefs/<id>/brief.damaged.json is such a file that was damaged, set
//     aside whole, see damaged.go.
//   - briefs/<id>/points.bin holds what the embedding model said of the
//     open brief's texts, see points.go. Only internal/stories writes
//     it, and the next brief takes it over.
//   - briefs/<id>/index.json holds what the counts read of a brief, see
//     index.go. Only the store writes it, when a count had to read the
//     brief whole.
//   - briefs/<id>/pages/<story>.json holds the pages research gave the
//     model for a story, see pages.go, written as each turn of research
//     ends. Forget removes those of a story in no brief.
//   - briefs/<id>/texts.jsonl.zst holds every text the app was given for a
//     brief, whole, see texts.go. Nothing that works while the user waits
//     reads it, and nothing removes it.
//   - laboratory.json holds what came of the last run of the Laboratory's
//     tests, see lab.go. Only internal/lab writes it, and Forget removes it
//     once it is old.
//   - decisions.jsonl is the decision log, one line per act, only ever
//     appended to, see decisions.go.
//
// Every file but the log is written to a new file beside it that then
// takes the old one's place, so a crash in the middle of a write leaves
// the last good file behind.
//
// It is safe to use from several goroutines. Read and Update hand out the
// data under one lock, and nothing handed out may be kept after they
// return.
//
// Who writes what in ethertimes.json, one writer for each part:
//
//   - A source's cursor and health, how far it was read, ReadTo, the
//     address of one that moved, how the last collection ended, and how
//     far what was cut is read again, Reread: only the collection,
//     internal/collect.
//   - How long the steps of a run took, Took, and whether the work on
//     the stories after it was stopped and in which stage, Stopped and
//     StoppedIn: the app's run, as it ends.
//   - What a paid API spent: only collect.Budgets.
//   - A suggested source, the app's own moves of a source's life, the
//     sites asked and how the last search for sources ended: only
//     internal/discover.
//   - The starting sources added, and a source its reader no longer
//     knows removed, and brought back once it knows it again:
//     collect.AddStarting, as the app opens.
//   - The user's acts on a source: only the bindings, through Data.Live,
//     Store.UndoLife, Data.RemoveSource and Data.NameSource, which hold
//     the rules.
//   - A search as it was asked, and what a question research left open
//     cost and whether it was answered and told: only internal/discover,
//     through Data.Asked, OpenAsked and OpenFound.
//   - The user's acts on a search and on the sites left out: only the
//     bindings, cmd/ethertimes-app/searches.go, through Data.AddSearch,
//     PauseSearch, RemoveSearch, PutBackSearch, AddExcluded,
//     RemoveExcluded and PutBackExcluded, which hold the rules.
//   - Letting go of the searches the runs made: Data.ForgetSearches.
//   - The tags, and what the user typed over a suggestion: only the
//     bindings, cmd/ethertimes-app/tags.go, through Data.AddTag, EditTag,
//     EditSuggested, NeverTag and ForgetTag, which hold the rules.
//   - Which stories of different days are one, by hand: only
//     internal/review, through Data.Say.
//
// Who writes what in a brief, through Store.UpdateBrief and
// Store.UpdateOpen, with Store.Newest for an act logged without a
// change, Store.UpdateUnsent for Queue, Reject and their take back on a
// story the newest brief did not send once it went out, and
// Store.UpdateWork for what research and drafting write, which run for
// minutes and follow their story, see work.go. While Publish sends the
// brief, see Hold, all but Publish are refused. The user's act is told so
// at once, and what the app writes by itself goes through AfterSend, which
// waits for the answer, since a send that fails leaves the brief open:
//
//   - Its items: the collection, internal/collect, which also has
//     Store.Forget take the words out of the items of old briefs, see
//     forget.go, and internal/review, as the user fixes the link of a
//     story's main source, see Item.Fixed, and as the story of a post
//     the user bookmarked is taken in, see Item.Bookmarked.
//   - Ethereum's shares of the industry, Brief.Shares: only the
//     collection, internal/collect, from what a dashboard's reader gave.
//   - Which story holds an item: internal/stories, as it groups them,
//     and internal/review, as the user splits one out of a story, see
//     Story.Apart.
//   - What the model said of a story, the event it tells, Story.Beside,
//     Parted and its headline, Ethereum's share of what it is news of,
//     Story.Share, whether it could wait, and its drafts with their marks:
//     only internal/stories. internal/review moves them as two stories
//     merge.
//   - A story's state, its note, the draft picked, the user's own
//     wording and the marks on it, a story of the user's own, and the brief's title, note
//     and order: only internal/review. After the brief went out, only
//     of a story it did not send, and Queued's hand order: its state,
//     and what the work running on it lands with, see UpdateWork, its
//     drafts, the draft picked, its research and its place among those
//     worked on.
//     Marked sent on Substack, the brief takes the order of the email
//     copied and the states that go with it from Brief.WentAsCopied,
//     which internal/publish calls.
//   - Taking a story out of the brief because it joined another that
//     tells the same news: only internal/stories, and only a story no
//     act of the user's names, Brief.Touched and Log.Named, so Undo
//     always finds the story it takes back.
//   - The stories a new brief starts with, those queued in the brief
//     before it, whole, and on each the briefs it waited in,
//     Story.WaitedIn: only the store, as Store.OpenBrief starts it, see
//     carryQueued.
//   - The day a story went into Queued, Story.QueuedOn: only the store,
//     as it writes and reads a brief, see Brief.markQueued.
//   - What research found on a story, Story.Research: only
//     internal/review, as Researched keeps what internal/research gave.
//   - The research a Relaunch ended, Story.Resume: only the bindings,
//     cmd/ethertimes-app/researching.go, through MarkResume as the app
//     quits into a new build, or something it needs is missing, and
//     TakeResumes as it comes back, or nothing is missing any more.
//   - The checks: only internal/brief.
//   - The post in the newsletter service, how far publishing got, the
//     link, its page on Substack beside Ghost's, when it goes out, the
//     email copied and the email as it went out, with the
//     reading time cap it went out under, and the threads, the brief
//     posted on a social network: only internal/publish.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"time"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// Version is the shape of the files. A file of a newer version is not
// opened, so an older build never writes over what a newer one kept. A
// field more is no new shape: an older build keeps it, see Newer.
const Version = 1

// FileName is the app's main file in its folder.
const FileName = "ethertimes.json"

// Newer is the fields of a part of the main file this build does not
// know, which a newer build keeps there. They are read with the part and
// written back as they were, so going from a pull request's build to an
// older one and back loses nothing: the numbers on Searches started over
// that way on 24 December 2026, issue 552. A part removed takes them
// along, and one this build writes new has none. Every part of the file
// has one, held by TestEveryPartOfTheMainFileKeepsAFieldItDoesNotKnow.
// A field taken out of the code stays in the file, since this build no
// longer knows it either, so its name is never given another meaning.
type Newer = json.RawMessage

// Data is what the main file holds.
type Data struct {
	Version int `json:"version"`
	// Settings holds the settings changed from their defaults, see
	// settings.go.
	Settings map[string]SettingValue `json:"settings"`
	// Sources are where collections read from, see sources.go.
	Sources []*Source `json:"sources"`
	// Spent is what each paid API spent in the month it names, see
	// budgets.go.
	Spent map[string]Spend `json:"spent"`
	// LanguageModel is the model picked in Settings, downloaded or not.
	// Empty until Tim picks one, and then the app takes the first it has.
	LanguageModel string `json:"language_model,omitempty"`
	// SpeechModel is the folder of the speech model Dictate hears with,
	// named by hand. Empty is the one in the models folder.
	SpeechModel string `json:"speech_model,omitempty"`
	// LastID is the last id handed out, see NewID.
	LastID int64 `json:"last_id"`
	// Started says the starting sources were added, once, so one Tim
	// removed does not come back, see collect.AddStarting.
	Started bool `json:"started,omitempty"`
	// Collected is how the last collection ended, nil before the first,
	// so the app knows after a restart when it last collected and says
	// how that went, see collect.DueAtStart.
	Collected *CollectionEnd `json:"collected,omitempty"`
	// Reread is how far the collections came reading again what the app cut
	// before 2 January 2027, see collect's reread.
	Reread Reread `json:"reread,omitzero"`
	// Found is how the last run of Find sources ended, nil before the
	// first, so Suggested says it after a restart, see internal/discover.
	Found *FindEnd `json:"found,omitempty"`
	// LinksOpen is the browser profile every link opens in, the setting
	// LinksProfile, see internal/browser. Empty, a link opens where the Mac
	// opens links.
	LinksOpen Where `json:"links_open,omitzero"`
	// Looked is when Find sources last asked something, see
	// internal/discover: each site whether it is a source, by kind and its
	// one name, so a site is asked again only once ProbationBriefs briefs
	// went out, however often stories link to it, and each story of a
	// brief where it started, "origin ", once, which goes once it no
	// longer counts. After a collection the field of Ethereum's makers
	// notes there each maker's domain asked for its homes, "home of ",
	// see discover.Finder.Field.
	Looked map[string]time.Time `json:"looked,omitempty"`
	// Shortcuts are the keys Tim gave the acts of Today in place of the
	// ones they came with, act to key, see shortcuts.go. Empty, every act
	// has its own.
	Shortcuts map[string]string `json:"shortcuts,omitempty"`
	// Searches are the searches Find sources asked Exa in the last month,
	// those paused and those the user added, see searches.go.
	Searches []*Search `json:"searches,omitempty"`
	// Excluded are the user's changes to the sites a search and a story's
	// own links leave out, made on Searches, see Exclusions.
	Excluded Exclusions `json:"excluded,omitzero"`
	// Tags are the people and organisations the brief tags where it goes
	// out, with their accounts, those Tim keeps and those he never wants
	// suggested, see tags.go.
	Tags Tags `json:"tags,omitempty"`
	// Edited is what Tim typed over a suggestion on Tags he has not taken
	// yet, by its account, see EditSuggested.
	Edited map[string]Tag `json:"suggestions_edited,omitempty"`
	// Connected is what the user said by hand of two stories of different
	// days, see connected.go.
	Connected []Connected `json:"connected,omitempty"`
	// Judged is what the user answered of two stories in the Laboratory on 29
	// December 2026. It is only read, see internal/memory: what they say of two
	// stories since stands in Connected alone.
	Judged []Connected `json:"judged,omitempty"`
	Newer  Newer       `json:",embed"`
}

// Where is one profile of one browser: the browser's app, and the folder
// it keeps the profile in, which a rename never changes.
type Where struct {
	App    string `json:"app"`
	Folder string `json:"folder"`
	Newer  Newer  `json:",embed"`
}

// Reread is a pass through the texts that were cut: when it began, whether it has
// brought one back whole, and in which brief the next collection goes on, after the
// link After. No Brief is the newest, and no After its first. Idle is how many
// passes in a row before it brought none.
type Reread struct {
	Began time.Time `json:"began,omitzero"`
	Got   bool      `json:"got,omitempty"`
	Brief string    `json:"brief,omitempty"`
	After string    `json:"after,omitempty"`
	Idle  int       `json:"idle,omitempty"`
	Newer Newer     `json:",embed"`
}

// CollectionEnd is how one collection of every source ended.
type CollectionEnd struct {
	At      time.Time `json:"at"`
	Sources int       `json:"sources"`
	Found   int       `json:"found"`
	Failed  int       `json:"failed"`
	// Stopped is a collection stopped by hand, which kept what it read,
	// or the work on the stories after it stopped by hand.
	Stopped bool `json:"stopped,omitempty"`
	// StoppedIn is the stage of the work on the stories it was stopped
	// in, empty when it was stopped while reading the sources, so
	// Continue after a restart carries on with the stories and reads no
	// source again.
	StoppedIn string `json:"stopped_in,omitempty"`
	// Took is how long its reading and each stage after it took, the
	// reading as "read", see Took, and Units how many units of work each
	// had, see Units.
	Took  Took  `json:"took,omitempty"`
	Units Units `json:"units,omitempty"`
	// Queue says the collection has not queued its stories yet: set as
	// its reading ends, and cleared once the work on its stories ran
	// through and looked for them, Continue and a restart included, see
	// review.AutoQueue.
	Queue bool  `json:"queue,omitempty"`
	Newer Newer `json:",embed"`
}

// FindEnd is how one run of Find sources ended, see internal/discover.
type FindEnd struct {
	At time.Time `json:"at"`
	// Suggested is how many sources it suggested.
	Suggested int `json:"suggested"`
	// Spent is what it cost, in millionths of a dollar, the app's count
	// against the paid APIs' price lists, and Searched how many Exa
	// searches it paid for, so the line under Find sources says what the
	// money bought even when nothing was found.
	Spent    int64 `json:"spent,omitempty"`
	Searched int   `json:"searched,omitempty"`
	// Stopped is a run stopped by hand, which kept what it found.
	Stopped bool `json:"stopped,omitempty"`
	// Unasked is why stories that wanted asking where they started were
	// not, NoSearchKey, SearchSpent or SearchToday, empty when they were or none did.
	Unasked string `json:"unasked,omitempty"`
	// Failed are the ways in whose asking failed, like Exa, and Why
	// the first reason, so the line beside the button says it, after a
	// restart too. What failed is asked again by the next run.
	Failed []string `json:"failed,omitempty"`
	Why    string   `json:"why,omitempty"`
	// After is a run the app started by itself after a collection, a
	// batch of a few searches, not one the user pressed.
	After bool `json:"after,omitempty"`
	// Took is how long each step of it took, see Took.
	Took Took `json:"took,omitempty"`
	// Traced is how many of the stories the user kept their own links
	// tell where they started, and Yours how many of those started at a
	// source the app reads: the share of news the app reads first-hand.
	Traced int `json:"traced,omitempty"`
	Yours  int `json:"yours,omitempty"`
	// Left is how many links of those stories each excluded site took,
	// which the run left out, by site, so Searches says whether a site
	// still earns its place, see Data.Excluded.
	Left map[string]int `json:"left,omitempty"`
	// Unjudged is a run with no language model there: it asked nothing
	// and suggested nothing, since every site is read by the model before
	// it is suggested.
	Unjudged bool `json:"unjudged,omitempty"`
	// Nothing is a run that had nothing new to ask: every story asked,
	// every site and team asked this month. The next collection brings
	// stories to ask.
	Nothing bool  `json:"nothing,omitempty"`
	Newer   Newer `json:",embed"`
}

// Why a run of Find sources asked no search, FindEnd.Unasked.
const (
	NoSearchKey = "no key"
	SearchSpent = "spent"
	// SearchToday is today's share of the month spent, which holds the
	// batch after a collection, see Data.Share.
	SearchToday = "today"
)

// SettingValue is a setting Tim changed, and when.
type SettingValue struct {
	Value     json.RawMessage `json:"value"`
	UpdatedAt time.Time       `json:"updated_at"`
	Newer     Newer           `json:",embed"`
}

// Store is the app's folder, open.
type Store struct {
	// files is the disk in the app, memory in a test.
	files     afero.Fs
	dir, path string
	mu        sync.Mutex
	data      *Data
	now       func() time.Time
	// briefs keeps one writer at a time on the brief files, see briefs.go,
	// and guards index, what the counts read of each brief, kept as each
	// is read or written, and in the brief's folder, see indexOf.
	briefs sync.Mutex
	index  map[string]*briefIndex
	// damaged hears of each damaged brief, under briefs, see HearDamage.
	damaged func(Damage)
	// writes counts the writes of each brief while the app runs, see
	// Writes, under briefs.
	writes map[string]uint64
	// links is what Links gave of each brief, under briefs.
	links map[string][]Choice
	// held is the briefs Publish is sending, which take no act, see
	// Hold, each with what is closed once it is released. It is kept only in memory: a send cut off by a quit is no
	// send in hand when the app starts again.
	held map[string]chan struct{}
	// carried is where the queued stories of each brief went as the
	// next one started, see Home, under briefs.
	carried map[string]carried
	// log is the decision log, see decisions.go.
	log *Log
	// maps keeps one site's map read or written at a time, see Map.
	maps sync.Mutex
	// texts keeps the texts of one brief read or written at a time, and guards
	// had, what hadTexts read of each.
	texts sync.Mutex
	had   map[string]map[string][]uint64
	// lab keeps what the tests of the Laboratory gave read or written at a
	// time, see Lab.
	lab sync.Mutex
}

// Open reads the app's folder dir on files, or starts a new one there.
// now is the clock the app's days go by, time.Now in the app. A test hands
// in one of its own, since the rules of a brief's day read it.
func Open(files afero.Fs, dir string, now func() time.Time) (*Store, error) {
	if err := files.MkdirAll(filepath.Join(dir, BriefsDir), 0o700); err != nil {
		return nil, err
	}
	s := &Store{files: files, dir: dir, path: filepath.Join(dir, FileName), now: now}
	raw, err := afero.ReadFile(files, s.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		s.data = &Data{Version: Version}
	case err != nil:
		return nil, err
	default:
		d := &Data{}
		if err := json.Unmarshal(raw, d); err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", s.path, err)
		}
		if d.Version > Version {
			return nil, fmt.Errorf("%s was written by a newer build of The Ether Times, version %d, so this build leaves it as it is", s.path, d.Version)
		}
		s.data = d
	}
	s.data.fill()
	s.log = &Log{files: files, path: filepath.Join(dir, DecisionsName), now: now}
	return s, nil
}

// fill gives every map and list a value, so the file always says {} and
// [] rather than null, and code never meets a nil map.
func (d *Data) fill() {
	d.Version = Version
	d.keepShortcuts()
	if d.Settings == nil {
		d.Settings = map[string]SettingValue{}
	}
	if d.Sources == nil {
		d.Sources = []*Source{}
	}
	if d.Spent == nil {
		d.Spent = map[string]Spend{}
	}
}

// Dir is the app's folder.
func (s *Store) Dir() string { return s.dir }

// Path is where the main file is.
func (s *Store) Path() string { return s.path }

// Now is the store's clock.
func (s *Store) Now() time.Time { return s.now() }

// Decisions is the decision log.
func (s *Store) Decisions() *Log { return s.log }

// Read hands the data to fn under the lock. fn must not change it.
func (s *Store) Read(fn func(d *Data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.data)
}

// Update hands the data to fn under the lock and writes it when fn
// returns nil. When fn fails, or the write does, the data in memory is put
// back as it was, so memory and the file never disagree.
func (s *Store) Update(fn func(d *Data) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.update(fn)
}

// update is Update with the lock held.
func (s *Store) update(fn func(d *Data) error) error {
	before, err := json.Marshal(s.data)
	if err != nil {
		return err
	}
	undo := func() {
		d := &Data{}
		if json.Unmarshal(before, d) == nil {
			d.fill()
			s.data = d
		}
	}
	if err := fn(s.data); err != nil {
		undo()
		return err
	}
	if err := write(s.files, s.path, s.data); err != nil {
		undo()
		return err
	}
	return nil
}

// write puts v, indented, in a new file beside the one at path, then
// moves it into place, which on one disk is all or nothing. The file is
// readable by its owner only, as a temporary file is made.
func write(files afero.Fs, path string, v any) error {
	body, err := json.MarshalIndent(v, "", "\t")
	if err != nil {
		return err
	}
	return fileio.WriteAtomic(files, path, append(body, '\n'))
}

// NewID gives the next id.
func (d *Data) NewID() int64 {
	d.LastID++
	return d.LastID
}
