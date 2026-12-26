// Package prompts is the test of the prompts: it asks the local language
// model the app's own questions again, on stories the user has already
// decided about, and counts how often the answers match what they did. The
// session that changes a prompt runs it with make prompts, see
// cmd/ethertimes-prompts, before the change is merged, and it is no part of
// the app.
//
// A prompt cannot be proven right, only better or worse than another on
// the same stories, so everything here is made to compare two versions:
//
//   - The stories are picked once, by Pick, and both versions get the same.
//   - Each version runs its own code. The version before is run by its own
//     checkout, so a change to how a question is put together is tested the
//     same way as a change to its words.
//   - The answers are scored once, by the newer code, Compare, so both are
//     held to the same measure.
//
// What the user did after a story is never in what the model reads of it:
// see Folder.Before.
//
// Three steps are tested, each by the code the app runs. The judge is asked
// Editor.ToJudge, and Write is Editor.Redraft, whole, with its asks for more
// drafts and its fact check. The plan is research.Run.Replan, the questions a
// story's first turn raises, held to what the facts of that turn and of the
// ones after it say.
package prompts

import (
	"time"

	"ethertimes/internal/store"
)

// The prompts that can be tested.
const (
	Judge = "judge"
	Write = "write"
	Plan  = "plan"
)

// Set is the stories one test asks about.
type Set struct {
	Prompt  string  `json:"prompt"`
	Stories []Story `json:"stories"`
}

// Story is one story of a set, and what the user made of it.
type Story struct {
	Brief string `json:"brief"`
	ID    string `json:"id"`
	// Sent says the user sent it, and Hand that they took it into the brief
	// themselves and the app did not, for a brief whose log is there. Good
	// says the judge of that day proposed it, see stories.Proposed, which
	// tells the stories that were in their way from the rest.
	Sent bool `json:"sent,omitempty"`
	Hand bool `json:"hand,omitempty"`
	Good bool `json:"good,omitempty"`
	// For is how many stories of its day one left out stands for, since as
	// many are taken of the few the judge proposed as of the many it did not.
	For float64 `json:"for,omitempty"`
	// Words is its headline and blurb as they went out.
	Words store.Words `json:"words,omitzero"`
}

// Answer is what one version gave for one story, one time.
type Answer struct {
	Brief string `json:"brief"`
	ID    string `json:"id"`
	Time  int    `json:"time"`
	// Letters is how much the model was given to read for it, and Asked a
	// fingerprint of every question, the same in two versions that ask the
	// same.
	Letters int    `json:"letters"`
	Asked   string `json:"asked"`
	// Odds is how likely the judge gave each score, from 1 to 5.
	Odds []float64 `json:"odds,omitempty"`
	// Event and Reach are what the judge says of a story it scored 4 or 5,
	// which order those of one score on Today, see stories.Better.
	Event bool `json:"event,omitempty"`
	Reach int  `json:"reach,omitempty"`
	// Elsewhere puts it under all of Ethereum's news, and Hack before all
	// other news once it is scored 4 or 5, see stories.Standing.
	Elsewhere bool `json:"elsewhere,omitempty"`
	Hack      bool `json:"hack,omitempty"`
	// Drafts is what Write gave.
	Drafts []Draft `json:"drafts,omitempty"`
	// Raised is the questions the plan raised, none where it had none to
	// raise.
	Raised []Raised `json:"raised,omitempty"`
	// Failed is why there is none of them, empty when there is one.
	Failed string `json:"failed,omitempty"`
}

// Draft is a draft as its card shows it. Red is what would be red on it, see
// store.Draft.Unstated.
type Draft struct {
	store.Words
	Red string `json:"red,omitempty"`
}

// Raised is a question the plan raised. Known says the facts it had read
// answer it already, and Found that those of a later turn do, see
// research.Replanned.
type Raised struct {
	Text  string `json:"text"`
	Known bool   `json:"known,omitempty"`
	Found bool   `json:"found,omitempty"`
}

// keep is how long an answer is kept to be used again: as long as the app
// keeps the words of an item.
const keep = 60 * 24 * time.Hour
