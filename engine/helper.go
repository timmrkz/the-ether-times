package engine

import (
	"os"
	"path/filepath"
)

// The helper of a language model: a small model that guesses the next few
// words the big one writes, and the big one checks all of them in the one
// pass it would have needed for a single word. So an answer takes fewer
// passes, and the words stay the big model's own: a guess it would not
// have written itself is thrown away. In a trial on the app's own asks,
// 24 December 2026, Gemma 4 26B A4B wrote about 3.3 tokens a pass with its
// helper where it writes one without.
//
// A model answers as well without its helper, only slower, so nothing about
// a helper ever keeps a model from being used: one that is not there, does
// not fit or is not the file it should be is left out, and the log says so.

// helperGuesses is the most tokens the helper guesses before the model
// checks them. Three is what llama.cpp's own guide for these helpers starts
// from, and what was tried on the app's asks. More guesses are more
// often wrong, and each costs the helper a pass.
const helperGuesses = 3

// helperAllowance is what a helper takes beside its weights. It keeps no
// cache of its own, it reads the big model's, so this is the buffers a
// batch is computed in and its output. llama-server b13177 took 90 MiB
// for them on the processor at 32,768 tokens and two slots, twice
// while it started, and a graphics chip takes more, see workingAllowance.
const helperAllowance = 512 << 20

// HelperDir is where the helpers of the language models in dir are, the
// models folder when empty. It is a folder of its own for the reason
// EmbeddingDir is one.
func HelperDir(dir string) string {
	if dir == "" {
		dir = ModelsDir()
	}
	return filepath.Join(dir, "helper")
}

// helperNeeds is the memory a helper takes.
func (m LanguageModel) helperNeeds() int64 { return m.Download + helperAllowance }

// HelperFor is the helper of m this machine would start it with, and
// whether there is one. The app offers its download only then.
func (mc *Machine) HelperFor(m LanguageModel) (LanguageModel, bool) {
	return mc.helperWith(m, warmContext, mc.slots(m.Name, warmContext))
}

// helperWith is HelperFor for m started with a context of ctx tokens for
// each of slots slots. A helper comes after the slots and the least room
// for copies of earlier prompts, see promptCacheLeast: what those save was
// timed on the Mac, and a helper never costs either. A machine that does
// not say how much memory it has runs without.
func (mc *Machine) helperWith(m LanguageModel, ctx, slots int) (LanguageModel, bool) {
	total := mc.machineMemory()
	if m.Helper == nil || total <= 0 {
		return LanguageModel{}, false
	}
	spare := (total - m.needsWith(ctx, slots) - m.Helper.helperNeeds() - memoryHeadroom) >> 20
	return *m.Helper, spare >= promptCacheLeast*int64(slots)
}

// HelperNeeds is the memory the helper of m takes beside it on this
// machine, or 0 where it is not in dir, the models folder when empty, or m
// is started without it.
func (mc *Machine) HelperNeeds(m LanguageModel, dir string) int64 {
	helper, ok := mc.HelperFor(m)
	if !ok || !helper.Installed(HelperDir(dir)) {
		return 0
	}
	return helper.helperNeeds()
}

// helperToStart is the file of the helper the model in the file model is
// started with now, and the memory it takes, or nothing when it is started
// without one.
func (e *Engine) helperToStart(model string, ctx, slots int) (string, int64) {
	known, ok := LanguageModelByName(filepath.Base(model))
	if !ok {
		return "", 0
	}
	helper, ok := e.helperWith(known, ctx, slots)
	dir := HelperDir(filepath.Dir(model))
	if !ok || !helper.Installed(dir) {
		return "", 0
	}
	path := filepath.Join(dir, helper.Name)
	if err := e.checkModel(path, dir, helper); err != nil {
		e.Log.Warn("the language model starts without its helper: %s", err)
		return "", 0
	}
	if err := e.roomWith(model, ctx, slots, helper.helperNeeds()); err != nil {
		e.Log.Info("the language model starts without its helper, there is not enough memory free for both")
		return "", 0
	}
	return path, helper.helperNeeds()
}

// Missing is how many bytes of m are still to download into dir, the
// models folder when empty: all of it, its helper alone, or nothing. A
// helper this machine would not start is not missing.
func (mc *Machine) Missing(m LanguageModel, dir string) int64 {
	var missing int64
	if !m.Installed(dir) {
		missing = m.Download
	}
	if helper, ok := mc.HelperFor(m); ok && !helper.Installed(HelperDir(dir)) {
		missing += helper.Download
	}
	return missing
}

// RemoveHelper deletes the helper of m from dir, the models folder when
// empty, and leaves m, which a server that runs it with the helper is
// started anew for. Without it the answers are the same, only slower.
func (mc *Machine) RemoveHelper(m LanguageModel, dir string) error {
	if m.Helper == nil {
		return nil
	}
	if dir == "" {
		dir = ModelsDir()
	}
	if err := RemoveLanguageModel(*m.Helper, HelperDir(dir)); err != nil {
		return err
	}
	mc.host.renew(filepath.Join(dir, m.Name))
	return nil
}

// OnDisk is how many bytes m takes in dir, the models folder when empty,
// its helper with it.
func (m LanguageModel) OnDisk(dir string) int64 {
	if dir == "" {
		dir = ModelsDir()
	}
	return sizeOf(filepath.Join(dir, m.Name)) + m.HelperOnDisk(dir)
}

// HelperOnDisk is how many bytes the helper of m takes in dir, the models
// folder when empty, or 0 without one.
func (m LanguageModel) HelperOnDisk(dir string) int64 {
	if m.Helper == nil {
		return 0
	}
	return sizeOf(filepath.Join(HelperDir(dir), m.Helper.Name))
}

// sizeOf is the size of the file at path, or 0 when there is none.
func sizeOf(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}
