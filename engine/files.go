package engine

import "github.com/spf13/afero"

// The engine reads and writes the files of the app's folder through an
// afero.Fs, never through os directly. The programs hand it the real disk,
// afero.NewOsFs, and a test hands it memory, afero.NewMemMapFs, because a
// test is about what our code does with a brief or a story, not about
// the drive under it. The file system is held by what owns the files, the
// Engine, a Project and the app's store, and a function that has no owner
// takes it as its first argument. The training records and the timings
// of past searches are held the same way, by Records, which the engine and
// the app's store own and hand to the edits that record, see records.go.
// The fonts installed on the machine are read through the Fonts a machine
// keeps, see Machine.Fonts. The programs point it at the disk's font
// folders, and a test points its own at fonts in memory.
//
// What an outside program reads or writes, llama-server above all, is on
// the real disk whatever the engine is given, because a separate process
// cannot see the memory of this one: llama-server's log and the models.
// Every other file goes through the file system given.
//
// What a path and a file are in a file system, where a path leads, whether
// a name stays inside its folder and a file replaced in one step, is
// engine/fileio, under every part of the engine.

// disk is the real disk, for the files that are on it whatever the engine
// is given: the models, which llama-server reads, and the notes about the
// programs this one started. It is never swapped.
var disk afero.Fs = afero.NewOsFs()
