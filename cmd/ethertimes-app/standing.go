package main

import "strings"

// How a choice of model stands at rest: whether it can do its work now,
// and if not, what is in the way. Go judges it, from the settings, the
// models folder and whether llama-server is here, and the
// settings only word it, see ModelCard.svelte.
//
// Work in hand is not at rest: a download on its way, one that stopped,
// The settings show that from the download, see models.go.

// Standing is how one choice of model stands, as if it were the one
// chosen, so the settings show a choice made by a click in the frame of
// the click, before Go has heard of it.
type Standing struct {
	// State is "ok" when the model can do its work now, "warn" when the app
	// works with less until a step is taken, and "err" when it does no work
	// without it, see setup.go.
	State string `json:"state"`
	// Says is what the line under the choice says, in the settings' own
	// words: "fetch", one
	// not downloaded yet, "ready", one here, "helper", one here whose helper
	// is still to download, see engine/helper.go, "folder", a speech model in a
	// folder named by hand, which Detail names, and "problem", what a
	// check found wrong, which Detail says.
	Says   string `json:"says"`
	Detail string `json:"detail,omitempty"`
}

// The words of Standing.State and Standing.Says.
const (
	standingOK   = "ok"
	standingWarn = "warn"
	standingErr  = "err"

	saysFetch   = "fetch"
	saysReady   = "ready"
	saysHelper  = "helper"
	saysFolder  = "folder"
	saysProblem = "problem"
)

// hereStanding is how a model that runs on this machine stands, as the
// one chosen. check is the language model's check, see languageCheck,
// and counts only for the model it was made for, the one in use: a model
// chosen by a click is judged by what is on disk until the check is made
// for it. server says whether llama-server is here, without which a model
// answers nothing.
//
// One that is not downloaded is in the way of all the app does, as the user
// asked on 30 December 2026, so it is no warning but an error.
//
// A model here that works says so also when its helper is still to come,
// helper, since it judges and writes without it, only slower.
func hereStanding(installed, inUse bool, check Check, server, helper bool) Standing {
	if !installed {
		return Standing{State: standingErr, Says: saysFetch}
	}
	if inUse && !check.OK {
		return Standing{State: standingErr, Says: saysProblem, Detail: check.Detail}
	}
	if !server {
		return Standing{State: standingErr, Says: saysReady}
	}
	if helper {
		return Standing{State: standingOK, Says: saysHelper}
	}
	return Standing{State: standingOK, Says: saysReady}
}

// speechStanding is how the speech model in use stands. check is the
// speech model's check, see speechCheck, named says its folder was named
// by hand in the settings, and installed that the model in use is in the
// models folder. Only Dictate goes without it, so it is never more than a
// warning. A problem is the check's first line, so the line under the choice
// stays one line.
func speechStanding(check Check, named, installed bool) Standing {
	switch {
	case !check.OK:
		return Standing{State: standingWarn, Says: saysProblem, Detail: firstLine(check.Detail)}
	case named:
		return Standing{State: standingOK, Says: saysFolder, Detail: check.Detail}
	case !installed:
		return Standing{State: standingWarn, Says: saysFetch}
	}
	return Standing{State: standingOK, Says: saysReady}
}

// firstLine is text up to its first line break.
func firstLine(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}
