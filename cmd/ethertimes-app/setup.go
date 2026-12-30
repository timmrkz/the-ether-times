package main

import (
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/rs/zerolog"

	"ethertimes/internal/keys"
	istore "ethertimes/internal/store"
)

// What is still to be set up, worked out here and nowhere else. A row of
// Settings warns by it, the dot on Settings in the sidebar wears the worst of
// it, and Collect, Find, Research and Write wait for it, so the three never
// say different things. On 30 December 2026 the user made a brief without the
// reading model: Settings knew, and nothing else did. A new part that can be
// missing is a case of modelNeeds, keyNeeds or placeSetups, and every place
// shows it.

// Need is one thing that is not set up.
type Need struct {
	// ID is the row of Settings it is said in: a kind of model, a kind of
	// key, the setting of a place Publish sends to, or llama-server.
	ID string `json:"id"`
	// State is standingErr when the app does no work without it, and
	// standingWarn when it works with less.
	State string `json:"state"`
	// Name is what is missing, and Why what is wrong with it.
	Name string `json:"name"`
	Why  string `json:"why"`
	// Find is what Settings is searched for to show its row.
	Find string `json:"find"`
	// Fetching says it is on its way.
	Fetching bool `json:"fetching"`
}

// PlaceSetup is how one place Publish sends to stands, by its setting.
type PlaceSetup struct {
	ID    string `json:"id"`
	Ready bool   `json:"ready"`
	// Needs is what is still missing there, empty once it is ready.
	Needs string `json:"needs"`
	// Typed is what is missing there while its address stands in its field
	// and is saved only once the field is left.
	Typed string `json:"typed"`
}

// Setup is what the window knows of it: what is missing, the worst first,
// and the places Publish sends to, the ones switched off too.
type Setup struct {
	Needs  []Need       `json:"needs"`
	Places []PlaceSetup `json:"places"`
}

// blocks are the names of what the app does no work without.
func (s Setup) blocks() []string {
	var names []string
	for _, n := range s.Needs {
		if n.State == standingErr {
			names = append(names, n.Name)
		}
	}
	return names
}

// serverID is the row of llama-server.
const serverID = "llama-server"

// settingUp is the setup as last looked at.
type settingUp struct {
	mu sync.Mutex
	// models is what is asked how the models stand, Models in the app, set by
	// tellWindow. Nil, in a test of something else, misses nothing.
	models func() ModelsState
	// told is what the window was told last, nil before the first look, and
	// blocked whether it did no work then.
	told    *Setup
	blocked bool
}

// setupNow works out what is missing.
func (s *EtherTimes) setupNow() Setup {
	out := Setup{Needs: []Need{}, Places: []PlaceSetup{}}
	if s.setup.models == nil {
		return out
	}
	out.Needs = append(modelNeeds(s.setup.models()), s.keyNeeds()...)
	out.Places = s.placeSetups()
	for _, p := range out.Places {
		on := false
		s.store.data.Read(func(d *istore.Data) { on = d.On(p.ID) })
		if on && !p.Ready {
			out.Needs = append(out.Needs, Need{ID: p.ID, State: standingWarn, Name: "Publish to " + placeNames[p.ID], Why: p.Needs + ".", Find: placeNames[p.ID]})
		}
	}
	slices.SortStableFunc(out.Needs, func(a, b Need) int { return strings.Compare(a.State, b.State) })
	return out
}

// modelNeeds are the models that cannot do their work, by how each stands,
// which is what its row in Settings shows, see standing.go. Without
// llama-server no model answers, and that is said once.
func modelNeeds(m ModelsState) []Need {
	var out []Need
	if !m.HasServer {
		out = append(out, Need{ID: serverID, State: standingErr, Name: serverID, Why: "Missing. Installing the app again brings it back.", Find: "Language model"})
	}
	add := func(kind, name, model string, st Standing) {
		of := func(state string) func(Download) bool {
			return func(d Download) bool { return d.Kind == kind && d.Name == model && d.State == state }
		}
		n := Need{ID: kind, State: st.State, Name: name, Find: name, Fetching: slices.ContainsFunc(m.Downloads, of("running"))}
		switch {
		case st.State == standingOK && slices.ContainsFunc(m.Downloads, of("failed")):
			// The model is here, and what makes it faster did not come.
			n.State, n.Why = standingWarn, "A download failed."
		case st.State == standingOK, st.Says == saysReady:
			return
		case n.Fetching:
			n.Why = "Downloading."
		case st.Says == saysFetch:
			n.Why = "Not downloaded yet."
		default:
			n.Why = st.Detail
		}
		out = append(out, n)
	}
	chosen, language := "", Standing{State: standingErr, Says: saysProblem, Detail: "None is chosen."}
	for _, v := range m.Language {
		if v.InUse {
			chosen, language = v.Name, v.Standing
		}
	}
	add(kindLanguage, "Language model", chosen, language)
	for _, v := range m.Embedding {
		add(kindEmbedding, "Embedding model", v.Name, v.Standing)
	}
	for _, v := range m.Reading {
		add(kindReading, "Reading model", v.Name, v.Standing)
	}
	for _, v := range m.Speech {
		if v.InUse {
			add(kindSpeech, "Speech model", v.Name, v.Standing)
		}
	}
	return out
}

