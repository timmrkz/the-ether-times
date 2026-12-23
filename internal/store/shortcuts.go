package store

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The shortcuts: which key does which act on Today. The acts, their
// names and the keys they came with are the interface's, in
// frontend/src/lib/shortcuts.ts, since only the window hears keys. The
// store keeps the keys Tim chose in place of those, and holds each to the
// shape the window writes:
//
//   - an act is a word of letters, like next or takeIn
//   - a key is one character, with cmd+ and then shift+ before it when
//     they are held, like j, /, shift+z or cmd+k. The space bar is none,
//     as Tim asked on 23 December 2026
//   - an empty key is none: the key that act came with went to another
//
// The window says which keys a Mac keeps for itself, Cmd+Q and the like,
// since it is the window that says why at the field.

// MaxShortcuts is the most acts the file keeps a key for, more than
// Today has, so a file grown by mistake is refused rather than kept.
const MaxShortcuts = 64

// SetShortcuts keeps keys as the shortcuts chosen in place of the ones
// the acts came with, all of them at once, the way the window works them
// out, so a key that moved from one act to another moves in one write.
// An empty map gives every act its own key back.
func (d *Data) SetShortcuts(keys map[string]string) error {
	if len(keys) > MaxShortcuts {
		return fmt.Errorf("there are %d shortcuts, and Today has fewer than %d acts", len(keys), MaxShortcuts)
	}
	taken := map[string]string{}
	for act, key := range keys {
		if !anAct(act) {
			return fmt.Errorf("%q is no act of Today", act)
		}
		if !aKey(key) {
			return fmt.Errorf("%q is no key the window writes", key)
		}
		if key == "" {
			continue
		}
		if other, ok := taken[key]; ok {
			return fmt.Errorf("%s is the key of both %s and %s", key, min(act, other), max(act, other))
		}
		taken[key] = act
	}
	if len(keys) == 0 {
		d.Shortcuts = nil
		return nil
	}
	d.Shortcuts = make(map[string]string, len(keys))
	for act, key := range keys {
		d.Shortcuts[act] = key
	}
	return nil
}

// keepShortcuts drops from the keys read from the file what SetShortcuts
// would refuse, so a file changed by hand or by another build gives no act
// anything but a key, and no key to two acts. Acts are kept in the order
// of their names, the first of two with one key keeps it, and past
// MaxShortcuts the rest go.
func (d *Data) keepShortcuts() {
	if len(d.Shortcuts) == 0 {
		d.Shortcuts = nil
		return
	}
	acts := make([]string, 0, len(d.Shortcuts))
	for act := range d.Shortcuts {
		acts = append(acts, act)
	}
	slices.Sort(acts)
	kept := map[string]string{}
	taken := map[string]bool{}
	for _, act := range acts {
		key := d.Shortcuts[act]
		if len(kept) == MaxShortcuts || !anAct(act) || !aKey(key) || (key != "" && taken[key]) {
			continue
		}
		kept[act] = key
		taken[key] = key != ""
	}
	d.Shortcuts = nil
	if len(kept) > 0 {
		d.Shortcuts = kept
	}
}

// ShortcutsChosen are the keys chosen in place of the acts' own, a copy.
func (d *Data) ShortcutsChosen() map[string]string {
	out := make(map[string]string, len(d.Shortcuts))
	for act, key := range d.Shortcuts {
		out[act] = key
	}
	return out
}

func anAct(act string) bool {
	if act == "" || len(act) > 32 {
		return false
	}
	for i, r := range act {
		if r > unicode.MaxASCII || !unicode.IsLetter(r) || (i == 0 && !unicode.IsLower(r)) {
			return false
		}
	}
	return true
}

func aKey(key string) bool {
	if key == "" {
		return true
	}
	rest := strings.TrimPrefix(key, "cmd+")
	rest = strings.TrimPrefix(rest, "shift+")
	r, n := utf8.DecodeRuneInString(rest)
	return n == len(rest) && r != utf8.RuneError && unicode.IsGraphic(r) && !unicode.IsSpace(r) && !unicode.IsUpper(r)
}