// keyNeeds are the keys that are missing: the one of each kind of source a
// Collect reads, and Exa's, which research searches with. GitHub's only leaves
// more links unread, and a sign-in to X from before the app read bookmarks
// still posts.
func (s *EtherTimes) keyNeeds() []Need {
	want := []keys.Kind{keys.Exa}
	s.store.data.Read(func(d *istore.Data) { want = append(want, s.kinds.KeysOf(d.Sources)...) })
	var out []Need
	for _, k := range s.Keys() {
		n := Need{ID: string(k.Kind), State: standingErr, Name: k.Title, Find: k.Title}
		switch {
		case k.Again:
			n.State, n.Why = standingWarn, "Connect again to read its bookmarks."
		case k.Saved:
			continue
		case k.Kind == keys.Exa:
			n.Why = "Not saved. Research searches the web with it."
		case slices.Contains(want, k.Kind):
			n.Why = "Not saved. Some sources are read with it."
		case k.Kind == keys.GitHub:
			n.State, n.Why = standingWarn, "Not saved. Most links to GitHub are left unread."
		default:
			// What a place needs to publish is said at the place.
			continue
		}
		out = append(out, n)
	}
	return out
}

// placeNames are the places Publish sends to, as their tiles name them.
var placeNames = map[string]string{
	istore.PublishGhost: "Ghost", istore.PublishSubstack: "Substack", istore.PublishX: "X", istore.PublishFarcaster: "Farcaster",
}

// placeSetups says of each place Publish can send to whether it is ready.
func (s *EtherTimes) placeSetups() []PlaceSetup {
	var ghost, substack string
	s.store.data.Read(func(d *istore.Data) {
		ghost, substack = d.Text(istore.GhostAddress), d.Text(istore.SubstackAddress)
	})
	has := s.store.keys.Has
	_, unsigned := s.xSaved()
	needs := func(id string, ready bool, what string) PlaceSetup {
		if ready {
			what = ""
		}
		return PlaceSetup{ID: id, Ready: ready, Needs: what, Typed: what}
	}
	token := "Needs its token, under Keys"
	address := "Needs its address, and its token under Keys"
	if has(keys.Ghost) {
		token, address = "", "Needs its address"
	}
	if ghost != "" {
		address = token
	}
	onSubstack := needs(istore.PublishSubstack, substack != "", "Needs its address")
	onSubstack.Typed = ""
	return []PlaceSetup{
		{ID: istore.PublishGhost, Ready: address == "", Needs: address, Typed: token},
		onSubstack,
		needs(istore.PublishX, unsigned == nil, "Needs connecting, under Keys"),
		needs(istore.PublishFarcaster, has(keys.Neynar) && has(keys.FarcasterSigner), "Needs the Neynar key and its signer, under Keys"),
	}
}

// Setup says what is still to be set up.
func (s *EtherTimes) Setup() Setup { return s.lookAtSetup() }

// lookAtSetup works out what is missing now, tells the window when that
// changed, and starts what waited for it once nothing the app needs is
// missing any more.
func (s *EtherTimes) lookAtSetup() Setup {
	s.setup.mu.Lock()
	now := s.setupNow()
	blocks := now.blocks()
	freed := s.setup.blocked && len(blocks) == 0
	s.setup.blocked = len(blocks) > 0
	if last := s.setup.told; last == nil || !slices.Equal(last.Needs, now.Needs) || !slices.Equal(last.Places, now.Places) {
		if last == nil || !slices.Equal(last.blocks(), blocks) {
			theLog.line(zerolog.InfoLevel, "app").Strs("missing", blocks).Msg("what the app needs to work was looked at")
		}
		s.setup.told = &now
		setupEvent.to(s.tell, now)
	}
	s.setup.mu.Unlock()
	if freed {
		s.setUpNow()
	}
	return now
}

// missing is why the app does no work now, nil when it can. Work that runs
// already goes on, and stopping it always works.
func (s *EtherTimes) missing() error {
	blocks := s.lookAtSetup().blocks()
	if len(blocks) == 0 {
		return nil
	}
	return errors.New("set this up in Settings first: " + strings.Join(blocks, ", "))
}

// held says the app does no work now, see missing.
func (s *EtherTimes) held() bool { return s.missing() != nil }

// setUpNow starts what waited for the setup: the work on the stories, the
// research a Relaunch ended, and the research of the stories taken into the
// brief meanwhile.
func (s *EtherTimes) setUpNow() {
	s.collecting.ready()
	brief := s.newest()
	if brief == "" || s.review == nil {
		return
	}
	if ids, start := s.resumed(brief); len(ids) > 0 {
		for _, id := range ids {
			s.researchAsked.forget(brief + "/" + id)
		}
		start()
	}
	t, err := s.review.Today(brief)
	if err != nil {
		return
	}
	var waited []string
	for _, row := range t.InBrief {
		if row.ToDraft {
			waited = append(waited, row.ID)
		}
	}
	s.researchAll(brief, waited, func(id string) workAs {
		return workAs{research: true, taken: true, byApp: s.appPicks.has(brief + "/" + id)}
	})
	s.catchUp(t, t.InBrief)
}
